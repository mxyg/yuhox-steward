package netaudit

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// lsof 的固定列（本机实测 macOS 15.6）：
//
//	COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME
//
// NAME 是最后一列，所以它整体取走、不参与列计数——与 internal/procs「自由文本必须排最后」同一条招。
const lsofMinFields = 9

// ParseLsofConns 把 `lsof -nP -i` 的输出解成连接表。第二个返回值是**解不出来的行数**：
// 这些行既不是表头也不是空行，形状我们认不得，只能计数不能装进表里（装了就是猜字段）。
//
// 一条都没解出来时返回 error，绝不返回空表：空表在界面上会被读成「没有进程在用网络」，
// 而真相是「这一路读不到」（owner 的红线）。
func ParseLsofConns(out string) ([]Conn, int, error) {
	var rows []Conn
	skipped := 0
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, " \t\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		f := strings.Fields(ln)
		if isLsofHeader(f) {
			continue // 表头不是连接，也不算"解不出"
		}
		c, ok := parseLsofLine(f)
		if !ok {
			skipped++
			continue
		}
		rows = append(rows, c)
	}
	if len(rows) == 0 {
		return nil, skipped, fmt.Errorf(
			"lsof 的输出里一条连接都没认出来（另有 %d 行形状不认识）—— 这是读不到，不是「没有进程在用网络」", skipped)
	}
	return rows, skipped, nil
}

func isLsofHeader(f []string) bool {
	return len(f) >= 2 && f[0] == "COMMAND" && f[1] == "PID"
}

// parseLsofLine 解一行。认不出的整行放弃（由调用方计入 Skipped），不填半个猜出来的字段：
// macOS 的 lsof 把 COMMAND 截到 9 字符（identitys/ControlCe），ESTABLISHED 用 `->`，
// 通配可能是 `(*)` 或 `*:*`，IPv6 整个被方括号包着——这几种都能落进表，落不进就明说。
func parseLsofLine(f []string) (Conn, bool) {
	if len(f) < lsofMinFields {
		return Conn{}, false
	}
	pid, err := strconv.Atoi(f[1])
	if err != nil || pid <= 0 {
		return Conn{}, false
	}
	net := strings.ToUpper(f[7]) // NODE 列：TCP / UDP
	if net != "TCP" && net != "UDP" {
		return Conn{}, false
	}
	local, remote, state, ok := splitLsofName(strings.Join(f[8:], " "))
	if !ok {
		return Conn{}, false
	}
	return Conn{
		Proto:   protoOf(net, f[4]),
		User:    f[2],
		Command: unescapeLsof(f[0]),
		Pid:     pid,
		Local:   local,
		Remote:  remote,
		State:   state,
	}, true
}

// protoOf 把 TYPE 列的族并进协议名（tcp4/tcp6/udp4/udp6）：不并就分不出
// [::1]:5432 与 127.0.0.1:5432，端口冲突的判定会跟着错。
func protoOf(net, typ string) string {
	fam := ""
	switch {
	case strings.Contains(strings.ToUpper(typ), "4"):
		fam = "4"
	case strings.Contains(strings.ToUpper(typ), "6"):
		fam = "6"
	}
	return strings.ToLower(net) + fam
}

// unescapeLsof 把 lsof 给空白加的转义还原：本机实测带空格的进程名（Chrome/Qoder 的 Helper）
// 被打成 `Google\x20Chrome\x20Helper`，不还原的话界面上就是一串反斜杠，客户只会以为程序坏了。
// 转义只影响空白，列切分不受影响——lsof 自己用 \x20 顶掉空格正是为了保持一列。
func unescapeLsof(s string) string {
	r := strings.NewReplacer(`\x20`, " ", `\x09`, "\t", `\x0a`, " ")
	return r.Replace(s)
}

