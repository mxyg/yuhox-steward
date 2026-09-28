package security

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/healthcheck"
)

// 这份文件里全部数字都是**手点数夹具**数出来的，不是跑一遍代码抄回来的。
// btm-real.txt 逐条手点（12 条 #N 里 #1、#10 的 Type 是 developer，不进总数）：
//
//	#2  365VPN          enabled, allowed   无 TeamID、无 Developer → 说不出来自哪家
//	#4  ifd-tdrccid     enabled, allowed   无 TeamID、无 Developer → 说不出来自哪家
//	#18 BaiduIM         enabled, disallowed
//	#30 贝锐向日葵       enabled, allowed   有 TeamID
//	#39 ToDesk          disabled, allowed
//	#3  Sideloadly      enabled, disallowed
//	#17 IDQuickLook     enabled, allowed   有 TeamID
//	#21 AcSpotlight     enabled, allowed   有 TeamID
//	#26 CodexDockTile   enabled, allowed   有 TeamID
//	#28 DockerHelper    enabled, allowed   有 TeamID
//
// ⇒ 总数 10、开着且放行 7、已禁用 1（#39）、说不出来自哪家 2。
// （这一格的合计第一轮手点成了 8，测试当场红；把 12 行 Disposition 逐行重数
// 一遍才是 7 —— 判据在，数错才藏不住。）
// （这一格第一轮就抓到我一次手加错：把 #18/#3 那两条 disallowed 数了进去，
// 判成 8。数错了不丢人，抄代码的数才丢人 —— 代码那儿的 7 是对着 12 行
// Disposition 逐行数出来的。）
func TestJudgeBTMRealFixtureCounts(t *testing.T) {
	items := JudgeBTM(Cmd{Out: fixture(t, "btm-real.txt")})
	if len(items) != 2 {
		t.Fatalf("出 %d 格，应为 2 格（总览 + 说不出来自哪家）", len(items))
	}
	var overview, noOrigin healthcheck.Item
	for _, it := range items {
		switch it.Key {
		case "btm":
			overview = it
		case "btm-unsigned":
			noOrigin = it
		default:
			t.Fatalf("多出一格 %q", it.Key)
		}
	}
	if overview.Status != healthcheck.StatusOK {
		t.Errorf("总览那格判成 %s：登记里有东西是正常的，这一格永远不该点灯", overview.Status)
	}
	want := "10 条登记（来自 3 个 UID 段）：现在开着且放行 7 条、已禁用 1 条"
	if overview.Value != want {
		t.Errorf("总览句和手点的数对不上：\n  got  %q\n  want %q", overview.Value, want)
	}
	if noOrigin.Status != healthcheck.StatusWarn {
		t.Errorf("有 2 条开着且放行却两个归属字段都空，判成 %s", noOrigin.Status)
	}
	if !strings.Contains(noOrigin.Value, "开着且放行的 7 条里，2 条说不出来自哪家") {
		t.Errorf("那一格的数不对：%q", noOrigin.Value)
	}
	// 名字要能指到具体是哪两条：只给一个数，下一个人还是得自己把 93 KB 翻一遍。
	for _, n := range []string{"365VPN", "ifd-tdrccid.bundle"} {
		if !strings.Contains(noOrigin.Value, n) {
			t.Errorf("没把 %s 列出来：%q", n, noOrigin.Value)
		}
	}
	if noOrigin.Fix == "" {
		t.Error("报了要紧却没给去哪儿看")
	}
	// 两格都得带出处：没有出处的"10 条"没法复查。
	for _, it := range items {
		if it.Source == "" {
			t.Errorf("%s 没写出处", it.Key)
		}
	}
}

