package security

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuhox/steward/internal/healthcheck"
)

// Cmd 是一路命令这一趟的下场：要么有原话，要么有原因。
//
// Out 与 Err 同时为空当作"这一路压根没跑"处理（走 unread）：
// 一条命令退 0 而什么都没印，和这台机器没有这道防线，在屏幕上必须是两句话。
type Cmd struct {
	Out string
	Err string
}

// Raw 是防线这一节要的全部材料。取数那一层（collect_*.go）只负责把原话搬进来，
// 判词全在这里。
type Raw struct {
	SIP        Cmd
	FileVault  Cmd
	Gatekeeper Cmd
	Firewall   Cmd
	BlockAll   Cmd
	Listen     Cmd
}

// 绑定的两类。线只有一条：环回算只在本机，其余一律算对外。
//
// 反过来写（默认只在本机、通配算例外）会漏：本机实测除了 *.端口 之外，
// 还有一个绑在具体网卡地址上的 192.0.2.100.8000 —— 那种一样是对外开着的。
const (
	ScopeLoopback = "只在本机"
	ScopeExternal = "所有网卡或具体网卡"
)

// Listener 是一个在听的 TCP 口。
type Listener struct {
	Port  int
	Addr  string
	Scope string
}

var (
	listenRe  = regexp.MustCompile(`(?m)^\s*(tcp\d*)\s+\d+\s+\d+\s+(\S+)\s+\S+\s+LISTEN`)
	portTail  = regexp.MustCompile(`\.(\d+)$`)
	loopAddrs = map[string]bool{"127.0.0.1": true, "::1": true}
)

// ParseListeners 读 netstat -an -p tcp 里那些 LISTEN 行。
//
// 去重按「端口 + 绑定类」：本机实测同一个口会在 tcp4 与 tcp6 各来一行，
// 不去重屏幕上会数出两倍的口子，而"这台机器开了 74 个对外端口"是句假话。
//
// 一份一个口都没开的输出（只有表头）返回空表且不报错；
// 一份连表头都不是的输出返回错误 —— 前者是"这台机器干净"，后者是"这一路没读到"。
func ParseListeners(out string) ([]Listener, error) {
	all := listenRe.FindAllStringSubmatch(out, -1)
	if len(all) == 0 {
		if strings.Contains(out, "Proto") && strings.Contains(out, "Local Address") {
			return nil, nil // 真的一个监听口都没有
		}
		return nil, fmt.Errorf("这份输出里一行 LISTEN 都没有，也不像 netstat 的表头（前 60 字：%q）", first60(out))
	}
	seen := map[string]bool{}
	var ls []Listener
	for _, m := range all {
		addr := m[2]
		port, err := netstatPort(addr)
		if err != nil {
			// 认不出的地址形状：整条丢掉会悄悄少报，所以宁可报错也不静默。
			return nil, fmt.Errorf("监听地址形状认不出：%q", addr)
		}
		scope := ScopeExternal
		host := strings.TrimSuffix(addr, "."+strconv.Itoa(port))
		if loopAddrs[host] {
			scope = ScopeLoopback
		}
		key := strconv.Itoa(port) + "|" + scope
		if seen[key] {
			continue
		}
		seen[key] = true
		ls = append(ls, Listener{Port: port, Addr: host, Scope: scope})
	}
	sort.Slice(ls, func(i, j int) bool { return ls[i].Port < ls[j].Port })
	return ls, nil
}

// netstatPort 从 netstat 那种「点分」地址里取端口：*.8099、127.0.0.1.2244、::1.3283。
// 端口永远是最后一段点之后的数。
func netstatPort(addr string) (int, error) {
	m := portTail.FindStringSubmatch(addr)
	if m == nil {
		return 0, fmt.Errorf("没有点分端口那一段")
	}
	p, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, err
	}
	return p, nil
}

// parseState 是四道防线共用的形状：从原话里认出"开着 / 关着 / 别的"。
// 每个状态给一组关键词，命中第一个算数；一组都没命中就报错走 unread。
func parseState(out string, want map[string][]string) (string, error) {
	low := strings.ToLower(out)
	// 顺序固定：先 on/enabled 那类，再 off/disabled，最后兜不住的走报错。
	// 为什么不能只按 map 的随机序：本机实测 "Firewall is disabled. (State = 0)" 里
	// 同时含有 "disabl"，而"正在转换中"那句里也含 "on"（c**on**version）——
	// 随机序会让同一份输入两次判成两个状态。
	for _, k := range []string{"converting", "enabled", "disabled", "on", "off"} {
		toks, ok := want[k]
		if !ok {
			continue
		}
		for _, t := range toks {
			if strings.Contains(low, t) {
				return k, nil
			}
		}
	}
	return "", fmt.Errorf("这句话里既没有我们认得的开/关形状：%q", first60(out))
}