// splitLsofName 解 NAME 列：`<本地>-><远端> (状态)`，三段里任何一段都可能缺席。
// 返回的 local 为空即整行不采信。
func splitLsofName(name string) (local, remote, state string, ok bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", "", false
	}
	rest := name
	var tail string
	if strings.HasSuffix(rest, ")") {
		if i := strings.LastIndex(rest, " ("); i >= 0 {
			tail = rest[i+2 : len(rest)-1]
			rest = strings.TrimSpace(rest[:i])
		}
	}
	parts := strings.Split(rest, "->")
	if len(parts) > 2 {
		return "", "", "", false // `a->b->c` 不是 lsof 的互联网套接字形状，不猜
	}
	l, ok := normalizeAddr(parts[0])
	if !ok {
		return "", "", "", false
	}
	local = l
	if len(parts) == 2 {
		r, ok := normalizeAddr(parts[1])
		if !ok {
			return "", "", "", false
		}
		remote = r
	}
	switch {
	case tail == "":
	case addressish(tail) && remote == "":
		// `UDP 127.0.0.1:53 (*:*)` 这类括号写法：括号里是**远端**，不是状态。
		// 当成状态填进去，界面上就会出现一条"状态叫 *:*"的假连接。
		if r, ok := normalizeAddr(tail); ok {
			remote = r
		}
	case addressish(tail):
		return local, remote, "", false // 已有远端又带括号地址：形状不认识，整行进 Skipped
	default:
		state = strings.ToUpper(tail)
	}
	return local, remote, state, true
}

// addressish 判断括号里到底是地址还是 TCP 状态：地址的端口段是数字或 `*`（`(*:*)`、`(*:53)`），
// 状态是字母/下划线（ESTABLISHED、LISTEN、CLOSE_WAIT）。注意 `*:*` 里没有数字，所以不能只看数字。
func addressish(s string) bool {
	s = strings.Trim(s, "()")
	if s == "*" {
		return true
	}
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return false
	}
	tail := s[i+1:]
	if tail == "*" {
		return true
	}
	n, err := strconv.Atoi(tail)
	return err == nil && n >= 0 && n <= 65535
}

// normalizeAddr 校一段 `地址:端口`（或通配 `*`、`*:*`），通不过就不采信整行。
//
// 两条硬判据：① 端口必须是 0~65535 的十进制或 `*`；② 地址部分里还有冒号时必须带方括号。
// 第二条是防"把裸 IPv6 切成 host=fe80: port=1"这种看起来很整齐其实是编的字段——
// lsof -nP 输出的 IPv6 一律是 `[fe80::1]:5353` 那种括号形状（本机实测），不括号又含冒号就是形状不对。
func normalizeAddr(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "(")
	s = strings.TrimSuffix(s, ")")
	if s == "" {
		return "", false
	}
	if s == "*" {
		return "*", true
	}
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return "", false
	}
	host, port := s[:i], s[i+1:]
	if host == "" || port == "" {
		return "", false
	}
	if port != "*" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 0 || n > 65535 {
			return "", false
		}
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "", false
	}
	return host + ":" + port, true
}

// ParseLsofListen 把 `lsof -nP -iTCP -sTCP:LISTEN` 解成按端口归并的监听表。
//
// 归并规则是这个函数的重点：**同一个端口的多条先并成一条**，然后只有"两个以上不同进程"
// 才算 Conflict。本机实测同一进程的双栈各占一条（rapportd 505 在 *:62567 上 IPv4、IPv6 各一行），
// 按条数判冲突会把这台完全正常的机器报成 12 个端口在打架。
func ParseLsofListen(out string) ([]Listen, error) {
	rows, skipped, err := ParseLsofConns(out)
	if err != nil {
		return nil, err
	}
	var listening []Conn
	for _, c := range rows {
		if c.State == "LISTEN" {
			listening = append(listening, c)
		}
	}
	if len(listening) == 0 {
		return nil, fmt.Errorf(
			"lsof 的 LISTEN 这一路认出了 %d 条连接行，却没有一条是 LISTEN（另有 %d 行形状不认识）"+
				"—— 这按读不到处理，不是「这台机器没开任何端口」", len(rows), skipped)
	}

	byPort := map[int]*listenGroup{}
	var ports []int
	for _, c := range listening {
		port, ok := portOf(c.Local)
		if !ok {
			continue // 端口都取不出来的行进不了结论，Skipped 已在 ParseLsofConns 那层计过
		}
		g := byPort[port]
		if g == nil {
			g = &listenGroup{port: port}
			byPort[port] = g
			ports = append(ports, port)
		}
		g.add(c)
	}
	if len(ports) == 0 {
		return nil, errors.New("LISTEN 行里一个端口号都没取出来 —— 按读不到处理，不是「没有监听端口」")
	}
	sort.Ints(ports)
	out2 := make([]Listen, 0, len(ports))
	for _, p := range ports {
		g := byPort[p]
		l := g.listen()
		l.Note = listenNote(l)
		out2 = append(out2, l)
	}
	return out2, nil
}

type listenGroup struct {
	port     int
	pids     []int
	commands []string
	families map[string]bool
	binds    []string
	protos   map[string]bool
}