func TestJudgeBTMDeveloperRecordsAloneAreNotClean(t *testing.T) {
	// 只有 developer 那一类记录（本机实测的 #1、#10 就是这一类）：它们不是常驻项，
	// 数进总数会把账翻倍；但"一家常驻项都没读到"绝不能印成"这台机器很干净"。
	only := ` Records for UID -2 : F0000000-0000-4000-8000-000000000000
========================

 Items:

 #1:
                 UUID: F0000000-0000-4000-8000-000000000001
                 Name: (null)
       Developer Name: (null)
                 Type: developer (0x20)
                Flags: [  ] (0)
          Disposition: [disabled, allowed, visible, not notified] (0x2)
           Identifier: Unknown Developer
                  URL: (null)
           Generation: 0
`
	items := JudgeBTM(Cmd{Out: only})
	if items[0].Status != healthcheck.StatusUnread {
		t.Fatalf("一段里只有 developer 条目时判成 %s，应为 unread", items[0].Status)
	}
	if !strings.Contains(items[0].Value, "不是「这台机器没有常驻项」") {
		t.Errorf("这一句要说清「没读到」不等于「没有」：%q", items[0].Value)
	}
	if items[1].Status != healthcheck.StatusUnread {
		t.Errorf("上一格没读到，第二格不许单独给个结论：%s", items[1].Status)
	}
	for _, it := range items {
		if it.Fix != "" {
			t.Errorf("%s 没判出来就不许开药方：%q", it.Key, it.Fix)
		}
	}
}

func TestJudgeBTMBothSidesOfUnread(t *testing.T) {
	// 三句"没读到"必须各不相同，因为该去查的地方不同：
	// 命令跑挂 → 要权限；一个字没印 → 查我们的采集；形状认不出 → 查判据。
	cases := []struct {
		name string
		c    Cmd
		want string
	}{
		{"跑挂", Cmd{Err: "sfltool: operation not permitted"}, "operation not permitted"},
		{"空输出", Cmd{}, "一个字没印"},
		{"形状认不出", Cmd{Out: "dumpbtm: usage: sfltool [-b bundle] ...\n"}, "认不出"},
	}
	for _, tc := range cases {
		items := JudgeBTM(tc.c)
		if len(items) != 2 {
			t.Fatalf("%s：出 %d 格，塌了也不许少格", tc.name, len(items))
		}
		if items[0].Status != healthcheck.StatusUnread {
			t.Errorf("%s：判成 %s，应为 unread", tc.name, items[0].Status)
		}
		if !strings.Contains(items[0].Value, tc.want) {
			t.Errorf("%s：Value 里没有那句原因（要含 %q）：%q", tc.name, tc.want, items[0].Value)
		}
		if !strings.HasPrefix(items[1].Value, "同上一格") {
			t.Errorf("%s：第二格没跟着上一格走，自己编了一句：%q", tc.name, items[1].Value)
		}
	}
}

func TestJudgeBTMAllKnownOriginIsGreenButSaysTheLine(t *testing.T) {
	// 「全都查得到是谁装的」那一档：这句必须带线，否则"这一格没问题"只是个形容词。
	// 夹具里那 7 条开着且放行的有 2 条说不出来自哪家 → 不是这一档，
	// 所以把那两条的归属字段补上（改动只有这两处，别的一条没动）。
	full := strings.ReplaceAll(fixture(t, "btm-real.txt"),
		"                 Name: 365VPN\n       Developer Name: (null)\n",
		"                 Name: 365VPN\n       Developer Name: 365VPN Ltd\n      Team Identifier: AAAA111111\n")
	full = strings.ReplaceAll(full,
		"                 Name: ifd-tdrccid.bundle\n       Developer Name: (null)\n",
		"                 Name: ifd-tdrccid.bundle\n       Developer Name: tdrccid\n      Team Identifier: BBBB222222\n")
	if full == fixture(t, "btm-real.txt") {
		t.Fatal("替换没落地：夹具的形状变了，这一档根本没测到")
	}
	items := JudgeBTM(Cmd{Out: full})
	if items[1].Status != healthcheck.StatusOK {
		t.Fatalf("补全归属后应判 ok，实为 %s（%q）", items[1].Status, items[1].Value)
	}
	if !strings.Contains(items[1].Value, "说不出来自哪家的：0 条") {
		t.Errorf("ok 那句得把线印出来：%q", items[1].Value)
	}
	if items[1].Fix != "" {
		t.Errorf("判成 ok 还开药方：%q", items[1].Fix)
	}
}

func TestCapListKeepsTheRestVisible(t *testing.T) {
	// 与端口那一格同一条线：8 个就收口，但"另有几个"必须留在句子里。
	many := make([]string, 12)
	for i := range many {
		many[i] = "包" + string(rune('a'+i))
	}
	got := capList(many)
	if !strings.Contains(got, "…另有 4 个") {
		t.Errorf("截断没留话：%q", got)
	}
	if strings.Contains(got, "包k") || !strings.Contains(got, "包a") {
		t.Errorf("前 8 个没铺全：%q", got)
	}
	if capList(nil) != "无" {
		t.Errorf("空表该印「无」：%q", capList(nil))
	}
	if capList([]string{"甲", "乙"}) != "甲、乙" {
		t.Errorf("没到线也该原样铺：%q", capList([]string{"甲", "乙"}))
	}
}

