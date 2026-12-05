package healthcheck

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/stats"
	"github.com/yuhox/steward/internal/sysinfo"
)

// 判据里的每一条线。
//
// 这些数字全是**我们自己定的**，不是苹果给的（苹果只在内存那一格给了
// "系统整体空闲内存百分比"这个量，线还是我们画的）。所以每条文案都必须把线
// 与数一起印出去：一个没有线的"磁盘紧张"只是形容词，客户无从复核，
// 我们也无从在换机器之后判断这条线还成不成立。
const (
	memFreePctWarn   = 20       // memory_pressure 的空闲百分比低于这个数判紧
	swapUsedPctWarn  = 50       // 交换分区用到一半以上：内存已经装不下了
	diskFreePctWarn  = 5        // 剩余不足整盘的 5%
	diskFreeMinBytes = 10 << 30 // 或不足 10 GiB（大盘只看比例会漏，小盘只看比例会吵）
	bootItemWarn     = 12       // 用户域常驻条目数
	leakMinPoints    = 6        // 泄漏趋势：同一家进程至少要几个点
	leakMinSpan      = 4 * time.Hour
	leakGrowthPct    = 25  // 相对涨幅（%）
	leakGrowthAbsPct = 3.0 // 绝对涨幅（内存百分点）：0.2%→1.2% 那种不算

	// 高负载归因那条线的口径，三个数都要印到文案里：
	//   - 一拍算「高负载」的线是 CPU 总利用率 ≥ 90%（与 stats.LoadCPUWarnPct 同源）；
	//   - 最近 3 小时里 ≥25% 的拍在 90% 以上判要紧 —— 偶尔一拍 100% 是谁都有的，
	//     "把机器按住"指的是成片的时间；
	//   - 依据要有底线：有效拍不足 12、或首尾采样覆盖不到窗口的 25%，判读不到。
	//     覆盖率那条专抓"机器新装/守护刚起"：占空比再吓人，也代表不了最近三小时。
	loadCPUPctWarn  = stats.LoadCPUWarnPct
	loadRatioWarn   = 25
	loadMinPoints   = 12
	loadMinCoverage = 25.0
)

// highLoadWindow 是高负载归因往外看的窗口。泄漏趋势看 24 小时（慢变量），
// 高负载看 3 小时（"卡了三小时"这种投诉的量级）——两条判据各看各的量级，不共窗口。
const highLoadWindow = 3 * time.Hour

// 来源。每一格都要印到界面上：客户有权知道"8.6%"是 statfs 给的还是我们算的。
const (
	srcMem     = "memory_pressure（苹果的系统整体空闲内存百分比）"
	srcSwap    = "sysctl -n vm.swapusage"
	srcDisk    = "statfs 根卷（与 stats 同一趟）"
	srcBoot    = "launchctl list + ~/Library/LaunchAgents 实扫"
	srcThermal = "pmset -g therm"
	srcResid   = "ps 全表 + 我们自己的进程台账"
	srcLeak    = "~/Library/Application Support/com.yuhox.steward/samples（常驻服务的采样历史）"
	srcLoad    = "samples 日分片（常驻服务约 30 秒一条的采样历史，最近 3 小时窗口聚合）"
)

func gib(n uint64) string { return fmt.Sprintf("%.1f GiB", float64(n)/float64(1<<30)) }

func pctOf(part, whole uint64) float64 { return float64(part) * 100 / float64(whole) }

// unreadOf 把"这一条没判成"写成人话。原因必须带进来：
// 界面只说"读不到"，用户就只会当成软件坏了。
func unreadOf(it Item, why string) Item {
	it.Status = StatusUnread
	it.Value = "读不到：" + why
	return it
}

