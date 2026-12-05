//go:build windows

package procs

import (
	"context"
	"fmt"
	"sort"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/redact"
)

// Windows 侧的进程采集，全部走 x/sys 原生 API，不起子进程：
//
//   - 枚举：CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS) —— 一次快照给出
//     pid / ppid / exe 名。快照是采集瞬间的机器状态，先取表再逐个开句柄补详情，
//     慢一步的进程读不到详情就如实置空，绝不拿猜补。
//   - 全路径：OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION) +
//     QueryFullProcessImageName —— Toolhelp 的 szExeFile 只有名字，没有路径。
//     大量系统进程会拒绝 OpenProcess（Access Denied），那是读到的真实形状，
//     这些行 Comm 退回快照里的 exe 名，其余字段（路径/启动时间/内存）置空。
//   - 启动时间与 CPU：GetProcessTimes —— CreationTime 填 Started（与 darwin 的
//     lstart 同一布局，登记处比对 pid 复用用的就是它）；kernel+user 累计除以
//     进程存活时长得 CpuPct，与 ps pcpu 的「存活期平均」口径同族（不是瞬时值）。
//   - 内存：GetProcessMemoryInfo 的工作集（WorkingSetSize）→ RssKB，不做二次加工。
//
// 纪律与 darwin 侧一致：读不到的字段如实置空（User/Args 两格 Windows 这一路
// 本来就读不到，恒为空串），0 只是 Go 的零值占位，界面对这几格不许印 0 的语义。
// 一条进程都没枚举到返回 error —— 快照 API 失败和「机器上没进程」必须分家。

// psapi 是 GetProcessMemoryInfo 的老家（kernel32 有同名转发，走 psapi 更稳）。
var psapi = windows.NewLazySystemDLL("psapi.dll")

var procGetProcessMemoryInfo = psapi.NewProc("GetProcessMemoryInfo")

// procMemoryCounters 对应 PROCESS_MEMORY_COUNTERS（与 C 侧布局逐字段对齐）。
type procMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

func Scan(ctx context.Context, _ execx.Runner) (Snapshot, error) {
	procs, unreadable, err := enumerateProcs()
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Procs: procs}
	if unreadable > 0 {
		s.Errors = append(s.Errors, fmt.Sprintf(
			"%d 个进程的路径/启动时间/内存/CPU 这一趟读不到（OpenProcess 被系统拒绝，系统进程常见）："+
				"这些行的对应格按读不到处理，Comm 退回快照里的 exe 名，别把空格当成 0", unreadable))
	}
	return s, nil
}

// enumerateProcs 取一次全表。第二个返回值是「开了句柄但详情没读全」的行数。
func enumerateProcs() ([]Proc, int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, 0, fmt.Errorf("CreateToolhelp32Snapshot 失败，进程表这一趟没取到：%w", err)
	}
	defer windows.CloseHandle(snap)

	var out []Proc
	unreadable := 0
	now := time.Now()
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	if err := windows.Process32First(snap, &e); err != nil {
		return nil, 0, fmt.Errorf("Process32First 失败，快照读不出第一行：%w", err)
	}
	for {
		if e.ProcessID > 0 {
			// pid 0（System Idle Process，内核的占位行）与 darwin 侧口径一致：不进表。
			p, ok := readOneProc(&e, now)
			if !ok {
				unreadable++
			}
			out = append(out, p)
		}
		if err := windows.Process32Next(snap, &e); err != nil {
			break // ERROR_NO_MORE_FILES 是正常收尾，别的错误也停：半张表比死循环强
		}
	}
	if len(out) == 0 {
		return nil, 0, fmt.Errorf(
			"快照枚举出 0 条进程 —— Toolhelp 快照在这台机器上从没空过，按读不到处理，不是「没进程在跑」")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pid < out[j].Pid })
	return out, unreadable, nil
}

// readOneProc 把快照里的一条补成 Proc。ok=false 表示详情没读全（OpenProcess 被拒），
// 此时 Comm 用快照里的 exe 名兜底，其余读不到的字段一律零值。
func readOneProc(e *windows.ProcessEntry32, now time.Time) (Proc, bool) {
	p := Proc{
		Pid:  int(e.ProcessID),
		Ppid: int(e.ParentProcessID),
		Comm: windows.UTF16ToString(e.ExeFile[:]),
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
	if err != nil {
		return p, false // 系统进程的常态：不猜路径、不编启动时间
	}
	defer windows.CloseHandle(h)
	ok := true

	// 全路径。Toolhelp 只给名字，路径必须问进程自己。
	if path := queryImageName(h); path != "" {
		comm, _ := redact.Secrets(path)
		p.Comm = comm
	} else {
		ok = false
	}

	// 启动时间 + CPU 累计。Started 布局与 darwin 的 ps lstart 对齐
	// （登记处比「pid 是不是换了进程」用字符串相等，两边必须同一形状）。
	created, cpuSecs, tErr := procTimes(h)
	if tErr == nil {
		p.Started = created.Format("Mon Jan _2 15:04:05 2006")
		if live := now.Sub(created).Seconds(); live > 0 {
			p.CpuPct = cpuSecs * 100 / live
		}
	} else {
		ok = false
	}

	// 内存工作集。
	if ws := workingSet(h); ws > 0 {
		p.RssKB = ws / 1024
	} else {
		ok = false
	}
	return p, ok
}

func queryImageName(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_PATH*4)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// procTimes 取创建时间与 kernel+user 累计 CPU 秒。
func procTimes(h windows.Handle) (time.Time, float64, error) {
	var create, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &create, &exit, &kernel, &user); err != nil {
		return time.Time{}, 0, err
	}
	if create.Nanoseconds() == 0 {
		return time.Time{}, 0, fmt.Errorf("CreationTime 读出来是 0，时间这一格读不出")
	}
	created := time.Unix(0, create.Nanoseconds()).Local()
	// kernel/user 两个 Filetime 装的是 100ns 单位的**时长**，不是时间戳：
	// Filetime.Nanoseconds() 会按时间戳减掉 1601→1970 的纪元偏移，对时长是错的，
	// 所以这里直接拼原始 64 位、按 100ns 换算。
	dur := func(ft windows.Filetime) float64 {
		return float64(uint64(ft.HighDateTime)<<32|uint64(ft.LowDateTime)) * 1e-7
	}
	return created, dur(kernel) + dur(user), nil
}

// workingSet 问 psapi!GetProcessMemoryInfo 拿工作集字节数。
func workingSet(h windows.Handle) uint64 {
	var m procMemoryCounters
	m.CB = uint32(unsafe.Sizeof(m))
	r, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.CB))
	if r == 0 {
		return 0
	}
	return uint64(m.WorkingSetSize)
}

// Args 与 User 两格的 Windows 口径，写在这免得每个读的人重新猜一遍：
// 整条命令行要 NtQueryInformationProcess（undocumented，且跨进程读参数缓冲的
// 形状随位宽/系统版本变），用户名要开 Token 查 SID（系统进程全被拒）。
// 两格这一路都不做，恒为空串 —— 是「读不到」，不是「没有参数/没有用户」。
