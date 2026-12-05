package stats

// 跨时间窗的高负载归因：在 samples/ 日分片上做窗口聚合，
// 回答「是谁把这机器按住 90% 三小时」。
//
// 三条口径在写代码之前就定死，别处不许各自发挥：
//
//  1. 高负载拍 = 一拍 CPU 总利用率 ≥ loadCPUPctWarn（与活动监视器同一口径的
//     busy = user + system + nice，见 BusyPct）。单拍高不算长压：要紧与否是
//     占比与最长段的事，判定在 healthcheck.HighLoadRule，这里只出数。
//  2. 分母只算**有可信 CPU 读数**的拍。CPU.Error 非空（tick 回走、窗口没变）
//     的拍既不算高也不算低 —— 把读不到折成 0% 就是这一包明令禁止的那种假话。
//  3. 读不到分片的时段如实落进 Gaps（按相邻两拍的间隔与正常节奏的偏差推出来），
//     绝不补 0、绝不把缺口说成「机器闲着」。
//
// 进程归组沿用 procs.GroupByApp 的口径：取 Comm 的 basename，同名多 pid 并成一家
// （Chrome 十几个 helper 在排行里是一家）。这里不 import procs——那边引着 action
// 一串，采样聚合只认自己手里的 stats.Proc，抄口径不抄依赖。
//
// 文件名是 window.go 不是 *_windows.go：后者是 Go 的平台后缀，会被当成
// 「只在 Windows 上编译」，恰恰与这件事相反。
import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// 窗口聚合自己的线。判定（要不要紧）在 healthcheck，但「一拍算不算高负载」
// 是采集与判定共用的口径，两边必须认同一个数 —— 所以放这里，healthcheck 引用。
const (
	// LoadCPUWarnPct 是「高负载拍」的线：一拍 CPU 总利用率到这个数就算压满了。
	LoadCPUWarnPct = 90.0
)

// AppLoad 是高负载段内一家的贡献读数。在榜点数是主排行（top5 榜单上一拍只有
// 五个位子，在榜多少拍比单点百分比更能说明「一直是谁在压」）；峰值与均值是辅助。
type AppLoad struct {
	Name       string  `json:"name"`
	Points     int     `json:"points"`     // 这一段里进过 top 榜的拍数
	MaxCPUPct  float64 `json:"maxCpuPct"`  // 段内单拍峰值
	MeanCPUPct float64 `json:"meanCpuPct"` // 在榜那几拍的均值
}

// LoadSegment 是一段连续高负载：起止、拍了多少拍、段内进程贡献排行。
type LoadSegment struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Points int       `json:"points"` // 段内高负载拍数（真实拍出来的，不含补的）
	Apps   []AppLoad `json:"apps"`   // 按在榜拍数降序
}

// LoadGap 是窗口里读不到采样的时段。起止都来自相邻两拍的真实时间戳，
// 中间发生了什么我们不知道 —— 所以只报区间，不给任何填进去的数。
type LoadGap struct {
	Start    time.Time     `json:"start"`
	End      time.Time     `json:"end"`
	Duration time.Duration `json:"duration"`
}

// WindowLoad 是一个时间窗的聚合结果。只出数不出结论：占比够不够要紧
// 是 healthcheck 的事，这里连「高」这个字都不下。
type WindowLoad struct {
	Window time.Duration `json:"window"`
	From   time.Time     `json:"from"` // 窗口起点（now - window）
	To     time.Time     `json:"to"`   // 窗口终点（now）

	Points     int     `json:"points"`     // 窗口内读到的采样拍数
	CPUPoints  int     `json:"cpuPoints"`  // 其中有可信 CPU 读数的拍数（占比的分母）
	HighPoints int     `json:"highPoints"` // CPU ≥ LoadCPUWarnPct 的拍数
	HighRatio  float64 `json:"highRatio"`  // 高负载拍占比（%），分母是 CPUPoints

	Coverage float64 `json:"coverage"` // 首尾两拍覆盖窗口的百分比：机器新装/守护没跑满时它小

	Longest *LoadSegment `json:"longest,omitempty"` // 最长的连续高负载段；没有高负载拍时为 nil
	Gaps    []LoadGap    `json:"gaps,omitempty"`    // 读不到采样的时段（含缺日分片）
}

