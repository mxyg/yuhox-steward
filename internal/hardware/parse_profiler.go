package hardware

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	sourceProfiler = "system_profiler"

	// MaxPeriphDevices / MaxPeriphProps 是给 JSON 兜底的闸门：
	// 一台接了扩展坞、坞上再串一串 hub 的工厂机器，SPUSBDataType 能吐出上百个节点。
	// 客户要的是"插了什么"，不是总线拓扑树——被压掉的条数必须说出来，不许默默截。
	MaxPeriphDevices = 60
	MaxPeriphProps   = 6

	// DisplayKeyPrefix 是显示器条目的键前缀，HeadlessCheck 只认这个前缀。
	// 用固定前缀而不是中文标签来找，是因为界面将来改文案不该把"有没有接屏"这个判定改坏。
	DisplayKeyPrefix = "display."
	// DisplayNoneKey / DisplayVerdictKey 是"段读到了但没列屏"与判定结论自己两条特殊键。
	// 它们都带着 display. 前缀，HeadlessCheck 必须把它们跳过：
	// 结论当证据用会形成循环（真机上第一次跑就把 display.verdict 数成了"一块在线状态读不到的屏"）。
	DisplayNoneKey    = "display.none"
	DisplayVerdictKey = "display.verdict"
)

// preferredProps 决定一个设备上先印哪几条属性（越靠前越先印）。
// 超过 MaxPeriphProps 被压掉的应当是"Series/Serial Number"这类没人看的，
// 而不是 Speed / Online 这种要用来下结论的。
var preferredProps = []string{
	"Online", "Connection Type", "Display Type", "Resolution", "Main Display",
	"Speed", "Status", "Medium Type", "Internal", "Protocol",
	"Minor Type", "Vendor Name", "Device Name", "Address",
	"Host Controller Driver", "Current Available (mA)", "Wattage (W)",
}

// SplitProfilerSections 把一次 `system_profiler SPADataType SPBDataType` 合并输出
// 按 0 缩进的根段（"Hardware:" / "Power:" / "USB:" …）切开。
//
// 为什么合并成一次调用：system_profiler 每起一次都要重建它的硬件仓库，本机实测单类型 0.1~0.4 秒、
// 冷启动能到几秒；一次问七个类型省的就是 Audit 的时间预算。
// 代价是要按段还原，所以各解析器拿到的仍是"单个类型的输出"，测试可以各用各的 fixture。
func SplitProfilerSections(out string) (map[string]string, error) {
	if strings.TrimSpace(out) == "" {
		return nil, errors.New("system_profiler 没有任何输出——这一趟所有 profiler 来源都读不到（不是「这台机器没有硬件」）")
	}
	if looksLikeProfilerError(out) {
		return nil, fmt.Errorf("system_profiler 回的是错误而不是清单：%s", firstLine(out))
	}
	secs := map[string]string{}
	var name string
	var buf strings.Builder
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t != "" && strings.HasSuffix(t, ":") && indentOf(ln) == 0 {
			if name != "" {
				secs[name] = buf.String()
			}
			name, buf = strings.TrimSuffix(t, ":"), strings.Builder{}
			continue
		}
		if name != "" {
			buf.WriteString(ln)
			buf.WriteString("\n")
		}
	}
	if name != "" {
		secs[name] = buf.String()
	}
	if len(secs) == 0 {
		return nil, fmt.Errorf("system_profiler 的输出里没有认得出任何根段（原文首行 %q）——整份按读不到处理", firstLine(out))
	}
	return secs, nil
}

// looksLikeProfilerError 挡的是"命令没跑成却退 0"这一类：输出里只有一句报错，
// 或者被截断成一份连键值形状都没有的碎纸。截断的半份清单必须当错误——
// 半份清单在界面上会被读成"这台机器只插了这几样"。
func looksLikeProfilerError(out string) bool {
	head := strings.ToLower(firstLine(out))
	for _, m := range []string{"could not", "unable to", "no such file", "command not found",
		"permission denied", "not authorized", "segmentation", "usage:", "error:"} {
		if strings.Contains(head, m) {
			return true
		}
	}
	return !strings.Contains(out, ":")
}

