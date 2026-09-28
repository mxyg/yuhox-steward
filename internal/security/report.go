package security

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yuhox/steward/internal/healthcheck"
)

// Report 是 steward security --json 的那一份契约。
//
// Items 是平的：界面按 Key 找格，不自己数"这一格算不算安全"。
// Errors 装的是"这一趟整体少了哪一路采集"，单个条目判不了不进这里 ——
// 那句已经在那个条目的 Value 里说清了，再合并一句界面会数出两个"读不到"。
type Report struct {
	GeneratedAt string             `json:"generatedAt"`
	TookMs      int64              `json:"tookMs"`
	Items       []healthcheck.Item `json:"items"`
	Total       int                `json:"total"`
	Errors      []string           `json:"errors"`
	Line        string             `json:"line"`
	Scope       string             `json:"scope"`
	// 签名那一路查了几家、预算外用掉了几家：这两个数只在采集层知道，
	// 而"漏了没查"必须能从 JSON 里读到，不许只在终端那趟印。
	SigChecked int `json:"sigChecked"`
	SigSkipped int `json:"sigSkipped"`
}

// Input 是纯函数要的全部材料。每一路都带自己的原话或自己的原因，
// 采集层不许替判据层先把"读不到"折算成空字符串。
type Input struct {
	Defenses Raw
	BTM      Cmd
	Hosts    Cmd
	Browsers []BrowserRead
	Sigs     SigRaw
	// BTMProvenance 是"这一路的账是什么时候、从哪儿取的"那一句，由采集层给。
	// 界面上没有这句，读者就会把半小时前那份账当成这台机器的现状。
	BTMProvenance string
	// Notes 装"这一趟整体少了什么"，原样进 Report.Errors ——
	// 活读成功但缓存没写下去就是第一条：这一屏的数对，下一次进来的不是同一份。
	Notes []string
}

// scopeNote 是这一格故意没做的事。由核心说，界面不另起一套说法。
const scopeNote = "这一版只摊开、不动手：不改任何防线开关、不删常驻项、不改浏览器设置。" +
	"病毒查杀不做（没有特征库，也不打算联网上报）；" +
	"苹果那本常驻账要一次系统授权才给，所以进这一页读的是上一次活读的那一份（活读是显式动作，我们代点不了那个密码框）；" +
	"TCC 授权表与 Safari 的偏好本机实测读不到，那两格按读不到处理"

// Build 把五路材料算成一份报告。
//
// 顺序写死：防线在前（那是"这台机器有没有底"），来源审计在中间（"谁在上面常驻"），
// 签名与劫持在后（"这些常驻项是谁封的、主页被谁改了"）。条数不固定 ——
// 浏览器几家在装几家出，但每一路塌了都以 unread 在场，不许从列表里消失。
func Build(in Input, tookMs int64, generatedAt string) Report {
	rep := Report{
		GeneratedAt: generatedAt,
		TookMs:      tookMs,
		Items:       []healthcheck.Item{},
		Errors:      []string{},
		Total:       0,
	}
	rep.Items = append(rep.Items, JudgeDefenses(in.Defenses)...)
	btm := JudgeBTM(in.BTM)
	// 出处那一句只有总览这一格带：第二格的 Source 写的就是"同一份"，
	// 两句都带时间等于同一件事在同一格里印两遍。
	if in.BTMProvenance != "" && len(btm) > 0 {
		btm[0].Value += in.BTMProvenance
	}
	rep.Items = append(rep.Items, btm...)
	rep.Items = append(rep.Items, JudgeHosts(in.Hosts.Out, in.Hosts.Err))
	rep.Items = append(rep.Items, JudgeBrowsers(in.Browsers)...)
	rep.Items = append(rep.Items, JudgeSignatures(in.Sigs))
	rep.SigChecked = in.Sigs.Checked
	rep.SigSkipped = in.Sigs.Skipped
	rep.Errors = append(rep.Errors, in.Notes...)
	// Items 不许为 nil：契约定死数组印成 []，界面 decode 到 null 会画出一格空的。
	if rep.Items == nil {
		rep.Items = []healthcheck.Item{}
	}
	rep.Total = len(rep.Items)
	rep.Scope = scopeNote
	rep.Line = lineOf(rep.Items)
	return rep
}

// lineOf 只报数，不报结论之外的东西。
//
// 三个数必须分开：一台装满了东西的机器上"要紧 3 条、读不到 2 条"和
// "要紧 5 条"是两句完全不同的话，合成一句"发现 5 项异常"就把该去要权限的那两条丢了。
func lineOf(items []healthcheck.Item) string {
	var warn, unread int
	for _, it := range items {
		switch it.Status {
		case healthcheck.StatusWarn:
			warn++
		case healthcheck.StatusUnread:
			unread++
		}
	}
	s := fmt.Sprintf("判了 %d 格：要紧 %d 格、读不到 %d 格", len(items), warn, unread)
	if unread > 0 {
		s += "（读不到不等于没问题）"
	}
	return s
}

