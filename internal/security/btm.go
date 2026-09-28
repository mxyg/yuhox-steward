// Package security 管的是 J 组那一格：这台机器上「谁能在你不在场的时候动起来」
// 与「苹果给你留的那几道防线还在不在」。
//
// 分工和仓库里别处一样：collect_*.go 只把系统给的那份原始文本搬回来，
// 所有判词都在这个包里的纯函数上算 —— 于是「哪一条算来源不明」「哪种形状要报警」
// 可以在任何一台机器上考，不必真找一台装了流氓软件的机器。
//
// 这一包故意不碰两样东西：
//   - DNS 与代理：E 组 internal/netaudit 已经把它们摊开了，同一个事实不许有第二本账；
//   - 病毒库：能力矩阵第 199 行写死不做查杀，我们的替代动作是把可疑常驻摊开给人看。
package security

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Record 是 BTSS（后台任务管理策略）里的一条登记。
//
// 字段全部照苹果那一份文本的形状来，一个都不合并：苹果自己把
// "Developer Name"、"Team Identifier"、"Parent Identifier" 分开印，
// 合成就等于把「谁登记的」和「谁嵌的」混成一句。
type Record struct {
	Number int    // 苹果在那一段里印的 #N，只用来把屏幕上的行号和这一条对上
	UUID   string // 苹果给这条登记自己编的号，不是机器身份，但也不印给人看
	Name   string
	// Developer 与 TeamID 是两回事：本机实测 ToDesk 有 Team ID 而 Developer Name 是
	// (null)，而 365VPN 两个都没有 —— 只看其中一个会把两类不同的东西读成一类。
	Developer string
	TeamID    string
	Type      string // "legacy agent" / "app" / "developer" …，括号里那半截拆到 TypeHex
	TypeHex   string
	Flags     string // "legacy" / "sandboxed"，空串表示苹果印的是 [  ]
	// Disposition 是原话（"[enabled, disallowed, visible, notified] (0x9)"），
	// 留着是因为界面上要说「系统设置里把它关了但登记还在」，那句得能指回出处。
	Disposition string
	Enabled     bool
	Allowed     bool
	Visible     bool
	Notified    bool
	Identifier  string
	// URL 三种形状（本机实测）：file:///Library/…、file:///Users/example/…、
	// 以及相对路径 Contents/Library/LoginItems/…（这一种是挂在某个父包里面的）。
	// 判「落在用户目录里」只认第二种，别把相对路径也算进去。
	URL        string
	ExecPath   string
	Generation int
	BundleID   string
	Parent     string
	Embedded   []string
}

// Section 是一个 UID 名下的全部登记。
//
// UID 号不脱敏也不当身份：-2 是系统自己那一段、0 是 root、501 起是人类用户。
// 「哪一段是我」这句判词全靠这个号，把它换成哈希就没人能回答了。
type Section struct {
	UID     int
	Records []Record
}

var (
	sectionRe = regexp.MustCompile(`^\s*Records for UID (-?\d+) : (\S+)`)
	// 记录头是「一个空格 + #N + 冒号 + 行尾」；段里嵌的那几行是四个空格 + #N + 冒号 + 值，
	// 两者靠缩进和「冒号后面有没有值」分开，不能只用 #\d+: 这一条式子。
	recordRe = regexp.MustCompile(`^ #(\d+):\s*$`)
	embedRe  = regexp.MustCompile(`^ {2,}#\d+: (\S.*)$`)
	fieldRe  = regexp.MustCompile(`^ +([A-Za-z][A-Za-z ]*):(.*)$`)
)

// blank 把苹果的 (null) 换成空串。
//
// 这一层非做不可：(null) 留在字段里，界面上就印得出「名字：(null)」，
// 而更糟的是"有没有值"那类判断会以为有值 —— 于是"没给归属"会被说成"归属是 (null)"。
func blank(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "(null)" {
		return ""
	}
	return v
}

// splitDisposition 拆 "[enabled, disallowed, visible, notified] (0x9)"。
//
// 逐词比而不是 strings.Contains：disallowed 里含着 allowed 这三个字母，
// 用包含判会当场把「用户在系统设置里关掉的那几条」全读成放行 ——
// 而那几条正是这一页最该报出来的。
func splitDisposition(s string) (enabled, allowed, visible, notified bool) {
	body := s
	if i := strings.Index(body, "["); i >= 0 {
		if j := strings.Index(body[i:], "]"); j > 0 {
			body = body[i+1 : i+j]
		}
	}
	for _, tok := range strings.Split(body, ",") {
		switch strings.TrimSpace(tok) {
		case "enabled":
			enabled = true
		case "allowed":
			allowed = true
		case "visible":
			visible = true
		case "notified":
			notified = true
		}
	}
	return
}

