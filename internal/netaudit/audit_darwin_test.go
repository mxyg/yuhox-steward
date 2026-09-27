//go:build darwin

package netaudit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 这一组用 execx.Fake 喂真机夹具，把"读不到"的每条分支都钉住：
// 分支不是靠记忆写的，是靠本机 2026-09-27 实抓的字节（含 nettop -k 那个"退 0 却不干活"的形状）。

// 命令失败的样子：execx 不判断成功与否，所以这些 err 只当"额外信息"参与措辞（见 execx 包注释）。
var (
	execNoSuchFile = errors.New(`exec: "/usr/bin/nettop": executable file not found in $PATH`)
	execExitOne    = errors.New("exit status 1")
	execExitEight  = errors.New("exit status 8")
)

const (
	keyConns   = "/usr/sbin/lsof -nP -i +c 0"
	keyListen  = "/usr/sbin/lsof -nP -iTCP -sTCP:LISTEN +c 0"
	keyNetstat = "/usr/sbin/netstat -an"
	keyNettopK = "/usr/bin/nettop -P -L 1 -x -k time,interface,bytes_in,bytes_out"
	keyNettopJ = "/usr/bin/nettop -P -L 1 -x -J time,interface,bytes_in,bytes_out"
	keyScutil  = "/usr/sbin/scutil --dns"
	keyRoute   = "/sbin/route -n get default"
	keyHwPorts = "/usr/sbin/networksetup -listallhardwareports"
	keyDNS1    = "/usr/sbin/networksetup -getdnsservers Wi-Fi"
	keyWeb     = "/usr/sbin/networksetup -getwebproxy Wi-Fi"
	keySecure  = "/usr/sbin/networksetup -getsecurewebproxy Wi-Fi"
	keyPac     = "/usr/sbin/networksetup -getautoproxyurl Wi-Fi"
	keySocks   = "/usr/sbin/networksetup -getsocksfirewallproxy Wi-Fi"
	keyIbn     = "/usr/sbin/netstat -ibn"
	keyRn      = "/usr/sbin/netstat -rn"
)

func fake(t *testing.T, results map[string]execx.Result) *execx.Fake {
	t.Helper()
	r := &execx.Fake{Results: map[string]execx.Result{}}
	for k, v := range results {
		r.Results[k] = v
	}
	return r
}

func withCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}

func TestConnections_lsofPath(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyConns: {Stdout: mustFixture(t, "lsof_i_fullcmd.txt")},
	})
	tab, err := Connections(withCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(tab.Rows) != 221 {
		t.Errorf("行数 = %d, 想要 221", len(tab.Rows))
	}
	if !strings.Contains(tab.Source, "+c 0") {
		t.Errorf("Source 该写清用的是哪条命令：%q", tab.Source)
	}
	if tab.Line == "" || !strings.HasPrefix(tab.Line, "连接表：") {
		t.Errorf("Line 不合规：%q", tab.Line)
	}
	// 未提权时"只看得见当前用户的连接"这句必须出现在 Line 里：否则表短了没人知道为什么。
	if !strings.Contains(tab.Line, "身份读") {
		t.Errorf("Line 该带上可见性口径：%q", tab.Line)
	}
	if _, called := containsCall(r.Calls, keyNetstat); called {
		t.Errorf("lsof 成功时不该再去跑 netstat：%v", r.Calls)
	}
}

// lsof 拒绝（本机不会发生，但客户机上会）：走 netstat 退路，来源与缺失的列都要说明。
func TestConnections_lsofRefused_usesNetstatFallback(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyConns:   {Stderr: "lsof: must be superuser to get the addresses of all processes", Err: os.ErrPermission},
		keyNetstat: {Stdout: mustFixture(t, "netstat_an_slice.txt")},
	})
	tab, err := Connections(withCtx(t), r)
	if err != nil {
		t.Fatalf("退路成功时不该整体失败：%v", err)
	}
	if len(tab.Rows) != 176 {
		t.Errorf("netstat 退路行数 = %d, 想要 176", len(tab.Rows))
	}
	if !strings.Contains(tab.Source, "netstat") {
		t.Errorf("Source 要说清来源换了：%q", tab.Source)
	}
	joined := strings.Join(tab.Errors, "\n")
	if !strings.Contains(joined, "pid") {
		t.Errorf("Errors 该写明这一路没有 pid/用户：%v", tab.Errors)
	}
	if !strings.Contains(tab.Line, "没有 pid") && !strings.Contains(joined, "没人连网") {
		t.Errorf("Line/Errors 该说清看不到进程这一层：%q / %v", tab.Line, tab.Errors)
	}
}

