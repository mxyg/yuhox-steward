package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/healthcheck"
)

// fixture 读的是本机这几条命令**当场抓回来的原话**（2026-09-29，一台 SIP 开着、
// FileVault 关着、防火墙关着、37 个口对外听着的真机器）。
// 唯一的例外是监听表里那个局域网地址，换成了文档保留段 192.0.2.100 —— 形状没动。
func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("夹具 %s 读不到：%v", name, err)
	}
	return string(raw)
}

func TestParseSIP(t *testing.T) {
	// 真机原话：System Integrity Protection status: enabled.
	st, err := ParseSIP(fixture(t, "sip.txt"))
	if err != nil {
		t.Fatalf("真机那份没认出来：%v", err)
	}
	if st != "enabled" {
		t.Errorf("SIP 读成 %q，应为 enabled", st)
	}
	// 下面这两档这台机器上造不出来（要改就得重启进恢复模式），是照苹果另一种说法手写的。
	// 记在这儿：这一档过了不等于真机验过，真装上开着 FileVault 的机器要再跑一遍。
	for in, want := range map[string]string{
		"System Integrity Protection status: disabled.\n": "disabled",
	} {
		st, err := ParseSIP(in)
		if err != nil || st != want {
			t.Errorf("ParseSIP(%q) = %q, %v，应为 %q", in, st, err, want)
		}
	}
	// 认不出的形状必须报错，不许当成"关着"也不许当成"开着"。
	if _, err := ParseSIP("SIP is a state of mind\n"); err == nil {
		t.Error("苹果换了说法时 ParseSIP 悄悄返回了成功，界面就会跟着印一句假话")
	}
}

func TestParseFileVault(t *testing.T) {
	// 真机原话：FileVault is Off.
	st, err := ParseFileVault(fixture(t, "filevault.txt"))
	if err != nil || st != "off" {
		t.Fatalf("ParseFileVault = %q, %v，应为 off", st, err)
	}
	// 这一档同样是手写的：这台机器没开加密，而「正在转换」是真机上会撞到的第三种形状，
	// 它既不是开也不是关 —— 这时候印"没加密"和印"加密了"都是假话。
	for in, want := range map[string]string{
		"FileVault is On.\n": "on",
		"FileVault encryption is in progress. Estimated completion: 1:07:04\n": "converting",
	} {
		st, err := ParseFileVault(in)
		if err != nil || st != want {
			t.Errorf("ParseFileVault(%q) = %q, %v，应为 %q", in, st, err, want)
		}
	}
	if _, err := ParseFileVault("fdesetup: this user must be an admin to run this tool.\n"); err == nil {
		t.Error("fdesetup 报的是权限，不该被读成一种加密状态")
	}
}

func TestParseGatekeeper(t *testing.T) {
	// 真机原话：assessments enabled
	st, err := ParseGatekeeper(fixture(t, "gatekeeper.txt"))
	if err != nil || st != "enabled" {
		t.Fatalf("ParseGatekeeper = %q, %v", st, err)
	}
	st, err = ParseGatekeeper("assessments disabled\n")
	if err != nil || st != "disabled" {
		t.Errorf("disabled 那档 = %q, %v", st, err)
	}
}

func TestParseFirewall(t *testing.T) {
	// 真机原话：Firewall is disabled. (State = 0)
	st, err := ParseFirewall(fixture(t, "fw-state.txt"))
	if err != nil || st != "disabled" {
		t.Fatalf("ParseFirewall = %q, %v，应为 disabled", st, err)
	}
	// 手写的另一档：开着的时候苹果印的是 State = 1，另有"防火墙被策略管着"那种
	// 不带 is enabled/disabled 的说法，认不出来就报错。
	if st, err := ParseFirewall("Firewall is enabled. (State = 1)\n"); err != nil || st != "enabled" {
		t.Errorf("enabled 那档 = %q, %v", st, err)
	}
	if _, err := ParseFirewall("Firewall is managed by a profile.\n"); err == nil {
		t.Error("这一句既不是开也不是关，必须报错走 unread")
	}
	// blockall 那一路单独判：它说的是"进不来的全丢"，和总开关是两件事。
	st, err = ParseFirewallBlockAll(fixture(t, "fw-blockall.txt"))
	if err != nil || st != "disabled" {
		t.Errorf("blockall = %q, %v", st, err)
	}
}

