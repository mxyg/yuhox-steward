//go:build darwin

package bootitem

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stub 是 Scan 测试用的执行器：它按真实命令的 argv 分发，把真机抓回来的输出交回去。
// 它存在只为了一件事 —— Scan 的测试不许去碰真机的 40 个 plist，否则"哪个来源塌了"
// 这种情形根本没法造。Disable/Enable 的测试仍用 execx.Fake（要看它记没记 Calls）。
type stub struct {
	launchctlOut string
	launchctlErr error
	plists       map[string]string // plist 路径 -> plutil 的 stdout
	plutilErr    map[string]error
	loginOut     string
	loginErr     error
	cronOut      string
	cronStderr   string
	cronErr      error
	calls        []string
}

func (s *stub) Run(_ context.Context, name string, args ...string) (string, string, error) {
	s.calls = append(s.calls, strings.Join(append([]string{name}, args...), " "))
	switch name {
	case "/bin/launchctl":
		return s.launchctlOut, "", s.launchctlErr
	case "/usr/bin/plutil":
		path := args[len(args)-1]
		return s.plists[path], "Property List error: Unexpected character # at line 1", s.plutilErr[path]
	case "/usr/bin/osascript":
		return s.loginOut, "", s.loginErr
	case "/usr/bin/crontab":
		return s.cronOut, s.cronStderr, s.cronErr
	}
	return "", "", fmt.Errorf("测试里没备这条命令：%s %v", name, args)
}

// isolateSystemDirs 把系统域临时目录塞进可注入的 systemDirs，测完复原。
func isolateSystemDirs(t *testing.T, agents, daemons string) {
	t.Helper()
	old := systemDirs
	systemDirs = []launchDir{
		{agents, "launchAgent", "system"},
		{daemons, "launchDaemon", "system"},
	}
	t.Cleanup(func() { systemDirs = old })
}