func TestBundlePathBoundary(t *testing.T) {
	// .app 后面必须跟串尾或斜杠：夹具里就有一条 Contents/PlugIns/IDQuickLookPreview.appex，
	// 系统里还有 .applet 这一族。只看子串会切出一个不存在的包名去 assess，
	// 回来的"No such file or directory"会被判成"签名异常"——那是我们自造的假话。
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"/Applications/365VPN.app/Contents/MacOS/helper", "/Applications/365VPN.app", true},
		{"/Applications/AweSun.app/Contents/Helpers/AweSun_Desktop.app/Contents/MacOS/AweSun_Desktop",
			"/Applications/AweSun.app", true}, // 一条里两个 .app：取外面那一家
		{"file:///Applications/ToDesk.app/", "/Applications/ToDesk.app", true},
		{"/Applications/X.app", "/Applications/X.app", true},
		{"/Applications/InDesign.appex/Contents/PlugIns", "", false},
		{"/Applications/My.apple/Contents", "", false},
		{"Contents/Library/LoginItems/DockerHelper.app", "", false}, // 相对路径挂在父包里，独立 assess 只会报"没这个包"
		{"/Library/LaunchDaemons/365VPNDaemon.plist", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := bundlePath(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("bundlePath(%q) = %q,%v，应为 %q,%v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// 夹具 10 条里能落成 app 包的只有这 5 家（手点：#2/#18/#30/#39/#3 的
// Executable Path 或 URL 带绝对 .app；#4 是 .bundle、#17/#21/#26/#28 是相对路径）。
func TestAppBundlesFromRealFixture(t *testing.T) {
	secs, err := ParseBTM(fixture(t, "btm-real.txt"))
	if err != nil {
		t.Fatalf("夹具认不出：%v", err)
	}
	got := AppBundlesFromRecords(secs)
	want := []string{
		"/Applications/365VPN.app",
		"/Applications/AweSun.app",
		"/Applications/Sideloadly.app",
		"/Applications/ToDesk.app",
		"/Library/Input Methods/BaiduIM.app",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("挑出的包不对：\n  got  %v\n  want %v", got, want)
	}
	// 173 条压成十几家才是这一页跑得完的前提；这条上限一旦被改动，
	// 采集层就要靠 Skipped 说话。这里先把"去重"钉住：AweSun 那条嵌套包只出一遍。
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Errorf("没排序或没去重：%v", got)
		}
	}
}

func TestBuildKeepsEveryLanePresent(t *testing.T) {
	// 全空材料：五路防线 + 两格 BTSS + hosts + 签名都得以 unread 在场。
	// 少了任何一格，屏幕上就是"这台机器只有这么几件事可查"。
	rep := Build(Input{}, 12, "2026-09-29T00:00:00+08:00")
	keys := map[string]bool{}
	for _, it := range rep.Items {
		keys[it.Key] = true
	}
	for _, k := range []string{"sip", "filevault", "gatekeeper", "firewall", "listeners",
		"btm", "btm-unsigned", "hosts", "signature"} {
		if !keys[k] {
			t.Errorf("少了一格 %q", k)
		}
	}
	if rep.Total != len(rep.Items) {
		t.Errorf("Total=%d 而 items=%d 条", rep.Total, len(rep.Items))
	}
	if rep.Line != "判了 9 格：要紧 0 格、读不到 9 格（读不到不等于没问题）" {
		t.Errorf("Line 与手点的数对不上：%q", rep.Line)
	}
	// 全空这一档里一条"要紧"都不该有：没读到不是发现问题。
	for _, it := range rep.Items {
		if it.Status == healthcheck.StatusWarn {
			t.Errorf("%s 什么都没读到却判成要紧：%q", it.Key, it.Value)
		}
	}
}

func TestBuildSeparatesWarnFromUnread(t *testing.T) {
	// 这台真机器的样子：防线三条要紧（加密没开、防火墙关着、有对外口）、
	// BTSS 一条要紧、签名一条要紧，其余都判得出来 —— 要紧与读不到两个数必须分开。
	in := Input{
		Defenses: Raw{
			SIP:        Cmd{Out: fixture(t, "sip.txt")},
			FileVault:  Cmd{Out: fixture(t, "filevault.txt")},
			Gatekeeper: Cmd{Out: fixture(t, "gatekeeper.txt")},
			Firewall:   Cmd{Out: fixture(t, "fw-state.txt")},
			BlockAll:   Cmd{Out: fixture(t, "fw-blockall.txt")},
			Listen:     Cmd{Out: fixture(t, "listen-tcp.txt")},
		},
		BTM:   Cmd{Out: fixture(t, "btm-real.txt")},
		Hosts: Cmd{Out: fixture(t, "hosts-apple.txt")},
		Sigs: SigRaw{
			Out: fixture(t, "sig-sealed.txt") + fixture(t, "sig-notarized.txt") +
				fixture(t, "sig-rejected.txt") + fixture(t, "sig-missing.txt"),
			Checked: 4,
		},
	}
	rep := Build(in, 24000, "2026-09-29T01:00:00+08:00")
	if rep.Line != "判了 9 格：要紧 5 格、读不到 0 格" {
		t.Errorf("Line = %q（要紧应是防线 3 + BTSS 1 + 签名 1，读不到 0）", rep.Line)
	}
	if strings.Contains(rep.Line, "读不到不等于没问题") {
		t.Errorf("一条读不到都没有还印那句尾巴：%q", rep.Line)
	}
	if rep.SigChecked != 4 {
		t.Errorf("SigChecked 没透传：%d", rep.SigChecked)
	}
}

func TestBuildReportsSkippedFamilies(t *testing.T) {
	// "漏了没查"必须能从 JSON 里读到：只印在终端那趟，界面就成了"全都查过了"。
	rep := Build(Input{Sigs: SigRaw{Out: fixture(t, "sig-notarized.txt"), Checked: 12, Skipped: 41}},
		0, "2026-09-29T01:00:00+08:00")
	if rep.SigSkipped != 41 {
		t.Errorf("SigSkipped=%d，应为 41", rep.SigSkipped)
	}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("这份契约印不出 JSON：%v", err)
	}
	if !strings.Contains(string(b), `"sigSkipped":41`) {
		t.Errorf("JSON 里没有 sigSkipped 这个键")
	}
}

