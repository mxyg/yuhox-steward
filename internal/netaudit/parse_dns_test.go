package netaudit

import (
	"strings"
	"testing"
)

// scutil_dns.txt / hwports.txt / route_default.txt / get*.txt 全部是本机 2026-09-27 实抓。
// 两份负例夹具是从同一份真机输出上**只删不造**得到的（删掉全局段 / 删掉 nameserver 行），
// 用来钉住"读不到"那条路：形状必须还是 macOS 的形状，编一个假形状等于自测自欺。

func TestParseScutilDns_real(t *testing.T) {
	res, ns, search, err := ParseScutilDns(mustFixture(t, "scutil_dns.txt"))
	if err != nil {
		t.Fatalf("真机输出不该报错：%v", err)
	}
	// 本机实测：全局段 7 个 resolver（1 个带 nameserver + 6 个 mdns），scoped 段又从 #1 重新编号。
	if res != 7 {
		t.Errorf("resolver 数 = %d，想要 7（只数全局段，scoped 不重复计入）", res)
	}
	if len(ns) != 1 || ns[0] != "114.114.114.114" {
		t.Errorf("nameserver = %v，想要 [114.114.114.114]", ns)
	}
	if len(search) != 0 {
		t.Errorf("本机没有 search domain，读到 %v 说明认错行了", search)
	}
}

// 只有 scoped 段（全局段一个 resolver 都没有）：必须报错，且不许把 scoped 那条当"系统默认 DNS"。
func TestParseScutilDns_noGlobalResolver(t *testing.T) {
	res, ns, search, err := ParseScutilDns(mustFixture(t, "scutil_dns_scoped_only.txt"))
	if err == nil {
		t.Fatalf("零值没有被拒掉：res=%d ns=%v search=%v", res, ns, search)
	}
	if res != 0 || len(ns) != 0 || len(search) != 0 {
		t.Errorf("报错时不许带回半套数：%d %v %v", res, ns, search)
	}
	if !strings.Contains(err.Error(), "scoped") || !strings.Contains(err.Error(), "读不到") {
		t.Errorf("错误要说清是全局段没读到：%v", err)
	}
}

// 全局段有 resolver 但一个 nameserver 都没有（纯 mdns 那种）：
// 这是"默认解析用的是谁读不到"，不是"这台机器不用 DNS"。
func TestParseScutilDns_noNameserver(t *testing.T) {
	res, ns, _, err := ParseScutilDns(mustFixture(t, "scutil_dns_no_nameserver.txt"))
	if err == nil {
		t.Fatalf("没 nameserver 却当成功返回：res=%d", res)
	}
	if len(ns) != 0 {
		t.Errorf("不该造出 nameserver：%v", ns)
	}
	if res != 7 {
		t.Errorf("resolver 数是真的读到了，该保留 7，got %d", res)
	}
	if !strings.Contains(err.Error(), "nameserver") {
		t.Errorf("错误措辞要点名缺的是 nameserver：%v", err)
	}
}

func TestParseScutilDns_synthetics(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		wantRes  int
		wantNS   []string
		wantSeek []string
		wantErr  string
	}{
		{
			name:    "带 search domain 的老形状（两种写法都要认）",
			in:      "DNS configuration\n\nresolver #1\n  nameserver[0] : 8.8.8.8\n  nameserver[1] : 8.8.4.4\n  search_domain : [0] : acme.local\n  search_domain : corp.local\n  reach    : 0x00000002 (Reachable)\n",
			wantRes: 1, wantNS: []string{"8.8.8.8", "8.8.4.4"}, wantSeek: []string{"acme.local", "corp.local"},
		},
		{
			name:    "重复地址去重",
			in:      "resolver #1\n  nameserver[0] : 1.1.1.1\nresolver #2\n  nameserver[0] : 1.1.1.1\n",
			wantRes: 2, wantNS: []string{"1.1.1.1"},
		},
		{name: "整篇没有 resolver", in: "DNS configuration\n\n  nameserver[0] : 1.1.1.1\n", wantErr: "一个 resolver 都没认出来"},
		{name: "空输出", in: "", wantErr: "一个 resolver 都没认出来"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, ns, search, err := ParseScutilDns(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("想要含 %q 的错误，got：%v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if res != tc.wantRes {
				t.Errorf("resolvers = %d, 想要 %d", res, tc.wantRes)
			}
			if strings.Join(ns, ",") != strings.Join(tc.wantNS, ",") {
				t.Errorf("nameservers = %v, 想要 %v", ns, tc.wantNS)
			}
			if tc.wantSeek != nil && strings.Join(search, ",") != strings.Join(tc.wantSeek, ",") {
				t.Errorf("search = %v, 想要 %v", search, tc.wantSeek)
			}
		})
	}
}

