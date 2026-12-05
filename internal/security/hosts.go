package security

import (
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/healthcheck"
)

// HostLine 是 /etc/hosts 里的一条映射。
//
// 只留判据要的两样：地址和它后面的名字。原始文件里那几行 # 开头的说明
// 不进场（它们是苹果出厂就带的）。
type HostLine struct {
	Addr  string
	Names []string
}

// 苹果出厂那三条（本机 2026-09-29 实测，/etc/hosts 一共 9 行、6 行是注释）：
//
//	127.0.0.1      localhost
//	255.255.255.255 broadcasthost
//	::1            localhost
//
// 这一条线之所以能写死，是因为出厂内容从来不变：任何多出来的映射都是有人
// （某个安装脚本、某个"加速器"、某个人）动过的手，动过就得能说出是谁动的。
var appleDefaultHosts = []HostLine{
	{Addr: "127.0.0.1", Names: []string{"localhost"}},
	{Addr: "255.255.255.255", Names: []string{"broadcasthost"}},
	{Addr: "::1", Names: []string{"localhost"}},
}

// ParseHosts 把 /etc/hosts 那份原文拆成映射行。
//
// 返回的 err 只有一种来源：一行有名字却没地址（或反过来）。那种形状判不了，
// 悄悄跳过就等于"这一行不存在"，而它可能正是把人往别处带的那一行。
func ParseHosts(text string) ([]HostLine, error) {
	var out []HostLine
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 行内注释（"1.2.3.4  evil.example # 加上去的"）先切掉再数名字。
		if j := strings.Index(line, "#"); j >= 0 {
			line = strings.TrimSpace(line[:j])
			if line == "" {
				continue
			}
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("第 %d 行只有 %q，一个地址配不了名字", i+1, line)
		}
		out = append(out, HostLine{Addr: fields[0], Names: fields[1:]})
	}
	return out, nil
}

// extraHostLines 挑出"出厂以外"的映射（darwin 口径：出厂那三条）。
func extraHostLines(lines []HostLine) []HostLine {
	return extraHostLinesWith(lines, appleDefaultHosts)
}

// extraHostLinesWith 按「地址 + 第一个名字」这一对比出厂基线挑出多出来的映射。
// 比对口径与 darwin 侧相同：不比对整行字符串，因为空格和制表符的数目
// 是本机排版，不是判据。Windows 侧的出厂基线在 defense_win.go（出厂全是注释、
// 活动映射 0 条，基线就是空表）。
func extraHostLinesWith(lines []HostLine, defaults []HostLine) []HostLine {
	def := map[string]bool{}
	for _, d := range defaults {
		def[d.Addr+"|"+d.Names[0]] = true
	}
	var extra []HostLine
	for _, l := range lines {
		if def[l.Addr+"|"+l.Names[0]] {
			continue
		}
		extra = append(extra, l)
	}
	return extra
}

// isLoopbackish 判这一条是不是"指回本机"那一族。
// 环回、广播、全零都算 —— 这一族的后果是"某个域名在这台机器上查不到了"，
// 去广告和某些破解补丁就长这样；指到别的地址那一族是"某个域名被带到了别台机器"，
// 那才是主页/银行域名劫持的形状。两族在屏幕上必须分开写。
func isLoopbackish(addr string) bool {
	return strings.HasPrefix(addr, "127.") || addr == "::1" ||
		addr == "0.0.0.0" || addr == "255.255.255.255"
}

// JudgeHosts 出 hosts 这一格。
//
// unread 的那一路带原文前 60 字：这台机器上 /etc/hosts 谁都读得到，
// 读不到本身就是件要说清的事（权限、或者文件不在），不许当成"没改过"。
func JudgeHosts(text string, readErr string) healthcheck.Item {
	it := healthcheck.Item{
		Key: "hosts", Title: "hosts 文件里的域名指向",
		Source: "/etc/hosts（苹果出厂只有 localhost、broadcasthost 三条）",
	}
	if readErr != "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：" + readErr
		return it
	}
	if strings.TrimSpace(text) == "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：这个文件一个字都没有（按没判处理）"
		return it
	}
	lines, err := ParseHosts(text)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：这份 hosts 的形状认不出（判据要更新）：%v —— 原文前 60 字 %q",
			err, first60(text))
		return it
	}
	extra := extraHostLines(lines)
	if len(extra) == 0 {
		it.Status = healthcheck.StatusOK
		it.Value = fmt.Sprintf("没动过：出厂那 %d 条之外一条映射都没有", len(appleDefaultHosts))
		return it
	}
	var local, away []string
	for _, l := range extra {
		s := l.Addr + " → " + strings.Join(l.Names, "、")
		if isLoopbackish(l.Addr) {
			local = append(local, s)
		} else {
			away = append(away, s)
		}
	}
	// 两族分开数、分开说：一条 "127.0.0.1 some-ads.com" 和一条
	// "185.x.x.x bank.example" 是两件不同的事，混成"改过 2 行"就把轻重丢了。
	it.Status = healthcheck.StatusWarn
	it.Value = fmt.Sprintf("出厂之外多 %d 条（线 = 出厂只有 3 条，多一条就是有人改过，改过得能说出是谁改的）",
		len(extra))
	if len(local) > 0 {
		it.Value += fmt.Sprintf("；%d 条指回本机（后果是那个域名在这台机器上查不到）：%s",
			len(local), strings.Join(local, "；"))
	}
	if len(away) > 0 {
		it.Value += fmt.Sprintf("；%d 条指到别台机器上（这一族才是域名带路的形状）：%s",
			len(away), strings.Join(away, "；"))
	}
	it.Fix = "这一页只摊开给你看，不动这个文件：改 hosts 要管理员权限，写错了整台机器上网都成问题"
	return it
}
