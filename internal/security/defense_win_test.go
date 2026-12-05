package security

import (
	"os"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/healthcheck"
)

// Windows 判据层的夹具测试。全部在 darwin 开发机直接跑：
// 判据文件与解析函数不带构建标签，夹具按真机形状构造；
// 真机抓回原始输出后应原样替换夹具并补出处。

func loadFix(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("夹具 %s 读不到：%v", name, err)
	}
	return string(b)
}

func TestParseNetshFirewallZh(t *testing.T) {
	profs, err := ParseNetshFirewall(loadFix(t, "netsh_fw_zh.txt"))
	if err != nil {
		t.Fatalf("中文 netsh 不该解析失败：%v", err)
	}
	if len(profs) != 3 {
		t.Fatalf("档数 = %d，要 3", len(profs))
	}
	want := map[string]string{"域": "enabled", "专用": "enabled", "公用": "disabled"}
	for _, p := range profs {
		if want[p.Name] != p.State {
			t.Errorf("%s 档 state = %q，要 %q", p.Name, p.State, want[p.Name])
		}
	}
}

func TestParseNetshFirewallEn(t *testing.T) {
	profs, err := ParseNetshFirewall(loadFix(t, "netsh_fw_en.txt"))
	if err != nil {
		t.Fatalf("英文 netsh 不该解析失败：%v", err)
	}
	if len(profs) != 3 {
		t.Fatalf("档数 = %d，要 3", len(profs))
	}
	for _, p := range profs {
		want := "enabled"
		if p.Name == "公用" {
			want = "disabled"
		}
		if p.State != want {
			t.Errorf("%s 档 state = %q，要 %q", p.Name, p.State, want)
		}
	}
}

func TestParseNetshFirewallGarbage(t *testing.T) {
	if _, err := ParseNetshFirewall("netsh 是一个内部命令……"); err == nil {
		t.Fatal("认不出形状的输出必须报错（走 unread），不许当「全关」或「全开」")
	}
	// 只有标题、没有操作模式的档：同样报错，不许塌成默认状态。
	if _, err := ParseNetshFirewall("域配置文件设置:\n---\n专用配置文件设置:\n---\n公用配置文件设置:\n---\n"); err == nil {
		t.Fatal("没有开关行的输出必须报错")
	}
}

func TestParseDefenderJSON(t *testing.T) {
	st, err := ParseDefenderJSON(loadFix(t, "defender_win.json"))
	if err != nil {
		t.Fatalf("正经的 Defender JSON 不该失败：%v", err)
	}
	if st.RTEnabled == nil || !*st.RTEnabled || st.AVEnabled == nil || !*st.AVEnabled {
		t.Errorf("av/rt 解析不对：%+v", st)
	}
	if st.EngineVer != "1.1.24010.5" || st.ThreatCount != 0 {
		t.Errorf("引擎/威胁数解析不对：%+v", st)
	}
	if _, err := ParseDefenderJSON(""); err == nil {
		t.Fatal("空输出必须报错")
	}
	if _, err := ParseDefenderJSON("Get-MpComputerStatus : 无法识别…"); err == nil {
		t.Fatal("非 JSON 输出必须报错")
	}
}

func TestJudgeDefender(t *testing.T) {
	// 正常形状：两格都 ok，威胁记录 0 条是判定出来的「没有」。
	items := judgeDefender(Cmd{Out: loadFix(t, "defender_win.json")})
	if len(items) != 2 {
		t.Fatalf("Defender 要出两格，出了 %d", len(items))
	}
	if items[0].Status != healthcheck.StatusOK || items[1].Status != healthcheck.StatusOK {
		t.Errorf("正常形状两格都该 ok：%+v / %+v", items[0], items[1])
	}
	if !strings.Contains(items[0].Value, "实时防护开着") || !strings.Contains(items[0].Value, "引擎") {
		t.Errorf("状态格判词不对：%q", items[0].Value)
	}

	// 实时防护关 + 有威胁：两格都要紧，绝不压成一格。
	items = judgeDefender(Cmd{Out: loadFix(t, "defender_win_threats.json")})
	if items[0].Status != healthcheck.StatusWarn {
		t.Errorf("rt=false 要 warn：%q", items[0].Value)
	}
	if items[1].Status != healthcheck.StatusWarn || !strings.Contains(items[1].Value, "Wacatac") {
		t.Errorf("威胁格要 warn 并点名：%q", items[1].Value)
	}
	// sigAge=21 天要触发病毒码过期那一句。
	if !strings.Contains(items[0].Value, "21 天没更新") {
		t.Errorf("病毒码过期要进判词：%q", items[0].Value)
	}

	// PowerShell 整路失败：两格都以 unread 在场，不许消失。
	items = judgeDefender(Cmd{Err: "预算用尽（给这一路 30s）"})
	if items[0].Status != healthcheck.StatusUnread || items[1].Status != healthcheck.StatusUnread {
		t.Errorf("失败要走 unread：%q / %q", items[0].Value, items[1].Value)
	}
}