func TestScopeSaysWhatThisVersionDoesNotDo(t *testing.T) {
	// 三件"没做"必须核心自己说：界面自己数就会数出"这台机器没这些事"。
	rep := Build(Input{}, 0, "2026-09-29T01:00:00+08:00")
	for _, want := range []string{"只摊开、不动手", "病毒查杀不做", "TCC", "Safari"} {
		if !strings.Contains(rep.Scope, want) {
			t.Errorf("Scope 里少了 %q：%q", want, rep.Scope)
		}
	}
}

func TestReportJSONArraysAreNeverNull(t *testing.T) {
	// 契约里那条命门：空的时候 items/errors 要印 []，界面 decode 到 null 会当场崩。
	// 这里逼出"空"的那一档：浏览器一家都没给（reads 为 nil），
	// 而 Errors 从 Build 起就是空的 —— 两份都必须以 [] 出场。
	b, err := json.Marshal(Build(Input{}, 0, "2026-09-29T01:00:00+08:00"))
	if err != nil {
		t.Fatalf("这份契约印不出 JSON：%v", err)
	}
	s := string(b)
	if strings.Contains(s, `"errors":null`) {
		t.Errorf("errors 印成了 null：%s", first60(s))
	}
	if !strings.Contains(s, `"errors":[]`) {
		t.Errorf("errors 没印成 []：%s", first60(s))
	}
	// Items 这一路塌不成空（每格都以 unread 在场），所以断言的是"非 null 且是真数组"。
	var peek struct {
		Items  []map[string]any `json:"items"`
		Errors []string         `json:"errors"`
	}
	if err := json.Unmarshal(b, &peek); err != nil {
		t.Fatalf("界面 decode 这份 JSON 就崩：%v", err)
	}
	if len(peek.Items) == 0 {
		t.Error("items 一条都没有")
	}
}