// 两路都是空的 ⇒ error，不是空表。这条是 owner 红线的直接体现。
func TestConnections_bothSourcesFail(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyConns:   {Stdout: mustFixture(t, "lsof_header_only.txt")},
		keyNetstat: {Stdout: "Active Internet connections (including servers)\n"},
	})
	tab, err := Connections(withCtx(t), r)
	if err == nil {
		t.Fatal("两路都读不到却返回了表格")
	}
	if len(tab.Rows) != 0 {
		t.Errorf("报错时不许带回半张表：%+v", tab.Rows)
	}
	if !strings.Contains(err.Error(), "读不到") {
		t.Errorf("错误措辞：%v", err)
	}
}

func TestConnections_nilRunner(t *testing.T) {
	if _, err := Connections(withCtx(t), nil); err == nil {
		t.Error("没有 runner 时必须报错")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Connections(ctx, &execx.Fake{}); !strings.Contains(err.Error(), "context canceled") {
		t.Errorf("上下文已结束时不该再跑命令：%v", err)
	}
}

func TestPorts_realFixture(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyListen: {Stdout: mustFixture(t, "lsof_listen.txt")},
	})
	rep, err := Ports(withCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Listeners) != 50 || rep.Conflicts != 0 {
		t.Errorf("端口/冲突 = %d/%d，想要 50/0", len(rep.Listeners), rep.Conflicts)
	}
	if rep.Line == "" || !strings.Contains(rep.Line, "端口体检") {
		t.Errorf("Line：%q", rep.Line)
	}
	// Conflicts==0 是读出来的结论，但可见性那一半必须同时说：否则"0 冲突"会被听成"整台机器没事"。
	if !strings.Contains(rep.Line, "身份读") {
		t.Errorf("Line 该带可见性口径：%q", rep.Line)
	}
}

func TestPorts_conflictReported(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyListen: {Stdout: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
			"node    100 tester 12u IPv4 0x1 0t0 TCP *:3000 (LISTEN)\n" +
			"python3 200 tester  3u IPv4 0x2 0t0 TCP *:3000 (LISTEN)\n"},
	})
	rep, err := Ports(withCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Conflicts != 1 {
		t.Fatalf("冲突数 = %d，想要 1：%+v", rep.Conflicts, rep.Listeners)
	}
	if !strings.Contains(rep.Line, "3000") {
		t.Errorf("Line 该点出冲突端口：%q", rep.Line)
	}
}

func TestPorts_lsofFails(t *testing.T) {
	cases := []struct {
		name string
		res  execx.Result
	}{
		{"lsof 直接拒绝", execx.Result{Stderr: "lsof 不认识你", Err: os.ErrPermission}},
		{"退 0 但只有表头", execx.Result{Stdout: mustFixture(t, "lsof_header_only.txt")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := Ports(withCtx(t), fake(t, map[string]execx.Result{keyListen: tc.res}))
			if err == nil {
				t.Fatal("端口读不到却返回了报告")
			}
			if len(rep.Listeners) != 0 || rep.Conflicts != 0 {
				t.Errorf("报错时不许带结论：%+v", rep)
			}
		})
	}
}

