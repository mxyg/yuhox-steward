//go:build windows

package procs

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/yuhox/steward/internal/execx"
)

// x/sys 没包 MEMORYSTATUSEX，自己按 C 侧布局逐字段对齐（cb 必须先填结构大小）。
type memoryStatusEx struct {
	Length               uint32
	DwMemoryLoad         uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").
	NewProc("GlobalMemoryStatusEx")

// MemoryPressure 取 GlobalMemoryStatusEx 的「可用物理内存 / 总物理内存」。
//
// 与 darwin 的 memory_pressure 同族但不同名：苹果那条是它自己算的
// System-wide memory free percentage；Windows 没有等价的单条 API，
// 这里给的是 GlobalMemoryStatusEx 两个原始数相除。两个口径必须各说各的名字，
// note 里写清出处，不许把这一条冒充苹果那条。
//
// 取不到时 err 必须非空，返回值里的 0 只是 Go 的零值占位，
// 界面必须先判 err、err 非空就印「读不到」——和 darwin 同一族规矩。
func MemoryPressure(ctx context.Context, _ execx.Runner) (int, string, error) {
	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	r, _, callErr := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return 0, "读不到", fmt.Errorf(
			"GlobalMemoryStatusEx 失败（%v），内存压力这一格读不出", callErr)
	}
	if st.TotalPhys == 0 {
		return 0, "读不到", fmt.Errorf(
			"GlobalMemoryStatusEx 给的总物理内存是 0，分母不能用，这一格读不出")
	}
	pct := int(st.AvailPhys * 100 / st.TotalPhys)
	note := fmt.Sprintf("口径：GlobalMemoryStatusEx 的可用物理内存/总物理内存（%d/%d 字节）",
		st.AvailPhys, st.TotalPhys)
	return pct, note, nil
}