// ParseHardwareData 从 SPHardwareDataType 里取键值（Model Name / Chip / Memory / 序列号…）。
// 一个键都没认出来 ⇒ error。
func ParseHardwareData(out string) (map[string]string, error) {
	if strings.TrimSpace(out) == "" {
		return nil, errors.New("SPHardwareDataType 没有输出——机型概况读不到（不是「这台机器没有型号」）")
	}
	res := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		if e, ok := splitKVLine(ln); ok {
			res[e.key] = e.val
		}
	}
	if len(res) == 0 {
		return nil, fmt.Errorf("SPHardwareDataType 里没认出任何一条键值（原文首行 %q）——按读不到处理", firstLine(out))
	}
	return res, nil
}

var (
	reCycleCount = regexp.MustCompile(`(?m)^\s*Cycle Count:\s*(\d+)\s*$`)
	reCondition  = regexp.MustCompile(`(?m)^\s*Condition:\s*(\S.*?)\s*$`)
	reMaxCap     = regexp.MustCompile(`(?m)^\s*Maximum Capacity:\s*(\d+)\s*%\s*$`)
	reCharging   = regexp.MustCompile(`(?m)^\s*Charging:\s*(Yes|No)\s*$`)
	reFullyChged = regexp.MustCompile(`(?m)^\s*Fully Charged:\s*(Yes|No)\s*$`)
	reSoc        = regexp.MustCompile(`(?m)^\s*State of Charge \(%\):\s*(\d+)\s*$`)
)

// ErrNoBattery 表示来源跑成功了、而苹果明确告诉我们这台机器没有电池。
// 调用方必须用 errors.Is 分诊：这条不是"读不到"，是"这台就没有"（Mac mini/Studio 常态）。
var ErrNoBattery = errors.New("这台机器没有电池（SPPowerDataType 里没有 Battery Information 段）")

// ParsePowerData 解析 SPPowerDataType 的健康三件套：循环次数、状况、最大容量百分比。
//
// 这一格是客户最愿意付钱的地方，所以宁可报错也不给近似值：三项缺任何一项，
// measured=false 且 err 点名缺哪几项——把"只读到 Condition: Normal"印成"电池健康：正常"
// 就是那句禁止说的假话（0% 与"没读到"长得很像）。
func ParsePowerData(out string) (cycleCount int, condition string, maxPct int, measured bool, err error) {
	cycleCount, maxPct = -1, -1
	if strings.TrimSpace(out) == "" {
		return cycleCount, "", maxPct, false, errors.New("SPPowerDataType 没有任何输出——电池健康读不到（不是「电池没问题」）")
	}
	if looksLikeProfilerError(out) {
		return cycleCount, "", maxPct, false, fmt.Errorf("SPPowerDataType 回的不是清单：%s", firstLine(out))
	}
	if !strings.Contains(out, "Battery Information") && !strings.Contains(out, "Health Information") {
		return cycleCount, BatteryStateNone, maxPct, false, ErrNoBattery
	}
	if m := reCycleCount.FindStringSubmatch(out); m != nil {
		cycleCount, _ = strconv.Atoi(m[1])
	}
	if m := reCondition.FindStringSubmatch(out); m != nil {
		condition = m[1]
	}
	if m := reMaxCap.FindStringSubmatch(out); m != nil {
		maxPct, _ = strconv.Atoi(m[1])
	}
	var missing []string
	if cycleCount < 0 {
		missing = append(missing, "Cycle Count")
	}
	if condition == "" {
		missing = append(missing, "Condition")
	}
	if maxPct < 0 {
		missing = append(missing, "Maximum Capacity")
	}
	if len(missing) > 0 {
		return cycleCount, condition, maxPct, false,
			fmt.Errorf("电池健康少了 %s（苹果这份输出里没给）——缺的那几格按读不到处理，不拿 0 顶上", strings.Join(missing, "/"))
	}
	return cycleCount, condition, maxPct, true, nil
}