// 本机四类代理全是 Enabled: No —— 这条测试钉的是"查询成功但没开"这个形状，
// 不是把没开当成没查到，也不是把 127.0.0.1:3213 那串配置丢掉。
func TestParseNetworksetupProxy_realShapes(t *testing.T) {
	cases := []struct {
		file   string
		kind   string
		want   Proxy
		usable bool
	}{
		{"getwebproxy_wifi.txt", "web",
			Proxy{Kind: KindHTTP, Enabled: false, Server: "127.0.0.1", Port: "3213", Service: "Wi-Fi"}, true},
		{"getsecurewebproxy_wifi.txt", "secureweb",
			Proxy{Kind: KindHTTPS, Enabled: false, Server: "127.0.0.1", Port: "3213", Service: "Wi-Fi"}, true},
		{"getsocksfirewallproxy_wifi.txt", "socks",
			Proxy{Kind: KindSOCKS, Enabled: false, Server: "127.0.0.1", Port: "7897", Service: "Wi-Fi"}, true},
		{"getautoproxyurl_wifi.txt", "autoproxyurl",
			Proxy{Kind: KindPAC, Enabled: false, Pac: "http://127.0.0.1:33330/commands/pac", Service: "Wi-Fi"}, true},
		// 服务名打错时它退 8 并只吐一句错误 —— 那句话里没有任何配置，不能塞进零值 Proxy。
		{"networksetup_unknown_service.txt", "web", Proxy{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			out := mustFixture(t, tc.file)
			if got := proxyOutputUsable(out); got != tc.usable {
				t.Fatalf("proxyOutputUsable = %v, 想要 %v（原文：%q）", got, tc.usable, firstLine(out))
			}
			if !tc.usable {
				return
			}
			p := ParseNetworksetupProxy(out, tc.kind, "Wi-Fi")
			if p != tc.want {
				t.Errorf("Proxy = %+v, 想要 %+v", p, tc.want)
			}
			if p.Kind == KindHTTP && p.Enabled {
				t.Error("Enabled: No 被读成开着的")
			}
		})
	}
}

// 真机上没有 Enabled: Yes 的样本（这台机器全关着），所以这一条只能合成，
// 形状完全照 networksetup 的原文，只把 No 换成 Yes。
func TestParseNetworksetupProxy_enabledYes(t *testing.T) {
	p := ParseNetworksetupProxy("Enabled: Yes\nServer: 127.0.0.1\nPort: 7890\nAuthenticated Proxy Enabled: 0\n", "web", "Wi-Fi")
	if !p.Enabled || p.Server != "127.0.0.1" || p.Port != "7890" {
		t.Errorf("Enabled: Yes 没读成开：%+v", p)
	}
	// 只认 networksetup 的原话，别的值一律当没开（宁缺毋造）。
	if ParseNetworksetupProxy("Enabled: maybe\nServer: x\n", "web", "Wi-Fi").Enabled {
		t.Error("把不认识的 Enabled 值读成了开")
	}
	if ParseNetworksetupProxy("", "unknown-kind", "Wi-Fi").Kind != kindUnknown {
		t.Error("不认识的 kind 该走「类型没认出」这条，而不是编一个类型名")
	}
}