// 本机实测的重点分支：-k 把我们点名的四列排除了（退 0、stderr 干净），代码必须发现并改走 -J。
func TestPerProcess_kTrapThenJ(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyNettopK: {Stdout: mustFixture(t, "nettop_k_drops_columns.txt")},
		keyNettopJ: {Stdout: mustFixture(t, "nettop_J.txt")},
	})
	rows, note, err := PerProcess(withCtx(t), r, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 66 {
		t.Errorf("行数 = %d, 想要 66", len(rows))
	}
	if !strings.Contains(note, "累计字节") || !strings.Contains(note, "不是每秒速率") {
		t.Errorf("note 该交代口径：%q", note)
	}
	// 走的是哪条通道必须留在 note 里：-k 那一路在这台 macOS 上是「排除列」，
	// 换机器/换系统版本时，只有印着 -J 才看得出这份数是从第二条通道来的。
	// （原来那句把"排除列"的机制也写给客户看 —— 那是工程日志不是读数口径，已挪到代码注释。）
	if !strings.Contains(note, "取数：nettop -J") {
		t.Errorf("note 该写明这次取数用的通道：%q", note)
	}
	// 总速率在别处这件事必须说，但说的是客户看得见的地方（网卡累计那一格），不是源码包名。
	if !strings.Contains(note, "网卡累计") {
		t.Errorf("note 该把总速率指回读数里那一格：%q", note)
	}
	want := []string{keyNettopK, keyNettopJ}
	if strings.Join(r.Calls, "|") != strings.Join(want, "|") {
		t.Errorf("调用顺序 = %v，想要先 -k 后 -J", r.Calls)
	}
}

// 换个 macOS 版本如果 -k 真的给列，就不该多跑一次：只用第一次的结果。
func TestPerProcess_kWorksFirstTry(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyNettopK: {Stdout: mustFixture(t, "nettop_J.txt")},
	})
	rows, note, err := PerProcess(withCtx(t), r, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("空列表等于说「没有进程在用网络」")
	}
	if !strings.Contains(note, "-k") {
		t.Errorf("note 该说这次用的是 -k：%q", note)
	}
	if len(r.Calls) != 1 {
		t.Errorf("第一次成功就不该再跑第二条：%v", r.Calls)
	}
}

// nettop 彻底不能用时的 shipped 措辞：这个要提权或系统给不了 + 我们能看到的那半截。
func TestPerProcess_unusable_reportsHalfWeCanSee(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyNettopK: {Err: execNoSuchFile, Stderr: "sh: nettop: command not found"},
		keyNettopJ: {Err: execNoSuchFile},
		keyConns:   {Stdout: mustFixture(t, "lsof_i.txt")},
	})
	rows, note, err := PerProcess(withCtx(t), r, 3*time.Second)
	if err == nil {
		t.Fatal("nettop 用不了必须报错")
	}
	if rows != nil || note != "" {
		t.Errorf("报错时不许带回空列表或半截 note：%v / %q", rows, note)
	}
	msg := err.Error()
	for _, need := range []string{"这个要提权或系统给不了", "每进程连接数", "读不到"} {
		if !strings.Contains(msg, need) {
			t.Errorf("错误措辞该含 %q，got：%v", need, msg)
		}
	}
	if !strings.Contains(msg, "WeChat") {
		t.Errorf("那半截（每进程连接数）该带上真名字：%v", msg)
	}
	if offends(msg) {
		t.Errorf("错误里不许断言「没有进程在用网络」（只有否定式才允许出现这句）：%v", msg)
	}
}

// 这句话本身可以出现，但只许以「不是「没有进程在用网络」」的否定形式出现：
// 我们绝不对客户下「没有进程在用网络」这个结论。
func offends(msg string) bool {
	const phrase = "没有进程在用网络"
	for i := 0; ; {
		j := strings.Index(msg[i:], phrase)
		if j < 0 {
			return false
		}
		start := i + j
		if !strings.HasSuffix(msg[:start], "不是「") {
			return true
		}
		i = start + len(phrase)
	}
}

// 连 lsof 也一起塌了：两半都是空的，那句"没有进程在用网络"更不许出现。
func TestPerProcess_bothHalvesEmpty(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyNettopK: {Err: execNoSuchFile},
		keyNettopJ: {Err: execNoSuchFile},
		keyConns:   {Err: os.ErrPermission, Stderr: "lsof: permission denied"},
	})
	_, _, err := PerProcess(withCtx(t), r, 3*time.Second)
	if err == nil {
		t.Fatal("必须报错")
	}
	if !strings.Contains(err.Error(), "两半都是空的") {
		t.Errorf("该说清两半都读不到：%v", err)
	}
}

func TestPerProcess_cancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := PerProcess(ctx, &execx.Fake{}, time.Second); err == nil {
		t.Error("上下文已结束就不该假装量到了")
	}
	if _, _, err := PerProcess(withCtx(t), &execx.Fake{}, -1); err == nil {
		t.Error("runner 什么都没注册时（没有输出）必须报错，不是空列表")
	}
}