func (g *listenGroup) add(c Conn) {
	if !containsInt(g.pids, c.Pid) {
		g.pids = append(g.pids, c.Pid)
	}
	name := c.Command
	if name == "" {
		name = "未知进程"
	}
	if !containsString(g.commands, name) {
		g.commands = append(g.commands, name)
	}
	if g.families == nil {
		g.families = map[string]bool{}
		g.protos = map[string]bool{}
	}
	if strings.HasSuffix(c.Proto, "4") {
		g.families["IPv4"] = true
	}
	if strings.HasSuffix(c.Proto, "6") {
		g.families["IPv6"] = true
	}
	g.protos[strings.TrimRight(c.Proto, "46")] = true
	if c.Local != "" && !containsString(g.binds, c.Local) {
		g.binds = append(g.binds, c.Local)
	}
}

func (g *listenGroup) listen() Listen {
	l := Listen{
		Port:     g.port,
		Pids:     append([]int(nil), g.pids...),
		Commands: append([]string(nil), g.commands...),
		Binds:    append([]string(nil), g.binds...),
		Family:   joinFamilies(g.families),
		Conflict: len(g.pids) > 1, // 只看进程个数：双栈两条不是冲突
	}
	var ps []string
	for p := range g.protos {
		ps = append(ps, p)
	}
	sort.Strings(ps)
	l.Proto = strings.Join(ps, "/")
	sort.Ints(l.Pids)
	return l
}

func joinFamilies(f map[string]bool) string {
	var v []string
	for k := range f {
		v = append(v, k)
	}
	sort.Strings(v)
	return strings.Join(v, "+")
}

