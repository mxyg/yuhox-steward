//go:build darwin

package netaudit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// proxyQueries 是四类代理的配置来源，全部走 networksetup 的只读 -get* 子命令。
// 顺序即界面顺序：网页 → 安全网页 → PAC → SOCKS（本机实测这四条都能不提权读到）。
var proxyQueries = []struct{ kind, flag string }{
	{"web", "-getwebproxy"},
	{"secureweb", "-getsecurewebproxy"},
	{"autoproxyurl", "-getautoproxyurl"},
	{"socks", "-getsocksfirewallproxy"},
}

// shellProxyRe 认 shell 启动文件里的代理变量。System Settings 说"没代理"时，终端里的
// curl/pip 仍然可能走代理——那是另一条生效路径，对客户是同一件"我的流量被谁转发"的事。
var shellProxyRe = regexp.MustCompile(`(?i)^\s*(?:export\s+)?(?:https?|all)_proxy\s*=\s*(\S+)`)

// shellProxyFiles 是 macOS 上会被登录 shell 读到的那几个文件（默认 shell 是 zsh）。
var shellProxyFiles = []string{".zshrc", ".zshenv", ".zprofile", ".bashrc", ".bash_profile"}

// Network 出 DNS 与代理体检。五路来源各论各的，任何一路塌了都不许把另外四路带走：
//
//	/usr/sbin/scutil --dns                     内核解析器实际在用什么
//	/sbin/route -n get default                  出口网卡与网关
//	networksetup -listallhardwareports          网卡名 ↔ 网络服务名（en0 ↔ "Wi-Fi"）
//	networksetup -getdnsservers <服务>          DNS 是**写死在网卡上**还是 DHCP 下发（本功能的核心区分）
//	networksetup -get{web,secureweb,autoproxyurl,socksfirewall}proxy <服务>
//
// home 用来查第五路：用户 shell 启动文件里的代理变量。传空不丢系统级那五路，但要留一句话，
// 免得"没查到代理变量"被读成"这台机器没有代理变量"。
func Network(ctx context.Context, r execx.Runner, home string) (DNSReport, error) {
	rep := DNSReport{Errors: []string{}, Sources: []string{}, Proxies: []Proxy{}}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器，DNS/代理这五路一路都没跑")
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}

	// ① scutil --dns：系统真正在用的解析器。
	out, stderr, runErr := r.Run(ctx, CmdScutil, "--dns")
	res, ns, search, perr := ParseScutilDns(out)
	switch {
	case perr != nil:
		msg := perr.Error()
		if runErr != nil {
			msg = fmt.Sprintf("%v（进程：%v / stderr：%s）", msg, runErr, firstLine(stderr))
		}
		rep.Errors = append(rep.Errors, "解析器读不到："+msg+" —— 这一格不许写「没配 DNS」")
	default:
		rep.Resolvers, rep.Nameservers, rep.SearchDomains = res, ns, search
		rep.Sources = append(rep.Sources, fmt.Sprintf(
			"系统实际在用的解析：%d 个 resolver，nameserver %s，search domain %s（来源 %s --dns 的全局段）",
			res, orNone(ns), orNoneSearch(search), CmdScutil))
	}

	// ② 默认路由：出口网卡与网关。
	out, stderr, runErr = r.Run(ctx, CmdRoute, "-n", "get", "default")
	gateway, iface, err := parseDefaultRoute(out)
	if gateway != "" {
		rep.Gateway = gateway
	}
	if err != nil {
		msg := err.Error()
		if runErr != nil && strings.TrimSpace(out) == "" {
			msg = fmt.Sprintf("%v（进程：%v / stderr：%s）", msg, runErr, firstLine(stderr))
		}
		rep.Errors = append(rep.Errors, "默认路由读不全："+msg)
	}
	if iface != "" {
		rep.Interface = iface
		rep.Sources = append(rep.Sources, fmt.Sprintf(
			"出口网卡 %s，网关 %s（来源 %s -n get default）", iface, orDash(gateway), CmdRoute))
	}

	// ③ 网卡名 ↔ 服务名：没有这一层，后面三条 networksetup 无从下嘴。
	service := ""
	out, stderr, runErr = r.Run(ctx, CmdNetworksetup, "-listallhardwareports")
	ports, err := parseHardwarePorts(out)
	switch {
	case err != nil:
		msg := err.Error()
		if runErr != nil {
			msg = fmt.Sprintf("%v（进程：%v / stderr：%s）", msg, runErr, firstLine(stderr))
		}
		rep.Errors = append(rep.Errors, "网络服务名读不到："+msg+" —— 网卡上写没写死 DNS、代理开没开，这三路都没查")
	case iface == "":
		rep.Errors = append(rep.Errors,
			"出口网卡没读出来，所以不知道该查哪个网络服务：DNS 是否写死与四路代理这一轮都没查（不是「没配」）")
	default:
		s, serr := serviceFor(ports, iface)
		if serr != nil {
			rep.Errors = append(rep.Errors, serr.Error())
		} else {
			service = s
			rep.Sources = append(rep.Sources, fmt.Sprintf(
				"网卡 %s 对应的网络服务名是「%s」（来源 %s -listallhardwareports）", iface, s, CmdNetworksetup))
		}
	}

	// ④ DNS 是写死的还是下发的 —— 这个区分就是这条能力的全部意义。
	// dnsState：0 没读到、1 写死了、2 没写死（走下发）。判定失败时 ManualDNS 保持 false，
	// 但 Line 与 Errors 必须写"没读到"，否则 false 会被看成"没写死"这句没发生过的好话。
	dnsState := 0
	if service != "" {
		out, stderr, runErr = r.Run(ctx, CmdNetworksetup, "-getdnsservers", service)
		manual, merr := applyManualDNS(&rep, out, service)
		switch {
		case merr != nil:
			msg := merr.Error()
			if runErr != nil {
				msg = fmt.Sprintf("%v（进程：%v / stderr：%s）", msg, runErr, firstLine(stderr))
			}
			rep.Errors = append(rep.Errors, "网卡上的 DNS 读不到："+msg+
				" —— manualDns=false 在这一轮是无意义的，别读成「没写死」")
		case manual:
			dnsState = 1
		default:
			dnsState = 2
		}
		// ⑤ 四类代理。
		queryProxies(ctx, r, service, &rep)
	}

	// ⑥ 用户 shell 里的代理变量（唯一一路文件读取，只读）。
	findings, unread := shellProxyFindings(home)
	rep.Sources = append(rep.Sources, findings...)
	rep.Errors = append(rep.Errors, unread...)

	rep.Line = dnsLine(rep, dnsState)
	return rep, nil
}