// ParseBTM 把 /usr/bin/sfltool dumpbtm 的那份文本切成按 UID 分段的登记。
//
// 一个段头都认不出来时必须报错，不许返回空表：sfltool 说"要权限"、说"这一台压根没登记过"、
// 和它的输出格式换了，这三件事在屏幕上得是三句话。返回空表不报错就是第三件事
// （苹果改了格式）被我们说成第二件（这台机器很干净）。
func ParseBTM(out string) ([]Section, error) {
	var secs []Section
	cur := -1 // 当前段下标
	rec := -1 // 当前记录下标
	embed := false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			uid, err := strconv.Atoi(m[1])
			if err != nil {
				// UID 号认不出来是形状变了，不是"这一台没有"：整份按读不到处理。
				return nil, fmt.Errorf("段头里的 UID 不是数：%q", line)
			}
			secs = append(secs, Section{UID: uid})
			cur, rec, embed = len(secs)-1, -1, false
			continue
		}
		if cur < 0 {
			continue // 段头之前的全局说明，不属任何一条
		}
		if m := recordRe.FindStringSubmatch(line); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, fmt.Errorf("记录号不是数：%q", line)
			}
			secs[cur].Records = append(secs[cur].Records, Record{Number: n})
			rec, embed = len(secs[cur].Records)-1, false
			continue
		}
		if rec < 0 {
			continue
		}
		if m := embedRe.FindStringSubmatch(line); m != nil && embed {
			secs[cur].Records[rec].Embedded = append(secs[cur].Records[rec].Embedded, blank(m[1]))
			continue
		}
		m := fieldRe.FindStringSubmatch(line)
		if m == nil {
			continue // 分隔线、空行、以后新出现的形状：都不该把整条记录弄丢
		}
		name, value := m[1], blank(m[2])
		embed = false
		r := &secs[cur].Records[rec]
		switch name {
		case "UUID":
			r.UUID = value
		case "Name":
			r.Name = value
		case "Developer Name":
			r.Developer = value
		case "Team Identifier":
			r.TeamID = value
		case "Type":
			// "legacy agent (0x10008)"：名字给界面印，十六进制留给判据用。
			r.Type, r.TypeHex = splitType(value)
		case "Flags":
			r.Flags = splitFlags(value)
		case "Disposition":
			r.Disposition = value
			r.Enabled, r.Allowed, r.Visible, r.Notified = splitDisposition(value)
		case "Identifier":
			r.Identifier = value
		case "URL":
			r.URL = value
		case "Executable Path":
			r.ExecPath = value
		case "Generation":
			r.Generation, _ = strconv.Atoi(value)
		case "Bundle Identifier":
			r.BundleID = value
		case "Parent Identifier":
			r.Parent = value
		case "Embedded Item Identifiers":
			// 这一行自己没值，值在下面那几行「#N: xxx」里。
			embed = value == ""
		default:
			// 未知字段：留着这条，丢掉这一行。苹果加字段不该让整页塌。
		}
	}
	if len(secs) == 0 {
		return nil, fmt.Errorf("这份输出里一个 UID 段都没有（前 60 字：%q）", first60(out))
	}
	return secs, nil
}

func splitType(v string) (string, string) {
	i := strings.Index(v, "(")
	if i < 0 {
		return strings.TrimSpace(v), ""
	}
	name := strings.TrimSpace(v[:i])
	hex := strings.TrimSuffix(strings.TrimSpace(v[i+1:]), ")")
	return name, hex
}

// splitFlags：苹果印的是 "[ legacy ] (0x1)" 或 "[  ] (0)"。方括号里可能有好几个词，
// 现在只见过一个，所以原样搬回来（去空格），不提前拆成集合。
func splitFlags(v string) string {
	i := strings.Index(v, "[")
	j := strings.LastIndex(v, "]")
	if i < 0 || j < 0 || j < i {
		return ""
	}
	return strings.TrimSpace(v[i+1 : j])
}

func first60(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return string(r)
}
