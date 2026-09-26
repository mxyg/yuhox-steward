package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/stats"
)

// StatsJSON 是界面（主窗口、悬浮球）吃的那份契约。缩进是为了人能直接 diff，
// 界面走的是同一份键名——不给"给人看的 JSON"和"给界面的 JSON"两套口径。
func StatsJSON(s stats.Stats) (string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}

// gib 只用于展示；JSON 里一律字节。
func gib(n uint64) string { return fmt.Sprintf("%.1f GiB", float64(n)/float64(1<<30)) }

func rate(bps float64) string {
	if bps < 1e6 {
		return fmt.Sprintf("%.0f KB/s", bps/1e3)
	}
	return fmt.Sprintf("%.1f MB/s", bps/1e6)
}

// block 是每一块唯一的表态方式：要么给数，要么给"读不到（为什么）"。
// 空着不印和把 0 印成测量值都不许出现——0 会被读成"这块没问题"。
func block(name, value, reason string) string {
	if reason != "" {
		return name + "：读不到（" + reason + "）"
	}
	return name + "：" + value
}

// StatsHuman 一行一块。内存那条把口径写在脸上（已用 = active+wired+压缩），
// 因为"可回收"常常比"已用"还大，不写清就会被读成机器快满了。
func StatsHuman(s stats.Stats) string {
	var lines []string
	lines = append(lines, block("CPU",
		fmt.Sprintf("%.1f%%（%d 核，窗口 %.2fs）", s.CPU.BusyPct, s.CPU.Cores, s.WindowSec), s.CPU.Error))
	lines = append(lines, block("内存",
		"已用 "+gib(s.Mem.Used)+"，可回收 "+gib(s.Mem.Reclaimable)+
			"（已用=活动+wired+压缩；wired "+gib(s.Mem.Wired)+"、压缩 "+gib(s.Mem.Compressed)+"，共 "+gib(s.Mem.Total)+"）",
		s.Mem.Error))
	lines = append(lines, block("交换", "已用 "+gib(s.Swap.Used)+"/"+gib(s.Swap.Total), s.Swap.Error))
	lines = append(lines, block("网速["+s.Net.Iface+"]",
		"收 "+rate(s.Net.RxPerSec)+"、发 "+rate(s.Net.TxPerSec)+
			"（累计 收 "+gib(s.Net.TotalIn)+"、发 "+gib(s.Net.TotalOut)+"）", s.Net.Error))
	lines = append(lines, block("磁盘 /", "剩 "+gib(s.Disk.Free)+"/"+gib(s.Disk.Total)+"（可用口径，不含留给系统的保留块）", s.Disk.Error))
	if s.ProcsErr != "" {
		lines = append(lines, block("进程", "", s.ProcsErr))
	} else {
		var ps []string
		for _, p := range s.Procs {
			ps = append(ps, fmt.Sprintf("%s(%d) %.1f%%", p.Comm, p.PID, p.CPUPct))
		}
		lines = append(lines, block("最烧 CPU 的进程", strings.Join(ps, "、"), ""))
	}
	return strings.Join(lines, "\n")
}
