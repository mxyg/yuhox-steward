package launchd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

func compact(s string) string { return strings.ReplaceAll(s, "\n", "") }

// 三个必须是：RunAtLoad（登录就起）、KeepAlive 只在异常退出时拉起、
// 以及**用户级**目录——装成 /Library/LaunchDaemons 就是常驻 root 服务，规格明令禁止。
func TestRenderShape(t *testing.T) {
	s := Render("/usr/local/bin/steward", "/Users/liuman/Library/Logs/com.yuhox.steward/agent.log")
	for _, want := range []string{
		"com.yuhox.steward",
		"<key>RunAtLoad</key><true/>",
		"<key>KeepAlive</key>",
		"<key>SuccessfulExit</key><false/>",
		"<string>/usr/local/bin/steward</string>",
		"<string>run</string>",
		"<string>/Users/liuman/Library/Logs/com.yuhox.steward/agent.log</string>",
	} {
		if !strings.Contains(compact(s), want) {
			t.Fatalf("plist 缺 %s\n%s", want, s)
		}
	}
	for _, ban := range []string{"/Library/LaunchDaemons", "<key>UserName</key>", "sudo"} {
		if strings.Contains(s, ban) {
			t.Fatalf("不许出现 root 级常驻服务的键 %q\n%s", ban, s)
		}
	}
	if !strings.HasPrefix(s, "<?xml") || !strings.HasSuffix(strings.TrimSpace(s), "</plist>") {
		t.Fatal("不是完整 plist")
	}
}

// 正常退出（用户主动停）不许再拉起，否则 uninstall 之后它会自己活过来。
func TestRenderKeepsAliveOnlyOnFailure(t *testing.T) {
	s := Render("/bin/steward", "/tmp/x.log")
	if !strings.Contains(s, "<key>SuccessfulExit</key>") {
		t.Fatal("KeepAlive 必须限定条件，无条件的 <true/> 等于杀不掉")
	}
	if strings.Contains(compact(s), "<key>KeepAlive</key><true/>") {
		t.Fatal("KeepAlive 不许写成无条件")
	}
}

// 路径里一个 & 就能把整份 plist 写坏，而 launchd 只会静默拒绝加载。
func TestRenderEscapesPaths(t *testing.T) {
	s := Render("/Users/a&b/bin/steward", "/Users/a&b/Library/Logs/agent.log")
	if strings.Contains(compact(s), "<string>/Users/a&b/") {
		t.Fatalf("路径没转义，plist 会是坏 XML：%s", s)
	}
	if !strings.Contains(s, "/Users/a&amp;b/bin/steward") {
		t.Fatalf("转义成了别的形状：%s", s)
	}
}

func TestPlistPathIsUserLevel(t *testing.T) {
	m := Mgr{Home: "/Users/liuman"}
	want := filepath.Join("/Users/liuman", "Library", "LaunchAgents", "com.yuhox.steward.plist")
	if got := m.PlistPath(); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func mkey(args ...string) string {
	return strings.Join(append([]string{"/bin/launchctl"}, args...), " ")
}

// 装了必须回读确认它在跑：launchctl 的退码在这条路上不算凭据。
func TestInstallWritesPlistAndBootstrapsGUIDomain(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "steward")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.yuhox.steward.plist")
	f := &execx.Fake{Results: map[string]execx.Result{
		mkey("bootstrap", "gui/501", plist):        {Stdout: "Boot-out failed: 3: No such process"},
		mkey("print", "gui/501/com.yuhox.steward"): {Stdout: "gui/501/com.yuhox.steward = {\n\tstate = running\n}\n"},
	}}
	m := Mgr{R: f, Home: home, UID: 501}
	if err := m.Install(context.Background(), bin); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(plist)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), bin) {
		t.Fatal("plist 没写进可执行路径")
	}
	if _, err := os.Stat(filepath.Join(home, "Library", "Logs", "com.yuhox.steward")); err != nil {
		t.Fatalf("日志目录得先建出来，否则 launchd 写不进日志：%v", err)
	}
	seen := strings.Join(f.Calls, " | ")
	if !strings.Contains(seen, "bootout gui/501/com.yuhox.steward") {
		t.Fatalf("重装前该先把旧的踢掉：%s", seen)
	}
	if !strings.Contains(seen, "bootstrap gui/501 "+plist) {
		t.Fatalf("calls=%s", seen)
	}
	if !strings.Contains(seen, "print gui/501/com.yuhox.steward") {
		t.Fatalf("装完没回读：%s", seen)
	}
}

