package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/stats"
)

// 主窗口与悬浮球直接吃这份 JSON：键不许缺席，数字不许靠"猜默认值"。
func TestStatsJSON契约(t *testing.T) {
	s := stats.Stats{
		GeneratedAt: "2026-09-26T10:00:00+08:00", WindowSec: 1.5,
		CPU:   stats.CPUStat{BusyPct: 17.6, Cores: 16},
		Mem:   stats.MemStat{Mem: stats.Mem{Total: 68719476736, Used: 4e10, Reclaimable: 2e10, Wired: 8e9, Compressed: 2e9, PageSize: 16384}},
		Swap:  stats.SwapStat{Total: 1 << 30, Used: 262 << 20},
		Net:   stats.NetStat{Iface: "en0", RxPerSec: 1234, TxPerSec: 567},
		Disk:  stats.DiskStat{Total: 1 << 40, Free: 1 << 38},
		Procs: []stats.Proc{{PID: 1, CPUPct: 60, MemPct: 1, Comm: "X"}},
		Host:  stats.HostInfo{GOOS: "darwin", Arch: "arm64"},
	}
	got, err := StatsJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"generatedAt", "windowSec", "cpu", "mem", "swap", "net", "disk", "procs", "host"} {
		if _, ok := m[k]; !ok {
			t.Errorf("顶层键 %s 缺席：界面会把它读成 0", k)
		}
	}
	if !strings.Contains(got, `"pageSize": 16384`) {
		t.Error("页大小要随 mem 一起出去：界面不许自己假设 4096")
	}
}

// 取不到的那一块必须"带着话出去"，而且数值仍是 0 —— 界面对 0 + error 的组合印"读不到"。
// 这条锁的是最容易被偷懒写坏的地方：把 error 咽掉、留个 0 在界面上显示"占用 0%"。
func TestStatsJSON取不到时不装作是零(t *testing.T) {
	s := stats.Stats{
		CPU:  stats.CPUStat{Error: "这个平台的 CPU 实采还没做"},
		Net:  stats.NetStat{Error: "没有可算的网卡"},
		Mem:  stats.MemStat{Error: "缺 active 这一项，算不出可信的内存口径"},
		Host: stats.HostInfo{GOOS: "linux"},
	}
	got, err := StatsJSON(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"error": "这个平台的 CPU 实采还没做"`, `"error": "没有可算的网卡"`, `"error": "缺 active 这一项，算不出可信的内存口径"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("读不到的话没带到界面（缺 %s）：%s", want, got)
		}
	}
	if !strings.Contains(got, `"busyPct": 0`) {
		t.Fatalf("读不到时数值必须还是 0（界面对 0+error 印「读不到」，对 0+无 error 印「占用零」）：%s", got)
	}
}

func TestStatsHuman每块各自表态(t *testing.T) {
	s := stats.Stats{WindowSec: 1,
		Mem:   stats.MemStat{Mem: stats.Mem{Total: 100 << 30, Used: 40 << 30, Reclaimable: 50 << 30}},
		Procs: []stats.Proc{{PID: 7, CPUPct: 55.5, Comm: "Qoder CN"}}}
	h := StatsHuman(s)
	for _, want := range []string{"CPU", "已用", "可回收", "Qoder CN"} {
		if !strings.Contains(h, want) {
			t.Errorf("人读出口里少了 %q：\n%s", want, h)
		}
	}
	if strings.Contains(h, "提速") {
		t.Error("不许出现「提速」这种没口径的说法（能力矩阵文末红线）")
	}
	// 七块一块都不能少：没采到的那块也要占一行，空着不印会被读成"没问题所以不写"。
	if n := len(strings.Split(strings.Trim(h, "\n"), "\n")); n != 6 {
		t.Errorf("人读出口应固定 6 行（CPU/内存/交换/网速/磁盘/进程），got %d：\n%s", n, h)
	}
}

func TestStatsHuman读不到就印读不到(t *testing.T) {
	s := stats.Stats{CPU: stats.CPUStat{Error: "未实现"}, Net: stats.NetStat{Error: "没有可算的网卡"},
		Mem: stats.MemStat{Error: "vm_stat 没认出页大小"}, Swap: stats.SwapStat{Error: "形状不认识"},
		Disk: stats.DiskStat{Error: "问不到"}, ProcsErr: "ps 没认出一条"}
	h := StatsHuman(s)
	for _, line := range strings.Split(h, "\n") {
		if !strings.Contains(line, "读不到") {
			t.Errorf("每一块都得说「读不到（原因）」，这块偷偷留了 0：%s", line)
		}
	}
	if strings.Contains(h, "0.0%") || strings.Contains(h, "0.0 B/s") {
		t.Errorf("读不到时不许把 0 印成测量值：\n%s", h)
	}
}
