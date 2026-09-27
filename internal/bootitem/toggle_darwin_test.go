//go:build darwin

package bootitem

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

const (
	domain501   = "gui/501"
	userPlist   = "/Users/tester/Library/LaunchAgents/com.example.agent.plist"
	systemPlist = "/Library/LaunchDaemons/com.example.helper.plist"
)

func openLedger(t *testing.T) *action.Store {
	t.Helper()
	st, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func userItem() Item {
	on := true
	return Item{
		Kind: "launchAgent", Scope: "user", Label: "com.example.agent", Path: userPlist,
		Program: "/bin/ls", Owner: "uid=501 user=tester", RunAtLoad: true, Loaded: &on, Pid: 4242,
		LastStatus: "0", Writable: true,
	}
}

// 产品的红线之一：系统域我们改不动，而且**连试都不试**。
// 这里用 execx.Fake 记下的 Calls 断言"一条命令都没发"——发了但失败，
// 在客户屏幕上就是一条看不出真假的红字。
func TestDisable_systemItemNeverTouchesRunner(t *testing.T) {
	f := &execx.Fake{Results: map[string]execx.Result{}}
	led := openLedger(t)
	it := Item{
		Kind: "launchDaemon", Scope: "system", Label: "com.example.helper", Path: systemPlist,
		Program: "/usr/bin/true", Owner: "uid=0 user=root", RunAtLoad: true, Writable: false,
	}
	c := Disable(context.Background(), f, led, 501, it)
	if len(f.Calls) != 0 {
		t.Fatalf("系统域却发了命令：%q", f.Calls)
	}
	if c.State != "未执行" {
		t.Errorf("State = %q，想要 未执行", c.State)
	}
	if !strings.Contains(c.Error, "管理员授权") {
		t.Errorf("拒绝理由必须说清是要管理员授权：%q", c.Error)
	}
	if !strings.Contains(c.Error, "一条命令都没发") {
		t.Errorf("要写明什么都没做：%q", c.Error)
	}
	// 拒了就不该在台账上留下一笔：台账只记「对机器动过的手」。
	if recs := led.Latest(); len(recs) != 0 {
		t.Errorf("没动手却写了台账：%+v", recs)
	}
	// Enable 走的是同一条线。
	f2 := &execx.Fake{Results: map[string]execx.Result{}}
	if c2 := Enable(context.Background(), f2, openLedger(t), 501, it); len(f2.Calls) != 0 || c2.State != "未执行" {
		t.Errorf("系统域 Enable 也发命令了：%q / %+v", f2.Calls, c2)
	}
}

// 登录项与 crontab 条目都在用户域，但没有 launchd 这条路：不能因为 scope=user 就放行。
func TestToggle_nonLaunchdKindsRefused(t *testing.T) {
	for _, kind := range []string{"loginItem", "cron", "calendar"} {
		f := &execx.Fake{Results: map[string]execx.Result{}}
		it := Item{Kind: kind, Scope: "user", Label: "x", Path: userPlist}
		c := Disable(context.Background(), f, openLedger(t), 501, it)
		if len(f.Calls) != 0 {
			t.Errorf("%s 却发了命令：%q", kind, f.Calls)
		}
		if c.State != "未执行" || c.Error == "" {
			t.Errorf("%s 必须带着理由拒绝：%+v", kind, c)
		}
	}
	// 没有 Label / 没有 plist 的半截条目也不能放行：拼出的 target 会踢错服务。
	for _, bad := range []Item{
		{Kind: "launchAgent", Scope: "user", Label: "", Path: userPlist},
		{Kind: "launchAgent", Scope: "user", Label: "com.example.agent", Path: ""},
	} {
		f := &execx.Fake{Results: map[string]execx.Result{}}
		if c := Enable(context.Background(), f, openLedger(t), 501, bad); len(f.Calls) != 0 || c.State != "未执行" {
			t.Errorf("残缺条目被放行了：%+v / %q", c, f.Calls)
		}
	}
}

func TestToggle_noLedgerMeansNoAction(t *testing.T) {
	f := &execx.Fake{Results: map[string]execx.Result{}}
	c := Disable(context.Background(), f, nil, 501, userItem())
	if len(f.Calls) != 0 {
		t.Errorf("台账打不开就不许动手，却发了：%q", f.Calls)
	}
	if c.State != "未执行" || !strings.Contains(c.Error, "台账") {
		t.Errorf("%+v", c)
	}
}

// listWithout 从真机抓来的 launchctl list 里删掉某一行，造出"这一趟它已经不在了"的回读。
// 除了那一行，其余 504 行都是原样——形状可信，结论才可迁移。
func listWithout(t *testing.T, label string) string {
	t.Helper()
	var keep []string
	dropped := 0
	for _, ln := range strings.Split(fixture(t, "launchctl_list.txt"), "\n") {
		if strings.HasSuffix(ln, "\t"+label) {
			dropped++
			continue
		}
		keep = append(keep, ln)
	}
	if dropped != 1 {
		t.Fatalf("fixture 里 %s 出现 %d 次，这条测试的前提变了", label, dropped)
	}
	return strings.Join(keep, "\n")
}

func TestDisable_bootoutThenConfirmedByReadback(t *testing.T) {
	const label = "ai.openclaw.gateway"
	it := userItem()
	it.Label = label
	it.Path = userPlist
	bootKey := "/bin/launchctl bootout " + domain501 + "/" + label
	listKey := "/bin/launchctl list"
	f := &execx.Fake{Results: map[string]execx.Result{
		bootKey: {Stdout: ""}, // 退出码 0、什么都没有：这正是"不许据退出码判成功"的那种返回
		listKey: {Stdout: listWithout(t, label)},
	}}
	led := openLedger(t)

	c := Disable(context.Background(), f, led, 501, it)
	if c.State != "off" {
		t.Errorf("回读里已经没有它，State 必须是 off，拿到 %q（%s）", c.State, c.Error)
	}
	if c.Cmd != bootKey {
		t.Errorf("Cmd = %q，想要 %q", c.Cmd, bootKey)
	}
	if !strings.Contains(c.Verify, "launchctl list") {
		t.Errorf("Verify 要说清回读方式：%q", c.Verify)
	}
	// 顺序即证据：bootout 之前必须已经有一列 list 之外的东西，且第一条命令就是 bootout，
	// 第二条才是回读 —— 中间那次 Append(intent) 是在这两条之前发生的（见台账断言）。
	want := []string{bootKey, listKey}
	if len(f.Calls) != len(want) || f.Calls[0] != want[0] || f.Calls[1] != want[1] {
		t.Fatalf("命令序列 = %q，想要 %q", f.Calls, want)
	}

	recs := led.Latest()
	if len(recs) != 1 {
		t.Fatalf("台账应该只剩一条权威记录：%+v", recs)
	}
	for _, r := range recs {
		if r.State != action.Verified {
			t.Errorf("回读确认后应闭合为 verified，拿到 %q", r.State)
		}
		if r.Capability != Capability {
			t.Errorf("Capability = %q", r.Capability)
		}
		if r.Rollback != "/bin/launchctl bootstrap "+domain501+" "+userPlist {
			t.Errorf("Rollback 必须是真能敲的反向命令：%q", r.Rollback)
		}
		if !strings.Contains(r.Cmd, "bootout") {
			t.Errorf("Cmd = %q", r.Cmd)
		}
		if !strings.Contains(r.Before, "loaded=是") {
			t.Errorf("Before 要留改动前的运行时事实：%q", r.Before)
		}
	}

	// 追加式台账的落盘顺序就是"先登记再动手"的证据：
	// 第一行必须是 intent，而且它早于任何一条命令（命令序列已由上面的 Calls 卡死）。
	lines := ledgerLines(t, led.Path())
	if len(lines) < 3 {
		t.Fatalf("台账至少 intent/applied/verified 三行，拿到 %d 行", len(lines))
	}
	if lines[0].State != action.Intent {
		t.Errorf("第一行必须是 intent，拿到 %q", lines[0].State)
	}
	if lines[len(lines)-1].State != action.Verified {
		t.Errorf("最后一行应是闭合态 verified，拿到 %q", lines[len(lines)-1].State)
	}
	if lines[0].Cmd != bootKey || lines[0].Rollback == "" || lines[0].Verify == "" {
		t.Errorf("intent 那行就得把要做的事、怎么回读、怎么还原写全：%+v", lines[0])
	}
}

// ledgerLines 按行读回台账（不过 Store.Latest 的去重），用来看真实写入顺序。
func ledgerLines(t *testing.T, path string) []action.Record {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []action.Record
	for _, ln := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var r action.Record
		if err := json.Unmarshal([]byte(ln), &r); err != nil {
			t.Fatalf("台账坏行 %q：%v", ln, err)
		}
		out = append(out, r)
	}
	return out
}