func TestParseListeners(t *testing.T) {
	ls, err := ParseListeners(fixture(t, "listen-tcp.txt"))
	if err != nil {
		t.Fatalf("真机那份 LISTEN 没认出来：%v", err)
	}
	if len(ls) == 0 {
		t.Fatal("一条监听都没认出来")
	}
	// 三种绑定形状（本机实测）：*.端口、127.0.0.1.端口、::1.端口、外加一个具体网卡地址。
	// 判"对不对外"只认环回那两种，其余一律算对外 —— 反过来（默认对外、环回例外）
	// 会让苹果以后新增的环回形状被误报成口子。
	scopes := map[string]int{}
	for _, l := range ls {
		scopes[l.Scope]++
	}
	if scopes[ScopeExternal] == 0 || scopes[ScopeLoopback] == 0 {
		t.Errorf("两类绑定形状没都认出来：%v", scopes)
	}
	var ext, lo []string
	for _, l := range ls {
		if l.Scope == ScopeExternal {
			ext = append(ext, itoaP(l.Port))
		} else {
			lo = append(lo, itoaP(l.Port))
		}
	}
	if !hasPort(ext, 8000) {
		t.Errorf("那个绑在具体网卡地址上的 8000 口没被算成对外：%v", ext)
	}
	if !hasPort(ext, 8099) {
		t.Errorf("*.8099 这种通配绑定没被算成对外：%v", ext)
	}
	if hasPort(lo, 8099) {
		t.Error("通配绑定被算成了只在本机")
	}
	// tcp4 与 tcp6 同一个口会各来一行：不去重的话屏幕上会数出两倍的口子，
	// 而"这台机器开了 74 个对外端口"这种话是假的。
	seen := map[int]bool{}
	for _, l := range ls {
		if l.Scope == ScopeExternal {
			if seen[l.Port] {
				t.Errorf("端口 %d 出现两次：tcp4/tcp6 去重没做", l.Port)
			}
			seen[l.Port] = true
		}
	}
}

func TestParseListenersRejectsGarbage(t *testing.T) {
	// 和 BTSS 那一路同一个命门：认不出形状不许返回空表当成"这台机器一个口都没开"。
	for _, in := range []string{"", "netstat: operation not permitted\n", "Active Internet connections\n"} {
		ls, err := ParseListeners(in)
		if err == nil {
			t.Errorf("这份输入没有一行 LISTEN，却返回了 %d 条没报错：%q", len(ls), in)
		}
	}
	// 反过来：一份**真的**一个监听口都没有的输出（只有表头），要返回空表且不报错。
	if _, err := ParseListeners("Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)\n"); err != nil {
		t.Errorf("一个口都没开是合法状态，不该报错：%v", err)
	}
}