// MemoryRule 判内存压力。freePct<0 是上游"读不到"的记号（与 procs 同一口径），
// 0 是真读到的 0 —— 两者绝不能合并，否则命令挂了的机器会印出"内存耗尽"。
func MemoryRule(freePct int, errText string) Item {
	it := Item{Key: "mem_pressure", Title: "内存压力", Source: srcMem}
	switch {
	case errText != "":
		return unreadOf(it, errText)
	case freePct < 0:
		return unreadOf(it, "memory_pressure 没给出百分比")
	}
	it.Value = fmt.Sprintf("系统整体空闲内存 %d%%（线：低于 %d%% 判紧）", freePct, memFreePctWarn)
	if freePct < memFreePctWarn {
		it.Status = StatusWarn
		it.Fix = "去 B 组「谁在烧」按内存排，退掉最占的那几家"
		it.Group = "B"
		return it
	}
	it.Status = StatusOK
	return it
}

// SwapRule 判交换分区。总量为 0 而用量也为 0 是正常状态（内存够用、系统还没开交换），
// 总量为 0 而用量不为 0 则是数不自洽 —— 后者按读不到处理，不能算成 100%。
func SwapRule(total, used uint64, errText string) Item {
	it := Item{Key: "swap", Title: "交换分区", Source: srcSwap}
	switch {
	case errText != "":
		return unreadOf(it, errText)
	case total == 0 && used == 0:
		it.Status = StatusOK
		it.Value = "系统还没开出交换分区（内存够用，正常）"
		return it
	case total == 0:
		return unreadOf(it, fmt.Sprintf("vm.swapusage 给了用量 %s 却没给总量，这条不判", gib(used)))
	}
	p := pctOf(used, total)
	it.Value = fmt.Sprintf("已用 %s / %s（%.1f%%；线：用到 %d%% 判紧）", gib(used), gib(total), p, swapUsedPctWarn)
	if p >= swapUsedPctWarn {
		it.Status = StatusWarn
		it.Fix = "去 B 组退掉最占内存的应用：交换分区写到 SSD 上，是内存不够时的兜底，不是常态"
		it.Group = "B"
		return it
	}
	it.Status = StatusOK
	return it
}

func DiskRule(total, free uint64, errText string) Item {
	it := Item{Key: "disk", Title: "磁盘剩余空间", Source: srcDisk}
	switch {
	case errText != "":
		return unreadOf(it, errText)
	case total == 0:
		return unreadOf(it, "根卷总量读到 0，分母不能用")
	case free > total:
		return unreadOf(it, fmt.Sprintf("剩余 %s 比总量 %s 还大，这一趟的数不自洽", gib(free), gib(total)))
	}
	p := pctOf(free, total)
	it.Value = fmt.Sprintf("剩 %s / %s（%.1f%%；线：不足 %d%% 或不足 %s 判紧）",
		gib(free), gib(total), p, diskFreePctWarn, gib(diskFreeMinBytes))
	if p < diskFreePctWarn || free < diskFreeMinBytes {
		it.Status = StatusWarn
		it.Fix = "去 C 组「空间与垃圾」：编目里标了「可移到废纸篓」的那几条一次移掉"
		it.Group = "C"
		return it
	}
	it.Status = StatusOK
	return it
}