// loadPoint 是窗口内的一拍：时间、CPU 读数（valid=false 表示这一拍读不到 CPU）、
// 以及这一拍的进程榜。
type loadPoint struct {
	at    time.Time
	busy  float64
	valid bool
	procs []Proc
}

// LoadWindow 从日分片里把 [now-window, now] 的采样聚合出来。
// window 可参数化；体检与对外口径统一用 3 小时（healthcheck 那边定死并印出来）。
func LoadWindow(s *SampleStore, now time.Time, window time.Duration) (*WindowLoad, error) {
	if s == nil {
		return nil, fmt.Errorf("采样历史还没开（没有目录可读）")
	}
	if window <= 0 {
		return nil, fmt.Errorf("窗口时长得是正数，给了 %v", window)
	}
	from := now.Add(-window)
	w := &WindowLoad{Window: window, From: from, To: now}

	pts, err := s.Recent(now, window)
	if err != nil {
		return nil, fmt.Errorf("%s 里的历史读不出：%w", s.Dir, err)
	}
	w.Points = len(pts)

	seq := make([]loadPoint, 0, len(pts))
	for _, st := range pts {
		ts, err := time.Parse(time.RFC3339, st.GeneratedAt)
		if err != nil {
			continue // Recent 已经滤过一遍，这里是双保险
		}
		e := loadPoint{at: ts, procs: st.Procs}
		// WindowSec<=0 是「第一拍只有基线」那种记录：差值量没算出来，
		// 不能算进占比的分母（守护进程那边本来就不写这种记录，见 daemon.sample）。
		if st.CPU.Error == "" && st.WindowSec > 0 {
			e.busy, e.valid = st.CPU.BusyPct, true
			w.CPUPoints++
			if st.CPU.BusyPct >= LoadCPUWarnPct {
				w.HighPoints++
			}
		}
		seq = append(seq, e)
	}
	if w.CPUPoints > 0 {
		w.HighRatio = float64(w.HighPoints) * 100 / float64(w.CPUPoints)
	}
	if len(seq) >= 2 {
		w.Coverage = seq[len(seq)-1].at.Sub(seq[0].at).Seconds() * 100 / window.Seconds()
		if w.Coverage > 100 {
			w.Coverage = 100
		}
	}

	// 正常节奏：相邻两拍间隔的中位数。缺口与分段都以它为基准 ——
	// 写死的 30 秒会在谁改了采样节奏的那天全线误报。
	median := medianInterval(seq)
	gapLine := gapThreshold(median)

	// 缺口：间隔超过正常节奏 3 倍（且至少 2 分钟，免得两拍之间一次慢命令就报警）。
	// 缺日分片、守护中断、机器睡眠，在这里都长成同一种样子 —— 我们分不清，就都不猜。
	for i := 1; i < len(seq); i++ {
		d := seq[i].at.Sub(seq[i-1].at)
		if d > gapLine {
			w.Gaps = append(w.Gaps, LoadGap{Start: seq[i-1].at, End: seq[i].at, Duration: d})
		}
	}

	// 连续高负载段：相邻两拍都是高负载拍就算连续；中间隔了缺口时，只要缺口
	// 在正常节奏容差内（≤ gapLine）仍算同一段 —— 长压中间丢一两拍是常态，
	// 为一拍丢样本把「压了三小时」断成两段，归因就废了。缺口本身照旧进 Gaps。
	var best *LoadSegment
	var cur *LoadSegment
	flush := func() {
		if cur != nil && cur.Points >= 2 && (best == nil || segDur(cur) > segDur(best)) {
			best = cur
		}
		cur = nil
	}
	var hi []loadPoint // 当前段内的高负载拍（按时间序）
	for _, e := range seq {
		if !e.valid || e.busy < LoadCPUWarnPct {
			flush()
			hi = hi[:0]
			continue
		}
		if cur == nil {
			c := &LoadSegment{Start: e.at}
			cur = c
			hi = hi[:0]
		} else if e.at.Sub(hi[len(hi)-1].at) > gapLine {
			// 段中间断得太久：当前段先收，重开一段
			flush()
			c := &LoadSegment{Start: e.at}
			cur = c
			hi = hi[:0]
		}
		cur.End = e.at
		cur.Points++
		hi = append(hi, e)
		cur.Apps = rankApps(hi)
	}
	flush()
	w.Longest = best
	return w, nil
}