// applyManualDNS 把 -getdnsservers 的回读落到 report 上，并做那笔关键对账：
// 写死在服务上的地址 vs scutil 里系统真正在用的地址。两边不一致时（VPN/其他服务接管）
// 必须说出来，否则客户以为"我改的 DNS 生效了"，而内核早换了一条路。
func applyManualDNS(rep *DNSReport, out, service string) (bool, error) {
	servers, manual, err := parseGetDnsServers(out)
	if err != nil {
		return false, err
	}
	rep.ManualDNS = manual
	if !manual {
		rep.Sources = append(rep.Sources, fmt.Sprintf(
			"服务「%s」上没有写死 DNS（networksetup -getdnsservers 回的是原话 %q）——"+
				"系统解析走的是 DHCP/路由器下发的那一组：地址见上面 scutil 那条", service, notSetMarker))
		return false, nil
	}
	rep.Sources = append(rep.Sources, fmt.Sprintf(
		"服务「%s」上「写死了」 %d 个 DNS：%s（来源 %s -getdnsservers %q）—— 这不是运营商或路由器下发的",
		service, len(servers), strings.Join(servers, "、"), CmdNetworksetup, service))
	// 与 scutil 对账：只有系统真的在用这些地址时，"写死生效了"才成立。
	if len(rep.Nameservers) > 0 {
		used := map[string]bool{}
		for _, x := range rep.Nameservers {
			used[x] = true
		}
		var notUsed []string
		for _, x := range servers {
			if !used[x] {
				notUsed = append(notUsed, x)
			}
		}
		if len(notUsed) > 0 {
			rep.Errors = append(rep.Errors, fmt.Sprintf(
				"写死在服务「%s」上的 %s 没有出现在 scutil 的解析器里 —— 这一轮系统实际用的不是它"+
					"（常见于 VPN 或其他服务接管）；两边各自是实读，不做取舍", service, strings.Join(notUsed, "、")))
		}
	}
	return true, nil
}

func queryProxies(ctx context.Context, r execx.Runner, service string, rep *DNSReport) {
	for _, q := range proxyQueries {
		out, stderr, runErr := r.Run(ctx, CmdNetworksetup, q.flag, service)
		if !proxyOutputUsable(out) {
			msg := firstLine(stderr)
			if msg == "" {
				msg = firstLine(out)
			}
			if runErr == nil && msg == "" {
				msg = "命令退 0 却一个字没吐"
			}
			rep.Errors = append(rep.Errors, fmt.Sprintf(
				"%s 上「%s」这一类代理没查到（%v / %s）—— 缺的这一条不许在界面上显示成「没开代理」",
				service, proxyKindLabel(q.kind), runErr, msg))
			continue
		}
		p := ParseNetworksetupProxy(out, q.kind, service)
		rep.Proxies = append(rep.Proxies, p)
		what := "未启用"
		if p.Enabled {
			what = "「已启用」"
		}
		switch {
		case p.Pac != "":
			rep.Sources = append(rep.Sources, fmt.Sprintf(
				"%s：%s，PAC 地址 %s（服务「%s」查询成功，来源 %s %s）", p.Kind, what, p.Pac, service, CmdNetworksetup, q.flag))
		default:
			rep.Sources = append(rep.Sources, fmt.Sprintf(
				"%s：%s，配置值 %s:%s（服务「%s」查询成功，来源 %s %s）",
				p.Kind, what, orDash(p.Server), orDash(p.Port), service, CmdNetworksetup, q.flag))
		}
	}
}