func TestNetwork_fullRead(t *testing.T) {
	home := t.TempDir()
	r := fake(t, networkFixtures(t))
	rep, err := Network(withCtx(t), r, home)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Resolvers != 7 || len(rep.Nameservers) != 1 || rep.Nameservers[0] != "114.114.114.114" {
		t.Errorf("解析器 = %d/%v，想要 7/[114.114.114.114]", rep.Resolvers, rep.Nameservers)
	}
	if rep.Interface != "en0" || rep.Gateway != "192.168.147.184" {
		t.Errorf("网卡/网关 = %q/%q，想要 en0/192.168.147.184", rep.Interface, rep.Gateway)
	}
	// 这台机器的真相：DNS 写死在 Wi-Fi 上，不是路由器下发的。
	if !rep.ManualDNS {
		t.Error("ManualDNS 该是 true（networksetup 实读回 114.114.114.114）")
	}
	if len(rep.Proxies) != 4 {
		t.Fatalf("四类代理都要有，got %+v", rep.Proxies)
	}
	for _, p := range rep.Proxies {
		if p.Enabled {
			t.Errorf("本机四类全是 Enabled: No，%s 被读成开着的", p.Kind)
		}
		if p.Service != "Wi-Fi" {
			t.Errorf("Service 该记查询的服务名：%+v", p)
		}
	}
	if !strings.Contains(strings.Join(rep.Sources, "\n"), "写死了") {
		t.Errorf("Sources 该带上「写死了」这条事实与来源：%v", rep.Sources)
	}
	if !strings.Contains(rep.Line, "写死了") || rep.Line == "" {
		t.Errorf("Line：%q", rep.Line)
	}
	// 写死的地址与系统真正在用的一致时，不该冒出对账告警。
	for _, e := range rep.Errors {
		if strings.Contains(e, "没有出现在 scutil") {
			t.Errorf("不该有对账告警：%v", rep.Errors)
		}
	}
}

// networkFixtures 是本机实抓的五路（scutil/route/硬件端口/DNS/四类代理）。
func networkFixtures(t *testing.T) map[string]execx.Result {
	t.Helper()
	return map[string]execx.Result{
		keyScutil:  {Stdout: mustFixture(t, "scutil_dns.txt")},
		keyRoute:   {Stdout: mustFixture(t, "route_default.txt")},
		keyHwPorts: {Stdout: mustFixture(t, "hwports.txt")},
		keyDNS1:    {Stdout: mustFixture(t, "getdnsservers_wifi.txt")},
		keyWeb:     {Stdout: mustFixture(t, "getwebproxy_wifi.txt")},
		keySecure:  {Stdout: mustFixture(t, "getsecurewebproxy_wifi.txt")},
		keyPac:     {Stdout: mustFixture(t, "getautoproxyurl_wifi.txt")},
		keySocks:   {Stdout: mustFixture(t, "getsocksfirewallproxy_wifi.txt")},
	}
}

