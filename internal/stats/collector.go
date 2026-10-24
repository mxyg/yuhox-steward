package stats

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 命令一律绝对路径（沿 S1-a：root 半边只有 /bin:/sbin:/usr/bin:/usr/sbin）。
// 磁盘不走命令，用 syscall.Statfs；默认路由从 CmdNetstat 的 -rn 那份读，见 DefaultIfaces。
const (
	CmdVmStat  = "/usr/bin/vm_stat"
	CmdNetstat = "/usr/sbin/netstat"
	CmdPS      = "/bin/ps"
	CmdSysctl  = "/usr/sbin/sysctl"

	// ProcTop 是界面"谁在烧机器"那一栏的行数。
	ProcTop = 5

	// DefaultProcsEverySec 是连续流里进程榜的重取节奏（秒）。榜要跑一次 `ps -r`，
	// 而球面那一档 1 秒一个点吃的是 tick 与网卡计数——两件事不该按同一个节奏烧。
	DefaultProcsEverySec = 5.0
)

// ErrNoWindow 表示这是本进程的第一个采样点：绝对值已经有了，
// 但 CPU 占用与网速都是差值量，没有第二个点就只能说"还在采"，不许报数。
var ErrNoWindow = errors.New("还没有两个采样点")

type CPUStat struct {
	BusyPct float64 `json:"busyPct"`
	Cores   int     `json:"cores"`
	Error   string  `json:"error,omitempty"`
}

type MemStat struct {
	Mem
	Error string `json:"error,omitempty"`
}

type NetStat struct {
	Iface    string  `json:"iface"`
	RxPerSec float64 `json:"rxPerSec"`
	TxPerSec float64 `json:"txPerSec"`
	TotalIn  uint64  `json:"totalIn"`
	TotalOut uint64  `json:"totalOut"`
	Error    string  `json:"error,omitempty"`
}

type DiskStat struct {
	Total uint64 `json:"total"`
	Free  uint64 `json:"free"`
	Error string `json:"error,omitempty"`
}

type SwapStat struct {
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
	Error string `json:"error,omitempty"`
}

type HostInfo struct {
	GOOS     string `json:"goos"`
	Arch     string `json:"arch"`
	MemTotal uint64 `json:"memTotal"`
	PageSize uint64 `json:"pageSize"`
}

// Stats 是界面的唯一实采契约。每一块自带 Error：
// Error 非空 ⇒ 那块数字全是 0，界面那一格必须印「读不到」，不许印 0。
type Stats struct {
	GeneratedAt string   `json:"generatedAt"`
	WindowSec   float64  `json:"windowSec"`
	CPU         CPUStat  `json:"cpu"`
	Mem         MemStat  `json:"mem"`
	Swap        SwapStat `json:"swap"`
	Net         NetStat  `json:"net"`
	Disk        DiskStat `json:"disk"`
	Procs       []Proc   `json:"procs"`
	ProcsErr    string   `json:"procsError,omitempty"`
	// ProcsAgeSec 说这份榜是几秒前取的：0 = 就是这一轮取的。
	// 连续流里榜降一档（见 Collector.ProcsEvery），沿用上一份时这一格必须自己说得出年龄，
	// 不然屏幕上那三行"谁在烧"会把 5 秒前的数当成这一秒的。
	ProcsAgeSec float64  `json:"procsAgeSec"`
	Host        HostInfo `json:"host"`
}

// Collector 只存上一轮的**原始量**（tick 累计、网卡字节累计），不存"上一轮算出的速度"。
// 存速度会让换窗口、补采样都得重算一遍历史，而原始量摊任何窗口都是同一条式子。
type Collector struct {
	R     execx.Runner
	Ticks func() (Ticks, int, error)
	Now   func() time.Time

	// ProcsEvery > 0 时进程榜按这个节奏重取，中间沿用上一份（ProcsAgeSec 报年龄）。
	// 只有连续流需要降档：`stats --json` 那种一次性的命令留 0，每个点各取一次——
	// 拿一份几秒前的榜答"现在谁在烧"是假话。
	ProcsEvery time.Duration

	lastProcs    []Proc
	lastProcsErr string
	lastProcsAt  time.Time

	prevTicks Ticks
	prevNet   NetPair
	prevAt    time.Time
	have      bool
}