// ParseChargeInfo 取充电状态：现在在不在充、是不是已充满、系统给的电量百分比。
//
// "插着电 + Charging: No + Fully Charged: Yes" 正是 macOS 的充电管理在起作用
// （为寿命停在 100%/80% 不再进电）。客户问的「24 小时插电会不会把电池充坏」
// 就靠这一格回答，所以它单独成一个函数，不塞进健康三件套里凑数。
func ParseChargeInfo(out string) (charging bool, fullyCharged bool, statePct int, err error) {
	statePct = -1
	if strings.TrimSpace(out) == "" {
		return false, false, statePct, errors.New("SPPowerDataType 没有任何输出——充电状态读不到")
	}
	if !strings.Contains(out, "Charge Information") {
		if !strings.Contains(out, "Battery Information") {
			return false, false, statePct, ErrNoBattery
		}
		return false, false, statePct, errors.New("SPPowerDataType 里没有 Charge Information 这一段——充电状态读不到，不是「没在充电」")
	}
	cm := reCharging.FindStringSubmatch(out)
	fm := reFullyChged.FindStringSubmatch(out)
	if cm == nil || fm == nil {
		return false, false, statePct, errors.New("充电状态里的 Charging / Fully Charged 两行认不出——按读不到处理")
	}
	charging, fullyCharged = cm[1] == "Yes", fm[1] == "Yes"
	if m := reSoc.FindStringSubmatch(out); m != nil {
		statePct, _ = strconv.Atoi(m[1])
	}
	return charging, fullyCharged, statePct, nil
}

// pnode 是设备树里的一个节点：它的缩进、名字、从根段下来的路径、挂在它名下的键值。
type pnode struct {
	indent   int
	name     string
	path     []string
	props    [][2]string
	children int
}

// parseProfilerNodes 按缩进走一遍树。
//
// 不写死"第几层是设备"：USB 的总线在 4 空格，蓝牙的控制器在 6 空格，显示器的屏在 8 空格，
// 苹果这四处形状各不相同，写死任一层号都会在另外三个上出错。
func parseProfilerNodes(out string) []pnode {
	var nodes []pnode
	var stack []int // nodes 下标栈，缩进严格递增
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || !strings.Contains(t, ":") {
			continue
		}
		i := indentOf(ln)
		if i == 0 {
			continue // 根段名（USB:、Graphics/Displays:）不是设备
		}
		for len(stack) > 0 && nodes[stack[len(stack)-1]].indent >= i {
			stack = stack[:len(stack)-1]
		}
		if strings.HasSuffix(t, ":") {
			path := make([]string, 0, len(stack)+1)
			for _, si := range stack {
				path = append(path, nodes[si].name)
			}
			name := strings.TrimSuffix(t, ":")
			path = append(path, name)
			if len(stack) > 0 {
				nodes[stack[len(stack)-1]].children++
			}
			nodes = append(nodes, pnode{indent: i, name: name, path: path})
			stack = append(stack, len(nodes)-1)
			continue
		}
		e, ok := splitKVLine(ln)
		if !ok || len(stack) == 0 {
			continue
		}
		cur := stack[len(stack)-1]
		nodes[cur].props = append(nodes[cur].props, [2]string{e.key, e.val})
	}
	return nodes
}

// ParseSystemProfiler 把一段 system_profiler 的树状输出摊平成设备清单。
// 只要"名字 + 属于哪一类 + 几条属性"，不要整棵树。
//
// 一个节点都没认出来 ⇒ error："输出是空的/被截断/命令没跑"和"这台机器什么都没插"
// 是两件事，后者由 ParseSystemProfilerTrunc 里的 display.none / 真实空总线形状来表达。
func ParseSystemProfiler(out string) (devices []Fact, err error) {
	devices, _, err = ParseSystemProfilerTrunc(out)
	return devices, err
}

