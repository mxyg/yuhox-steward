package bootitem

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yuhox/steward/internal/redact"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ParseLaunchctlList 解析 `launchctl list` 的输出（三列：PID / Status / Label，制表符分隔）。
//
// 三处真机形状：① PID 可能是 "-"（装着但这一趟没起）；② Status 可能是 "-"（没状态可报）、
// "0"（上次正常）、"-9"（上次被 SIGKILL 收掉）——所以 Status 留字符串，原样带到界面，
// 把它转成 int 再判 0 会把"-9 次次崩"洗成"没记录"；③ 表头之外每行恰好三个字段。
//
// 空输出 / 表头不认 / 一行都没认出来 —— 三种都返回 error，绝不返回一个空 map 让人以为
// "系统里一个常驻服务都没在跑"。
func ParseLaunchctlList(out string) (map[string]RunState, error) {
	lines := strings.Split(out, "\n")
	var body []string
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		body = append(body, ln)
	}
	if len(body) == 0 {
		return nil, errors.New("launchctl list 没有任何输出（命令没跑起来？）——这不是「没有在跑的服务」")
	}
	head := strings.Fields(body[0])
	if len(head) != 3 || head[0] != "PID" || head[1] != "Status" || head[2] != "Label" {
		return nil, fmt.Errorf("launchctl list 表头不认（拿到 %q），整份输出按读不到处理", strings.TrimSpace(body[0]))
	}
	states := map[string]RunState{}
	skipped := 0
	for _, ln := range body[1:] {
		f := strings.Fields(ln)
		if len(f) != 3 {
			skipped++
			continue
		}
		st := RunState{Status: f[1]}
		if f[0] != "-" {
			pid, err := strconv.Atoi(f[0])
			if err != nil || pid < 0 {
				skipped++
				continue
			}
			st.Pid, st.HasPid = pid, true
		}
		states[f[2]] = st
	}
	if len(states) == 0 {
		return nil, fmt.Errorf("launchctl list 认不出任何一行（%d 行形状都不对）", skipped)
	}
	return states, nil
}

