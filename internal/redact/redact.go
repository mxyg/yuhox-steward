package redact

import (
	"regexp"
	"strings"
)

// Package redact 把命令行里的凭证换掉。
//
// 原来这一份住在 internal/bootitem 里。搬出来是因为 internal/procs 读的是同一类东西：
// `ps -o args=` 拿到的完整命令行里同样写着 `--token eyJ…`（本机就有一条 cloudflared 隧道），
// 而 procs 那一份是要变成 `steward procs --json` 原样打到 stdout 的。
// 两家各写一遍，迟早有一家用错。
//
// 凭证脱敏：在**读取层**做，不在界面上藏。
//
// 为什么不能只在界面上藏：这份报告一路要变成 JSON、CLI 输出、动作台账，
// 将来还可能被贴进工单。cloudflared 那条启动项的 ProgramArguments 里就写着
// `--token eyJhbGci...`，那是一把能直接接管隧道的钥匙——只要它从核心原样出来一次,
// 就已经进过一次别人的屏幕、日志和搜索索引。所以在字段落地那一刻就换掉。
//
// 判定只看**开关的名字**像不像凭证，不看值长什么样：
// 宁可多遮一个（比如 --password-file 后面的路径），也不放过一个改了名字的 token。
// 遮了就必须说出来（Item.Note），不许悄悄改用户的原文——
// 他看到「值已隐去」知道自己机器上有这么一条，和看到一串乱码以为是文件坏了，是两回事。

// Mark 是替掉凭证的那句话。用中文是因为这一栏整列都是给人读的，
// 留 `<REDACTED>` 那种英文记号会让人以为是命令本身长这样。
const Mark = "〈凭证已隐去〉"

// secretKeyRe 认凭证类开关名。匹配的是开关那一段（--token、--token=、TOKEN=），不是整行。
var secretKeyRe = regexp.MustCompile(`(?i)(token|password|passwd|secret|apikey|api[-_]key|access[-_]?key|credential|private[-_]?key|auth[-_]?key|signature|bearer)`)

// userinfoRe 认 `scheme://user:pass@host` 这一段：URL 里嵌的凭证不走开关形状。
var userinfoRe = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^/\s@]*@`)

// credBlobRe 认「长得就是凭证」的值：JWT（eyJ 开头，段与段之间是点）、24 位以上的 base64url/hex 串。
//
// 它只用来处理**单字母短开关**（-t / -p）：那种名字看不出是不是凭证（-p 是 password 还是 port？），
// 而值长成这样就没什么可犹豫的了。名字清楚的走上面那条，不看值的形状。
//
// 点只放进 JWT 那一支：带点的「24 位以上普通参数」（比如 com.example.some.long.path）满地都是，
// 放宽过去就会把正常命令行吃干净。
var credBlobRe = regexp.MustCompile(`^(eyJ[A-Za-z0-9_\-.]{8,}|[A-Za-z0-9_\-]{24,}=*)$`)

// Secrets 把一行命令行里的凭证换成 Mark。
// 第二个返回值说明到底遮没遮过：调用方靠它决定要不要在 Note 里留话，
// 不许用「字符串变了吗」来判断——那样连空格被折叠都会被当成遮过。
func Secrets(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	fields := strings.Fields(s)
	out := make([]string, 0, len(fields))
	changed := false
	// pending 记的是「上一段是个开关，下一段要不要遮」。
	// 分成两类是因为 -p 这种单字母开关自己说不清是 password 还是 port：
	// 判错了会把 8443 遮掉，把一条能看懂的命令弄成谜。
	pending := ""
	for _, f := range fields {
		switch pending {
		case "named":
			pending = ""
			if f == Mark {
				// 上一遍已经遮过了：这次什么都没藏，别把 changed 点亮，
				// 否则同一条目重复过一遍核心就会多出一句「有凭证被隐去」的谎。
				out = append(out, f)
				continue
			}
			out = append(out, Mark)
			changed = true
			continue
		case "short":
			pending = ""
			if f == Mark {
				out = append(out, f)
				continue
			}
			if credBlobRe.MatchString(f) {
				out = append(out, Mark)
				changed = true
				continue
			}
			// 不像凭证：这一段仍要继续走一遍（它自己可能就是 --token=xxx）。
		}
		if m := userinfoRe.FindStringIndex(f); m != nil {
			f = redactURL(f, m)
			changed = true
		}
		// --token=xxx / TOKEN=xxx：等号左边像凭证，右边的值整段换掉。
		if i := strings.Index(f, "="); i > 0 && secretKeyRe.MatchString(f[:i]) {
			out = append(out, f[:i+1]+Mark)
			changed = true
			continue
		}
		if strings.HasPrefix(f, "-") && secretKeyRe.MatchString(f) {
			pending = "named"
			out = append(out, f)
			continue
		}
		if len(f) == 2 && strings.HasPrefix(f, "-") && !strings.HasPrefix(f, "--") {
			pending = "short"
			out = append(out, f)
			continue
		}
		out = append(out, f)
	}
	if pending != "" {
		// 开关后面没值（被截断、或值是空串）：仍然标一下，
		// 否则界面看起来那是一条干净的命令，而它其实只是凭证掉在了行尾之外。
		out = append(out, Mark)
		changed = true
	}
	return strings.Join(out, " "), changed
}

// redactURL 只换掉 URL 里 @ 前面那截。
//
// 有冒号时用户名留着（它不是秘密，而且「谁家的 URL」是人判断这条启动项要不要紧的唯一线索）；
// 没有冒号时整段就是凭证本身（GitHub 的 https://ghp_xxx@github.com 这种），一起换掉。
func redactURL(f string, m []int) string {
	body := f[m[0]:m[1]]
	head, userinfo := body[:strings.Index(body, "://")+3], body[strings.Index(body, "://")+3:len(body)-1]
	if i := strings.Index(userinfo, ":"); i >= 0 {
		return f[:m[0]] + head + userinfo[:i+1] + Mark + "@" + f[m[1]:]
	}
	return f[:m[0]] + head + Mark + "@" + f[m[1]:]
}