func New(r execx.Runner) *Collector {
	return &Collector{R: r, Ticks: ReadTicks, Now: time.Now}
}

func (c *Collector) run(ctx context.Context, name string, args ...string) string {
	out, _, err := c.R.Run(ctx, name, args...)
	if err != nil {
		return "" // 交给各解析器：拿不到可信输出就是读不出
	}
	return out
}

type point struct {
	ticks    Ticks
	net      NetPair
	iface    string
	cpuErr   error
	netErr   error
	mem      Mem
	memErr   error
	swap     SwapStat
	disk     DiskStat
	procs    []Proc
	procsErr string
	procsAt  time.Time
	host     HostInfo
}

// readPoint 取一次绝对量。差值一律不在这里算——这里算不出窗口。
// now 由调用方给：测试里 Now 每调一次就走一格，这里再调一次会把窗口挪歪。
func (c *Collector) readPoint(ctx context.Context, now time.Time) point {
	p := point{host: HostInfo{GOOS: runtime.GOOS, Arch: runtime.GOARCH}}
	p.ticks, _, p.cpuErr = c.Ticks()

	vmOut := c.run(ctx, CmdVmStat)
	p.host.MemTotal = parseUintLine(c.run(ctx, CmdSysctl, "-n", "hw.memsize"))
	if pages, pageSize, err := ParseVMStat(vmOut); err != nil {
		p.memErr = err
	} else {
		p.host.PageSize = pageSize
		m, err := MemView(pages, pageSize, p.host.MemTotal)
		if err != nil {
			p.memErr = err
		} else {
			p.mem = m
		}
	}

	counters, err := ParseNetIBN(c.run(ctx, CmdNetstat, "-ibn"))
	if err != nil {
		p.netErr = err
	} else {
		ifaces := NetIfaces(counters, DefaultIfaces(c.run(ctx, CmdNetstat, "-rn")))
		if pair, e := SumNet(counters, ifaces); e != nil {
			p.netErr = e
		} else {
			p.net, p.iface = pair, strings.Join(ifaces, ",")
		}
	}

	if total, used, e := ParseSwap(c.run(ctx, CmdSysctl, "-n", "vm.swapusage")); e != nil {
		p.swap.Error = e.Error()
	} else {
		p.swap = SwapStat{Total: total, Used: used}
	}

	if total, free, e := DiskUsage("/"); e != nil {
		p.disk.Error = e.Error()
	} else {
		p.disk = DiskStat{Total: total, Free: free}
	}

	// 进程榜按节奏重取，没到点的沿用上一份：连续流是 1 秒一个点连着一整天跑的，
	// 而 `ps -r` 一次要摊 961 行（本机实测 0.03 秒）——为一列 5 秒不会变的榜每秒起一个进程，
	// 这笔账不划算。沿用时必须把年龄如实带出去，界面才知道那一列是几秒前的。
	if c.ProcsEvery > 0 && !c.lastProcsAt.IsZero() && now.Sub(c.lastProcsAt) < c.ProcsEvery {
		p.procs, p.procsErr, p.procsAt = c.lastProcs, c.lastProcsErr, c.lastProcsAt
		return p
	}
	if procs, e := ParsePS(c.run(ctx, CmdPS, "-Aceo", "pid,pcpu,pmem,comm", "-r"), ProcTop); e != nil {
		p.procsErr = e.Error()
	} else {
		p.procs = procs
	}
	p.procsAt = now
	c.lastProcs, c.lastProcsErr, c.lastProcsAt = p.procs, p.procsErr, now
	return p
}