// ParsePlistJSON 吃 `/usr/bin/plutil -convert json -o - <path>` 的原始 JSON。
// 不引第三方 plist 库：苹果自己转出来的 JSON 才是权威形状，我们少一套解析器就少一处说谎的地方。
//
// 契约（Scan 依赖它）：出错时返回的 Item 仍然带着 Path / Note，调用方必须把它收进清单——
// 一份读不懂的 plist 是"这里有东西，但我说不清它干什么"，不是"这里没东西"。
func ParsePlistJSON(raw []byte, path string) (Item, error) {
	it := Item{Path: path, Kind: "launchAgent", Scope: "user", Loaded: nil}
	// 只有根级 /Library/... 才是系统域：~/Library/LaunchAgents 里也含 "/Library/LaunchAgents/"
	// 这个子串，用 Contains 判会把用户自己的启动项标成系统域，进而把 Writable 关掉、
	// 把 Disable 拒掉 —— 那是把一个能改的东西说成不能改。
	if strings.HasPrefix(path, "/Library/LaunchDaemons/") {
		it.Kind, it.Scope = "launchDaemon", "system"
	} else if strings.HasPrefix(path, "/Library/LaunchAgents/") {
		it.Kind, it.Scope = "launchAgent", "system"
	}
	if strings.TrimSpace(string(raw)) == "" {
		it.Note = "plutil 没吐任何内容：这份 plist 读不到，不是它没有内容"
		return it, errors.New("plutil 输出为空")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		it.Note = fmt.Sprintf("plutil 的 JSON 解析失败（%v），下面这几格是空的", err)
		return it, err
	}
	if len(m) == 0 {
		// 本机真实样本：~/Library/LaunchAgents/com.google.keystone.agent.plist 是 <dict/>，
		// 转换成功但整份是空的。这种必须留在清单里，否则用户看到的是"这个启动项不存在"。
		it.Note = "plist 能读但内容全空（苹果安装器留下的占位文件常见），无法判定它启动什么"
		return it, errors.New("plist 内容为空 dict")
	}
	it.Label = str(m["Label"])
	// 命令行里的凭证在**这里**就换掉：这一栏要摊给人看「它到底跑什么」，
	// 而有些启动项（cloudflared 那种）把能直接接管账号的令牌写在了参数里。
	var redacted bool
	it.Program, redacted = redact.Secrets(programOf(m))
	it.RunAtLoad = boolOf(m["RunAtLoad"])
	// RunAsDaemon 出现在 LaunchAgents 目录里时，它是 root 侧守护进程的形状：Kind 说实话，
	// Scope 仍由文件所在目录决定（Scan 会按目录口径覆盖）。
	if boolOf(m["RunAsDaemon"]) {
		it.Kind = "launchDaemon"
	}
	it.Schedule = scheduleOf(m)
	var notes []string
	if boolOf(m["RunAsDaemon"]) && !strings.HasPrefix(it.Path, "/Library/LaunchDaemons/") {
		notes = append(notes, "声明了 RunAsDaemon 却不在 /Library/LaunchDaemons 下：它到底被哪一侧加载，这一趟判定不了")
	}
	var keepNote string
	it.KeepAlive, keepNote = keepAliveOf(m["KeepAlive"])
	if it.Label == "" {
		notes = append(notes, "plist 里没有 Label，launchd 可能压根不会加载它")
	}
	if it.Program == "" {
		notes = append(notes, "plist 里没有 Program/ProgramArguments，看不清它到底跑什么")
	} else if _, hasArgs := m["ProgramArguments"]; !hasArgs {
		notes = append(notes, "只声明了 Program 单键")
	}
	if redacted {
		notes = append(notes, "命令行里有凭证类参数（token / password / secret 那一类），值已隐去："+
			"这一栏给你看的是它跑什么，不是它带着哪把钥匙")
	}
	if keepNote != "" {
		notes = append(notes, keepNote)
	}
	if !it.RunAtLoad && it.Schedule != "" {
		notes = append(notes, "没写 RunAtLoad，按 launchd 默认当作不随登录启动")
	}
	it.Note = strings.Join(notes, "；")
	return it, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func boolOf(v any) bool {
	b, _ := v.(bool)
	return b
}

// programOf：ProgramArguments 优先（它是数组，拼起来才是真正执行的命令），退到 Program。
func programOf(m map[string]any) string {
	if arr, ok := m["ProgramArguments"].([]any); ok && len(arr) > 0 {
		parts := make([]string, 0, len(arr))
		for _, a := range arr {
			if s, ok := a.(string); ok {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, " ")
		}
	}
	return str(m["Program"])
}

// keepAliveOf 返回 (会不会复活, 需要如实转达的那半句话)。
// KeepAlive 写成 dict 时是"有条件复活"，只报 true 会让人以为它崩了必被拉起、或者反之。
func keepAliveOf(v any) (bool, string) {
	switch t := v.(type) {
	case nil:
		return false, ""
	case bool:
		return t, ""
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return true, "KeepAlive 是条件式的（仅 " + strings.Join(keys, "/") + " 成立时才拉起），不是无条件常驻"
	case []any:
		return true, "KeepAlive 形状是数组（少见），按常驻处理"
	default:
		return false, "KeepAlive 字段形状看不懂，按不常驻处理并保留此说明"
	}
}

// scheduleOf：StartCalendarInterval 与 StartInterval 都可能存在；两个都在就都写进摘要。
func scheduleOf(m map[string]any) string {
	var parts []string
	if v, ok := m["StartCalendarInterval"]; ok {
		if s := SummarizeSchedule(v); s != "" {
			parts = append(parts, s)
		}
	}
	if v, ok := m["StartInterval"]; ok {
		if s := SummarizeSchedule(v); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "；")
}

var cnWeekday = map[int]string{
	0: "周日", 1: "周一", 2: "周二", 3: "周三", 4: "周四", 5: "周五", 6: "周六", 7: "周日",
}

// SummarizeSchedule 把 StartCalendarInterval（dict 或 dict 数组）/ StartInterval（秒）
// 翻成人读一句话。纯函数，好拿真机 JSON 直接测。
// 认不出来的形状返回一句"形状不认识"而不是空串——空串在界面上等于"它没有调度"，那是假话。
func SummarizeSchedule(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case float64:
		return intervalText(int64(t))
	case int:
		return intervalText(int64(t))
	case int64:
		return intervalText(t)
	case []any:
		var pts []string
		for _, e := range t {
			if s := calendarText(e); s != "" {
				pts = append(pts, s)
			}
		}
		if len(pts) == 0 {
			return "StartCalendarInterval 是数组但一项都没认出来"
		}
		return strings.Join(pts, "、")
	case map[string]any:
		s := calendarText(t)
		if s == "" {
			return "StartCalendarInterval 里没认出 Hour/Minute/Weekday"
		}
		return s
	case string:
		if s := strings.TrimSpace(t); s != "" {
			return "调度值形状是字符串：" + s
		}
		return ""
	default:
		return fmt.Sprintf("调度字段形状不认识（%T）", v)
	}
}