func TestParseGetDnsServers(t *testing.T) {
	cases := []struct {
		name       string
		file       string
		in         string
		wantManual bool
		wantNS     []string
		wantErr    bool
	}{
		// 本机实测：Wi-Fi 上写死了 114.114.114.114 —— 这是"网卡上写死了"那一半。
		{name: "写死了", file: "getdnsservers_wifi.txt", wantManual: true, wantNS: []string{"114.114.114.114"}},
		// Thunderbolt Bridge 实测回的是原话 "There aren't any DNS Servers set on Thunderbolt Bridge."
		// ⇒ 这一格的真相是"走 DHCP/路由器下发"，manual=false 是有据的 false。
		{name: "没写死（走下发）", file: "getdnsservers_none.txt", wantManual: false},
		{name: "两个地址", in: "8.8.8.8\n1.1.1.1\n", wantManual: true, wantNS: []string{"8.8.8.8", "1.1.1.1"}},
		{name: "IPv6 地址", in: "2001:4860:4860::8888\n", wantManual: true, wantNS: []string{"2001:4860:4860::8888"}},
		{name: "服务名错的报错原文", file: "networksetup_unknown_service.txt", wantErr: true},
		{name: "空输出", in: "", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in
			if tc.file != "" {
				in = mustFixture(t, tc.file)
			}
			ns, manual, err := parseGetDnsServers(in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("形状不认识却返回了 manual=%v ns=%v —— 那会被读成「没写死」", manual, ns)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if manual != tc.wantManual {
				t.Errorf("manual = %v, 想要 %v", manual, tc.wantManual)
			}
			if strings.Join(ns, ",") != strings.Join(tc.wantNS, ",") {
				t.Errorf("servers = %v, 想要 %v", ns, tc.wantNS)
			}
		})
	}
}

func TestParseHardwarePorts(t *testing.T) {
	ports, err := parseHardwarePorts(mustFixture(t, "hwports.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 8 {
		t.Fatalf("本机实抓 8 个端口，got %d", len(ports))
	}
	// 核心用途：route 只说 en0，networksetup 只认「Wi-Fi」，这一层对不上就没法查 DNS/代理。
	svc, err := serviceFor(ports, "en0")
	if err != nil || svc != "Wi-Fi" {
		t.Errorf(`en0 应该对应 "Wi-Fi"，got %q err=%v`, svc, err)
	}
	if _, err := serviceFor(ports, "en9"); err == nil {
		t.Error("查不到服务名时必须报错，不能返回空串让后面五路静默跳过")
	}
	// 形状被截断（段数与 Device 数不等）必须报错而不是配错对。
	if _, err := parseHardwarePorts("Hardware Port: Wi-Fi\nDevice: en0\nHardware Port: Ethernet\n"); err == nil {
		t.Error("段数与 Device 数不等却没报错")
	}
	if _, err := parseHardwarePorts(""); err == nil {
		t.Error("空输出该按读不到处理")
	}
}

func TestParseDefaultRoute(t *testing.T) {
	g, i, err := parseDefaultRoute(mustFixture(t, "route_default.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if g != "192.168.147.184" || i != "en0" {
		t.Errorf("gateway/interface = %q/%q，想要 192.168.147.184/en0", g, i)
	}
	cases := []struct {
		name      string
		in        string
		wantG     string
		wantI     string
		wantErrIn string
	}{
		{"没有 gateway（点对点那种）", "route to: default\ndestination: default\n  interface: utun4\n", "", "utun4", "gateway"},
		{"没有 interface", "route to: default\n    gateway: 10.217.106.229\n", "10.217.106.229", "", "interface"},
		{"route 打错误页", "route: writing to routing socket: not in table\n", "", "", "读不到"},
		{"空输出", "", "", "", "读不到"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ifc, err := parseDefaultRoute(tc.in)
			if err == nil {
				t.Fatal("该报错")
			}
			if !strings.Contains(err.Error(), tc.wantErrIn) {
				t.Errorf("错误措辞该含 %q：%v", tc.wantErrIn, err)
			}
			if got != tc.wantG || ifc != tc.wantI {
				t.Errorf("部分读到的字段也要交回去（got %q/%q，want %q/%q）", got, ifc, tc.wantG, tc.wantI)
			}
		})
	}
}