func writePlistTree(t *testing.T, names ...string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("<plist/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func findItem(items []Item, label string) (Item, bool) {
	for _, it := range items {
		if it.Label == label {
			return it, true
		}
	}
	return Item{}, false
}

func contains(hay []string, needle string) bool {
	for _, h := range hay {
		if strings.Contains(h, needle) {
			return true
		}
	}
	return false
}

func TestScan_userPlistCarriesRuntimeFacts(t *testing.T) {
	home := writePlistTree(t, "ai.openclaw.gateway.plist", "com.broken.plist", "com.empty.plist")
	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)

	goodPath := filepath.Join(home, "Library", "LaunchAgents", "ai.openclaw.gateway.plist")
	brokenPath := filepath.Join(home, "Library", "LaunchAgents", "com.broken.plist")
	emptyPath := filepath.Join(home, "Library", "LaunchAgents", "com.empty.plist")
	s := &stub{
		launchctlOut: fixture(t, "launchctl_list.txt"),
		plists: map[string]string{
			goodPath:  fixture(t, "plist_ai.openclaw.gateway.json"),
			emptyPath: fixture(t, "plist_com.google.keystone.agent.json"),
			// com.broken.plist：plutil 直接失败、一个字都没吐（真机上这就是权限/坏文件的样子）
			brokenPath: "",
		},
		plutilErr:  map[string]error{brokenPath: errors.New("exit status 1")},
		loginOut:   fixture(t, "login_items.txt"),
		cronStderr: fixture(t, "crontab_none.txt"),
		cronErr:    errors.New("exit status 1"),
	}
	rep, err := Scan(context.Background(), s, home, 501)
	if err != nil {
		t.Fatalf("Scan 不该整体失败（来源各自失败算数据）：%v", err)
	}
	if rep.Source == "" {
		t.Error("Source 必须印出来，界面要知道结论从哪来")
	}

	it, ok := findItem(rep.Items, "ai.openclaw.gateway")
	if !ok {
		t.Fatalf("用户 plist 没进清单：%v", labelsOf(rep.Items))
	}
	if it.Kind != "launchAgent" || it.Scope != "user" {
		t.Errorf("口径 = %s/%s", it.Kind, it.Scope)
	}
	if !it.Writable {
		t.Errorf("自己家目录里、我们能读写的 plist 必须 Writable=true（Note=%q）", it.Note)
	}
	if it.Loaded == nil || !*it.Loaded {
		t.Fatalf("launchctl list 里有它，Loaded 不能是 nil/false：%+v", it)
	}
	if it.Pid != 6405 || it.LastStatus != "0" {
		t.Errorf("运行时事实没带出来：pid=%d status=%q", it.Pid, it.LastStatus)
	}
	if !strings.Contains(it.Owner, "uid=") {
		t.Errorf("Owner 没读出来：%q", it.Owner)
	}
	if it.Program == "" || it.Schedule != "" {
		t.Errorf("Program/Schedule = %q / %q", it.Program, it.Schedule)
	}

	// 坏 plist 必须留在清单里并说明，而不是消失。
	if b, ok := findItem(rep.Items, "com.broken"); !ok {
		t.Errorf("plutil 读不出来的 plist 被丢掉了（这是最像「查过、没有」的谎）：%v", labelsOf(rep.Items))
	} else if b.Note == "" {
		t.Error("坏 plist 必须带 Note")
	} else if b.Loaded != nil {
		t.Errorf("Label 是从文件名猜的，不许拿它去 launchctl 里对号后宣称 Loaded=%v", *b.Loaded)
	}

	// {} 形状的占位 plist 同样不许消失。
	if e, ok := findItem(rep.Items, "com.empty"); !ok {
		t.Errorf("内容全空的 plist 被丢掉了")
	} else if !strings.Contains(e.Note, "空") {
		t.Errorf("占位 plist 的 Note 要说清它为什么是半截：%q", e.Note)
	}

	// 登录项这条来源也必须在。
	if _, ok := findItem(rep.Items, "KeepingYouAwake"); !ok {
		t.Errorf("登录项没进清单：%v", labelsOf(rep.Items))
	}
	// no crontab 是"确实没有"：既不许出现在 Unread，也不许编出一条 Item。
	for _, u := range append(rep.Unread, rep.Errors...) {
		if strings.Contains(u, "crontab") {
			t.Errorf("no crontab 被当成读不到了：%q", u)
		}
	}
	for _, i := range rep.Items {
		if i.Kind == "cron" {
			t.Errorf("没有 crontab 却造出了一条：%+v", i)
		}
	}
}

// 这条直接对着产品红线：目录读不到必须说"读不到（原因）"，不能悄悄少一类。
func TestScan_unreadableDirectoryShowsUpInUnread(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 下 chmod 000 拦不住读，这条测试断言不了 permission 这条路")
	}
	home := writePlistTree(t)
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.WriteFile(filepath.Join(dir, "com.hidden.plist"), []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)
	s := &stub{launchctlOut: fixture(t, "launchctl_list.txt"), loginOut: fixture(t, "login_items.txt")}
	rep, err := Scan(context.Background(), s, home, 501)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Unread) == 0 {
		t.Fatal("读不到的目录必须落进 Unread，一条都不能少")
	}
	if !contains(rep.Unread, "读不到") || !contains(rep.Unread, dir) {
		t.Errorf("Unread 里找不到那个目录：%q", rep.Unread)
	}
	if !contains(rep.Unread, "permission") {
		t.Errorf("原因要写出来（界面要原样印），拿到 %q", rep.Unread)
	}
	// 关键是"其它来源没被带走"：登录项还在。
	if len(rep.Items) == 0 {
		t.Error("一个目录读不到不该把别的来源也清空")
	}
}