// JudgeBTM 把 sfltool dumpbtm 那份常驻登记算成两格。
//
// 为什么是两格而不是一格：总数那一格永远不点灯（登记里有东西是正常的，
// 这台机器实测 173 条），客户真正要看的是"开着且放行、却连是谁签的都说不出来"那一族。
// 混成一格就会变成"173 条常驻，要紧"这种谁都没法动手的话。
func JudgeBTM(c Cmd) []healthcheck.Item {
	base := healthcheck.Item{
		Key:   "btm",
		Title: "常驻登记（BTSS）总览",
		Source: "/usr/sbin/sfltool dumpbtm（苹果那本账：谁在开机时常驻、系统放没放行）" +
			"—— 本机实测这一条要走一次系统授权（停在 AuthorizationCopyRights，屏幕上会弹密码框），" +
			"没人点就不返回；所以进这一页读的是上一次活读的那一份，活读只跟着显式那颗按钮走",
	}
	unknown := healthcheck.Item{
		Key:    "btm-unsigned",
		Title:  "开着且放行、却说不出来自哪家",
		Source: "同一份 dumpbtm：Team Identifier 与 Developer Name 两个字段都空的记录",
	}
	if c.Err != "" {
		base.Status, base.Value = healthcheck.StatusUnread, "读不到："+c.Err
		unknown.Status, unknown.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{base, unknown}
	}
	if strings.TrimSpace(c.Out) == "" {
		base.Status, base.Value = healthcheck.StatusUnread, "读不到：这一路退 0 但一个字没印（按没判处理）"
		unknown.Status, unknown.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{base, unknown}
	}
	sections, err := ParseBTM(c.Out)
	if err != nil {
		base.Status = healthcheck.StatusUnread
		base.Value = fmt.Sprintf("读不到：这份登记形状认不出（判据要更新）：%v —— 原文前 60 字 %q",
			err, first60(c.Out))
		unknown.Status, unknown.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{base, unknown}
	}
	var total, enabled, disabled, noOrigin int
	var names []string
	for _, s := range sections {
		for _, r := range s.Records {
			if r.Type == "developer" {
				continue // 那一类是厂商条目本身，不是常驻项，数进总数会把账翻倍。
			}
			total++
			if r.Enabled && r.Allowed {
				enabled++
			}
			if !r.Enabled {
				disabled++
			}
			if r.Enabled && r.Allowed && r.TeamID == "" && r.Developer == "" {
				noOrigin++
				names = append(names, firstNonEmpty(r.Name, r.Identifier))
			}
		}
	}
	if total == 0 {
		base.Status = healthcheck.StatusUnread
		base.Value = "一条常驻登记都没读到（按没判处理，不是「这台机器没有常驻项」）"
		unknown.Status, unknown.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{base, unknown}
	}
	sort.Strings(names)
	base.Status = healthcheck.StatusOK
	base.Value = fmt.Sprintf("%d 条登记（来自 %d 个 UID 段）：现在开着且放行 %d 条、已禁用 %d 条",
		total, len(sections), enabled, disabled)
	if noOrigin == 0 {
		unknown.Status = healthcheck.StatusOK
		unknown.Value = fmt.Sprintf("开着且放行的 %d 条里，说不出来自哪家的：0 条", enabled)
	} else {
		unknown.Status = healthcheck.StatusWarn
		unknown.Value = fmt.Sprintf("开着且放行的 %d 条里，%d 条说不出来自哪家（线 = 苹果那本账上 Team Identifier "+
			"与 Developer Name 至少有一个；两个都空意味着这台机器上有个常驻东西查不到是谁装的）：%s",
			enabled, noOrigin, capList(names))
		unknown.Fix = "这一页只摊开：删常驻项要在系统设置里动手，或看 B 组那一份启动项找是谁起的"
	}
	return []healthcheck.Item{base, unknown}
}

// capList 与端口那一格同一条线：最多 8 个就收口，并留"另有 N 个"。
func capList(items []string) string {
	if len(items) == 0 {
		return "无"
	}
	if len(items) <= 8 {
		return strings.Join(items, "、")
	}
	return strings.Join(items[:8], "、") + fmt.Sprintf("…另有 %d 个", len(items)-8)
}

// AppBundlesFromRecords 从常驻登记里挑出"某个 app 包"的路径。
//
// 为什么限定在 app 包：签名的单位是包，而 173 条里大部分是命令行工具、
// 智能卡驱动、输入法里的一格里 —— 逐条 assess 本机实测一家 0.06~2.9 秒，
// 173 家最坏 500 秒，远超一页 25 秒的预算。收成包就把 173 次压成十几家，
// 而"这家包是谁封的"正是那一页要答的问题。
func AppBundlesFromRecords(sections []Section) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range sections {
		for _, r := range s.Records {
			for _, cand := range []string{r.ExecPath, r.URL} {
				if p, ok := bundlePath(cand); ok && !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// bundlePath 从一条路径或 file:// URL 里取出 .app 那一段。
//
// 取的是**第一个** .app 结束的位置：本机实测 /Applications/AweSun.app/Contents/Helpers/
// AweSun_Desktop.app/… 这种一条里出现两次 .app（嵌套的 App Helper），外面那一家才是要 assess 的包。
//
// 命中之后必须跟"串尾或斜杠"：夹具里就有一条 Contents/PlugIns/IDQuickLookPreview.appex，
// 而系统里还有 .appex / .applet / .bundle 这一族 —— 只找子串会把 InDesign.appex
// 切成 InDesign.app 交去 assess，回来的那句"没有这个包"会被判成签名异常。
func bundlePath(s string) (string, bool) {
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
	}
	if !strings.HasPrefix(s, "/") {
		return "", false
	}
	const dot = ".app"
	for from := 0; ; {
		j := strings.Index(s[from:], dot)
		if j < 0 {
			return "", false
		}
		end := from + j + len(dot)
		if end == len(s) || s[end] == '/' {
			return s[:end], true
		}
		from = end // 这一处 .app 后面还接着字符（.appex、.apple…），往后找下一处
	}
}