// shellProxyFindings 只读用户 shell 启动文件里那一行代理赋值。
// 文件不存在是"确实没有"（不报错）；存在但读不动是"没读到"（必须留话）。
func shellProxyFindings(home string) (findings, unread []string) {
	if home == "" {
		return nil, []string{"主目录没传进来（home 为空），用户 shell 里的代理变量这一路没查 —— 别当成「没有代理变量」"}
	}
	for _, name := range shellProxyFiles {
		path := filepath.Join(home, name)
		b, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue // 没有这个文件就是没有，这是真话
			}
			unread = append(unread, fmt.Sprintf("%s 读不到（%s），里面的代理变量无法判定", name, whyErr(err)))
			continue
		}
		for _, ln := range strings.Split(string(b), "\n") {
			m := shellProxyRe.FindStringSubmatch(ln)
			if m == nil {
				continue
			}
			findings = append(findings, fmt.Sprintf("终端里的代理变量：%s 写着 %s（来源 %s）——"+
				"它只对命令行生效，不进 networksetup 那四类代理，也不进 scutil", "~/"+name, trim(m[1]), name))
			if len(findings) >= 4 {
				return findings, unread // 只报前四条，免得一句 Line 变成文件转储
			}
		}
	}
	if len(findings) == 0 {
		findings = append(findings, fmt.Sprintf(
			"%s 里没写 http(s)_proxy/all_proxy 这类变量（这一路是逐文件读出来的，不是假设）",
			strings.Join(prefixHome(home, shellProxyFiles), "、")))
	}
	return findings, unread
}

func prefixHome(home string, names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, filepath.Join(home, n))
	}
	return out
}

// dnsLine 是那一句结论。写法纪律：读到的点名说，没读到的点名说，中间不用"正常/干净"这种词。
// dnsState：0 这一路没读到、1 网卡上写死了、2 没写死（走 DHCP/路由器下发）。
func dnsLine(rep DNSReport, dnsState int) string {
	var b strings.Builder
	b.WriteString("DNS 与代理体检：")
	if len(rep.Nameservers) > 0 {
		fmt.Fprintf(&b, "系统实际在用的是 %s（%d 个 resolver）", strings.Join(rep.Nameservers, "、"), rep.Resolvers)
	} else {
		b.WriteString("解析器读不到")
	}
	if rep.Interface != "" {
		fmt.Fprintf(&b, "，出口网卡 %s、网关 %s", rep.Interface, orDash(rep.Gateway))
	}
	switch dnsState {
	case 1:
		b.WriteString("，网卡上「写死了」 DNS（不是路由器/运营商下发）")
	case 2:
		b.WriteString("，网卡上没有写死 DNS，走的是 DHCP/路由器下发")
	default:
		b.WriteString("，DNS 是写死还是下发这一路没读到")
	}
	if len(rep.Proxies) > 0 {
		var on, off []string
		for _, p := range rep.Proxies {
			if p.Enabled {
				on = append(on, p.Kind)
			} else {
				off = append(off, p.Kind)
			}
		}
		b.WriteString("；代理查了 " + fmt.Sprintf("%d", len(rep.Proxies)) + " 类")
		if len(on) > 0 {
			b.WriteString("，「已启用」：" + strings.Join(on, "、"))
		}
		if len(off) > 0 {
			b.WriteString("，未启用：" + strings.Join(off, "、"))
		}
	} else {
		b.WriteString("；代理四类都没查到")
	}
	if len(rep.SearchDomains) > 0 {
		b.WriteString("；search domain：" + strings.Join(rep.SearchDomains, "、"))
	}
	if len(rep.Errors) > 0 {
		b.WriteString("；另有 " + fmt.Sprintf("%d", len(rep.Errors)) + " 处没读到，逐条列在下面")
	}
	b.WriteString("。")
	return b.String()
}

func orNone(v []string) string {
	if len(v) == 0 {
		return "无"
	}
	return strings.Join(v, "、")
}

func orNoneSearch(v []string) string {
	if len(v) == 0 {
		return "没有"
	}
	return strings.Join(v, "、")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func trim(s string) string {
	s = strings.Trim(s, `"'`)
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

// whyErr 把 os 的错误短语翻成界面能直接印的说法（与 internal/bootitem 同一口径）。
func whyErr(err error) string {
	switch {
	case err == nil:
		return "未知原因"
	case errors.Is(err, os.ErrPermission):
		return err.Error() + "（permission）"
	case errors.Is(err, os.ErrNotExist):
		return err.Error() + "（不存在）"
	default:
		return err.Error()
	}
}