func TestJudgeDefenses(t *testing.T) {
	// 这一档就是这台真机器的样子：SIP 开、加密关、Gatekeeper 开、防火墙关、有对外口。
	raw := Raw{
		SIP:        Cmd{Out: fixture(t, "sip.txt")},
		FileVault:  Cmd{Out: fixture(t, "filevault.txt")},
		Gatekeeper: Cmd{Out: fixture(t, "gatekeeper.txt")},
		Firewall:   Cmd{Out: fixture(t, "fw-state.txt")},
		BlockAll:   Cmd{Out: fixture(t, "fw-blockall.txt")},
		Listen:     Cmd{Out: fixture(t, "listen-tcp.txt")},
	}
	items := JudgeDefenses(raw)
	if len(items) != 5 {
		t.Fatalf("判出 %d 条，应为 5 条（SIP/加密/Gatekeeper/防火墙/对外口）", len(items))
	}
	byKey := map[string]healthcheck.Item{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	if byKey["sip"].Status != healthcheck.StatusOK {
		t.Errorf("SIP 开着却判成 %s", byKey["sip"].Status)
	}
	if byKey["filevault"].Status != healthcheck.StatusWarn {
		t.Errorf("这台机器没开加密，判成 %s", byKey["filevault"].Status)
	}
	if byKey["firewall"].Status != healthcheck.StatusWarn {
		t.Errorf("这台机器防火墙关着，判成 %s", byKey["firewall"].Status)
	}
	if byKey["listeners"].Status != healthcheck.StatusWarn {
		t.Errorf("这台机器有对外口，判成 %s", byKey["listeners"].Status)
	}
	// 每条都要带出处：没有出处的"关着"是一句没法复查的话。
	for _, it := range items {
		if it.Source == "" {
			t.Errorf("%s 没写出处", it.Key)
		}
		if it.Status == healthcheck.StatusWarn && it.Fix == "" {
			t.Errorf("%s 报了要紧却没给去哪儿修", it.Key)
		}
	}
}

func TestJudgeDefensesUnreadCarriesReason(t *testing.T) {
	// 权限不给那一档：命令跑挂了，屏幕上要印的是"这一路为什么没判"，
	// 而不是"这道防线是关的"（吓唬人），也不是"这道防线没问题"（骗人），
	// 更不是 0 个对外端口（把读不到当成一个数）。
	raw := Raw{
		SIP:        Cmd{Err: "csrutil: 需要管理员权限"},
		Listen:     Cmd{Err: "netstat: operation not permitted"},
		Gatekeeper: Cmd{Out: "assessments enabled\n"},
	}
	items := JudgeDefenses(raw)
	byKey := map[string]healthcheck.Item{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	for _, k := range []string{"sip", "listeners"} {
		it := byKey[k]
		if it.Status != healthcheck.StatusUnread {
			t.Errorf("%s 这一路塌了却判成 %s", k, it.Status)
		}
		// 要求是「读不到」＋命令自己那句原因**原样**带上：原因翻成我们自己的话，
		// 下一个人就没法拿这句话去复查到底是权限还是别的。
		if !strings.Contains(it.Value, "读不到") {
			t.Errorf("%s 的 unread 没说是读不到：%q", k, it.Value)
		}
		want := map[string]string{"sip": "需要管理员权限", "listeners": "operation not permitted"}[k]
		if !strings.Contains(it.Value, want) {
			t.Errorf("%s 的 unread 没把核心那句原因原样带上：%q（要含 %q）", k, it.Value, want)
		}
		if it.Fix != "" {
			t.Errorf("%s 没判出来就不许开药方：%q", k, it.Fix)
		}
	}
	// 塌的那两路不许把别的路带走：Gatekeeper 那一条照常判完。
	if byKey["gatekeeper"].Status != healthcheck.StatusOK {
		t.Errorf("别的路塌了，Gatekeeper 这条被带走了：%s", byKey["gatekeeper"].Status)
	}
	// 五路里塌了两路，条目数还是 5 —— 塌了的那几条以 unread 在场，不是少了。
	if len(items) != 5 {
		t.Errorf("塌两路只剩 %d 条，应为 5 条", len(items))
	}
}

func TestJudgeDefensesUnknownShapeIsUnread(t *testing.T) {
	// 苹果改了说法（不是命令挂掉，是输出变了）：这一档和"没权限"是两句话，
	// 前者该去查我们的判据，后者该去要权限。混成一句就没人会去查判据。
	items := JudgeDefenses(Raw{FileVault: Cmd{Out: "FileVault: some new sentence from Apple\n"}})
	var fv healthcheck.Item
	for _, it := range items {
		if it.Key == "filevault" {
			fv = it
		}
	}
	if fv.Status != healthcheck.StatusUnread {
		t.Fatalf("认不出的形状判成 %s，应为 unread", fv.Status)
	}
	if !strings.Contains(fv.Value, "认不出") {
		t.Errorf("这一档要说清是「我们的判据跟不上」：%q", fv.Value)
	}
	if !strings.Contains(fv.Value, "some new sentence") {
		t.Errorf("没把原话带上，下一个人没法复查：%q", fv.Value)
	}
}

func TestDefenseItemEmptyOutputIsNotWrongShape(t *testing.T) {
	// 「这一路退 0 但一个字没印」和「苹果换了说法」是两句话：
	// 前者该去查这一路到底跑没跑，后者该来改判据。
	// 合成一句会让下一个人去改一条本来是对的判据，而真正没跑的那条命令还是没人管。
	var sip healthcheck.Item
	for _, it := range JudgeDefenses(Raw{SIP: Cmd{Out: "  \n"}}) {
		if it.Key == "sip" {
			sip = it
		}
	}
	if sip.Status != healthcheck.StatusUnread {
		t.Fatalf("一个字没印却判成 %s", sip.Status)
	}
	if strings.Contains(sip.Value, "认不出") {
		t.Errorf("把「这一路没跑」说成了「判据跟不上」：%q", sip.Value)
	}
	if !strings.Contains(sip.Value, "没判") {
		t.Errorf("这一档要明说按没判处理：%q", sip.Value)
	}
}

func TestFirewallBlockAllClauseOnlyWhenOn(t *testing.T) {
	// 「全丢」是同一道防火墙上的第二个事实，只在总开关开着时才有意义：
	// 关着的时候把「全丢没开」并进来写，读的人会以为有两道可以分别动的手。
	off := firewallItem(Cmd{Out: fixture(t, "fw-state.txt")}, Cmd{Out: fixture(t, "fw-blockall.txt")})
	if off.Status != healthcheck.StatusWarn {
		t.Errorf("真机那份防火墙是关着的，判成 %s", off.Status)
	}
	if strings.Contains(off.Value, "全丢") {
		t.Errorf("防火墙关着还写「全丢」那一档：%q", off.Value)
	}
	// 这台机器上造不出「防火墙开着」，下面两份是手写的：只验这一句话的形状。
	on := firewallItem(Cmd{Out: "Firewall is enabled. (State = 1)\n"},
		Cmd{Out: "Firewall has block all state set to disabled.\n"})
	if !strings.Contains(on.Value, "「全丢」没开") {
		t.Errorf("开着的时候要把第二档一起摊开：%q", on.Value)
	}
	blind := firewallItem(Cmd{Out: "Firewall is enabled. (State = 1)\n"}, Cmd{Err: "要权限"})
	if !strings.Contains(blind.Value, "读不到") {
		t.Errorf("第二档没读到要说没读到，不许悄悄不提（不提＝说成没开）：%q", blind.Value)
	}
}

func TestJudgeDefensesPortListIsCapped(t *testing.T) {
	// 真机那份有几十个对外口。全铺会把这一格撑成一屏数字，
	// 而数字不是判词、数量才是；收口之后必须留一句「另有 N 个」，
	// 不然列出来的那几行会被读成全部。
	const marker = "端口 "
	var it healthcheck.Item
	for _, x := range JudgeDefenses(Raw{Listen: Cmd{Out: fixture(t, "listen-tcp.txt")}}) {
		if x.Key == "listeners" {
			it = x
		}
	}
	// 先量尺子：夹具里必须真的有 8 个以上的对外口，否则这一条考的是"字符串里有没有、"，
	// 收口那道线坏了也照样绿。
	ls, err := ParseListeners(fixture(t, "listen-tcp.txt"))
	if err != nil {
		t.Fatalf("夹具读不出：%v", err)
	}
	if n := extCount(ls); n <= 8 {
		t.Fatalf("夹具只有 %d 个对外口，够不到 8 个那道线，这一条考不到收口", n)
	}
	i := strings.Index(it.Value, marker)
	if i < 0 {
		t.Fatalf("要紧的那条没列端口：%q", it.Value)
	}
	tail := it.Value[i+len(marker):]
	if n := strings.Count(tail, "、"); n > 7 {
		t.Errorf("端口列了 %d 个，线是 8 个就收口：%q", n+1, tail)
	}
	if !strings.Contains(tail, "另有") {
		t.Errorf("被收掉的那些没留话，读的人会以为列出来的是全部：%q", tail)
	}
}

func extCount(ls []Listener) int {
	n := 0
	for _, l := range ls {
		if l.Scope == ScopeExternal {
			n++
		}
	}
	return n
}

func hasPort(ports []string, p int) bool {
	want := itoaP(p)
	for _, s := range ports {
		if s == want {
			return true
		}
	}
	return false
}