func containsInt(xs []int, n int) bool {
	for _, x := range xs {
		if x == n {
			return true
		}
	}
	return false
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// portOf 从已经normalize过的 `地址:端口` 里取端口。
func portOf(addr string) (int, bool) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(addr[i+1:])
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// commonPorts 是"这个数字对客户有意义"的那几个端口：值是这个端口的常规用途，
// 只用来把 Note 写成人话，不参与任何好坏判断。
var commonPorts = map[int]string{
	53:    "系统 DNS 的常规端口",
	80:    "HTTP 的常规端口",
	443:   "HTTPS 的常规端口",
	1080:  "SOCKS 代理的常规端口",
	3128:  "HTTP 代理（Squid 系）的常规端口",
	7890:  "Clash 系代理的常规混合端口",
	7897:  "Clash 系代理的常用 SOCKS/HTTP 端口",
	8080:  "备用 HTTP 的常规端口",
	8118:  "Privoxy 的常规端口",
	8443:  "备用 HTTPS 的常规端口",
	8888:  "常见代理/调试端口",
	10808: "V2Ray 系本地 SOCKS 的常规端口",
	10809: "V2Ray 系本地 HTTP 的常规端口",
}

// proxyHints 只用来认出"这个进程名字像代理内核"。命中后的措辞是观察，不是结论，
// 更不会写"恶意"——这台机器上装什么是客户自己的事。
var proxyHints = []string{
	"clash", "mihomo", "v2ray", "xray", "sing-box", "surge", "trojan", "hysteria",
	"shadowsock", "ss-local", "obfs", "privoxy", "squid", "proxy", "proxychains",
	"redsocks", "tun2socks", "cloudflared", "mitm", "charles", "fiddler",
}

// listenNote 是这个端口的一句话结论。顺序：谁占着 → 绑在哪 → 是不是冲突 → 端口常识/代理观察。
func listenNote(l Listen) string {
	var b strings.Builder
	who := strings.Join(l.Commands, "、")
	fmt.Fprintf(&b, "%d 端口由 %s（pid %s）在监听", l.Port, who, joinInts(l.Pids, "、"))
	switch scope := bindScope(l.Binds); scope {
	case "":
		b.WriteString("，监听地址没读出来")
	case "all":
		b.WriteString("，绑在所有网卡上（局域网里别的主机连得进来）")
	case "loopback":
		b.WriteString("，只绑在本机回环（外部连不进来）")
	default:
		b.WriteString("，绑在 " + scope)
	}
	if l.Conflict {
		fmt.Fprintf(&b, "；冲突：这个端口上有 %d 个不同进程 —— lsof 只看得到现象，"+
			"到底是前一个把后一个挤掉了、还是它们开了端口复用（SO_REUSEPORT），这一路分不出", len(l.Pids))
	} else if strings.Contains(l.Family, "+") || len(l.Binds) > 1 {
		// 本机实测：双栈的两行在 -n 之下都写作 *:62567，地址归并后会只剩一条，
		// 所以判"并过"要看族而不是看地址条数。
		b.WriteString("；同一个进程的多条（IPv4/IPv6 双栈）已并成一条，不算冲突")
	}
	if use, ok := commonPorts[l.Port]; ok {
		b.WriteString("；" + use)
		if proxyish(l.Commands) {
			b.WriteString("，而持有它的进程名字像代理内核 —— 这是观察，只报现象，不判断它该不该在")
		}
	}
	return b.String()
}

// bindScope 把这一端口上的本地地址归成三种说法。混合时原样列出，不硬凑成一个。
func bindScope(binds []string) string {
	if len(binds) == 0 {
		return ""
	}
	all, loop := false, false
	var specific []string
	for _, x := range binds {
		host := x
		if i := strings.LastIndex(x, ":"); i >= 0 {
			host = x[:i]
		}
		switch {
		case host == "*" || host == "::" || host == "[::]":
			all = true
		case host == "127.0.0.1" || host == "localhost" || host == "[::1]" || strings.HasPrefix(host, "127."):
			loop = true
		default:
			specific = append(specific, x)
		}
	}
	switch {
	case len(specific) > 0:
		return strings.Join(specific, "、")
	case all && loop:
		return "所有网卡（另有本机回环一条）"
	case all:
		return "all"
	case loop:
		return "loopback"
	default:
		return strings.Join(binds, "、")
	}
}

func proxyish(commands []string) bool {
	for _, c := range commands {
		low := strings.ToLower(c)
		for _, h := range proxyHints {
			if strings.Contains(low, h) {
				return true
			}
		}
	}
	return false
}

func joinInts(xs []int, sep string) string {
	ss := make([]string, 0, len(xs))
	for _, x := range xs {
		ss = append(ss, strconv.Itoa(x))
	}
	return strings.Join(ss, sep)
}

// parseNetstatAn 是 lsof 读不到时的退路：`netstat -an` 不需要权限就能看到全机连接，
// 但它**没有 pid 与用户两列**，所以这里填出来的是空 Command/User 与 Pid=0。
// 这不是"没进程在用"，是"这一路看不到进程"——那句话由调用方写进 Source/Errors，别让它沉默。
//
// 只认 `tcp4/tcp6/tcp46/udp4/udp6/udp46` 开头的行，其余整段跳过：本机实测 netstat -an 后面还跟着
// UNIX 域（stream/dgram）、kernel event（kevt）、kernel control（kctl）三张完全不同的表，
// 把它们算进"解不出的行数"会得到一个几百左右的 Skipped，把真正的解析失败淹掉。
func parseNetstatAn(out string) ([]Conn, int, error) {
	var rows []Conn
	skipped := 0
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Fields(ln)
		if len(f) == 0 {
			continue
		}
		if !inetProto(f[0]) {
			continue // 别的地址族/表头：不在这一路的管辖范围，不是读不到
		}
		if len(f) < 4 {
			skipped++
			continue
		}
		local, ok := netstatAddr(f[3])
		if !ok {
			skipped++
			continue
		}
		c := Conn{Proto: f[0], Local: local}
		if len(f) >= 5 {
			if remote, ok := netstatAddr(f[4]); ok {
				c.Remote = remote
			}
		}
		if len(f) >= 6 {
			c.State = strings.ToUpper(strings.Join(f[5:], " "))
		}
		rows = append(rows, c)
	}
	if len(rows) == 0 {
		return nil, skipped, fmt.Errorf("netstat -an 里一条互联网连接都没认出来（跳过 %d 行）—— 按读不到处理", skipped)
	}
	return rows, skipped, nil
}

func inetProto(p string) bool {
	if len(p) < 4 || len(p) > 6 {
		return false
	}
	base := p[:3]
	if base != "tcp" && base != "udp" {
		return false
	}
	for _, r := range p[3:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return (base == "tcp" || base == "udp") && len(p) > 3
}

// netstatAddr 把 netstat 的 `地址.端口` 翻成 lsof 那套 `地址:端口`，两个来源进同一张表就得同一种写法。
func netstatAddr(s string) (string, bool) {
	i := strings.LastIndex(s, ".")
	if i < 0 || i == len(s)-1 {
		return "", false
	}
	host, port := s[:i], s[i+1:]
	if host == "" || port == "" {
		return "", false
	}
	if port != "*" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 0 || n > 65535 {
			return "", false
		}
	}
	return host + ":" + port, true
}
