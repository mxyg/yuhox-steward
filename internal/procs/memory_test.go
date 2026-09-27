//go:build darwin

package procs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

const fakeMPKey = "memory_pressure"

func TestParseMemoryPressureRealCapture(t *testing.T) {
	pct, note, err := parseMemoryPressure(readFixture(t, "memory_pressure.txt"))
	if err != nil {
		t.Fatalf("本机实测输出解析失败：%v", err)
	}
	if pct <= 0 || pct > 100 {
		t.Errorf("free%% 读成 %d", pct)
	}
	for _, want := range []string{"System-wide memory free percentage", "68719476736", "16384"} {
		if !strings.Contains(note, want) {
			t.Errorf("note 没带上口径实数 %q：%q", want, note)
		}
	}
}

func TestParseMemoryPressureGarbage(t *testing.T) {
	for _, in := range []string{"", "The system has ... (no percent line)", "percentage: abc%"} {
		if _, _, err := parseMemoryPressure(in); err == nil {
			t.Errorf("输入 %q 竟被判成功 —— 读不到必须 err 非空，不许拿 0 充数", in)
		}
	}
}

func TestMemoryPressureWithFake(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{
		fakeMPKey: {Stdout: readFixture(t, "memory_pressure.txt")},
	}}
	pct, note, err := MemoryPressure(context.Background(), fake)
	if err != nil || pct <= 0 || note == "" {
		t.Fatalf("pct=%d note=%q err=%v", pct, note, err)
	}
}

func TestMemoryPressureRunFailure(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{
		fakeMPKey: {Stdout: "", Stderr: "operation not permitted", Err: errors.New("exit status 2")},
	}}
	pct, note, err := MemoryPressure(context.Background(), fake)
	if err == nil {
		t.Fatal("读不到必须 err 非空")
	}
	if pct != 0 || note != "读不到" {
		t.Errorf("失败路径要明说读不到（0 只是零值占位，err 才是话事人）：%d %q", pct, note)
	}
}
