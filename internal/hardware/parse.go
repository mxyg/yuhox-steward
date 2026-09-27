package hardware

// 这一份全是纯函数：输入是这台机器真实抓回来的输出（testdata/），不碰 IO。
// 形状与 stats/parse.go、bootitem/parse.go 一致——解析器负责"认不出来就报错"，
// 带 IO 的那一半（audit_darwin.go）负责把错误落成 Measured=false 的 Fact。

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// reSysctlKey 只收"看起来像个 oid"的键（hw.model、machdep.cpu.brand_string）。
// sysctl 失败时会往 stderr 吐 `sysctl: unknown oid 'x'`，那行的冒号前是 "sysctl"，
// 收进 map 无害（我们只查 hw.* 这些键），但按形状挡掉更干净。
var reSysctlKey = regexp.MustCompile(`^[A-Za-z0-9_.\-]+$`)

// ParseSysctl 吃 `sysctl key1 key2 ...`（**不带 -n**）的输出，返回 oid→值。
//
// 为什么不用 -n：-n 只给值不给键，某个键被系统拿掉时（苹果换 ARM 机器上常见）
// 剩下的值会整体前移一位，"读到的值"就成了别的键的值——那是最恶劣的一种假数据。
// 带键名的输出天然错位不了：缺键就是 map 里少一项，调用方按"读不到"处理。
//
// 绝对不许退到 `sysctl -a`：本机一次 35 万行级别，会把 JSON 撑爆。
func ParseSysctl(out string) map[string]string {
	res := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		i := strings.Index(ln, ":")
		if i <= 0 {
			continue
		}
		k := strings.TrimSpace(ln[:i])
		v := strings.TrimSpace(ln[i+1:])
		if !reSysctlKey.MatchString(k) || v == "" {
			continue
		}
		res[k] = v
	}
	return res
}

var reSwVers = regexp.MustCompile(`(?m)^(ProductName|ProductVersion|BuildVersion):\s*(.*)$`)

// ParseSwVers 解析 sw_vers。缺哪个字段就在 err 里点哪个名，
// 已经读到的那部分照样返回出去——"版本读到了、build 没读到"不该整体作废。
func ParseSwVers(out string) (product, version, build string, err error) {
	for _, m := range reSwVers.FindAllStringSubmatch(out, -1) {
		v := strings.TrimSpace(m[2])
		switch m[1] {
		case "ProductName":
			product = v
		case "ProductVersion":
			version = v
		case "BuildVersion":
			build = v
		}
	}
	var missing []string
	if product == "" {
		missing = append(missing, "ProductName")
	}
	if version == "" {
		missing = append(missing, "ProductVersion")
	}
	if build == "" {
		missing = append(missing, "BuildVersion")
	}
	if len(missing) > 0 {
		if product == "" && version == "" && build == "" {
			return "", "", "", fmt.Errorf("sw_vers 的输出里一个版本字段都没认出（缺 %s，原文 %q）——系统版本读不到", strings.Join(missing, "/"), firstLine(out))
		}
		return product, version, build, fmt.Errorf("sw_vers 少了 %s", strings.Join(missing, "/"))
	}
	return product, version, build, nil
}

var (
	reUpMain = regexp.MustCompile(`up\s+(.*?),\s+\d+ user`)
	reLoad   = regexp.MustCompile(`load averages?:\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)`)
)

// ParseUptime 把 `uptime` 那一行拆成"运行了多久"和"负载三档"。
//
// 运行时长不许用「现在时刻 − boottime」自己算：那要猜时区与格式，而 uptime 已经印好了。
// 一条都没认出来就返回 error——把"读不到"印成"运行时长未知"和印成"0 天"是两件事。
func ParseUptime(out string) (upText string, load string, err error) {
	line := firstLine(out)
	if line == "" {
		return "", "", errors.New("uptime 没有任何输出——运行时长读不到（不是「刚开机」）")
	}
	if m := reUpMain.FindStringSubmatch(line); m != nil {
		upText = strings.TrimSpace(m[1])
	}
	if m := reLoad.FindStringSubmatch(line); m != nil {
		load = strings.TrimSpace(m[1] + " / " + m[2] + " / " + m[3])
	}
	if upText == "" && load == "" {
		return "", "", fmt.Errorf("uptime 的形状不认识（原文 %q），运行时长与负载都按读不到处理", line)
	}
	return upText, load, nil
}