// BootRule 数的是**用户域里 plist 写着"开机自己起来"**的那几条。
//
// 三条口径都是为了让这个数可复核：
//   - 只数用户域：系统域那几十条我们改不动，把它们混进来只会让每条机器都"爆表"；
//   - 按 plist 的 RunAtLoad / KeepAlive 数，不按 launchctl 的"此刻在不在跑"：
//     launchctl 挂掉时后者全是未知，而"装了多少常驻"这件事 plist 自己就说清了；
//   - gaps 是这一趟没读全的来源（某个目录列不出来、登录项问不成）。有 gap 又一条
//     用户域都没数到，那条结论就只能判 unread —— 否则就是把"没看见"报成"没有"。
func BootRule(items []bootitem.Item, gaps []string, errText string) Item {
	it := Item{Key: "boot_items", Title: "常驻启动项", Source: srcBoot}
	if errText != "" {
		return unreadOf(it, errText)
	}
	var resident, running, unknown, systemScope int
	for _, b := range items {
		if b.Scope != "user" {
			if b.Scope == "system" {
				systemScope++
			}
			continue
		}
		if !b.RunAtLoad && !b.KeepAlive {
			continue
		}
		resident++
		if b.Loaded == nil {
			unknown++
		} else if *b.Loaded {
			running++
		}
	}
	if resident == 0 && len(gaps) > 0 {
		return unreadOf(it, fmt.Sprintf("用户域一条常驻都没数到，而这一趟有 %d 处来源没读全（%s）——按读不到处理",
			len(gaps), strings.Join(gaps, "；")))
	}
	it.Value = fmt.Sprintf("用户域里 %d 条 plist 写着开机自己起（线：%d 条以上判多），其中此刻在跑 %d 条；系统域 %d 条不计（改不动，也不拿它吓人）",
		resident, bootItemWarn, running, systemScope)
	if unknown > 0 {
		it.Value += fmt.Sprintf("；另有 %d 条查不到在不在跑（launchctl 那一路没答），仍按 plist 计入", unknown)
	}
	if len(gaps) > 0 {
		it.Value += fmt.Sprintf("；这一趟还有 %d 处来源没读全：%s", len(gaps), strings.Join(gaps, "；"))
	}
	if resident >= bootItemWarn {
		it.Status = StatusWarn
		it.Fix = "去 B 组「启动项」，从不认识的那条开始停：停掉的都还能一键开回来"
		it.Group = "B"
		return it
	}
	it.Status = StatusOK
	return it
}

