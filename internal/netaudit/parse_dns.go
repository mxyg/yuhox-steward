package netaudit

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
)

var (
	reResolver    = regexp.MustCompile(`(?m)^resolver #\d+`)
	reNameserver  = regexp.MustCompile(`(?m)^\s*nameserver\[\d+\]\s*:\s*(\S+)`)
	reSearchDom   = regexp.MustCompile(`(?m)^\s*search_domain\s*:\s*(.+?)\s*$`)
	reHwPortName  = regexp.MustCompile(`(?m)^Hardware Port:\s*(.+?)\s*$`)
	reHwDevice    = regexp.MustCompile(`(?m)^Device:\s*(\S+)\s*$`)
	reGateway     = regexp.MustCompile(`(?m)^\s*gateway\s*:\s*(\S+)`)
	reRouteIface  = regexp.MustCompile(`(?m)^\s*interface\s*:\s*(\S+)`)
	reProxyEnable = regexp.MustCompile(`(?m)^\s*Enabled\s*:\s*(.+?)\s*$`)
	reProxyServer = regexp.MustCompile(`(?m)^\s*Server\s*:\s*(.+?)\s*$`)
	reProxyPort   = regexp.MustCompile(`(?m)^\s*Port\s*:\s*(\S+)`)
	reProxyURL    = regexp.MustCompile(`(?m)^\s*URL\s*:\s*(.+?)\s*$`)
)

// scopedMarker 是 scutil 自己印的第二段标题。两段都数会把同一件事说成两遍：
// 本机实测全局段 7 个 resolver、scoped 段又从 #1 重新编号，整篇数是 8 个。
const scopedMarker = "DNS configuration (for scoped queries)"

// ParseScutilDns 解析 `scutil --dns`，只取**全局段**（系统默认解析真正走的那一段）。
//
// resolvers 数全局段的 resolver 块；nameservers 全局段出现顺序去重；search 同理。
// 三种情况返回 error，界面上那一格必须写读不到：
//  1. 整篇一个 resolver 都没有（输出形状变了/被截了）；
//  2. 全局段没有 resolver（只有 scoped 段那条）—— 拿 scoped 当"系统默认 DNS"就是错报口径；
//  3. 全局段一个 nameserver 都没有（本机只有 mdns 那种纯域名 resolver）—— 这是"读不到默认解析用的是谁"，
//     不是"这台机器没配 DNS"。
func ParseScutilDns(out string) (resolvers int, nameservers []string, search []string, err error) {
	global := out
	var scoped string
	if i := strings.Index(out, scopedMarker); i >= 0 {
		global, scoped = out[:i], out[i:]
	}
	resolvers = len(reResolver.FindAllString(global, -1))
	if resolvers == 0 {
		if len(reResolver.FindAllString(scoped, -1)) > 0 {
			return 0, nil, nil, errors.New(
				"scutil --dns 的全局段没认出 resolver，只有 scoped 段那几条 —— 系统默认解析用的是谁读不到，" +
					"不拿 scoped 当全局（那是两块不同的口径）")
		}
		return 0, nil, nil, errors.New("scutil --dns 里一个 resolver 都没认出来 —— 这是读不到，不是「没配 DNS」")
	}
	nameservers = dedupe(submatchAll(reNameserver, global))
	if len(nameservers) == 0 {
		inScoped := dedupe(submatchAll(reNameserver, scoped))
		if len(inScoped) > 0 {
			return resolvers, nil, nil, fmt.Errorf(
				"scutil --dns 全局段的 %d 个 resolver 里没有任何 nameserver（scoped 段倒是有：%s）"+
					"—— 默认解析用的是谁，这一路读不到", resolvers, strings.Join(inScoped, "、"))
		}
		return resolvers, nil, nil, fmt.Errorf(
			"scutil --dns 全局段的 %d 个 resolver 里没有任何 nameserver（多半全是 mdns 那种带 domain 的）"+
				"—— 这一路读不到，不是「这台机器不用 DNS」", resolvers)
	}
	search = dedupe(submatchAll(reSearchDom, global))
	for i, s := range search {
		search[i] = strings.TrimSpace(stripIndexPrefix(s))
	}
	return resolvers, nameservers, search, nil
}

// stripIndexPrefix 兼容 scutil 的两种写法：`search_domain : foo.com` 与
// `search_domain : [0] : foo.com`（不同 macOS 版本实测两种都有；`[0]` 与冒号之间还有空格）。
func stripIndexPrefix(s string) string {
	if !strings.HasPrefix(s, "[") {
		return s
	}
	j := strings.Index(s, "]")
	if j < 0 {
		return s
	}
	rest := strings.TrimSpace(s[j+1:])
	rest = strings.TrimPrefix(rest, ":")
	return strings.TrimSpace(rest)
}