func TestScan_oneFailingSourceDoesNotLoseTheOthers(t *testing.T) {
	home := writePlistTree(t, "com.good.plist")
	goodPath := filepath.Join(home, "Library", "LaunchAgents", "com.good.plist")
	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)
	if err := os.WriteFile(filepath.Join(agents, "com.sys.plist"), []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &stub{
		// 第一路（launchctl）整个失败：这一趟没人能判定"在不在跑"。
		launchctlOut: "", launchctlErr: errors.New("launchctl list 挂了"),
		plists: map[string]string{goodPath: `{"Label":"com.good","Program":"/bin/ls","RunAtLoad":true}`},
		// 第二路（登录项）被拒：必须落成读不到。
		loginOut: "", loginErr: errors.New("exit status 1"),
		// 第三路（crontab）读失败且不是 no crontab：也要落成读不到。
		cronStderr: "crontab: you are not allowed to use crontab", cronErr: errors.New("exit status 1"),
	}
	rep, err := Scan(context.Background(), s, home, 501)
	if err != nil {
		t.Fatalf("来源失败是数据不是错误：%v", err)
	}
	if it, ok := findItem(rep.Items, "com.good"); !ok {
		t.Fatalf("launchctl 挂了就把 plist 也丢了：%v", labelsOf(rep.Items))
	} else {
		if it.Loaded != nil {
			t.Errorf("launchctl 没读到，Loaded 只能是 nil，拿到 %v", *it.Loaded)
		}
		if !strings.Contains(it.Note, "launchctl") {
			t.Errorf("要说清这一格为什么空：%q", it.Note)
		}
	}
	if len(rep.Errors) == 0 || !contains(rep.Errors, "launchctl list") {
		t.Errorf("launchctl 失败要进 Errors：%q", rep.Errors)
	}
	if !contains(rep.Unread, "登录项") {
		t.Errorf("登录项被拒要进 Unread：%q", rep.Unread)
	}
	if !contains(rep.Unread, "crontab") {
		t.Errorf("crontab 读失败要进 Unread：%q", rep.Unread)
	}
	// 系统域那条：Loaded 必须是 nil（用户身份看不到 root 域），而不是 false。
	if sys, ok := findItem(rep.Items, "com.sys"); !ok {
		t.Errorf("系统域 plist 没进清单：%v", labelsOf(rep.Items))
	} else {
		if sys.Loaded != nil {
			t.Errorf("系统域是否在跑判定不了，Loaded 必须 nil，拿到 %v", *sys.Loaded)
		}
		if sys.Writable {
			t.Error("系统域永远不许 Writable=true：我们没有管理员授权")
		}
	}
}

// 空输出且命令没报错：这里既不能说"没有"，也不能什么都不说。
func TestScan_crontabEmptyOutputIsUnread(t *testing.T) {
	home := writePlistTree(t)
	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)
	s := &stub{launchctlOut: fixture(t, "launchctl_list.txt"), loginOut: fixture(t, "login_items.txt")}
	rep, err := Scan(context.Background(), s, home, 501)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(rep.Unread, "crontab") {
		t.Errorf("crontab 一字不吐必须进 Unread：%q", rep.Unread)
	}
}

func TestScan_hiddenPlistIsKeptWithNote(t *testing.T) {
	home := writePlistTree(t, ".com.hidden.plist")
	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)
	s := &stub{launchctlOut: fixture(t, "launchctl_list.txt"), loginOut: fixture(t, "login_items.txt")}
	rep, err := Scan(context.Background(), s, home, 501)
	if err != nil {
		t.Fatal(err)
	}
	it, ok := findItem(rep.Items, ".com.hidden.plist")
	if !ok {
		t.Fatalf("隐藏 plist 被悄悄跳过了：%v", labelsOf(rep.Items))
	}
	if it.Note == "" || it.Writable {
		t.Errorf("隐藏 plist 要说明且不可改：%+v", it)
	}
}

func TestScan_nilRunnerIsAFullStop(t *testing.T) {
	if _, err := Scan(context.Background(), nil, "/Users/liuman", 501); err == nil {
		t.Fatal("没有执行器时不许返回一个看起来正常的 Report")
	}
}

// HOME 没传进来：用户域这一路压根没看，必须说。
func TestScan_missingHomeIsUnreadNotEmpty(t *testing.T) {
	agents, daemons := t.TempDir(), t.TempDir()
	isolateSystemDirs(t, agents, daemons)
	s := &stub{launchctlOut: fixture(t, "launchctl_list.txt"), loginOut: fixture(t, "login_items.txt")}
	rep, err := Scan(context.Background(), s, "", 501)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(rep.Unread, "用户域") {
		t.Errorf("home 为空要说「用户域没读」：%q", rep.Unread)
	}
}