// ThermalRule 判热告警。判定本身交给 sysinfo.Thermal，这里只补它说不出的那两件事：
// 空输出（读不到）与形状不对（也读不到）——与硬件审计那一格同一口径，两处不许各说一套。
func ThermalRule(raw, errText string) Item {
	it := Item{Key: "thermal", Title: "系统热告警", Source: srcThermal}
	if errText != "" {
		return unreadOf(it, errText)
	}
	trimmed := strings.TrimSpace(raw)
	warned, _ := sysinfo.Thermal(raw)
	switch {
	case trimmed == "":
		return unreadOf(it, "pmset -g therm 一个字都没输出——这一条读不到，不是「没有过热告警」")
	case warned:
		it.Status = StatusWarn
		it.Value = "苹果记下了过热告警（原话：" + firstLine(raw) + "）"
		it.Fix = "先降负载：去 B 组按 CPU 排，退掉最占的那几家。散热压不住时，减负载比任何设置都管用"
		it.Group = "B"
		return it
	case strings.Contains(strings.ToLower(raw), "no thermal warning level has been recorded"):
		it.Status = StatusOK
		it.Value = "没有过热告警记录（pmset -g therm 原话：No thermal warning level has been recorded）"
		return it
	default:
		return unreadOf(it, "pmset -g therm 的回话对不上苹果那三行 Note（原话「"+firstLine(raw)+"」）")
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// ResidualRule 判"我们标过号、现在还赖着不走"的进程。
//
// registered==0 走 unread 而不是 ok：台账空着时这一条看不见任何东西，
// 报"没有残留"就是把工具的 0 当成机器的 0。
func ResidualRule(registered, residual int, errText string) Item {
	it := Item{Key: "residual", Title: "残留进程", Source: srcResid}
	switch {
	case errText != "":
		return unreadOf(it, errText)
	case registered == 0:
		it.Status = StatusUnread
		it.Value = "还没标记过任何进程（台账是空的），这一条无从判起 —— 在 B 组退过应用之后它就有的判了"
		return it
	}
	it.Value = fmt.Sprintf("台账里标过 %d 个进程，其中 %d 个现在还在（线：有残留就报）", registered, residual)
	if residual > 0 {
		it.Status = StatusWarn
		it.Fix = "去 B 组看那几条是不是真在干活，确认了再一键回收"
		it.Group = "B"
		return it
	}
	it.Status = StatusOK
	return it
}

// LeakRule 判内存泄漏趋势：同一家进程在采样历史里内存占比一路往上。
//
// 用的是 ps 的 %mem（采样历史里就存了这个），不是绝对字节：同一台机器上分母一致，
// 跨机器不可比，所以文案里把"按 %mem"说明白。点数与跨度不够就判读不到 ——
// 三个点连不成线，硬连一条出来等于把噪声说成趋势。
func LeakRule(samples []stats.Stats, errText string) Item {
	it := Item{Key: "leak_trend", Title: "内存泄漏趋势", Source: srcLeak}
	if errText != "" {
		return unreadOf(it, errText)
	}
	type series struct {
		at   []time.Time
		pcts []float64
	}
	byComm := map[string]*series{}
	var order []string
	for _, s := range samples {
		ts, err := time.Parse(time.RFC3339, s.GeneratedAt)
		if err != nil {
			continue
		}
		for _, p := range s.Procs {
			if p.Comm == "" {
				continue
			}
			se, ok := byComm[p.Comm]
			if !ok {
				se = &series{}
				byComm[p.Comm] = se
				order = append(order, p.Comm)
			}
			se.at = append(se.at, ts)
			se.pcts = append(se.pcts, p.MemPct)
		}
	}
	if len(samples) < 2 || len(order) == 0 {
		return unreadOf(it, fmt.Sprintf("采样历史只有 %d 个点，连不成线（要同一家 %d 个点、跨 %d 小时才判）",
			len(samples), leakMinPoints, int(leakMinSpan.Hours())))
	}
	sort.Strings(order)

	var bestComm, bestNote string
	var bestDelta float64
	// judged 记的是"有几家凑够了判趋势所需的点与跨度"。0 家与"有 N 家但都没涨"
	// 是两种下场：前者是依据不够（unread），后者是判过了、答案是没问题（ok）。
	// 把它们并成一句"凑不出线"，机器上真有历史时界面就永远是"读不到"，
	// 而那恰恰是这条规则最该出声的时候。
	var judged int
	var flatNote string
	var flatDelta float64
	for _, comm := range order {
		se := byComm[comm]
		n := len(se.pcts)
		if n < leakMinPoints {
			continue
		}
		span := se.at[n-1].Sub(se.at[0])
		if span < leakMinSpan {
			continue
		}
		judged++
		k := n / 3
		if k < 1 {
			k = 1
		}
		from := mean(se.pcts[:k])
		to := mean(se.pcts[n-k:])
		delta := to - from
		if delta > flatDelta || flatNote == "" {
			flatDelta = delta
			flatNote = fmt.Sprintf("最大的一家是 %s：%.1f%% → %.1f%%（跨 %d 小时、%d 个点）",
				comm, from, to, int(span.Hours()), n)
		}
		if delta < leakGrowthAbsPct || (from > 0 && delta*100/from < leakGrowthPct) {
			continue
		}
		if delta > bestDelta {
			bestComm, bestDelta = comm, delta
			bestNote = fmt.Sprintf("%s 在这段采样里内存占比从 %.1f%% 涨到 %.1f%%（跨 %d 小时、%d 个点）",
				comm, from, to, int(span.Hours()), n)
		}
	}
	if bestComm == "" {
		if judged == 0 {
			return unreadOf(it, fmt.Sprintf("凑不出一条够长的线（%d 家进程进过 top，要同一家 %d 个点、跨 %d 小时才判）",
				len(order), leakMinPoints, int(leakMinSpan.Hours())))
		}
		it.Status = StatusOK
		it.Value = fmt.Sprintf("判过 %d 家进程的内存占比，没有一家在涨。%s（线：涨 ≥%.0f 个百分点且 ≥%d%%）",
			judged, flatNote, leakGrowthAbsPct, leakGrowthPct)
		return it
	}
	it.Value = bestNote + fmt.Sprintf("（线：涨 ≥%.0f 个百分点且 ≥%d%%）", leakGrowthAbsPct, leakGrowthPct)
	it.Status = StatusWarn
	it.Fix = "去 B 组盯这一家的内存：确认是涨不是波动之后，退掉它再看还剩多少"
	it.Group = "B"
	return it
}

// HighLoadRule 判高负载归因：最近 3 小时里有多大比例的时间 CPU 被压在 90% 以上，
// 最长那段是谁压的。这一条答的是 F 组还欠的那半句 —— "是谁把这机器按住 90% 三小时"。
//
// 判过的两种下场都把数与线一起印：占比、分母（有效拍数）、段起止与段内排行。
// 读不到的三种理由分开说：没有采样历史（没装常驻服务）、有效拍太少、
// 采样覆盖不到窗口（机器新装/守护中断）——三种原因用户要能分清，界面只搬原话。
// 缺口只补一句"有几处读不到"，绝不为缺口编一个低的占比。
func HighLoadRule(agg *stats.WindowLoad, errText string) Item {
	it := Item{Key: "high_load", Title: "高负载归因", Source: srcLoad}
	if errText != "" {
		return unreadOf(it, errText)
	}
	if agg.CPUPoints < loadMinPoints {
		return unreadOf(it, fmt.Sprintf("最近 %s 的采样里只有 %d 拍带 CPU 读数（要 ≥%d 拍才判）——采样历史太少，多半是刚装上",
			durCN(agg.Window), agg.CPUPoints, loadMinPoints))
	}
	if agg.Coverage < loadMinCoverage {
		return unreadOf(it, fmt.Sprintf("采样只覆盖了最近 %s 的 %.0f%%（线：≥%.0f%% 才判）——守护没跑满这一窗，读数代表不了整段时间",
			durCN(agg.Window), agg.Coverage, loadMinCoverage))
	}
	ratio := fmt.Sprintf("%.0f%%", agg.HighRatio)
	it.Value = fmt.Sprintf("最近 %s 里 %s 的时间 CPU≥%.0f%%（%d 拍高负载 / %d 拍有效读数；线：≥%d%% 判要紧）",
		durCN(agg.Window), ratio, loadCPUPctWarn, agg.HighPoints, agg.CPUPoints, loadRatioWarn)
	if agg.Longest != nil {
		seg := agg.Longest
		it.Value += fmt.Sprintf("；最长一段 %s（%s 起、%s 止、%d 拍），段内排行：",
			durCN(segDur(seg)), clockOf(seg.Start), clockOf(seg.End), seg.Points)
		it.Value += rankLine(seg.Apps, 3)
	}
	if len(agg.Gaps) > 0 {
		it.Value += fmt.Sprintf("；另有 %d 处采样缺口（最长 %s），缺口不补数、不计入占比", len(agg.Gaps), durCN(longestGap(agg.Gaps)))
	}
	if agg.HighRatio >= float64(loadRatioWarn) {
		it.Status = StatusWarn
		it.Fix = "去 B 组按 CPU 排：段内排行第一的那家就是先把机器按住的那个，退掉它再看占比掉不掉"
		it.Group = "B"
		return it
	}
	it.Status = StatusOK
	return it
}

// rankLine 把段内排行前 n 名念成一句话：「X（在榜 41 拍、峰值 118%）、Y…」。
// 排行空着不算错：高负载段里一张榜都没抓到（榜单那路全挂）也要说出口，
// 不能一句排行悄悄不印。
func rankLine(apps []stats.AppLoad, n int) string {
	if len(apps) == 0 {
		return "没抓到进程榜（那一路的读数在这一段全缺）"
	}
	parts := make([]string, 0, n)
	for i, a := range apps {
		if i >= n {
			break
		}
		parts = append(parts, fmt.Sprintf("%s（在榜 %d 拍、峰值 %.0f%%）", a.Name, a.Points, a.MaxCPUPct))
	}
	return strings.Join(parts, "、")
}

func longestGap(gaps []stats.LoadGap) time.Duration {
	var max time.Duration
	for _, g := range gaps {
		if g.Duration > max {
			max = g.Duration
		}
	}
	return max
}

func segDur(s *stats.LoadSegment) time.Duration { return s.End.Sub(s.Start) }

// durCN 时长念成人话："2 小时 13 分"、"40 分"、"55 秒"。对外口径只到分钟。
func durCN(d time.Duration) string {
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%d 小时 %d 分", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%d 分", int(d.Minutes()))
	default:
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
}

// clockOf 只到分钟：段起止给人看的是"15:02"，不是纳秒级时间戳。
func clockOf(t time.Time) string { return t.Format("15:04") }

func mean(v []float64) float64 {
	var sum float64
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}
