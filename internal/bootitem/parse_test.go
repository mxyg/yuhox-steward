package bootitem

// 这里的数据全部是这台 M4 Max 真机抓回来的原始输出（testdata/），不是手写样例。
// 唯一的例外是 crontab_with_entries.txt：本机没有 crontab（实测 `crontab -l` 输出
// "crontab: no crontab for tester"，那份形状照 crontab 手册构造，文件里也写明了出处）。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读 fixture %s：%v", name, err)
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		t.Fatalf("fixture %s 是空的——空文件上的「通过」不算通过", name)
	}
	return string(b)
}

func TestParseLaunchctlList_realFixture(t *testing.T) {
	out := fixture(t, "launchctl_list.txt")
	states, err := ParseLaunchctlList(out)
	if err != nil {
		t.Fatalf("真机输出解析失败：%v", err)
	}
	if len(states) < 400 {
		t.Errorf("条数少得可疑：拿到 %d 条（这份 fixture 有 505 行数据）", len(states))
	}
	cases := []struct {
		label      string
		wantPid    int
		wantStatus string
		wantHasPID bool
	}{
		// 真机行：6405	0	ai.openclaw.gateway —— 在跑，上次状态 0
		{"ai.openclaw.gateway", 6405, "0", true},
		// 真机行：-	78	homebrew.mxcl.ollama —— 注册了但这一趟没进程，上次退出码 78
		{"homebrew.mxcl.ollama", 0, "78", false},
		// 真机行：-	-9	com.apple.progressd —— Status 是负号开头的信号数，不是缺失
		{"com.apple.progressd", 0, "-9", false},
		// 真机行：97994	-9	com.apple.cloudphotod —— 有 pid 且上次被信号收掉
		{"com.apple.cloudphotod", 97994, "-9", true},
	}
	for _, c := range cases {
		st, ok := states[c.label]
		if !ok {
			t.Errorf("%s 没解析出来", c.label)
			continue
		}
		if st.Pid != c.wantPid || st.Status != c.wantStatus || st.HasPid != c.wantHasPID {
			t.Errorf("%s = %+v，想要 pid=%d status=%q hasPid=%v", c.label, st, c.wantPid, c.wantStatus, c.wantHasPID)
		}
	}
}

func TestParseLaunchctlList_refusesToSayEmptyIsNothing(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"空输出", ""},
		{"只有空白", "\n \n\t\n"},
		{"表头不对", "PID Status\n559 0 com.foo\n"},
		{"整份是别的命令的报错", "launchctl: unknown subcommand\n"},
		{"表头对但每行形状都不对", "PID\tStatus\tLabel\n只有一列\n又是两列\tx\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			states, err := ParseLaunchctlList(c.in)
			if err == nil {
				t.Fatalf("必须报错，却拿到 %d 条（界面会把它们渲染成「没有在跑的服务」）", len(states))
			}
			if len(states) != 0 {
				t.Errorf("报错时不该带回半份结果：%+v", states)
			}
		})
	}
}