func TestDisable_stillLoadedAfterBootoutIsReportedAsOn(t *testing.T) {
	// bootout 退 0（这台机器上"退 0 但没生效"是真的），回读里它还在 → 必须说 on，不许说 off。
	const label = "ai.openclaw.gateway"
	it := userItem()
	it.Label = label
	f := &execx.Fake{Results: map[string]execx.Result{
		"/bin/launchctl bootout " + domain501 + "/" + label: {},
		"/bin/launchctl list":                               {Stdout: fixture(t, "launchctl_list.txt")},
	}}
	led := openLedger(t)
	c := Disable(context.Background(), f, led, 501, it)
	if c.State != "on" {
		t.Errorf("回读里它还着，State 必须是 on，拿到 %q", c.State)
	}
	if c.Error == "" || !strings.Contains(c.Error, "launchctl list") {
		t.Errorf("要说清为什么没关掉：%q", c.Error)
	}
	if len(f.Calls) != 2 {
		t.Errorf("调用序列 = %q", f.Calls)
	}
	for _, r := range led.Latest() {
		if !r.State.Settled() {
			t.Errorf("机器侧没被改变，这条要就地闭合，拿到 %q", r.State)
		}
	}
}

func TestEnable_bootstrapThenConfirmedByReadback(t *testing.T) {
	const label = "ai.openclaw.gateway"
	off := false
	it := userItem()
	it.Label = label
	it.Loaded = &off
	it.Pid = 0
	f := &execx.Fake{Results: map[string]execx.Result{
		"/bin/launchctl bootstrap " + domain501 + " " + userPlist: {},
		"/bin/launchctl list": {Stdout: fixture(t, "launchctl_list.txt")}, // 回读里有它
	}}
	led := openLedger(t)
	c := Enable(context.Background(), f, led, 501, it)
	if c.State != "on" {
		t.Errorf("State = %q（%s）", c.State, c.Error)
	}
	if c.Cmd != "/bin/launchctl bootstrap "+domain501+" "+userPlist {
		t.Errorf("Cmd = %q", c.Cmd)
	}
	if f.Calls[0] != c.Cmd {
		t.Errorf("第一条命令 = %q", f.Calls[0])
	}
	for _, r := range led.Latest() {
		if r.Rollback != "/bin/launchctl bootout "+domain501+"/"+label {
			t.Errorf("Enable 的反向命令是 bootout，拿到 %q", r.Rollback)
		}
		if r.State != action.Verified {
			t.Errorf("State = %q", r.State)
		}
	}
}