// Sample 采一个点。第一次只播种并返回 ErrNoWindow：那一轮的 CPU 与网速全是"还没采到"，
// 而不是 0%、0 B/s。
func (c *Collector) Sample(ctx context.Context) (Stats, error) {
	now := c.Now()
	p := c.readPoint(ctx, now)

	s := Stats{
		GeneratedAt: now.Format(time.RFC3339),
		Host:        p.host,
		Mem:         MemStat{Mem: p.mem},
		Swap:        p.swap,
		Disk:        p.disk,
		Procs:       p.procs,
		ProcsErr:    p.procsErr,
		ProcsAgeSec: round1(now.Sub(p.procsAt).Seconds()),
		Net:         NetStat{Iface: p.iface, TotalIn: p.net.In, TotalOut: p.net.Out},
	}
	if p.memErr != nil {
		s.Mem = MemStat{Error: p.memErr.Error()}
	}
	if p.netErr != nil {
		s.Net = NetStat{Error: p.netErr.Error()}
	}

	if !c.have {
		c.prevTicks, c.prevNet, c.prevAt, c.have = p.ticks, p.net, now, true
		return s, ErrNoWindow
	}
	secs := now.Sub(c.prevAt).Seconds()
	s.WindowSec = secs

	if p.cpuErr != nil {
		s.CPU.Error = p.cpuErr.Error()
	} else if pct, cores, e := BusyPct(c.prevTicks, p.ticks); e != nil {
		s.CPU.Error = e.Error()
	} else {
		s.CPU = CPUStat{BusyPct: pct, Cores: cores}
	}

	if p.netErr == nil {
		if rx, tx, e := NetRate(c.prevNet, p.net, secs); e != nil {
			// 累计字节还是真话，速度不是：留着总数，只把速度这一格标成读不到。
			s.Net.Error = e.Error()
		} else {
			s.Net.RxPerSec, s.Net.TxPerSec = rx, tx
		}
	}

	c.prevTicks, c.prevNet, c.prevAt = p.ticks, p.net, now
	return s, nil
}

// SampleWithin 给一次性的读法（CLI、界面开机第一屏）：先播种，等 gap，再采第二点。
// 窗口用的是两次 Now 的真实差，不是 gap —— 命令本身要跑多久不由我们决定。
func (c *Collector) SampleWithin(ctx context.Context, gap time.Duration) (Stats, error) {
	if _, err := c.Sample(ctx); err != nil && !errors.Is(err, ErrNoWindow) {
		return Stats{}, err
	}
	select {
	case <-ctx.Done():
		return Stats{}, ctx.Err()
	case <-time.After(gap):
	}
	return c.Sample(ctx)
}

// round1 把秒数收成一位小数：榜的年龄给人看的是"半秒前"还是"四秒前"，不是纳秒。
func round1(v float64) float64 { return math.Round(v*10) / 10 }

var tickNames = [4]string{"user", "system", "idle", "nice"}// BusyPct 把两次 tick 摊成 0~100 的占用率。
// busy = user + system + nice（低优先级任务也在烧 CPU，活动监视器就这么算）。
// 没有增量时报错而不是返回 0：0% 会被读成「这台机器闲着」。
func BusyPct(prev, cur Ticks) (pct float64, cores int, err error) {
	for i, t := range cur {
		if t < prev[i] {
			return 0, 0, fmt.Errorf("CPU %s tick 往回走了（%d→%d），这一轮占用率读不出", tickNames[i], prev[i], t)
		}
	}
	busy := (cur[0] - prev[0]) + (cur[1] - prev[1]) + (cur[3] - prev[3])
	idle := cur[2] - prev[2]
	if busy+idle == 0 {
		return 0, 0, errors.New("窗口内 CPU tick 没有变化，占用率读不出（不是 0%）")
	}
	return float64(busy) * 100 / float64(busy+idle), runtime.NumCPU(), nil
}

func parseUintLine(s string) uint64 {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