func sipTokens() map[string][]string {
	return map[string][]string{
		"enabled":  {"protection status: enabled", "sip status: enabled"},
		"disabled": {"protection status: disabled", "sip status: disabled"},
	}
}

func fileVaultTokens() map[string][]string {
	return map[string][]string{
		// converting 必须排在 on 前面：parseState 的固定序里它就是为这个而存在的。
		"converting": {"in progress", "converting"},
		"on":         {"filevault is on"},
		"off":        {"filevault is off"},
	}
}

func gatekeeperTokens() map[string][]string {
	return map[string][]string{
		"enabled":  {"assessments enabled"},
		"disabled": {"assessments disabled"},
	}
}

func firewallTokens() map[string][]string {
	return map[string][]string{
		"enabled":  {"firewall is enabled"},
		"disabled": {"firewall is disabled"},
	}
}

func blockAllTokens() map[string][]string {
	return map[string][]string{
		"enabled":  {"block all state set to enabled"},
		"disabled": {"block all state set to disabled"},
	}
}

// ParseSIP 读 csrutil status 那一句。
func ParseSIP(out string) (string, error) { return parseState(out, sipTokens()) }

// ParseFileVault 读 fdesetup status 那一句。
func ParseFileVault(out string) (string, error) { return parseState(out, fileVaultTokens()) }

// ParseGatekeeper 读 spctl --status 那一句。
func ParseGatekeeper(out string) (string, error) { return parseState(out, gatekeeperTokens()) }

// ParseFirewall 读 socketfilterfw --getglobalstate 那一句。
func ParseFirewall(out string) (string, error) { return parseState(out, firewallTokens()) }

// ParseFirewallBlockAll 读 --getblockall：那是另一件事（进来的全丢，连"允许已签名"都不给）。
func ParseFirewallBlockAll(out string) (string, error) { return parseState(out, blockAllTokens()) }

// verdict 是一条防线判完之后的下场。文案里必须带着"线"：
// 没有线的"这道防线没问题"只是一个形容词，下一个人没法复查。
type verdict struct {
	status string
	value  string
	fix    string
	group  string
}

// defenseItem 把一路命令走成一条条目。四道防线共用这一条流程，
// 于是"塌了要说塌了"这条规矩不会在某一道上漏掉。
func defenseItem(c Cmd, key, title, source string,
	p parseFn, say func(string) verdict) healthcheck.Item {
	it := healthcheck.Item{Key: key, Title: title, Source: source}
	switch {
	case c.Err != "":
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：" + c.Err
		return it
	case strings.TrimSpace(c.Out) == "":
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：这一路退 0 但一个字没印（按没判处理）"
		return it
	}
	st, err := p(c.Out)
	if err != nil {
		// 这一档和"没权限"分开说：该去修判据的人被写成去要权限，就没人会去修判据了。
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：苹果这句话的形状认不出（判据要更新）：%q", first60(c.Out))
		return it
	}
	v := say(st)
	it.Status = v.status
	it.Value = v.value
	it.Fix = v.fix
	it.Group = v.group
	return it
}

type parseFn func(string) (string, error)

// JudgeDefenses 出防线这一节的五条条目。
//
// 顺序写死，条数写死：塌掉的那几路以 unread 在场，不许从列表里消失 ——
// 少了两条和"这台机器只有三条可查"在屏幕上长得一样，而这两件事差得远。
func JudgeDefenses(raw Raw) []healthcheck.Item {
	items := []healthcheck.Item{
		defenseItem(raw.SIP, "sip", "系统完整性保护 SIP", "/usr/bin/csrutil status",
			ParseSIP, func(s string) verdict {
				if s == "enabled" {
					return verdict{status: healthcheck.StatusOK, value: "开着：系统文件别人改不动"}
				}
				return verdict{healthcheck.StatusWarn, "关着：任何进程都能改 /System 与 /Library 下的东西",
					"要恢复得重启进恢复模式跑 csrutil enable —— 这一页不做这个动作", ""}
			}),
		defenseItem(raw.FileVault, "filevault", "磁盘加密 FileVault", "/usr/bin/fdesetup status",
			ParseFileVault, func(s string) verdict {
				switch s {
				case "on":
					return verdict{status: healthcheck.StatusOK, value: "开着：盘上的东西离了这台机器读不出来"}
				case "converting":
					return verdict{healthcheck.StatusWarn, "正在加密，还没加密完：这一段时间里盘仍是明文",
						"等它转完（进度看系统设置 → 隐私与安全性 → 文件保险箱）", ""}
				default:
					return verdict{healthcheck.StatusWarn, "没开：机器丢了，里面所有文件都还在",
						"系统设置 → 隐私与安全性 → 文件保险箱（要重启一次，这一页不做这个动作）", ""}
				}
			}),
		defenseItem(raw.Gatekeeper, "gatekeeper", "Gatekeeper 评估", "/usr/sbin/spctl --status",
			ParseGatekeeper, func(s string) verdict {
				if s == "enabled" {
					return verdict{status: healthcheck.StatusOK, value: "开着：新拖进来的东西要过签名与公证这一道"}
				}
				return verdict{healthcheck.StatusWarn, "关着：没有签名、没有公证的东西也直接放行",
					"系统设置 → 隐私与安全性 → 安全性（这一页不做这个动作）", ""}
			}),
	}
	items = append(items, firewallItem(raw.Firewall, raw.BlockAll))
	items = append(items, listenerItem(raw.Listen))
	return items
}