func TestJudgeFirewallWin(t *testing.T) {
	it := judgeFirewallWin(Cmd{Out: loadFix(t, "netsh_fw_zh.txt")})
	if it.Status != healthcheck.StatusWarn || !strings.Contains(it.Value, "公用") {
		t.Errorf("公用关着要 warn 并点名：%q", it.Value)
	}
	it = judgeFirewallWin(Cmd{Err: "netsh 没跑成"})
	if it.Status != healthcheck.StatusUnread {
		t.Errorf("失败要走 unread：%q", it.Value)
	}
}

func TestJudgeUAC(t *testing.T) {
	if it := judgeUAC(1, true, ""); it.Status != healthcheck.StatusOK {
		t.Errorf("EnableLUA=1 要 ok：%q", it.Value)
	}
	it := judgeUAC(0, true, "")
	if it.Status != healthcheck.StatusWarn || !strings.Contains(it.Value, "EnableLUA=0") {
		t.Errorf("EnableLUA=0 要 warn：%q", it.Value)
	}
	it = judgeUAC(0, false, "注册表键打不开（拒绝访问）")
	if it.Status != healthcheck.StatusUnread || !strings.Contains(it.Value, "拒绝访问") {
		t.Errorf("读不到要走 unread 并带原因：%q", it.Value)
	}
}

func TestJudgeBootAccounts(t *testing.T) {
	on := true
	rep := bootitem.Report{
		Items: []bootitem.Item{
			{Label: "OneDrive", Scope: "user", Kind: "runKey"},
			{Label: "GoogleUpdate", Scope: "user", Kind: "runKey"},
			{Label: "WinDefend 相关服务", Scope: "system", Kind: "service"},
		},
		Unread: []string{"计划任务名单读不到（schtasks 没输出）"},
	}
	it := judgeBootAccounts(rep, nil)
	if it.Status != healthcheck.StatusWarn {
		t.Errorf("有塌路要 warn：%q", it.Value)
	}
	if !strings.Contains(it.Value, "3 条（用户域 2 / 系统域 1）") || !strings.Contains(it.Value, "schtasks") {
		t.Errorf("判词要带数与塌路原因：%q", it.Value)
	}
	if !strings.Contains(it.Source, "Defender") {
		t.Errorf("出处要带 Defender 口径那句：%q", it.Source)
	}
	_ = on

	// 三路全塌：unread，不是「这台机器很干净」。
	it = judgeBootAccounts(bootitem.Report{
		Unread: []string{"注册表键 HKCU\\…\\Run 读不到", "计划任务名单读不到", "服务清单读不到"},
	}, nil)
	if it.Status != healthcheck.StatusUnread {
		t.Errorf("三路全塌要走 unread：%q", it.Value)
	}
	// 整趟没跑成。
	it = judgeBootAccounts(bootitem.Report{}, context_dummyErr())
	if it.Status != healthcheck.StatusUnread {
		t.Errorf("整趟失败要走 unread：%q", it.Value)
	}
}

func TestJudgeHostsWin(t *testing.T) {
	it := JudgeHostsWin(loadFix(t, "hosts-win-factory.txt"), "")
	if it.Status != healthcheck.StatusOK || !strings.Contains(it.Value, "没动过") {
		t.Errorf("出厂 hosts（全注释）要 ok：%q", it.Value)
	}
	it = JudgeHostsWin(loadFix(t, "hosts-win-modified.txt"), "")
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("动了 hosts 要 warn：%q", it.Value)
	}
	// 两族分开：指回本机 1 条、指到别处 1 条，绝不混成「改过 2 行」。
	if !strings.Contains(it.Value, "1 条指回本机") || !strings.Contains(it.Value, "1 条指到别台机器") {
		t.Errorf("两族要分开说：%q", it.Value)
	}
	if it := JudgeHostsWin("", "open C:\\Windows\\System32\\drivers\\etc\\hosts: 拒绝访问"); it.Status != healthcheck.StatusUnread {
		t.Errorf("读不到要走 unread：%q", it.Value)
	}
}

// context_dummyErr 造一个普通错误（judgeBootAccounts 的 err 参数测试用）。
func context_dummyErr() error { return &dummyErr{} }

type dummyErr struct{}

func (*dummyErr) Error() string { return "整趟没跑成" }

// Scope 口径钉死三条：不动手 / 病毒查杀不做 / Defender 不按常驻报。
func TestWinScopeNote(t *testing.T) {
	for _, want := range []string{"不动手", "病毒查杀不做", "Defender", "Get-AuthenticodeSignature"} {
		if !strings.Contains(winScopeNote, want) {
			t.Errorf("winScopeNote 缺 %q：%s", want, winScopeNote)
		}
	}
}