func submatchAll(re *regexp.Regexp, s string) []string {
	var v []string
	for _, m := range re.FindAllStringSubmatch(s, -1) {
		if len(m) > 1 {
			v = append(v, m[1])
		}
	}
	return v
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// Proxy 四种 kind 的界面文案。Swift 那边原样印，所以这里必须是中文说法而不是 socks/web 这种工具词。
const (
	KindHTTP    = "HTTP 网页代理"
	KindHTTPS   = "HTTPS 网页代理"
	KindPAC     = "PAC 自动代理"
	KindSOCKS   = "SOCKS 代理"
	kindUnknown = "代理（类型没认出）"
)

// ParseNetworksetupProxy 解析 `networksetup -getwebproxy/-getsecurewebproxy/
// -getautoproxyurl/-getsocksfirewallproxy <服务>` 那几行。
//
// 只认输出里真实出现的 `Enabled:`/`Server:`/`Port:`/`URL:` 四种标签：
// `Enabled: No` 就照实给 Enabled=false（Server/Port 仍然留着——"配过但没开"本身是事实）。
// 一句标签都没认出时不要调它：那种输出（比如 `** Error: Unable to find item…`）由调用方
// 先用 proxyOutputUsable 判掉，写进 Errors，而不是塞进一个零值 Proxy 被读成"没开代理"。
func ParseNetworksetupProxy(out, kind, service string) Proxy {
	p := Proxy{Kind: proxyKindLabel(kind), Service: service}
	if m := reProxyEnable.FindStringSubmatch(out); m != nil {
		v := strings.ToLower(m[1])
		p.Enabled = v == "yes" || v == "1" || v == "true" // 只认 networksetup 自己写的 Yes，别猜
	}
	if m := reProxyServer.FindStringSubmatch(out); m != nil {
		p.Server = m[1]
	}
	if m := reProxyPort.FindStringSubmatch(out); m != nil {
		p.Port = m[1]
	}
	if m := reProxyURL.FindStringSubmatch(out); m != nil {
		p.Pac = m[1]
	}
	return p
}

func proxyKindLabel(kind string) string {
	switch kind {
	case "web":
		return KindHTTP
	case "secureweb":
		return KindHTTPS
	case "autoproxyurl":
		return KindPAC
	case "socks":
		return KindSOCKS
	default:
		return kindUnknown
	}
}

// proxyOutputUsable 判断这一路 networksetup 的代理输出到底是不是"查到了"。
// 判据是输出里出现过 Enabled:/URL: 标签：查不到服务时它退 8 并只吐
// `** Error: Unable to find item in network database.`（本机实测），那句话里什么配置都没有。
func proxyOutputUsable(out string) bool {
	return reProxyEnable.MatchString(out) || reProxyURL.MatchString(out)
}

// notSetMarker 是 networksetup 表示"这一格没写死"的原话（本机实测 Thunderbolt Bridge 就是这样）。
const notSetMarker = "There aren't any DNS Servers set"

// parseGetDnsServers 解 `networksetup -getdnsservers <服务>`。
//
// manual=true ⇒ DNS 是写死在这个网络服务上的（这正是本功能要区分的那一半）；
// manual=false ⇒ 它回的是那句"There aren't any DNS Servers set on …"，即 DHCP/路由器下发。
// 两种都不是"读不到"。形状两边都不像才返回 error——那种情况绝不返回 (nil,false,nil)，
// 否则 false 会被界面读成"没写死"。
func parseGetDnsServers(out string) (servers []string, manual bool, err error) {
	if strings.Contains(out, notSetMarker) {
		return nil, false, nil
	}
	for _, ln := range strings.Split(out, "\n") {
		for _, tok := range strings.Fields(ln) {
			if ip := net.ParseIP(strings.TrimSuffix(tok, ",")); ip != nil {
				servers = append(servers, ip.String())
			}
		}
	}
	servers = dedupe(servers)
	if len(servers) == 0 {
		return nil, false, fmt.Errorf("networksetup -getdnsservers 的输出形状不认识：既没认出 IP 地址，"+
			"也没有「没写死、走 DHCP」那句原话（原文：%q）", firstLine(out))
	}
	return servers, true, nil
}

// hwPort 是网络服务名与网卡名的对应（本机：Wi-Fi ↔ en0）。
// 这一层对应是必需的：scutil/route 只说 en0，而 networksetup 只认「Wi-Fi」这种服务名。
type hwPort struct {
	Service string `json:"service"`
	Device  string `json:"device"`
}

func parseHardwarePorts(out string) ([]hwPort, error) {
	names := reHwPortName.FindAllStringSubmatch(out, -1)
	devs := reHwDevice.FindAllStringSubmatch(out, -1)
	if len(names) != len(devs) {
		return nil, fmt.Errorf("networksetup -listallhardwareports 的形状对不上：Hardware Port 有 %d 段、Device 有 %d 行",
			len(names), len(devs))
	}
	if len(names) == 0 {
		return nil, errors.New("networksetup -listallhardwareports 一个硬件端口都没认出来 —— 按读不到处理")
	}
	ports := make([]hwPort, 0, len(names))
	for i := range names {
		ports = append(ports, hwPort{Service: names[i][1], Device: devs[i][1]})
	}
	return ports, nil
}

// serviceFor 按网卡名找网络服务名。找不到时返回 error：
// 没有服务名就没法查 -getdnsservers 与代理四路，那三路必须留"没查"而不是空的。
func serviceFor(ports []hwPort, iface string) (string, error) {
	for _, p := range ports {
		if p.Device == iface {
			return p.Service, nil
		}
	}
	return "", fmt.Errorf("网卡 %s 在 -listallhardwareports 里没有对应的网络服务名（这一路的 DNS/代理配置没查，"+
		"不是「没配」）", iface)
}

// parseDefaultRoute 解 `route -n get default` 的 gateway 与 interface。
// 缺 gateway 是真会发生的（点对点/部分 VPN 出口），那种情况按读不到处理而不是填空串。
func parseDefaultRoute(out string) (gateway, iface string, err error) {
	g := reGateway.FindStringSubmatch(out)
	i := reRouteIface.FindStringSubmatch(out)
	switch {
	case g == nil && i == nil:
		return "", "", errors.New("route -n get default 里既没有 gateway 也没有 interface —— 按读不到处理（默认路由可能压根没有）")
	case g == nil:
		return "", i[1], errors.New("route -n get default 没有 gateway 这一行：网关读不到，不拿空串当「没有网关」")
	case i == nil:
		return g[1], "", errors.New("route -n get default 没有 interface 这一行：出口网卡读不到，无法确定该查哪个网络服务")
	}
	return g[1], i[1], nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