func intervalText(sec int64) string {
	if sec <= 0 {
		return fmt.Sprintf("StartInterval=%d 秒（非正值，launchd 怎么解释未定义）", sec)
	}
	switch {
	case sec%86400 == 0:
		return "每 " + strconv.FormatInt(sec/86400, 10) + " 天跑一次"
	case sec%3600 == 0:
		return "每 " + strconv.FormatInt(sec/3600, 10) + " 小时跑一次"
	case sec%60 == 0:
		return "每 " + strconv.FormatInt(sec/60, 10) + " 分钟跑一次"
	default:
		return "每 " + strconv.FormatInt(sec, 10) + " 秒跑一次"
	}
}

// calendarText 单条 StartCalendarInterval。launchd 的省略语义是真的会放大触发范围：
// 省掉 Hour 表示"这一天的每个小时的这一分钟"，两个都省表示"这一天每分钟"。含糊不得。
func calendarText(v any) string {
	t, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	hour, hasHour := intOf(t["Hour"])
	minute, hasMinute := intOf(t["Minute"])
	day, hasDay := intOf(t["Weekday"])
	if !hasHour && !hasMinute && !hasDay {
		return ""
	}
	var b strings.Builder
	if hasDay {
		if name, known := cnWeekday[day]; known {
			b.WriteString(name)
		} else {
			b.WriteString("Weekday=" + strconv.Itoa(day))
		}
		b.WriteString(" ")
	} else {
		b.WriteString("每天 ")
	}
	switch {
	case hasHour && hasMinute:
		fmt.Fprintf(&b, "%02d:%02d", hour, minute)
	case hasHour:
		fmt.Fprintf(&b, "%d 点的每分钟", hour)
	case hasMinute:
		fmt.Fprintf(&b, "每小时第 %d 分", minute)
	default:
		b.WriteString("全天每分钟")
	}
	return b.String()
}

func intOf(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		return n, err == nil
	}
	return 0, false
}