func TestNetwork_dnsFromDHCP(t *testing.T) {
	res := networkFixtures(t)
	res[keyDNS1] = execx.Result{Stdout: mustFixture(t, "getdnsservers_none.txt")}
	rep, err := Network(withCtx(t), fake(t, res), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if rep.ManualDNS {
		t.Error("networksetup 回的是「没写死」那句，ManualDNS 必须是 false")
	}
	if !strings.Contains(rep.Line, "DHCP/路由器下发") {
		t.Errorf("Line 要说清 DNS 的来源：%q", rep.Line)
	}
}

// 写死的地址与系统实际用的不一致（VPN 接管那种）：两边都是实读，必须并列说出来。
func TestNetwork_manualButNotUsed(t *testing.T) {
	res := networkFixtures(t)
	res[keyDNS1] = execx.Result{Stdout: "1.1.1.1\n"}
	rep, err := Network(withCtx(t), fake(t, res), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !rep.ManualDNS {
		t.Error("网卡上确实写死了，ManualDNS 该是 true")
	}
	found := false
	for _, e := range rep.Errors {
		if strings.Contains(e, "没有出现在 scutil") {
			found = true
		}
	}
	if !found {
		t.Errorf("该有对账告警：%v", rep.Errors)
	}
}

// 服务名不存在时 networksetup 退 8 并只吐一句错误：那一路是"没查到"，
// 不许变成一个零值 Proxy 被界面读成"没开代理"。
func TestNetwork_proxyQueryFailedIsNotNoProxy(t *testing.T) {
	res := networkFixtures(t)
	bad := execx.Result{
		Stdout: mustFixture(t, "networksetup_unknown_service.txt"),
		Err:    execExitEight,
	}
	res[keyWeb], res[keySecure], res[keyPac], res[keySocks] = bad, bad, bad, bad
	rep, err := Network(withCtx(t), fake(t, res), t.TempDir())
	if err != nil {
		t.Fatalf("另外几路读到了，整体不该失败：%v", err)
	}
	if len(rep.Proxies) != 0 {
		t.Errorf("查不到却产出了 Proxy：%+v", rep.Proxies)
	}
	if got := strings.Count(strings.Join(rep.Errors, "\n"), "没查到"); got != 4 {
		t.Errorf("四类各留一条读不到，got %d：%v", got, rep.Errors)
	}
	if !strings.Contains(rep.Line, "都没查到") {
		t.Errorf("Line 该说代理没查到：%q", rep.Line)
	}
}

// scutil 那一路塌了：Nameservers 留空，但 Line 必须写"解析器读不到"，
// 绝不能因为空数组就让人读成"这台机器没配 DNS"。
func TestNetwork_scutilFails(t *testing.T) {
	res := networkFixtures(t)
	res[keyScutil] = execx.Result{Err: os.ErrPermission, Stderr: "scutil: 不给看"}
	rep, err := Network(withCtx(t), fake(t, res), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Nameservers) != 0 || rep.Resolvers != 0 {
		t.Errorf("读不到就该留空，got %v/%d", rep.Nameservers, rep.Resolvers)
	}
	if !strings.Contains(rep.Line, "解析器读不到") {
		t.Errorf("Line：%q", rep.Line)
	}
	joined := strings.Join(rep.Errors, "\n")
	if !strings.Contains(joined, "这一格不许写") {
		t.Errorf("Errors 要拦住「没配 DNS」那种读法：%v", rep.Errors)
	}
	// 其它几路（代理、网关）照样读到并写进了 Sources，一条都没被带走。
	if len(rep.Proxies) != 4 || rep.Gateway == "" {
		t.Errorf("塌一路不该带走其余四路：%+v %q", rep.Proxies, rep.Gateway)
	}
}

// route 读不到 ⇒ 不知道出口网卡 ⇒ 后面五路 networksetup 无从下嘴，必须写成"没查"而不是"没配"。
func TestNetwork_noRouteMeansNoServiceQueries(t *testing.T) {
	res := networkFixtures(t)
	res[keyRoute] = execx.Result{Stdout: "route: writing to routing socket: not in table\n", Err: execExitOne}
	rep, err := Network(withCtx(t), fake(t, res), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Interface != "" || len(rep.Proxies) != 0 || rep.ManualDNS {
		t.Errorf("没有网卡就不该有服务级结论：%+v", rep)
	}
	joined := strings.Join(rep.Errors, "\n")
	if !strings.Contains(joined, "没查") {
		t.Errorf("Errors 要写「没查」而不是沉默：%v", rep.Errors)
	}
	if !strings.Contains(rep.Line, "没读到") {
		t.Errorf("Line：%q", rep.Line)
	}
}

// home 传空不是"没有代理变量"，是"这一路没查"。
func TestNetwork_homeEmpty(t *testing.T) {
	res := networkFixtures(t)
	rep, err := Network(withCtx(t), fake(t, res), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(rep.Errors, "\n"), "主目录没传进来") {
		t.Errorf("该留一条没查的说明：%v", rep.Errors)
	}
}

// 终端里的代理变量：System Settings 说没代理时，curl/pip 照样可能走代理。
func TestNetwork_shellProxyVarFound(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshrc"),
		[]byte("export PATH=/x\nexport https_proxy=http://127.0.0.1:7890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := Network(withCtx(t), fake(t, networkFixtures(t)), home)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(rep.Sources, "\n")
	if !strings.Contains(joined, "终端里的代理变量") || !strings.Contains(joined, "http://127.0.0.1:7890") {
		t.Errorf("该把 shell 代理变量作为事实+来源写出来：%v", rep.Sources)
	}
	if !strings.Contains(joined, "只对命令行生效") {
		t.Errorf("要说清生效范围：%v", rep.Sources)
	}
}

func TestNetwork_nilRunner(t *testing.T) {
	if _, err := Network(withCtx(t), nil, ""); err == nil {
		t.Error("没有 runner 时必须报错")
	}
}

// 网卡累计收发：只转手 internal/stats 的解析与选口，这里只验它确实读到了那两份实抓。
func TestAggregateThroughput_delegatesToStats(t *testing.T) {
	r := fake(t, map[string]execx.Result{
		keyIbn: {Stdout: mustFixture(t, "netstat_ibn.txt")},
		keyRn:  {Stdout: mustFixture(t, "netstat_rn.txt")},
	})
	a, err := AggregateThroughput(withCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Ifaces) == 0 {
		t.Fatal("选口为空 —— stats.NetIfaces 没读到东西，说明夹具或调用方式不对")
	}
	if a.In == 0 || a.Out == 0 {
		t.Errorf("累计字节为 0：%+v", a)
	}
	// 出处要留，但留的是**能核对的命令**，不是我们的内部包名 —— 这一句是直接印到客户屏幕上的。
	// 速率这件事必须说清楚是累计：不说的话，"入 40.5 GiB"看着就像"现在在收 40 GiB/s"。
	if !strings.Contains(a.Line, "netstat -ib") || !strings.Contains(a.Line, "不是现在的速率") {
		t.Errorf("Line 要交代口径与出处：%q", a.Line)
	}
	if strings.Contains(a.Line, "internal/") {
		t.Errorf("Line 是要给人读的，不许出现源码包名：%q", a.Line)
	}
	for _, i := range a.Ifaces {
		if i == "lo0" {
			t.Error("lo0 不许进选口（stats 的口径）")
		}
	}
}

func TestAggregateThroughput_noCounters(t *testing.T) {
	if _, err := AggregateThroughput(withCtx(t), &execx.Fake{}); err == nil {
		t.Error("netstat 没输出时必须报错，不是 0 字节")
	}
}

func containsCall(calls []string, key string) ([]string, bool) {
	for _, c := range calls {
		if c == key {
			return calls, true
		}
	}
	return calls, false
}

// TestLiveReadOnly 是唯一真跑本机命令的一条：它只读（lsof/netstat/nettop/scutil/
// networksetup -get*/route 全是没有副作用的查询），用来钉住"解析器吃的真是这机器
// 现在吐的形状"。go test -short 会跳过它，CI 上跑不到本机也不该红。
//
// 断言只到结构与措辞，绝不断言具体条数——机器是活的，连接数每一秒都在变。
func TestLiveReadOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("-short：不跑真机命令")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r := execx.Real{}

	t.Run("连接表", func(t *testing.T) {
		tab, err := Connections(ctx, r)
		if err != nil {
			t.Fatalf("真机 lsof 读连接表失败：%v（Errors：%v）", err, tab.Errors)
		}
		if tab.Line == "" {
			t.Error("Line 为空：客户界面上会是一片空白")
		}
		if tab.Source == "" {
			t.Error("Source 为空：说不出这些数据是从哪条命令读的")
		}
		if tab.Errors == nil {
			t.Error("Errors 必须是非 nil 切片（nil 会被编码成 null，看不出'读得干净'）")
		}
		t.Logf("真机：source=%q 行数=%d 跳过=%d 读不到=%v", tab.Source, len(tab.Rows), tab.Skipped, tab.Errors)
		t.Logf("真机 Line：%s", tab.Line)
		for _, c := range tab.Rows {
			if c.Proto == "" || c.Local == "" {
				t.Fatalf("有一行没读出协议或本地地址：%+v（来源行是误判）", c)
			}
		}
	})

	t.Run("监听端口", func(t *testing.T) {
		rep, err := Ports(ctx, r)
		if err != nil {
			t.Fatalf("真机读监听端口失败：%v（Errors：%v）", err, rep.Errors)
		}
		if len(rep.Listeners) == 0 {
			t.Fatalf("这台机器上不可能一个监听端口都没有，读到 0 个说明解析错了：%q", rep.Line)
		}
		if rep.Line == "" {
			t.Error("Line 为空")
		}
		var portsWithNote, proxyish int
		for _, l := range rep.Listeners {
			if l.Port <= 0 || l.Port > 65535 {
				t.Fatalf("端口号不像话：%+v", l)
			}
			if l.Note == "" {
				t.Errorf("端口 %d 没有给出口语结论：%+v", l.Port, l)
			}
			if len(l.Pids) == 0 && len(l.Binds) == 0 {
				t.Errorf("端口 %d 既没 pid 也没绑定地址，这行等于没信息：%+v", l.Port, l)
			}
			if strings.Contains(l.Note, "这是观察") {
				proxyish++
			}
			portsWithNote++
		}
		t.Logf("真机：监听端口 %d 个（其中代理类端口的口语结论 %d 个）冲突 %d 处", portsWithNote, proxyish, rep.Conflicts)
		t.Logf("真机 Line：%s", rep.Line)
		for _, l := range rep.Listeners {
			if strings.Contains(l.Note, "恶意") || strings.Contains(l.Note, "危险") {
				t.Errorf("代理类端口下判了：不许说\"恶意/危险\"：%+v", l)
			}
		}
	})

	t.Run("DNS与代理", func(t *testing.T) {
		home, _ := os.UserHomeDir()
		rep, err := Network(ctx, r, home)
		if err != nil {
			t.Fatalf("真机 DNS/代理体检失败：%v（Errors：%v）", err, rep.Errors)
		}
		if rep.Line == "" {
			t.Error("Line 为空")
		}
		if len(rep.Sources) == 0 {
			t.Error("Sources 为空：说不出这些结论是从哪几路读的")
		}
		if rep.Resolvers == 0 && !strings.Contains(rep.Line, "读不到") {
			t.Errorf("解析器数为 0 却没在 Line 里说读不到：%q", rep.Line)
		}
		if rep.ManualDNS && len(rep.Nameservers) == 0 {
			t.Error("说 DNS 写死了却没给出地址——这是凭空断言")
		}
		for _, p := range rep.Proxies {
			if p.Kind == "" || p.Service == "" {
				t.Errorf("代理条目缺类名或服务名：%+v", p)
			}
			if p.Enabled && p.Server == "" {
				t.Errorf("说代理开着却没服务器地址：%+v", p)
			}
		}
		t.Logf("真机：解析器 %d 个 DNS=%v 出口网卡=%q 网关=%q 写死=%v",
			rep.Resolvers, rep.Nameservers, rep.Interface, rep.Gateway, rep.ManualDNS)
		for _, p := range rep.Proxies {
			t.Logf("真机代理：%-12s 服务=%-6s 开=%-5v %s:%s PAC=%s", p.Kind, p.Service, p.Enabled, p.Server, p.Port, p.Pac)
		}
		t.Logf("真机 Line：%s", rep.Line)
		if len(rep.Errors) > 0 {
			t.Logf("真机读不到：%v", rep.Errors)
		}
	})

	t.Run("每进程流量", func(t *testing.T) {
		rows, note, err := PerProcess(ctx, r, 3*time.Second)
		if err != nil {
			// 报错也要报得像个交代，不许含糊。
			msg := err.Error()
			if !strings.Contains(msg, "读不到") {
				t.Errorf("错误没说清读不到：%v", err)
			}
			if offends(msg) {
				t.Errorf("错误里断言了「没有进程在用网络」：%v", err)
			}
			t.Logf("本机 nettop 这次没交出字节：%v", err)
			return
		}
		if len(rows) == 0 {
			t.Fatal("有字节列却解出 0 行——这是「没有进程在用网络」的形状")
		}
		if note == "" {
			t.Error("note 为空：没说清这是累计值还是速率")
		}
		var sum uint64
		for _, p := range rows {
			if p.Name == "" {
				t.Fatalf("有一行进程名读成空：%+v", p)
			}
			sum += p.In + p.Out
		}
		t.Logf("真机：nettop 可用，%d 个进程，累计收发合计 %d 字节", len(rows), sum)
		t.Logf("真机 note：%s", note)
	})
}
