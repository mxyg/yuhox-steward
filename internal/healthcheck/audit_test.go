package healthcheck

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/stats"
)

func fixture(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", rel))
	if err != nil {
		t.Skipf("借用的夹具读不到（%s）：%v", rel, err)
	}
	return string(b)
}

// TestAuditAllSourcesDead 是这一趟接线的反面考卷：每条命令一个字都不回时，
// 八条规则里除磁盘（statfs 不走命令，读的是真卷）以外**必须全部落 unread**，
// 而且一条都不许开药方。
//
// 这条考的是接线而不是判据：SwapRule 自己测得很严，但 Audit 里把 Disk 的数
// 喂给 Swap、或者把 error 传丢，规则那边照样全绿 —— 上一批就在别处栽过一次。
func TestAuditAllSourcesDead(t *testing.T) {
	r := &execx.Fake{Results: map[string]execx.Result{}}
	rep := Audit(context.Background(), r, Deps{Home: "/nonexistent-for-test", UID: os.Getuid()})
	if len(rep.Items) != 8 {
		t.Fatalf("八条规则该全在，得 %d 条", len(rep.Items))
	}
	for _, it := range rep.Items {
		if it.Key == "disk" {
			continue // 磁盘走 syscall.Statfs，Fake 管不着它，这一格由真机决定
		}
		if it.Status != StatusUnread {
			t.Errorf("%s 在一条命令都没回话的情况下判成了 %s：%s", it.Key, it.Status, it.Value)
		}
		if !strings.HasPrefix(it.Value, "读不到") && !strings.Contains(it.Value, "没标记过") {
			t.Errorf("%s 的 unread 没说清原因：%s", it.Key, it.Value)
		}
		if it.Fix != "" {
			t.Errorf("%s 没判出病却开了药方：%s", it.Key, it.Fix)
		}
	}
	if !strings.Contains(rep.Line, "一条都没判成") && !strings.Contains(rep.Line, "判了 1 条") {
		t.Errorf("总述没如实反映判了几条：%s", rep.Line)
	}
	if rep.Total != len(rep.Items) {
		t.Errorf("total=%d 与 items=%d 对不上：这份契约塌了", rep.Total, len(rep.Items))
	}
	if rep.Scope == "" {
		t.Error("Scope 空着：用户无从知道这一趟故意没查哪几样")
	}
}

// TestAuditWiresEachSourceToItsRule 用真夹具证明"哪条命令的数进了哪条规则"。
// 断言只挑夹具里那几个数：85% 只能来自 memory_pressure，GiB 那句只能来自 vm.swapusage。
func TestAuditWiresEachSourceToItsRule(t *testing.T) {
	r := &execx.Fake{Results: map[string]execx.Result{
		"/usr/bin/vm_stat":                    {Stdout: fixture(t, "stats/testdata/vm_stat.txt")},
		"/usr/sbin/sysctl -n hw.memsize":      {Stdout: fixture(t, "stats/testdata/hw_memsize.txt")},
		"/usr/sbin/sysctl -n vm.swapusage":    {Stdout: fixture(t, "stats/testdata/swap.txt")},
		"/usr/sbin/netstat -ibn":              {Stdout: fixture(t, "stats/testdata/netstat_ibn.txt")},
		"/usr/sbin/netstat -rn":               {Stdout: fixture(t, "stats/testdata/netstat_rn.txt")},
		"/bin/ps -Aceo pid,pcpu,pmem,comm -r": {Stdout: fixture(t, "stats/testdata/ps.txt")},
		"memory_pressure":                     {Stdout: fixture(t, "procs/testdata/memory_pressure.txt")},
	}}
	rep := Audit(context.Background(), r, Deps{Home: "/nonexistent-for-test", UID: os.Getuid(), Now: func() time.Time {
		return time.Date(2026, 9, 27, 12, 0, 0, 0, time.Local)
	}})
	by := map[string]Item{}
	for _, it := range rep.Items {
		by[it.Key] = it
	}
	if got := by["mem_pressure"]; got.Status != StatusOK || !strings.Contains(got.Value, "85%") {
		t.Errorf("内存压力没接上 memory_pressure 的夹具（85%%）：%s / %s", got.Status, got.Value)
	}
	if got := by["swap"]; got.Status == StatusUnread || !strings.Contains(got.Value, "GiB") {
		t.Errorf("交换没接上 vm.swapusage：%s / %s", got.Status, got.Value)
	}
	if got := by["leak_trend"]; got.Status != StatusUnread {
		t.Errorf("没给采样目录时泄漏趋势必须读不到，得 %s：%s", got.Status, got.Value)
	}
	if got := by["thermal"]; got.Status != StatusUnread {
		t.Errorf("pmset 没回话时热告警必须读不到，得 %s：%s", got.Status, got.Value)
	}
	if rep.GeneratedAt == "" {
		t.Error("GeneratedAt 空：界面没法说这份报告是什么时候的")
	}
}

