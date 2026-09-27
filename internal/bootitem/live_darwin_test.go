//go:build darwin

package bootitem

// 真机活测：`go test -short` 会跳过它。它只读，绝不 bootout/bootstrap ——
// 这一点由 readOnlyRunner 在每次 Run 的入口把关：见到写侧命令立刻让测试失败。
// 这台机器上用户的 agent（openclaw、ollama、redis 等）正在跑，误关一个是事故，不是"测试结果"。

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

type readOnlyRunner struct{ inner execx.Runner }

var mutators = []string{"bootout", "bootstrap", "enable", "disable", "unload", "load", "kill", "remove"}

func (r readOnlyRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	for _, a := range args {
		for _, m := range mutators {
			if a == m {
				// 测试路径里出现写侧命令 = 我们正准备动用户的服务，立刻停。
				panic(fmt.Sprintf("活测里不许发写侧命令：%s %v", name, args))
			}
		}
	}
	return r.inner.Run(ctx, name, args...)
}

func TestScan_liveMachineReadOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("-short：不跑真机活测")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("拿不到家目录：%v", err)
	}
	if _, err := os.Stat(home); err != nil {
		t.Skipf("家目录不在那儿：%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	rep, err := Scan(ctx, readOnlyRunner{execx.Real{}}, home, os.Getuid())
	if err != nil {
		t.Fatalf("真机上 Scan 整体失败：%v", err)
	}
	if rep.Source == "" {
		t.Error("Source 必须带出来给界面印")
	}
	t.Logf("条目 %d 条，读不到 %d 处，错误 %d 处", len(rep.Items), len(rep.Unread), len(rep.Errors))

	userDir := filepath.Join(home, "Library", "LaunchAgents")
	if _, err := os.Stat(userDir); err == nil {
		// 本机实测这个目录存在且有 17 份 plist。读出来一条都没有就是漏读。
		n := 0
		for _, it := range rep.Items {
			if it.Scope == "user" && strings.HasPrefix(it.Path, userDir+string(os.PathSeparator)) {
				n++
			}
		}
		if n == 0 {
			t.Errorf("用户 LaunchAgents 目录存在却一条都没列出（Unread=%q）", rep.Unread)
		} else {
			t.Logf("用户域 plist 列出 %d 条", n)
		}
	} else if !contains(rep.Unread, "读不到") {
		t.Errorf("这个目录读不到就必须进 Unread：%q", rep.Unread)
	}

	// 本机实测 osascript 那条不问权限就能出名单；出不来就必须说读不到。
	sawLogin := false
	for _, it := range rep.Items {
		if it.Kind == "loginItem" {
			sawLogin = true
			break
		}
	}
	if !sawLogin && !contains(rep.Unread, "登录项") {
		t.Errorf("登录项这一路既没出名字，也没说读不到：%q / %q", labelsOf(rep.Items), rep.Unread)
	}

	// 诚实性不变式：每条 Loaded=nil 都得有 Note 说清为什么空。
	for _, it := range rep.Items {
		if it.Loaded == nil && it.Note == "" {
			t.Errorf("%s/%s 判不了是否在跑却没写原因：%+v", it.Kind, it.Label, it)
		}
		if it.Writable && (it.Scope != "user" || !strings.HasSuffix(it.Path, ".plist")) {
			t.Errorf("把不该我们改的东西标成了可改：%+v", it)
		}
		if it.Scope == "system" && it.Loaded != nil {
			t.Errorf("用户身份看不到 root 域的加载状态，Loaded 出现非 nil 就是编的：%+v", it)
		}
		if it.Scope == "system" && it.Writable {
			t.Errorf("系统域永远不许 Writable：%+v", it)
		}
	}
	for _, u := range rep.Unread {
		if strings.TrimSpace(u) == "" {
			t.Error("Unread 里有空条目")
		}
		if !strings.Contains(u, "读不到") && !strings.Contains(u, "没读") {
			t.Errorf("Unread 的每一条都要说「读不到」：%q", u)
		}
	}

	// 这台机器上 launchctl list 一定读得到（已实测 505 行）；读不到时 Errors 必须有话。
	anyLoaded := false
	for _, it := range rep.Items {
		if it.Loaded != nil {
			anyLoaded = true
		}
	}
	if !anyLoaded && !contains(rep.Errors, "launchctl list") {
		t.Errorf("没有任何一条判定出运行时状态，却没写 launchctl 的失败原因：%q", rep.Errors)
	}
}

// 真机逐条对上一份 plist：本机 ~/Library/LaunchAgents/ai.openclaw.gateway.plist 确实在，
// 而且 launchctl list 里有它的 pid。这一条把"三个来源说的是同一件事"钉住。
func TestScan_liveAgreesWithLaunchctl(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("拿不到家目录：%v", err)
	}
	p := filepath.Join(home, "Library", "LaunchAgents", "ai.openclaw.gateway.plist")
	if _, err := os.Stat(p); err != nil {
		t.Skipf("这份 plist 不在这台机器上了（%v），前提变了", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rep, err := Scan(ctx, readOnlyRunner{execx.Real{}}, home, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	it, ok := findItem(rep.Items, "ai.openclaw.gateway")
	if !ok {
		t.Fatalf("真机清单里没有 ai.openclaw.gateway：%v", labelsOf(rep.Items))
	}
	if it.Path != p || it.Scope != "user" {
		t.Errorf("口径不对：%+v", it)
	}
	if !strings.Contains(it.Program, "openclaw") {
		t.Errorf("Program 没带出真正执行的命令：%q", it.Program)
	}
	if !it.Writable {
		t.Errorf("自己家目录里、属于自己 uid 的 plist 必须可改：%q", it.Note)
	}
	// launchctl 里它到底在不在，我们不做假设：两种结果都合法，但必须自洽。
	if it.Loaded != nil && *it.Loaded && it.LastStatus == "" {
		t.Errorf("说它在跑却没带 launchctl 的 Status 列：%+v", it)
	}
	t.Logf("ai.openclaw.gateway: loaded=%v pid=%d status=%q keepAlive=%v runAtLoad=%v note=%q",
		it.Loaded, it.Pid, it.LastStatus, it.KeepAlive, it.RunAtLoad, it.Note)
}