func TestParsePlistJSON_realFixtures(t *testing.T) {
	cases := []struct {
		file          string
		path          string // 真机上这个文件的实际位置（决定 Scope/Kind 的口径）
		wantLabel     string
		wantProg      string
		wantRunAtLoad bool
		wantKeepAlive bool
		wantSched     string
		wantKind      string
		wantScope     string
		wantErr       bool
	}{
		{
			file:      "plist_ai.openclaw.gateway.json",
			path:      "/Users/tester/Library/LaunchAgents/ai.openclaw.gateway.plist",
			wantLabel: "ai.openclaw.gateway",
			wantProg: "/bin/sh /Users/tester/.openclaw/service-env/ai.openclaw.gateway-env-wrapper.sh " +
				"/Users/tester/.openclaw/service-env/ai.openclaw.gateway.env " +
				"/opt/homebrew/opt/node/bin/node /opt/homebrew/lib/node_modules/openclaw/dist/index.js gateway --port 18789",
			wantRunAtLoad: true, wantKeepAlive: true, wantKind: "launchAgent", wantScope: "user",
		},
		{
			// 真机形状：StartCalendarInterval 是 dict，Hour=6 Minute=52，没写 RunAtLoad。
			file:      "plist_com.adobe.GC.Invoker.json",
			path:      "/Users/tester/Library/LaunchAgents/com.adobe.GC.Invoker-1.0.plist",
			wantLabel: "com.adobe.GC.Scheduler-1.0",
			wantProg:  "/Library/Application Support/Adobe/AdobeGCClient/agcinvokerutility -mode=scheduled",
			wantSched: "每天 06:52", wantKind: "launchAgent", wantScope: "user",
		},
		{
			// 真机形状：StartInterval=3600，没有 RunAtLoad。
			file:      "plist_com.google.GoogleUpdater.wake.json",
			path:      "/Users/tester/Library/LaunchAgents/com.google.GoogleUpdater.wake.plist",
			wantLabel: "com.google.GoogleUpdater.wake",
			wantSched: "每 1 小时跑一次", wantKind: "launchAgent", wantScope: "user",
		},
		{
			// 真机形状：只有 Program 单键的 root 守护进程，RunAtLoad=true。
			file:          "plist_org.wireshark.ChmodBPF.json",
			path:          "/Library/LaunchDaemons/org.wireshark.ChmodBPF.plist",
			wantLabel:     "org.wireshark.ChmodBPF",
			wantProg:      "/Library/Application Support/Wireshark/ChmodBPF/ChmodBPF",
			wantRunAtLoad: true, wantKind: "launchDaemon", wantScope: "system",
		},
		{
			// 真机形状：KeepAlive 明确写成 false —— 不能因为"有 KeepAlive 这个键"就报常驻。
			file:      "plist_com.adobe.fpsaud.json",
			path:      "/Library/LaunchDaemons/com.adobe.fpsaud.plist",
			wantLabel: "com.adobe.fpsaud",
			wantProg:  "/Library/Application Support/Adobe/Flash Player Install Manager/fpsaud",
			wantSched: "每 1 小时跑一次", wantKind: "launchDaemon", wantScope: "system",
		},
		{
			// 真机形状：<dict/> 转出来是 {} —— 读到了，但读不出任何东西。
			file:      "plist_com.google.keystone.agent.json",
			path:      "/Users/tester/Library/LaunchAgents/com.google.keystone.agent.plist",
			wantErr:   true,
			wantKind:  "launchAgent",
			wantScope: "user",
		},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			raw := fixture(t, c.file)
			it, err := ParsePlistJSON([]byte(raw), c.path)
			if (err != nil) != c.wantErr {
				t.Fatalf("err=%v，想要 wantErr=%v（Item=%+v）", err, c.wantErr, it)
			}
			if it.Label != c.wantLabel {
				t.Errorf("Label = %q，想要 %q", it.Label, c.wantLabel)
			}
			if c.wantProg != "" && it.Program != c.wantProg {
				t.Errorf("Program =\n%q\n想要\n%q", it.Program, c.wantProg)
			}
			if it.RunAtLoad != c.wantRunAtLoad {
				t.Errorf("RunAtLoad = %v，想要 %v", it.RunAtLoad, c.wantRunAtLoad)
			}
			if it.KeepAlive != c.wantKeepAlive {
				t.Errorf("KeepAlive = %v，想要 %v", it.KeepAlive, c.wantKeepAlive)
			}
			if c.wantSched != "" && it.Schedule != c.wantSched {
				t.Errorf("Schedule = %q，想要 %q", it.Schedule, c.wantSched)
			}
			if it.Kind != c.wantKind {
				t.Errorf("Kind = %q，想要 %q", it.Kind, c.wantKind)
			}
			if it.Scope != c.wantScope {
				t.Errorf("Scope = %q，想要 %q（根级 /Library/ 才是 system）", it.Scope, c.wantScope)
			}
			if it.Loaded != nil {
				t.Errorf("Loaded 必须留给 nil（纯解析器不猜运行时状态），拿到 %v", *it.Loaded)
			}
			if c.wantErr && it.Note == "" {
				t.Errorf("报错的 Item 必须带 Note 说明它为什么是半截信息")
			}
			if it.Path != c.path {
				t.Errorf("Path = %q，想要 %q", it.Path, c.path)
			}
		})
	}
}

// 这条挡住一个具体的谎：~/Library/LaunchAgents 的路径里也含 "/Library/LaunchAgents/" 这个子串，
// 按子串判域会把用户自己的启动项标成系统域，于是 Writable=false、Disable 直接拒——
// 一个明明改得动的东西被说成改不动。
func TestParsePlistJSON_userHomeIsNotSystemScope(t *testing.T) {
	raw := fixture(t, "plist_ai.openclaw.gateway.json")
	it, err := ParsePlistJSON([]byte(raw), "/Users/tester/Library/LaunchAgents/ai.openclaw.gateway.plist")
	if err != nil {
		t.Fatal(err)
	}
	if it.Scope != "user" || it.Kind != "launchAgent" {
		t.Errorf("家目录下的 plist 被标成了 scope=%s kind=%s", it.Scope, it.Kind)
	}
}