// ParseLoginItems 解析那句 osascript 的返回：`钉钉, duet, KeepingYouAwake`。
//
// 空输出必须是 error 而不是 0 条：登录项列表为空和"System Events 没理我们 / 用户拒绝了自动化"
// 在界面上会长得一模一样，而后者才是这台机器上更常见的那一半。
// 已知形状代价：苹果用 ", " 连接，名字里真带逗号的项会被切开——所以每条都留了 Note 说明来源口径。
func ParseLoginItems(out string) ([]Item, error) {
	joined := strings.TrimSpace(out)
	if joined == "" {
		return nil, errors.New("登录项查询没有任何返回：读不到，不等于「这台机器没有登录项」")
	}
	if looksLikeAppleScriptError(joined) {
		return nil, fmt.Errorf("登录项查询返回的是错误而不是名单：%s", firstLine(joined))
	}
	var items []Item
	for _, piece := range strings.Split(joined, ",") {
		name := strings.Trim(strings.TrimSpace(piece), `"`)
		if name == "" {
			continue
		}
		it := Item{
			Kind:  "loginItem",
			Scope: "user",
			Label: name,
			// 老式登录项（System Events 口径）没有 plist，也没有 launchd 状态可言：
			// Loaded 保持 nil，Note 说清这一格为什么是空的。
			Loaded: nil,
			Note:   "来源是 System Events 的登录项名单（老式 loginwindow 口径）：读不到它的可执行路径、启动参数与是否在跑",
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("登录项输出没切出任何名字（原文 %q）", firstLine(joined))
	}
	return items, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// looksLikeAppleScriptError：osascript 失败时的句子形状。
// 中文系统上是「“System Events”遇到一个错误：…」，引号是全角的，
// 所以按错误特征词判，不拼 ASCII 引号里的应用名（那样在中文机器上永远匹配不上，
// 结果就是把"用户拒绝了我们"印成"这台机器没有登录项"）。
func looksLikeAppleScriptError(s string) bool {
	for _, m := range []string{
		"execution error", "遇到一个错误", "not authorized",
		"is not allowed", "-1743", "-600", "尚未获批准", "不允许“",
	} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

var reCronTok = regexp.MustCompile(`^[\dA-Za-z*/,\-]+$`)

// ParseCrontab 解析 `crontab -l`。
//
// 这条的诚实性全在一个字符串上：本机实测输出是 `crontab: no crontab for liuman`（还退 1），
// 它是"这个人确实一条计划任务都没有"，不是"读不到"——所以返回 nil, nil，界面可以印"没有"。
// 反过来，一条长得像任务却被我们认不出式子的行，必须原样留在清单里带 Note，
// 不许悄悄丢掉：丢掉的代价就是"看起来一条都没有"。
func ParseCrontab(out string) []Item {
	if hasNoCrontabSentinel(out) {
		return nil
	}
	var items []Item
	for _, ln := range strings.Split(out, "\n") {
		line := strings.TrimSpace(ln)
		if line == "" || strings.HasPrefix(line, "#") {
			continue // 注释与空行不是启动项，这是真的"没有"
		}
		if reEnvLine.MatchString(line) {
			continue // 环境变量行（PATH=...、MAILTO=...）：它不启动任何东西，但也不是读不到
		}
		f := strings.Fields(line)
		const daemonNote = "来源是用户 crontab；这一趟没有判定 cron 守护进程本身是否在跑"
		// cron 行里同样会写明文凭证（备份脚本最常见的就是这一种），所以三个出口都要过一遍脱敏。
		const redactNote = "；命令行里有凭证类参数（token / password / secret 那一类），值已隐去"
		if strings.HasPrefix(line, "@") && len(f) >= 2 {
			prog, red := redact.Secrets(strings.Join(f[1:], " "))
			note := daemonNote
			if red {
				note += redactNote
			}
			items = append(items, Item{
				Kind:     "cron",
				Scope:    "user",
				Label:    "cron " + f[0],
				Program:  prog,
				Schedule: specialCronText(f[0]),
				Note:     note,
			})
			continue
		}
		if len(f) >= 6 && looksLikeCron(line) {
			sched := strings.Join(f[:5], " ")
			cmdStart, note := 5, daemonNote
			if userLike(f[5]) && len(f) >= 7 {
				// 系统式 crontab 多一列用户名；用户 crontab 没有。认错了会把用户名当成命令。
				cmdStart = 6
				note = "按「五段时间式 + 用户名 " + f[5] + " + 命令」解释（系统式 crontab 形状）" + daemonNote
			}
			prog, red := redact.Secrets(strings.Join(f[cmdStart:], " "))
			if red {
				note += redactNote
			}
			items = append(items, Item{
				Kind:     "cron",
				Scope:    "user",
				Label:    "cron " + sched,
				Program:  prog,
				Schedule: sched,
				Note:     note,
			})
			continue
		}
		prog, red := redact.Secrets(line)
		tail := ""
		if red {
			tail = redactNote
		}
		items = append(items, Item{
			Kind:    "cron",
			Scope:   "user",
			Label:   "crontab 里一行认不出的内容",
			Program: prog,
			Note:    "这一行不像标准五段式或 @ 开头的 crontab 条目，原样收录：不能断定它会不会被执行" + tail,
		})
	}
	return items
}

var reEnvLine = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// hasNoCrontabSentinel 只认 crontab 自己那一行错误（形如 `crontab: no crontab for liuman`）。
// 不能整份输出里 grep 这个短语就完事：`crontab -l` 会把用户文件里的注释原样打出来，
// 一句提到 "no crontab for" 的注释会把明明存在的条目洗成「这个人没有计划任务」。
func hasNoCrontabSentinel(out string) bool {
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "crontab:") && strings.Contains(ln, "no crontab for") {
			return true
		}
	}
	return false
}

func userLike(s string) bool {
	return reUserToken.MatchString(s)
}

var reUserToken = regexp.MustCompile(`^[A-Za-z_@][A-Za-z0-9_.\-]*$`)

// looksLikeCron 只判"前三段 + 第五段像时间字段"，够把 PATH=... 这类行挡在外面。
func looksLikeCron(line string) bool {
	f := strings.Fields(line)
	if len(f) < 5 {
		return false
	}
	seenStarOrDigit := false
	for i := 0; i < 5; i++ {
		if !reCronTok.MatchString(f[i]) {
			return false
		}
		if strings.ContainsAny(f[i], "*0123456789") {
			seenStarOrDigit = true
		}
	}
	return seenStarOrDigit
}

func specialCronText(at string) string {
	switch strings.ToLower(at) {
	case "@reboot":
		return "每次开机"
	case "@yearly", "@annually":
		return "每年一次"
	case "@monthly":
		return "每月 1 日"
	case "@weekly":
		return "每周一次"
	case "@daily", "@midnight":
		return "每天一次"
	case "@hourly":
		return "每小时一次"
	default:
		return at
	}
}