// ParseSystemProfilerTrunc 多回一个"被闸门压掉多少台设备"，Audit 要把它印出来。
func ParseSystemProfilerTrunc(out string) (devices []Fact, truncated int, err error) {
	if strings.TrimSpace(out) == "" {
		return nil, 0, errors.New("system_profiler 外设那几段没有任何输出——外设清单读不到（不是「这台机器没插东西」）")
	}
	if looksLikeProfilerError(out) {
		return nil, 0, fmt.Errorf("system_profiler 外设段回的是错误而不是清单：%s", firstLine(out))
	}
	category := profilerCategory(out)
	nodes := parseProfilerNodes(out)
	seen := map[string]int{}
	for _, n := range nodes {
		if len(n.props) == 0 {
			continue // 分组标题（Not Connected / Displays）或纯叶子：设备在它下面，不在这里
		}
		if len(devices) >= MaxPeriphDevices {
			truncated++
			continue
		}
		key := deviceKey(category, n)
		if seen[key]++; seen[key] > 1 {
			key = fmt.Sprintf("%s-%d", key, seen[key])
		}
		devices = append(devices, Fact{
			Key:      key,
			Label:    category + "：" + strings.Join(n.path, " › "),
			Value:    compactProps(n.props),
			Measured: true,
			Source:   sourceProfiler,
		})
	}
	devices = appendDisplayNone(devices, out)
	if len(devices) == 0 {
		return nil, truncated, fmt.Errorf(
			"system_profiler 的外设段里一个设备节点都没认出来（原文首行 %q）——按读不到处理，不报「没插任何外设」", firstLine(out))
	}
	return devices, truncated, nil
}

// appendDisplayNone 补一条"这段读到了、确实没接屏幕"的证据。
//
// 没有这条，无头机器（Mac mini 接不了屏）的外设清单里就没有 display.* 条目，
// HeadlessCheck 只能回"读不到"——而这里我们其实读到了"没有"。
func appendDisplayNone(devices []Fact, out string) []Fact {
	if !strings.Contains(out, "Graphics/Displays") && !strings.Contains(out, "Displays:") {
		return devices
	}
	for _, f := range devices {
		if strings.HasPrefix(f.Key, DisplayKeyPrefix) && f.Key != DisplayNoneKey {
			return devices
		}
	}
	return append(devices, Fact{
		Key:      DisplayNoneKey,
		Label:    "显示器",
		Value:    "显卡段读到了，下面没列出任何显示器",
		Measured: true,
		Source:   sourceProfiler,
		Note:     "这是判定出来的「没接屏幕」，不是读不到（Mac mini / 头台机常见形状）",
	})
}

// deviceKey 给设备一条稳定的键。显示器单独走前缀：无头判定要精确地只捞它们。
func deviceKey(category string, n pnode) string {
	for i, p := range n.path {
		if strings.EqualFold(p, "Displays") && i+1 < len(n.path) {
			return DisplayKeyPrefix + slug(strings.Join(n.path[i+1:], "-"))
		}
	}
	return "dev." + slug(category) + "." + slug(strings.Join(n.path, "."))
}

// compactProps 把属性压成 "K=V；K=V"。
// 排序按 preferredProps 先来，保证 Speed / Online 这类要用来下结论的字段不会被闸门挤掉。
func compactProps(props [][2]string) string {
	ordered := make([][2]string, len(props))
	copy(ordered, props)
	rank := func(k string) int {
		for i, p := range preferredProps {
			if strings.EqualFold(p, k) {
				return i
			}
		}
		return len(preferredProps)
	}
	sort.SliceStable(ordered, func(i, j int) bool { return rank(ordered[i][0]) < rank(ordered[j][0]) })
	if len(ordered) > MaxPeriphProps {
		omitted := len(ordered) - MaxPeriphProps
		ordered = ordered[:MaxPeriphProps]
		parts := make([]string, 0, len(ordered)+1)
		for _, p := range ordered {
			parts = append(parts, p[0]+"="+p[1])
		}
		return strings.Join(parts, "；") + fmt.Sprintf("；（另有 %d 条属性没列，界面按外设名查完整树请用系统信息）", omitted)
	}
	parts := make([]string, 0, len(ordered))
	for _, p := range ordered {
		parts = append(parts, p[0]+"="+p[1])
	}
	return strings.Join(parts, "；")
}

// PropValue 从 compactProps 那种 "K=V；K=V" 串里取一个键的值（大小写不敏感）。
// 导出是给界面/测试复核用的：界面自己不再拆字符串时，可以走这里。
func PropValue(compact, key string) string {
	for _, piece := range strings.Split(compact, "；") {
		i := strings.Index(piece, "=")
		if i <= 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(piece[:i]), key) {
			return strings.TrimSpace(piece[i+1:])
		}
	}
	return ""
}