func segDur(s *LoadSegment) time.Duration { return s.End.Sub(s.Start) }

// medianInterval 正常采样节奏：相邻两拍间隔的中位数。
func medianInterval(seq []loadPoint) time.Duration {
	if len(seq) < 2 {
		return 0
	}
	ds := make([]time.Duration, 0, len(seq)-1)
	for i := 1; i < len(seq); i++ {
		ds = append(ds, seq[i].at.Sub(seq[i-1].at))
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[len(ds)/2]
}

// gapThreshold 正常节奏的 3 倍，地板 2 分钟：节奏 30 秒的机器丢两拍不该算缺口。
func gapThreshold(median time.Duration) time.Duration {
	const floor = 2 * time.Minute
	t := median * 3
	if t < floor {
		return floor
	}
	return t
}

// rankApps 段内进程贡献排行：按 Comm 的 basename 归组（沿用 procs.GroupByApp
// 的口径），按在榜拍数降序、并列按单拍峰值，再并列按名字 —— 前两条是
// 「谁一直压着机器」的正答，第三条只为让输出稳定可测。
func rankApps(hi []loadPoint) []AppLoad {
	type acc struct {
		name   string
		points int     // 在榜拍数：一拍里同一家有几个 pid 都只记一拍
		sum    float64 // 在榜那几拍的「同拍合计 CPU」之和（均值分母与 points 对齐）
		max    float64 // 峰值：单拍内同 pid 合计（沿用 procs.GroupByApp 把同拍多 pid 相加的口径）
	}
	byName := map[string]*acc{}
	var order []string
	perSample := map[string]float64{} // 本拍各家的合计，拍与拍之间清掉
	for _, e := range hi {
		for k := range perSample {
			delete(perSample, k)
		}
		for _, pr := range e.procs {
			name := appKey(pr.Comm)
			if name == "" {
				continue
			}
			perSample[name] += pr.CPUPct
		}
		for name, sum := range perSample {
			a, ok := byName[name]
			if !ok {
				a = &acc{name: name}
				byName[name] = a
				order = append(order, name)
			}
			a.points++
			a.sum += sum
			if sum > a.max {
				a.max = sum
			}
		}
	}
	sort.Strings(order) // map 遍历无序：并列时的第三排序键（名字）靠它兜底稳定
	out := make([]AppLoad, 0, len(order))
	for _, n := range order {
		a := byName[n]
		out = append(out, AppLoad{Name: a.name, Points: a.points, MaxCPUPct: a.max, MeanCPUPct: a.sum / float64(a.points)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		if out[i].MaxCPUPct != out[j].MaxCPUPct {
			return out[i].MaxCPUPct > out[j].MaxCPUPct
		}
		return strings.Compare(out[i].Name, out[j].Name) < 0
	})
	return out
}

// appKey 与 procs.baseName 同一条式子：取路径最后一段。空名与"."不成组。
func appKey(comm string) string {
	name := path.Base(strings.TrimSpace(comm))
	if name == "" || name == "." || name == "/" {
		return ""
	}
	return name
}