func TestEnable_notLoadedAfterBootstrap(t *testing.T) {
	const label = "ai.openclaw.gateway"
	f := &execx.Fake{Results: map[string]execx.Result{
		"/bin/launchctl bootstrap " + domain501 + " " + userPlist: {},
		"/bin/launchctl list": {Stdout: listWithout(t, label)}, // 回读里没有它
	}}
	led := openLedger(t)
	c := Enable(context.Background(), f, led, 501, userItemLabeled(label))
	if c.State != "off" {
		t.Errorf("bootstrap 退 0 但回读里没有它 = 没生效，State 应 off，拿到 %q", c.State)
	}
	if c.Error == "" {
		t.Error("必须带上命令的原始返回，说清是没生效而不是成功")
	}
}

// 回读拿不到可判定的结果时，绝不允许塌成 "off"（那等于宣布机器已经安全了）。
func TestToggle_unreadableReadbackIsUnconfirmed(t *testing.T) {
	for name, res := range map[string]execx.Result{
		"报错输出": {Stdout: "launchctl: no such line", Err: errors.New("exit status 1")},
		"空输出":  {Stdout: ""},
		"半截输出": {Stdout: "PID\tStatus\tLabel\n"},
	} {
		f := &execx.Fake{Results: map[string]execx.Result{
			"/bin/launchctl bootout " + domain501 + "/ai.openclaw.gateway": {},
			"/bin/launchctl list": res,
		}}
		led := openLedger(t)
		c := Disable(context.Background(), f, led, 501, userItemLabeled("ai.openclaw.gateway"))
		if c.State != stateUnconfirmed {
			t.Errorf("%s：State = %q，想要 %q", name, c.State, stateUnconfirmed)
		}
		if c.Error == "" {
			t.Errorf("%s：未确认也要说清原因", name)
		}
		// 台账必须留在未闭合：机器侧可能已经改了，欠一次核对。
		if u := led.Unsettled(); len(u) != 1 {
			t.Errorf("%s：未闭合记录 = %d，想要 1（%+v）", name, len(u), u)
		}
	}
}

func userItemLabeled(label string) Item {
	it := userItem()
	it.Label = label
	return it
}

// plist 还在原位：bootout 只关掉这一趟，重新登录还会回来。这句话必须写在 Verify 里，
// 因为界面把它印成"已停用"而用户以为永久关了，是最容易升级成客诉的误解。
func TestDisable_verifyTextAdmitsPlistStillThere(t *testing.T) {
	const label = "ai.openclaw.gateway"
	f := &execx.Fake{Results: map[string]execx.Result{
		"/bin/launchctl bootout " + domain501 + "/" + label: {},
		"/bin/launchctl list":                               {Stdout: listWithout(t, label)},
	}}
	c := Disable(context.Background(), f, openLedger(t), 501, userItemLabeled(label))
	if !strings.Contains(c.Verify, "重新登录") {
		t.Errorf("Verify 要说清 plist 未移走：%q", c.Verify)
	}
}