var (
	rePowerSource = regexp.MustCompile(`drawing from\s*'(AC|Battery) Power'`)
	reSwapUsage   = regexp.MustCompile(`total\s*=\s*([\d.]+)\s*([KMG]?)\s+used\s*=\s*([\d.]+)\s*([KMG]?)`)
)

// ParsePmsetBatt 解析 `pmset -g batt`。真机形状（本机 M4 Max，见 testdata/pmset_batt.txt）：
//
//	Now drawing from 'AC Power'
//	 -InternalBattery-0 (id=7143523)	100%; charged; 0:00 remaining present: true
//
// 三种"没有"必须分开：
//
//	① 整段空输出 ⇒ err（读不到）
//	② 只有电源那一行、没有电池行 ⇒ state=BatteryStateNone，err=nil（这台就没有电池）
//	③ 有电池行但形状对不上 ⇒ err（读不到，绝不能落到 ②）
func ParsePmsetBatt(out string) (percent int, state string, timeLeft string, onAC bool, err error) {
	percent = -1
	if strings.TrimSpace(out) == "" {
		return percent, "", "", false, errors.New("pmset -g batt 一个字都没输出——电量读不到（这不是「电池 0%」）")
	}
	ps := rePowerSource.FindStringSubmatch(out)
	if ps == nil {
		return percent, "", "", false, fmt.Errorf("pmset -g batt 里没有「Now drawing from ...」这行（原文 %q），整段按读不到处理", firstLine(out))
	}
	onAC = ps[1] == "AC"

	var battLine string
	for _, ln := range strings.Split(out, "\n") {
		if t := strings.TrimSpace(ln); strings.HasPrefix(t, "-") {
			battLine = t
			break
		}
	}
	if battLine == "" || strings.Contains(out, "No batteries") || strings.Contains(out, "present: false") {
		// 桌面机（Mac mini/Studio）与电池被拔掉的机器都走这里：这是判定出来的"没有电池"。
		return percent, BatteryStateNone, "", onAC, nil
	}
	f := reBattFields.FindStringSubmatch(battLine)
	if f == nil {
		return percent, "", "", onAC, fmt.Errorf("电池那一行形状不认识（原文 %q）——电量读不到，不能当成「没有电池」", battLine)
	}
	p, e := strconv.Atoi(f[1])
	if e != nil || p < 0 || p > 100 {
		return percent, "", "", onAC, fmt.Errorf("电量百分比认不出（原文 %q）", battLine)
	}
	percent = p
	state = strings.TrimSpace(f[2])
	timeLeft = strings.TrimSpace(f[3])
	switch timeLeft {
	case "(no estimate)":
		timeLeft = "充电中，系统不给剩余时间估计"
	case "":
		timeLeft = "系统没给剩余时间"
	}
	return percent, state, timeLeft, onAC, nil
}

var reBattFields = regexp.MustCompile(`(\d+)\s*%;\s*([A-Za-z][A-Za-z ]*?);\s*(.*?)\s*(?:remaining|present:)`)

// reSchedRepeat 只用来判"输出确实是被我们认得的形状"。
var reSchedHead = regexp.MustCompile(`(?m)^Scheduled power events:`)
var reSchedEntry = regexp.MustCompile(`^\[\s*\d+\]\s+(.*\S)\s*$`)

// ParsePmsetSched 解析 `pmset -g sched`。这些条目就是 A 组「定时唤醒」的凭据：
// 用户问"机器为什么半夜自己醒"，如果这里有一条 `wake at ... by 'ToDesk_Service'`，
// 答案就不是我们猜的，是别的软件登记的。
//
// 返回 nil,nil 表示"确实一条都没有"（输出里有 no events 这句话）；
// 头部形状不对 / 整段空 ⇒ error，那是读不到，不是"没有定时唤醒"。
func ParsePmsetSched(out string) ([]string, error) {
	if strings.TrimSpace(out) == "" {
		return nil, errors.New("pmset -g sched 没有任何输出——定时唤醒读不到（不是「没有定时唤醒」）")
	}
	if !reSchedHead.MatchString(out) {
		return nil, fmt.Errorf("pmset -g sched 的输出里没有「Scheduled power events:」这一行（原文 %q），整段按读不到处理", firstLine(out))
	}
	low := strings.ToLower(out)
	if strings.Contains(low, "no scheduled events") || strings.Contains(low, "no power events") || strings.Contains(low, "no events") {
		return nil, nil
	}
	var entries []string
	var unmatched []string
	inBody := false
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if strings.HasSuffix(t, ":") && !strings.HasPrefix(t, "[") {
			inBody = true // "Scheduled power events:" / "Repeat power events:" 两段都收
			continue
		}
		if !inBody {
			continue
		}
		if m := reSchedEntry.FindStringSubmatch(t); m != nil {
			entries = append(entries, m[1])
			continue
		}
		unmatched = append(unmatched, t)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("pmset -g sched 有 %d 行内容但一条都没认出形状（首行 %q）——按读不到处理，不报「没有定时唤醒」", len(unmatched), firstLine(out))
	}
	return entries, nil
}

