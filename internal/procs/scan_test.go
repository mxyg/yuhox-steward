//go:build darwin

package procs

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

const fakePsKey = "ps -axww -o " + "pid=,ppid=,user=,pcpu=,rss=,lstart=,args="

func TestScanWithFake(t *testing.T) {
	fix := readFixture(t, "ps_ax.txt")
	fake := &execx.Fake{Results: map[string]execx.Result{
		fakePsKey: {Stdout: fix},
	}}
	s, err := Scan(context.Background(), fake)
	if err != nil {
		t.Fatalf("Scan 失败：%v", err)
	}
	if len(s.Procs) < 50 {
		t.Fatalf("只回 %d 条", len(s.Procs))
	}
	if len(s.Errors) != 0 {
		t.Errorf("全都读到了却写了 Errors：%v", s.Errors)
	}
	if len(fake.Calls) != 1 || fake.Calls[0] != fakePsKey {
		t.Errorf("ps 的调用形状变了：%v", fake.Calls)
	}
}

func TestScanEmptyOutputIsError(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{fakePsKey: {Stdout: ""}}}
	if _, err := Scan(context.Background(), fake); err == nil {
		t.Fatal("ps 空输出必须报 error，不能交一张空表说「机器上没进程」")
	}
}

func TestScanRunErrorWithGoodOutputGoesToErrors(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{fakePsKey: {
		Stdout: readFixture(t, "ps_small.txt"),
		Stderr: "some noise",
		Err:    errors.New("exit status 1"),
	}}}
	s, err := Scan(context.Background(), fake)
	if err != nil {
		t.Fatalf("输出解析成功了，顶层不该 error：%v", err)
	}
	if len(s.Errors) == 0 || !strings.Contains(s.Errors[0], "exit status 1") {
		t.Errorf("ps 报错这一路必须写进 Errors，得的是 %v", s.Errors)
	}
}

func TestScanReportsDroppedLines(t *testing.T) {
	good := "  123   1 tester             0.5  1024 Mon Sep 21 11:42:12 2026     /bin/cat\n"
	fake := &execx.Fake{Results: map[string]execx.Result{fakePsKey: {
		Stdout: good + "garbage line without shape\n",
	}}}
	s, err := Scan(context.Background(), fake)
	if err != nil {
		t.Fatalf("丢一行不该让整路失败：%v", err)
	}
	if len(s.Errors) != 1 || !strings.Contains(s.Errors[0], "没能完整解析") {
		t.Errorf("丢行必须出现在 Errors：%v", s.Errors)
	}
	if len(s.Procs) != 1 {
		t.Errorf("想要 1 条，得 %d", len(s.Procs))
	}
}
