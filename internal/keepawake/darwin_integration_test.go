//go:build integration && darwin

package keepawake

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

// §2.1 的验收口径（真机才跑，默认跳过；在 tools/verify/s1a.sh 里点名跑）：
//  1. 断言行出现在 `pmset -g assertions` 且 pid 属于我们这个进程；
//  2. named: 后面是我们给的那句产品字；
//  3. Release 之后 5 秒内该行消失 —— 这条是"进程死了不会留下永不休眠的机器"的证据。
func TestAssertionVisibleAndGoneOnRelease(t *testing.T) {
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Release() })

	pid := "pid " + strconv.Itoa(os.Getpid()) + "("
	out := assertions(t)
	if !strings.Contains(out, pid) {
		t.Fatalf("断言没归到我们这个 pid 上：\n%s", out)
	}
	if !strings.Contains(out, reasonSystem) {
		t.Fatalf("named: 里没看到我们那句产品字 %q：\n%s", reasonSystem, out)
	}

	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !strings.Contains(assertions(t), pid) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("Release 之后 5 秒内断言行没消失")
}

// 换模式不许在系统里叠出两条我们的断言。
func TestModeSwitchDoesNotStackAssertions(t *testing.T) {
	h, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	if err := h.Hold(ModeDisplayAndSystem); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Release() })

	pid := "pid " + strconv.Itoa(os.Getpid()) + "("
	n := strings.Count(assertions(t), pid)
	if n != 1 {
		t.Fatalf("系统里同时挂着我们 %d 条断言，换模式没撤旧的：\n%s", n, assertions(t))
	}
}

func assertions(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, errStr, err := (execx.Real{}).Run(ctx, sysinfo.Pmset, "-g", "assertions")
	if err != nil {
		t.Fatalf("pmset -g assertions 跑不起来（返回码不算判据，但这里要看原文）：%v %s", err, errStr)
	}
	return out
}