// 回读标记：由 audit_darwin.go 那条 awk 管道在 END 里印出来。
// 它的存在代表"管道真的跑完了"，字段里带的是判定依据（读了多少行、匹配多少条）。
// 没有这行 ⇒ 整段唤醒历史按读不到处理——这正是"以回读为凭，不以退出码为凭"。
const logMarker = "##PMSETLOGDONE"

var reLogMarker = regexp.MustCompile(logMarker + `\s+lines=(\d+)\s+matches=(\d+)\s+shown=(\d+)`)
var reWakeLine = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\s+[+-]\d{4})\s+(Wake|DarkWake)\s+(.*\S)\s*$`)
var reWakeDue = regexp.MustCompile(`due to\s+(.*?)\s+Using\s+`)

// ParsePmsetLog 解析 `pmset -g log` 的唤醒片段（本机实测整份 35 万行/74MB，
// 而且苹果的 `-t 秒数` 与事件类型过滤在 15.6 上被完全忽略——亲测三种写法输出一字不差，
// 所以只能像 audit_darwin.go 那样在管道里用 awk 截尾，解析器只吃截完的那份）。
//
// 三个返回值里的 note 是给人看的那句话，err 只在"这一趟判不出有没有"时非空。
func ParsePmsetLog(out string) (wakes []Wake, note string, err error) {
	if strings.TrimSpace(out) == "" {
		return nil, "", errors.New("pmset -g log 的抓取没有任何输出——唤醒历史读不到")
	}
	mk := reLogMarker.FindStringSubmatch(out)
	if mk == nil {
		return parseWakeLines(out), "", fmt.Errorf(
			"唤醒历史的输出里没有回读标记 %s（管道没跑完或被截断）——这一趟条数不可信，按读不到处理", logMarker)
	}
	lines, _ := strconv.Atoi(mk[1])
	matches, _ := strconv.Atoi(mk[2])
	shown, _ := strconv.Atoi(mk[3])
	wakes = parseWakeLines(out)
	if lines == 0 {
		return wakes, "", errors.New("pmset -g log 一行都没吐（电源日志 store 打不开？）——唤醒历史读不到，这不等于「这台机器没睡过」")
	}
	if matches == 0 {
		return nil, fmt.Sprintf("电源日志读了 %d 行，里面一条唤醒事件都没有：这台机器在日志留存期内没有唤醒记录（这是判定出来的「没有」，不是读不到）", lines), nil
	}
	if len(wakes) == 0 {
		return nil, fmt.Sprintf("日志里匹配到 %d 条休眠/唤醒相关行，但没有一条是唤醒事件（多为 HibernateStats 统计行）", matches), nil
	}
	note = fmt.Sprintf("日志共 %d 行，匹配 %d 条休眠/唤醒相关事件，取最近 %d 条（%s 至 %s）",
		lines, matches, shown, wakes[0].When, wakes[len(wakes)-1].When)
	if shown > len(wakes) {
		note += fmt.Sprintf("；另有 %d 条休眠统计之类的行没算进唤醒次数", shown-len(wakes))
	}
	return wakes, note, nil
}

func parseWakeLines(out string) []Wake {
	var wakes []Wake
	for _, ln := range strings.Split(out, "\n") {
		m := reWakeLine.FindStringSubmatch(strings.TrimSpace(ln))
		if m == nil {
			continue
		}
		detail := m[3]
		kind := m[2]
		if strings.Contains(detail, "to FullWake") {
			kind = "FullWake" // 从浅睡彻底醒了：屏幕会亮，用户能看见
		}
		reason := "日志里没写触发源"
		if r := reWakeDue.FindStringSubmatch(detail); r != nil {
			reason = strings.Trim(strings.TrimSpace(r[1]), "/")
		}
		wakes = append(wakes, Wake{When: m[1], Kind: kind, Reason: reason})
	}
	return wakes
}

// SummarizeWakeReasons 把唤醒事件按触发源归堆，回答"到底是谁把它弄醒的"。
// 返回按次数降序的 "源 ×次数" 串；一条都没有时返回说明而不是空串——
// 空串在界面上会被读成"没有唤醒原因"，那是假话。
func SummarizeWakeReasons(wakes []Wake) string {
	if len(wakes) == 0 {
		return "读不到（这一趟没有拿到任何唤醒事件，无从归纳触发源）"
	}
	count := map[string]int{}
	for _, w := range wakes {
		for _, part := range strings.Fields(w.Reason) {
			count[part]++
		}
	}
	type kv struct {
		k string
		n int
	}
	var list []kv
	for k, n := range count {
		list = append(list, kv{k, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].n != list[j].n {
			return list[i].n > list[j].n
		}
		return list[i].k < list[j].k
	})
	var parts []string
	for i, e := range list {
		if i >= 4 {
			parts = append(parts, fmt.Sprintf("…另有 %d 类", len(list)-4))
			break
		}
		parts = append(parts, fmt.Sprintf("%s×%d", e.k, e.n))
	}
	return strings.Join(parts, "、")
}

// ParseSwapUsage 认 `sysctl -n vm.swapusage` 那种一行（本机：
// `total = 1024.00M  used = 254.19M  free = 769.81M  (encrypted)`），
// 交回一句能直接给客户看的话。形状不认识就返回 error——
// "swap 读不到"和"swap 是 0"在头台机器上是两个完全不同的结论。
func ParseSwapUsage(out string) (string, error) {
	m := reSwapUsage.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return "", fmt.Errorf("vm.swapusage 的形状不认识（原文 %q）——虚拟内存读不到", firstLine(out))
	}
	enc := "未说明是否加密"
	if strings.Contains(out, "(encrypted)") {
		enc = "已加密"
	} else if strings.Contains(out, "(unencrypted)") {
		enc = "未加密"
	}
	return fmt.Sprintf("总 %s%s，已用 %s%s，%s",
		m[1], unitName(m[2]), m[3], unitName(m[4]), enc), nil
}

func unitName(u string) string {
	if u == "" {
		return "B"
	}
	return u + "B"
}

// ParsePmsetSettings 从 `pmset -g` 里认几项和"会不会自己醒/会不会睡着"直接相关的设置。
// 返回值一律是 map，缺键就是读不到（交给调用方），这里不填默认值。
func ParsePmsetSettings(out string) map[string]string {
	want := map[string]string{
		"hibernatemode": "休眠模式",
		"hibernatefile": "休眠镜像位置",
		"powernap":      "Power Nap（睡眠中继续干活）",
		"womp":          "网络唤醒（Wake On LAN）",
		"ttyskeepawake": "有终端连接时不睡",
		"disksleep":     "磁盘闲置多少分钟休眠",
		"SleepDisabled": "系统睡眠被禁用",
	}
	res := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Fields(strings.TrimSpace(ln))
		if len(f) < 2 {
			continue
		}
		key := strings.ToLower(f[0])
		label, ok := want[key]
		if !ok {
			continue
		}
		val := strings.TrimSpace(strings.Join(f[1:], " "))
		if val == "" {
			continue
		}
		res[key] = val + "\t" + label
	}
	return res
}

// splitKV 把 `  Key: value` 形状的输出（diskutil / system_profiler）收成有序键值对。
// 同名键会重复出现（例如多个卷都有 Capacity），所以是切片不是 map。
type kv struct{ key, val string }

func splitKVLine(ln string) (kv, bool) {
	t := strings.TrimSpace(ln)
	if t == "" || strings.HasSuffix(t, ":") {
		return kv{}, false // 结尾带冒号的是小节标题，不是键值
	}
	i := strings.Index(t, ":")
	if i <= 0 {
		return kv{}, false
	}
	k := strings.TrimSpace(t[:i])
	v := strings.TrimSpace(t[i+1:])
	if k == "" || v == "" {
		return kv{}, false
	}
	return kv{k, v}, true
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