// bootstrap 报错 + 回读说没这条服务 = 真没装上，必须把失败传出去。
func TestInstallFailsWhenNotLoaded(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "steward")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &execx.Fake{Results: map[string]execx.Result{
		mkey("print", "gui/501/com.yuhox.steward"): {Stdout: "Could not find service com.yuhox.steward in domain for user: 501"},
	}}
	m := Mgr{R: f, Home: home, UID: 501}
	if err := m.Install(context.Background(), bin); err == nil {
		t.Fatal("回读说没装上也返回了成功")
	} else if !strings.Contains(err.Error(), "com.yuhox.steward") {
		t.Fatalf("错误里得带着 label 和现场：%v", err)
	}
}

// 退码 0 但 print 里没有 = 一样不算装上。这条是本项目反复踩到的口径。
func TestInstallDoesNotTrustExitCode(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "steward")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &execx.Fake{Results: map[string]execx.Result{}} // 全部退 0、无输出
	m := Mgr{R: f, Home: home, UID: 501}
	if err := m.Install(context.Background(), bin); err == nil {
		t.Fatal("launchctl 一声不吭也当成功了")
	}
}

// 指向一个不存在的二进制：登录时静默失败、launchd 反复重试，是最难查的一种坏安装。
func TestInstallRefusesMissingBinary(t *testing.T) {
	home := t.TempDir()
	f := &execx.Fake{Results: map[string]execx.Result{}}
	m := Mgr{R: f, Home: home, UID: 501}
	if err := m.Install(context.Background(), filepath.Join(home, "nope")); err == nil {
		t.Fatal("可执行文件不存在该拒绝")
	}
	if len(f.Calls) != 0 {
		t.Fatalf("拒绝就不该碰 launchctl：%v", f.Calls)
	}
	if _, err := os.Stat(m.PlistPath()); err == nil {
		t.Fatal("拒绝就不该留下 plist")
	}
}

func TestUninstallBootsOutAndRemovesPlist(t *testing.T) {
	home := t.TempDir()
	m := Mgr{Home: home, UID: 501}
	if err := os.MkdirAll(filepath.Dir(m.PlistPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.PlistPath(), []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &execx.Fake{Results: map[string]execx.Result{}}
	m.R = f
	if err := m.Uninstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(f.Calls, " | "), "bootout gui/501/com.yuhox.steward") {
		t.Fatalf("calls=%v", f.Calls)
	}
	if _, err := os.Stat(m.PlistPath()); !os.IsNotExist(err) {
		t.Fatal("卸载要把 plist 删掉，否则下次登录又起来了")
	}
}

// 没装过也要能卸干净（幂等）：这是用户手上的"清除"按钮，不能因为没找到就报错。
func TestUninstallIsIdempotent(t *testing.T) {
	home := t.TempDir()
	f := &execx.Fake{Results: map[string]execx.Result{
		mkey("bootout", "gui/501/com.yuhox.steward"): {Stderr: "Boot-out failed: 3: No such process", Err: os.ErrInvalid},
	}}
	m := Mgr{R: f, Home: home, UID: 501}
	if err := m.Uninstall(context.Background()); err != nil {
		t.Fatalf("没装过也算失败？%v", err)
	}
}

func TestLoadedReadsBack(t *testing.T) {
	f := &execx.Fake{Results: map[string]execx.Result{
		mkey("print", "gui/501/com.yuhox.steward"): {Stdout: "gui/501/com.yuhox.steward = {\n\tstate = running\n}"},
	}}
	m := Mgr{R: f, Home: "/Users/liuman", UID: 501}
	if !m.Loaded(context.Background()) {
		t.Fatal("print 里有这条 label 就是已加载")
	}
	m2 := Mgr{R: &execx.Fake{Results: map[string]execx.Result{}}, Home: "/Users/liuman", UID: 501}
	if m2.Loaded(context.Background()) {
		t.Fatal("print 读不出东西不许当已加载")
	}
}