func firewallItem(state, block Cmd) healthcheck.Item {
	it := defenseItem(state, "firewall", "防火墙", "/usr/libexec/ApplicationFirewall/socketfilterfw --getglobalstate",
		ParseFirewall, func(s string) verdict {
			if s == "enabled" {
				return verdict{status: healthcheck.StatusOK, value: "开着：进来的连接默认要放行才给过"}
			}
			return verdict{healthcheck.StatusWarn, "关着：谁都能连进来的口就这么露着",
				"系统设置 → 网络 → 防火墙（这一页不做这个动作）", ""}
		})
	// 「全丢」是同一道防火墙上的第二个事实，只在总开关开着时才有意义：
	// 关着的时候谈全丢没有意义，所以那一档不并进来写。
	if it.Status != healthcheck.StatusUnread && strings.Contains(it.Value, "开着") {
		if block.Err != "" || strings.TrimSpace(block.Out) == "" {
			it.Value += "；「全丢」那一档读不到"
		} else if st, err := ParseFirewallBlockAll(block.Out); err != nil {
			it.Value += "；「全丢」那一档形状认不出"
		} else if st == "enabled" {
			it.Value += "；而且「全丢」也开着（连已签名的入站都不给过）"
		} else {
			it.Value += "；「全丢」没开"
		}
	}
	return it
}

func listenerItem(c Cmd) healthcheck.Item {
	it := healthcheck.Item{
		Key: "listeners", Title: "对外开着的端口",
		Source: "/usr/sbin/netstat -an -p tcp（LISTEN 行，按端口去重）",
	}
	if c.Err != "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：" + c.Err
		return it
	}
	ls, err := ParseListeners(c.Out)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：这份 netstat 的形状认不出（判据要更新）：%q", first60(c.Out))
		return it
	}
	var ext, lo []int
	for _, l := range ls {
		if l.Scope == ScopeExternal {
			ext = append(ext, l.Port)
		} else {
			lo = append(lo, l.Port)
		}
	}
	// 线写死在这一句里：一个都不许有。为什么这么严 —— 一台家用机器上
	// 绑在 *.3000 的开发服务，和整层楼里任何一台设备都能连上它，是同一件事。
	switch {
	case len(ext) == 0 && len(lo) == 0:
		it.Status = healthcheck.StatusOK
		it.Value = "一个 TCP 监听口都没有"
	case len(ext) == 0:
		it.Status = healthcheck.StatusOK
		it.Value = fmt.Sprintf("%d 个监听口全都只绑在本机（环回）：线 = 绑到网卡上的一个都不许有", len(lo))
	default:
		it.Status = healthcheck.StatusWarn
		it.Value = fmt.Sprintf("%d 个口绑在网卡上（本机另有 %d 个只绑本机）：线 = 绑到网卡上的一个都不许有。端口 %s",
			len(ext), len(lo), portList(ext))
		it.Fix = "这一页只摊开给你看，不替你关：想知道某个口是谁在听，去 B 组按进程找"
		it.Group = "B"
	}
	return it
}

// portList 最多报 8 个端口就收口：全铺的话一台跑了开发栈的机器会把这一格撑成
// 一屏数字，而数字本身不是判词 —— 数量才是。
func portList(ports []int) string {
	if len(ports) == 0 {
		return "无"
	}
	var b strings.Builder
	for i, p := range ports {
		if i == 8 {
			fmt.Fprintf(&b, "…另有 %d 个", len(ports)-i)
			break
		}
		if i > 0 {
			b.WriteString("、")
		}
		b.WriteString(itoaP(p))
	}
	return b.String()
}

func itoaP(n int) string { return strconv.Itoa(n) }