// HeadlessCheck 回答产品里那一行："这台机器现在到底有没有接显示器"。
//
// 语义要说清，否则这一格最容易说谎：
//   - displayConnected = 有没有任何一块"在线"的屏（内置 LCD 也算——笔记本合盖头台跑时它不在线）
//   - evidence 里必须分开讲内置和外接，并且把读不到的部分写成"读不到（原因）"
//
// 外设清单里一条 display.* 都没有 ⇒ 判定不了（读不到），绝不返回"没接"。
func HeadlessCheck(periphs []Fact) (displayConnected bool, evidence string) {
	var online, offline, unknown, names []string
	var external, internal int
	var none *Fact
	for i := range periphs {
		f := periphs[i]
		if !strings.HasPrefix(f.Key, DisplayKeyPrefix) {
			continue
		}
		if f.Key == DisplayVerdictKey {
			continue // 结论不是证据：把 verdict 数进来就成了自己喂自己
		}
		if f.Key == DisplayNoneKey {
			if f.Measured {
				cp := f
				none = &cp
			}
			continue
		}
		name := strings.TrimPrefix(f.Key, DisplayKeyPrefix)
		if !f.Measured {
			unknown = append(unknown, name)
			continue
		}
		names = append(names, name)
		switch strings.ToLower(PropValue(f.Value, "Online")) {
		case "yes":
			online = append(online, describeDisplay(f))
			if strings.EqualFold(PropValue(f.Value, "Connection Type"), "Internal") {
				internal++
			} else {
				external++
			}
		case "no":
			offline = append(offline, name)
		default:
			unknown = append(unknown, name+"（苹果这份输出里没有 Online 这一行，在线状态判不了）")
		}
	}
	displayConnected = len(online) > 0
	switch {
	case len(names) == 0 && none != nil:
		return false, "没接显示器（" + none.Value + "，" + none.Note + "）"
	case len(names) == 0 && len(unknown) == 0:
		return false, unreadNote("外设清单里没有任何显示器条目：system_profiler 的 SPDisplaysDataType 那一段没回来") +
			"——判不出有没有接屏幕，这不等于「没接」"
	case len(online) == 0 && len(unknown) > 0 && len(offline) == 0:
		return false, unreadNote("显示器列出来了但 Online 状态读不到：" + strings.Join(unknown, "、"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "接着 %d 块屏（内置 %d、外接 %d）：%s", len(online), internal, external, strings.Join(online, "、"))
	if external == 0 {
		b.WriteString("；没看到外接显示器")
	}
	if len(offline) > 0 {
		fmt.Fprintf(&b, "；另有 %d 块列出但未在线：%s", len(offline), strings.Join(offline, "、"))
	}
	if len(unknown) > 0 {
		fmt.Fprintf(&b, "；%d 块屏的在线状态读不到：%s", len(unknown), strings.Join(unknown, "、"))
	}
	return displayConnected, b.String()
}

// describeDisplay 把一块屏压成给客户看的一小串。
func describeDisplay(f Fact) string {
	name := strings.TrimPrefix(f.Key, DisplayKeyPrefix)
	kind := "外接"
	if strings.EqualFold(PropValue(f.Value, "Connection Type"), "Internal") {
		kind = "内置"
	}
	res := PropValue(f.Value, "Resolution")
	if res == "" {
		res = "分辨率没给"
	}
	dt := PropValue(f.Value, "Display Type")
	if dt != "" {
		res = dt + " / " + res
	}
	main := ""
	if strings.EqualFold(PropValue(f.Value, "Main Display"), "Yes") {
		main = "，主显"
	}
	return fmt.Sprintf("%s(%s,%s%s)", name, kind, res, main)
}

// profilerCategory 从根段名推这一段的类别名（"USB" / "Bluetooth" / "Graphics/Displays"）。
func profilerCategory(out string) string {
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t != "" && strings.HasSuffix(t, ":") && indentOf(ln) == 0 {
			return strings.TrimSuffix(t, ":")
		}
	}
	return "外设"
}

// profilerHeadIndent 返回"设备标题"那一层的缩进（第一处 >0 的标题行）。
// 认不出来（一段里没有任何标题）时返回 error，让调用方去区分"确实空"和"读不到"。
func profilerHeadIndent(out string) (int, error) {
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t != "" && strings.HasSuffix(t, ":") {
			if i := indentOf(ln); i > 0 {
				return i, nil
			}
		}
	}
	return 0, errors.New("输出里没有设备标题行")
}