// TestAuditWiresSamplesToHighLoad 走真日分片证明第八条接的是 samples/：
// 最后 1 小时被 Foo 压满的采样历史，体检出来 high_load 这条要判紧并点名 Foo。
// 反面那一半（Samples 为 nil 时整条落 unread、别的条不受牵连）在
// TestAuditAllSourcesDead 里已经钉住。
func TestAuditWiresSamplesToHighLoad(t *testing.T) {
	dir := t.TempDir()
	s, err := stats.OpenSamples(filepath.Join(dir, "samples"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.Local)
	start := now.Add(-3 * time.Hour)
	for i := 0; i < 90; i++ { // 每 2 分钟一拍铺满 3 小时
		st := stats.Stats{WindowSec: 30}
		if i >= 60 {
			st.CPU = stats.CPUStat{BusyPct: 95, Cores: 10}
			st.Procs = []stats.Proc{{PID: 100, CPUPct: 150, Comm: "/Applications/Foo.app/Contents/MacOS/Foo"}}
		} else {
			st.CPU = stats.CPUStat{BusyPct: 12, Cores: 10}
		}
		if err := s.Write(st, start.Add(time.Duration(i)*2*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	r := &execx.Fake{Results: map[string]execx.Result{
		"/usr/bin/vm_stat":                    {Stdout: fixture(t, "stats/testdata/vm_stat.txt")},
		"/usr/sbin/sysctl -n hw.memsize":      {Stdout: fixture(t, "stats/testdata/hw_memsize.txt")},
		"/usr/sbin/sysctl -n vm.swapusage":    {Stdout: fixture(t, "stats/testdata/swap.txt")},
		"/usr/sbin/netstat -ibn":              {Stdout: fixture(t, "stats/testdata/netstat_ibn.txt")},
		"/usr/sbin/netstat -rn":               {Stdout: fixture(t, "stats/testdata/netstat_rn.txt")},
		"/bin/ps -Aceo pid,pcpu,pmem,comm -r": {Stdout: fixture(t, "stats/testdata/ps.txt")},
		"memory_pressure":                     {Stdout: fixture(t, "procs/testdata/memory_pressure.txt")},
	}}
	rep := Audit(context.Background(), r, Deps{Home: "/nonexistent-for-test", UID: os.Getuid(),
		Samples: s, Now: func() time.Time { return now }})
	if rep.Total != len(rep.Items) || len(rep.Items) != 8 {
		t.Fatalf("八条契约塌了：total=%d items=%d", rep.Total, len(rep.Items))
	}
	var hl *Item
	for i := range rep.Items {
		if rep.Items[i].Key == "high_load" {
			hl = &rep.Items[i]
		}
	}
	if hl == nil {
		t.Fatal("第八条没上报告")
	}
	if hl.Status != StatusWarn || !strings.Contains(hl.Value, "Foo") {
		t.Errorf("压满一小时该判紧并点名 Foo：%s / %s", hl.Status, hl.Value)
	}
	if !strings.Contains(hl.Value, "33%") || !strings.Contains(hl.Value, "58 分") {
		t.Errorf("占比与段时长没跟上聚合读数：%s", hl.Value)
	}
	if !strings.Contains(rep.Scope, "高负载归因") {
		t.Errorf("Scope 没把第八条报出来：%s", rep.Scope)
	}
}