// KeepAlive 写成条件式 dict 时（本机 /Library/LaunchDaemons/com.cloudflare.cloudflared.plist 就是），
// 光报 true 会让人以为"崩了必被拉起"，条件本身必须进 Note。
func TestParsePlistJSON_conditionalKeepAliveGoesToNote(t *testing.T) {
	raw := `{"Label":"com.example.x","ProgramArguments":["/bin/ls"],"KeepAlive":{"SuccessfulExit":false}}`
	it, err := ParsePlistJSON([]byte(raw), "/Users/tester/Library/LaunchAgents/com.example.x.plist")
	if err != nil {
		t.Fatal(err)
	}
	if !it.KeepAlive {
		t.Error("条件式 KeepAlive 至少要说它会被拉起")
	}
	if !strings.Contains(it.Note, "SuccessfulExit") {
		t.Errorf("条件没带出来：%q", it.Note)
	}
}

func TestParsePlistJSON_unreadablePlistStaysInTheList(t *testing.T) {
	// 真机的 plutil 报错原文（拿 /etc/hosts 当 plist 读）：
	//   /etc/hosts: Property List error: Unexpected character # at line 1 / JSON error: ...
	fakeErr := fixture(t, "plutil_error_hosts.txt")
	if !strings.Contains(fakeErr, "Property List error") {
		t.Fatal("fixture 里没有 plutil 的报错原文，这条测试的前提没了")
	}
	truncated := `{"Label": "com.x` // 从真机 JSON 上截一刀：半截输出是真的会出现的形状
	for _, raw := range []string{truncated, "", "   ", "不是 JSON", fakeErr} {
		it, err := ParsePlistJSON([]byte(raw), "/Library/LaunchDaemons/com.x.plist")
		if err == nil {
			t.Errorf("raw=%s 必须报错，不能让界面读成「它没有内容」", firstN(raw))
			continue
		}
		if it.Path == "" {
			t.Errorf("raw=%s 出错时也要带回 Path，否则清单里这一条会掉", firstN(raw))
		}
		if it.Note == "" {
			t.Errorf("raw=%s 出错时也要带回 Note", firstN(raw))
		}
	}
}

func TestParseLoginItems_realFixture(t *testing.T) {
	out := fixture(t, "login_items.txt")
	items, err := ParseLoginItems(out)
	if err != nil {
		t.Fatalf("真机输出解析失败：%v", err)
	}
	want := []string{"钉钉", "duet", "KeepingYouAwake"}
	if len(items) != len(want) {
		t.Fatalf("拿到 %d 条 %v，想要 %d 条", len(items), labelsOf(items), len(want))
	}
	for i, w := range want {
		if items[i].Label != w {
			t.Errorf("[%d] Label = %q，想要 %q", i, items[i].Label, w)
		}
		if items[i].Kind != "loginItem" || items[i].Scope != "user" {
			t.Errorf("[%d] = %+v", i, items[i])
		}
		// 老式登录项没有 launchd 状态：这三格必须保持"没判定"，不许填 0/false 充数。
		if items[i].Loaded != nil {
			t.Errorf("[%d] Loaded = %v，必须是 nil（这一路读不到是否在跑）", i, *items[i].Loaded)
		}
		if items[i].Writable {
			t.Errorf("[%d] Writable 必须 false：登录项不在 launchd 域里，bootout 对它没用", i)
		}
		if items[i].Note == "" {
			t.Errorf("[%d] 必须带 Note 说清这一条为什么是半截信息", i)
		}
	}
}

// 这条是整个包最容易写错的地方：空输出返回 0 条且不报错，
// 界面就会对着一台可能拒绝了我们自动化权限的机器说「没有登录项」。
func TestParseLoginItems_emptyOutputIsAnError(t *testing.T) {
	for _, in := range []string{"", "   \n", "\n", ", , ,", `""`} {
		items, err := ParseLoginItems(in)
		if err == nil {
			t.Errorf("输入 %s 必须报错，拿到 %d 条", firstN(in), len(items))
		}
		if len(items) != 0 {
			t.Errorf("输入 %s 报错时不该带条目", firstN(in))
		}
	}
}

