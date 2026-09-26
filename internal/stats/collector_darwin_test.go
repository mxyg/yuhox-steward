//go:build darwin

package stats

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 真机跑一次：这一条测的是 cgo 那片（host_processor_info），
// 其余测试里的 tick 都是注入的，测不到苹果这个调用到底通不通。
func Test真机采一轮(t *testing.T) {
	c := New(execx.Real{})
	s, err := c.SampleWithin(context.Background(), 1200*time.Millisecond)
	if err != nil {
		t.Fatalf("真机采样失败：%v", err)
	}
	t.Logf("cpu=%.1f%% cores=%d 页大小=%d 已用=%.1fGiB 可回收=%.1fGiB 口=%s rx=%.0f tx=%.0f 窗口=%.2fs",
		s.CPU.BusyPct, s.CPU.Cores, s.Mem.PageSize,
		float64(s.Mem.Used)/1e9, float64(s.Mem.Reclaimable)/1e9,
		s.Net.Iface, s.Net.RxPerSec, s.Net.TxPerSec, s.WindowSec)
	if s.CPU.Error != "" {
		t.Fatalf("CPU 这块在这台机器上就该读得到：%s", s.CPU.Error)
	}
	if s.CPU.BusyPct <= 0 || s.CPU.BusyPct > 100 {
		t.Fatalf("占用率不在 0~100：%v", s.CPU.BusyPct)
	}
	if s.CPU.Cores < 2 {
		t.Fatalf("核心数读成 %d", s.CPU.Cores)
	}
	if s.Mem.PageSize != 16384 {
		t.Fatalf("这台机器页大小 16384，got %d", s.Mem.PageSize)
	}
	if s.Mem.Error != "" || s.Mem.Used == 0 {
		t.Fatalf("内存读不到：%s", s.Mem.Error)
	}
	if s.Net.Iface == "" {
		t.Fatal("没说清算的哪块口")
	}
	if s.Disk.Error != "" || s.Disk.Total == 0 {
		t.Fatalf("磁盘读不到：%s", s.Disk.Error)
	}
	if len(s.Procs) != ProcTop {
		t.Fatalf("前 %d 名，got %d", ProcTop, len(s.Procs))
	}
}

// 连续采三轮：这一条盯的是"每轮都重新问系统"，不是"第一轮的数留在那儿刷"。
func Test真机连采三轮窗口都在走(t *testing.T) {
	c := New(execx.Real{})
	var secs []float64
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(400 * time.Millisecond)
		}
		s, err := c.Sample(context.Background())
		if errors.Is(err, ErrNoWindow) {
			continue // 第一轮只播种，本来就没有窗口
		}
		if err != nil {
			t.Fatalf("第 %d 轮：%v", i, err)
		}
		if s.WindowSec <= 0 {
			t.Fatalf("第 %d 轮窗口 %v：基线没刷新", i, s.WindowSec)
		}
		secs = append(secs, s.WindowSec)
		if s.CPU.Error != "" {
			t.Fatalf("第 %d 轮 CPU 读不到：%s", i, s.CPU.Error)
		}
	}
	if len(secs) != 2 {
		t.Fatalf("三轮里应有两轮出窗口，got %v", secs)
	}
}