func TestParseLoginItems_rejectsErrorTextNotAList(t *testing.T) {
	// 真机上权限被收回时的报错走 stderr；一旦被并进 stdout 也必须判成读不到。
	for _, in := range []string{
		`40:71: execution error: “System Events”遇到一个错误：应用程序没有运行。 (-600)`,
		`“System Events”遇到一个错误：不允许文件操作程序“steward”控制“System Events”。 (-1743)`,
	} {
		if items, err := ParseLoginItems(in); err == nil {
			t.Errorf("把报错原文当名单返回了：%+v", items)
		}
	}
}

func TestParseCrontab_noCrontabIsAbsenceNotFailure(t *testing.T) {
	none := fixture(t, "crontab_none.txt")
	if !strings.Contains(none, "no crontab for") {
		t.Fatal("fixture 不是真机的 no crontab 输出，这条测试的前提没了")
	}
	if items := ParseCrontab(none); len(items) != 0 {
		t.Errorf("no crontab 必须翻成「确实没有」，拿到 %+v", items)
	}

	// 反过来：有条目时必须逐条列出，时间式原样进 Schedule。
	entries := ParseCrontab(fixture(t, "crontab_with_entries.txt"))
	if len(entries) != 3 {
		t.Fatalf("想要 3 条，拿到 %d：%+v", len(entries), entries)
	}
	if entries[0].Schedule != "*/5 * * * *" || entries[0].Program != "/usr/local/bin/backup.sh" {
		t.Errorf("[0] = %+v", entries[0])
	}
	if entries[0].Kind != "cron" || entries[0].Scope != "user" || entries[0].Loaded != nil {
		t.Errorf("[0] 口径不对：%+v", entries[0])
	}
	if !strings.Contains(entries[0].Label, "*/5 * * * *") {
		t.Errorf("[0] Label 要能让人认出是哪一行：%q", entries[0].Label)
	}
	if entries[1].Schedule != "每次开机" || entries[1].Program != "/bin/echo rebooted" {
		t.Errorf("[1] = %+v", entries[1])
	}
	// 认不出的行不许消失：必须原样收录并说明。
	if !strings.Contains(entries[2].Note, "不像标准") {
		t.Errorf("认不出的行必须带说明：%+v", entries[2])
	}
	if entries[2].Program != "weird line without schedule" {
		t.Errorf("认不出的行要把原文留在 Program 里：%+v", entries[2])
	}
	if len(ParseCrontab("# 只是注释\n\n")) != 0 {
		t.Error("注释与空行不该被当成启动项")
	}
	if len(ParseCrontab("PATH=/usr/bin:/bin\n")) != 0 {
		t.Error("crontab 里的环境变量行不启动任何东西")
	}
}

func TestSummarizeSchedule_shapes(t *testing.T) {
	cases := []struct {
		name string
		in   string // JSON 片段，解码后交给 SummarizeSchedule
		want string
	}{
		{"dict 带周", `{"Weekday":1,"Hour":6,"Minute":52}`, "周一 06:52"},
		{"dict 周日(7)", `{"Weekday":7,"Hour":0,"Minute":30}`, "周日 00:30"},
		{"数组多项", `[{"Weekday":6,"Hour":9,"Minute":0},{"Minute":45}]`, "周六 09:00、每天 每小时第 45 分"},
		{"省 Hour", `{"Weekday":3,"Minute":15}`, "周三 每小时第 15 分"},
		{"省 Minute", `{"Hour":4}`, "每天 4 点的每分钟"},
		{"只有 Weekday", `{"Weekday":2}`, "周二 全天每分钟"},
		{"StartInterval 秒", `3600`, "每 1 小时跑一次"},
		{"StartInterval 天", `172800`, "每 2 天跑一次"},
		{"StartInterval 非整分", `90`, "每 90 秒跑一次"},
		{"非正间隔", `0`, "StartInterval=0 秒（非正值，launchd 怎么解释未定义）"},
		{"空值", `null`, ""},
		{"认不出的形状", `"some-day"`, "调度值形状是字符串：some-day"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var v any
			if err := json.Unmarshal([]byte(c.in), &v); err != nil {
				t.Fatalf("用例本身写坏了：%v", err)
			}
			if got := SummarizeSchedule(v); got != c.want {
				t.Errorf("SummarizeSchedule(%s) = %q，想要 %q", c.in, got, c.want)
			}
		})
	}
}

func firstN(s string) string {
	if len(s) > 24 {
		return fmt.Sprintf("%q…", s[:24])
	}
	return fmt.Sprintf("%q", s)
}

func labelsOf(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out
}
