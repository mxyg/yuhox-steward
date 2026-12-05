package healthcheck

import (
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/stats"
)

// 这一份考卷钉的是三件事：状态只能是那三种、越线判据里必须带着数与线、
// 以及**读不到永远不许写成 0**。最后一条是本包存在的全部理由。

func TestMemoryRule(t *testing.T) {
	cases := []struct {
		name         string
		freePct      int
		errText      string
		wantStatus   string
		wantContains []string
	}{
		{"宽松", 73, "", StatusOK, []string{"73%"}},
		{"吃紧", 12, "", StatusWarn, []string{"12%", "20%"}},
		{"正好在线上", 20, "", StatusOK, []string{"20%"}},
		{"读不到", -1, "memory_pressure 退 0 但一个字没印", StatusUnread, []string{"读不到", "一个字没印"}},
		// -1 是上游"读不到"的记号，它可能带着错误文案来，也可能只带这一个数来
		// （命令退 0、百分比那行没认出来）。少了这条，"没给出百分比"那一支就是死代码，
		// 而 -1 会一路走到 `freePct < 20` 上，界面印出"空闲内存 -1% —— 内存耗尽"。
		{"负号单独到来", -1, "", StatusUnread, []string{"读不到", "没给出百分比"}},
		// 0 是最坏的一种谎：命令挂了的机器上界面会印出"空闲 0% —— 内存耗尽"。
		{"零不是判据", 0, "", StatusWarn, []string{"0%"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := MemoryRule(tc.freePct, tc.errText)
			if it.Status != tc.wantStatus {
				t.Fatalf("freePct=%d err=%q 判成 %s（要 %s）：%s", tc.freePct, tc.errText, it.Status, tc.wantStatus, it.Value)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(it.Value, want) {
					t.Errorf("文案里没有 %q：%s", want, it.Value)
				}
			}
			if it.Source == "" {
				t.Error("来源空着：用户没法核这个数是从哪来的")
			}
			if tc.wantStatus == StatusWarn && (it.Fix == "" || it.Group == "") {
				t.Errorf("判紧要给出修法与去处，得 fix=%q group=%q", it.Fix, it.Group)
			}
			if tc.wantStatus != StatusWarn && it.Fix != "" {
				t.Errorf("没判出病不许开药方：%s", it.Fix)
			}
		})
	}
}

func TestSwapRule(t *testing.T) {
	gib := uint64(1) << 30
	cases := []struct {
		name       string
		total      uint64
		used       uint64
		err        string
		wantStatus string
		wantIn     string
	}{
		{"没开交换", 0, 0, "", StatusOK, "还没开出"},
		{"用得少", 16 * gib, 2 * gib, "", StatusOK, "12.5%"},
		{"用满一半", 16 * gib, 9 * gib, "", StatusWarn, "56.2%"},
		{"读不到", 0, 0, "sysctl 没答", StatusUnread, "读不到"},
		// 总量 0 而用量非 0：这不是"交换用满了"，是这条读数不自洽，
		// 拿它算百分比就是除零。
		{"有用量没总量", 0, 4 * gib, "", StatusUnread, "这条不判"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := SwapRule(tc.total, tc.used, tc.err)
			if it.Status != tc.wantStatus {
				t.Fatalf("%v/%v err=%q 判成 %s（要 %s）：%s", tc.used, tc.total, tc.err, it.Status, tc.wantStatus, it.Value)
			}
			if tc.wantIn != "" && !strings.Contains(it.Value, tc.wantIn) {
				t.Errorf("文案里没有 %q：%s", tc.wantIn, it.Value)
			}
		})
	}
	// 分母为 0 而分子不为 0 是真会发生的（sysctl 只给了半截）：不能算成 100%。
	it := SwapRule(0, 3*gib, "")
	if it.Status != StatusUnread {
		t.Errorf("总量 0 却有用量，应判读不到，得 %s：%s", it.Status, it.Value)
	}
}

func TestDiskRule(t *testing.T) {
	gib := uint64(1) << 30
	cases := []struct {
		name       string
		total      uint64
		free       uint64
		err        string
		wantStatus string
		wantIn     string
	}{
		{"大盘但剩得多", 926 * gib, 480 * gib, "", StatusOK, "51.8%"},
		{"大盘见底", 926 * gib, 8 * gib, "", StatusWarn, "不足"},
		// 128G 的盘剩 11 GiB 是 8.6%：只看比例会天天报警，只看绝对量又会在 1T 盘剩 20 G
		// 时不出声。所以两条线各管一头，撞哪条算哪条 —— 这一条 case 钉的就是这个。
		{"小盘剩得下", 128 * gib, 11 * gib, "", StatusOK, "8.6%"},
		{"小盘见底", 128 * gib, 9 * gib, "", StatusWarn, "9.0 GiB"},
		{"大盘按比例紧", 926 * gib, 20 * gib, "", StatusWarn, "2.2%"},
		{"读不到", 0, 0, "statfs 挂", StatusUnread, "读不到"},
		// 下面两条钉的是"数不自洽"那一族：命令退 0、字段也齐，但两个数互相打脸。
		// 少了它们，分母是 0 的除法会印出一个 NaN 百分比，而剩余比总量大会判成"空间充足"。
		{"总量为零", 0, 0, "", StatusUnread, "总量读到 0"},
		{"剩余比总量还大", 100 * gib, 200 * gib, "", StatusUnread, "不自洽"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := DiskRule(tc.total, tc.free, tc.err)
			if it.Status != tc.wantStatus {
				t.Fatalf("total=%d free=%d err=%q 判成 %s（要 %s）：%s", tc.total, tc.free, tc.err, it.Status, tc.wantStatus, it.Value)
			}
			if tc.wantIn != "" && !strings.Contains(it.Value, tc.wantIn) {
				t.Errorf("文案里没有 %q：%s", tc.wantIn, it.Value)
			}
			if it.Status == StatusWarn && it.Group != "C" {
				t.Errorf("磁盘要紧要带人去 C 组，得 %q", it.Group)
			}
		})
	}
}

func item(scope string, loaded *bool, runAtLoad, keepAlive bool) bootitem.Item {
	return bootitem.Item{Scope: scope, Loaded: loaded, RunAtLoad: runAtLoad, KeepAlive: keepAlive, Label: "x"}
}

func TestBootRule(t *testing.T) {
	yes, no := true, false
	loaded := []bootitem.Item{
		item("user", &yes, true, false),
		item("user", &yes, false, true),
		item("user", &yes, true, true),
		item("user", &no, true, true),    // 没在跑：不算常驻
		item("user", nil, true, true),    // 判不了在不在跑：不算，也不吓唬
		item("system", &yes, true, true), // 系统域：我们改不动，不计进"你的机器上有多少"
	}
	it := BootRule(loaded, nil, "")
	if it.Status != StatusOK {
		t.Fatalf("5 条常驻不该判多，得 %s：%s", it.Status, it.Value)
	}
	// 口径：按 plist 数 5 条（在不在跑不影响"装了多少常驻"），此刻在跑的 3 条另说。
	for _, want := range []string{"5 条 plist", "在跑 3 条", "1 条查不到在不在跑"} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("文案里缺 %q：%s", want, it.Value)
		}
	}

	var many []bootitem.Item
	for i := 0; i < 12; i++ {
		many = append(many, item("user", &yes, true, false))
	}
	if it := BootRule(many, nil, ""); it.Status != StatusWarn {
		t.Errorf("12 条该判多，得 %s：%s", it.Status, it.Value)
	}
	if it := BootRule(many, nil, ""); it.Group != "B" {
		t.Errorf("去处不是 B 组：%q", it.Group)
	}
	// 扫挂了 ≠ 0 条常驻：这一条被别处踩过两次了。
	if it := BootRule(nil, nil, "launchctl 整段失败"); it.Status != StatusUnread {
		t.Errorf("扫描失败应判读不到，得 %s：%s", it.Status, it.Value)
	}
	if it := BootRule([]bootitem.Item{}, nil, ""); it.Status != StatusOK {
		t.Errorf("真扫出来 0 条是 ok 不是 unread，得 %s", it.Status)
	}
	// 0 条 + 有来源没读全 = 没看见，不是没有。
	if it := BootRule([]bootitem.Item{}, []string{"~/Library/LaunchAgents 列不出来"}, ""); it.Status != StatusUnread {
		t.Errorf("用户域没读全却报 0 条，得 %s：%s", it.Status, it.Value)
	}
	// 数到了条目，缺口只补一句话，不把整条判废。
	if it := BootRule(loaded, []string{"crontab 没读到"}, ""); !strings.Contains(it.Value, "没读全") {
		t.Errorf("有缺口必须说出来：%s", it.Value)
	}
}

func TestThermalRule(t *testing.T) {
	cases := []struct{ name, raw, err, wantStatus, wantIn string }{
		{"拒答", "Note: No thermal warning level has been recorded\nNote: No performance warning level has been recorded",
			"", StatusOK, "没有过热告警记录"},
		{"有告警", "Note: Thermal warning level has been recorded", "", StatusWarn, "过热告警"},
		{"空输出", "", "", StatusUnread, "一个字都没输出"},
		{"形状不对", "Unable to fetch thermal info", "", StatusUnread, "对不上"},
		{"命令挂", "", "pmset: 权限不足", StatusUnread, "权限不足"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := ThermalRule(tc.raw, tc.err)
			if it.Status != tc.wantStatus {
				t.Fatalf("raw=%q 判成 %s（要 %s）：%s", tc.raw, it.Status, tc.wantStatus, it.Value)
			}
			if !strings.Contains(it.Value, tc.wantIn) {
				t.Errorf("文案里没有 %q：%s", tc.wantIn, it.Value)
			}
		})
	}
}

func TestResidualRule(t *testing.T) {
	if it := ResidualRule(0, 3, ""); it.Status != StatusUnread {
		t.Errorf("台账空着时不该判残留，得 %s：%s", it.Status, it.Value)
	}
	if it := ResidualRule(0, 3, ""); !strings.Contains(it.Value, "没标记过") {
		t.Errorf("要说清是「我们没记过」而不是「读不到数」：%s", it.Value)
	}
	if it := ResidualRule(8, 0, ""); it.Status != StatusOK {
		t.Errorf("记过 8 条、0 条残留该判 ok，得 %s：%s", it.Status, it.Value)
	}
	it := ResidualRule(8, 2, "")
	if it.Status != StatusWarn || it.Group != "B" {
		t.Errorf("2 条残留该判紧并带去 B 组，得 %s/%s", it.Status, it.Group)
	}
	if !strings.Contains(it.Value, "2") || !strings.Contains(it.Value, "8") {
		t.Errorf("两个数都得印出来：%s", it.Value)
	}
	if it := ResidualRule(0, 0, "ps 读不到"); it.Status != StatusUnread {
		t.Errorf("采集失败该判读不到，得 %s", it.Status)
	}
}

// 泄漏趋势这一条最难：这台机器现在压根没有采样历史，所以**它今天必然判 unread**。
// 但判 unread 的理由必须是真的（点太少 / 跨时太短 / 目录不存在），
// 而不是"这一条还没实现"——所以规则本身要用合成序列测穿。

func sample(at time.Time, comm string, memPct float64) stats.Stats {
	return stats.Stats{
		GeneratedAt: at.Format(time.RFC3339),
		Procs:       []stats.Proc{{PID: 1, Comm: comm, MemPct: memPct}},
	}
}

func spaced(n int, step time.Duration, comm string, from, to float64) []stats.Stats {
	start := time.Date(2026, 9, 27, 8, 0, 0, 0, time.Local)
	out := make([]stats.Stats, 0, n)
	for i := 0; i < n; i++ {
		pct := from + (to-from)*float64(i)/float64(n-1)
		out = append(out, sample(start.Add(time.Duration(i)*step), comm, pct))
	}
	return out
}

func TestLeakRule(t *testing.T) {
	if it := LeakRule(nil, "采样目录不存在"); it.Status != StatusUnread {
		t.Errorf("没历史该判读不到，得 %s：%s", it.Status, it.Value)
	}
	if it := LeakRule(nil, ""); it.Status != StatusUnread {
		t.Errorf("空历史不能算「没泄漏」，得 %s：%s", it.Status, it.Value)
	}
	// 点够、跨时够、但平：判 ok。
	flat := spaced(10, 30*time.Minute, "Foo", 2.0, 2.4)
	if it := LeakRule(flat, ""); it.Status != StatusOK {
		t.Errorf("平的序列不该判泄漏，得 %s：%s", it.Status, it.Value)
	}
	// 一路涨：2% → 14%，八个点跨 6 小时 —— 这就是 F 组要抓的那个形状。
	grow := spaced(9, 45*time.Minute, "Leaker", 2.0, 14.0)
	it := LeakRule(grow, "")
	if it.Status != StatusWarn {
		t.Fatalf("涨六倍该判紧，得 %s：%s", it.Status, it.Value)
	}
	if it.Group != "B" {
		t.Errorf("去处该是 B 组，得 %q", it.Group)
	}
	if !strings.Contains(it.Value, "Leaker") {
		t.Errorf("要点出是谁在涨：%s", it.Value)
	}
	// 涨幅大但绝对量小（0.2% → 1.2%）不算泄漏：那是正常波动。
	small := spaced(9, 45*time.Minute, "Tiny", 0.2, 1.2)
	if got := LeakRule(small, ""); got.Status != StatusOK {
		t.Errorf("绝对量太小的涨幅不该报，得 %s：%s", got.Status, got.Value)
	}
	// 点太少：六个点里只有三个属于同一家。
	thin := []stats.Stats{}
	thin = append(thin, spaced(3, 3*time.Hour, "Foo", 5, 9)...)
	thin = append(thin, sample(time.Now(), "Bar", 1))
	if got := LeakRule(thin, ""); got.Status != StatusUnread {
		t.Errorf("点不够该判读不到而不是「没问题」，得 %s：%s", got.Status, got.Value)
	}
}

func TestLineOf(t *testing.T) {
	items := []Item{
		{Status: StatusOK}, {Status: StatusOK},
		{Status: StatusWarn},
		{Status: StatusUnread}, {Status: StatusUnread}, {Status: StatusUnread},
		{Status: StatusOK},
	}
	line := LineOf(items)
	for _, want := range []string{"7", "判了 4", "1 条要紧", "3 条读不到"} {
		if !strings.Contains(line, want) {
			t.Errorf("总述里缺 %q：%s", want, line)
		}
	}
	// 一条都没判成：这句绝不能听着像"机器很健康"。
	if line := LineOf([]Item{{Status: StatusUnread}}); !strings.Contains(line, "一条都没判成") {
		t.Errorf("全读不到时要显形：%s", line)
	}
}

// 高负载归因的四档考卷：正常 / 高负载 / 数据不足 / 采样覆盖不到窗口（分片缺失
// 与机器新装在规则眼里是同一种「覆盖不足」）。每档钉一个读数与灯色。
// 聚合层（stats.LoadWindow）的四档在 stats 那边钉，这里钉判定。

func loadAgg(cpu, high int, ratio, coverage float64, seg *stats.LoadSegment, gaps int) *stats.WindowLoad {
	w := &stats.WindowLoad{
		Window:     highLoadWindow,
		From:       time.Now().Add(-highLoadWindow),
		To:         time.Now(),
		Points:     cpu,
		CPUPoints:  cpu,
		HighPoints: high,
		HighRatio:  ratio,
		Coverage:   coverage,
		Longest:    seg,
	}
	for i := 0; i < gaps; i++ {
		w.Gaps = append(w.Gaps, stats.LoadGap{Duration: 40 * time.Minute})
	}
	return w
}

func pressSeg() *stats.LoadSegment {
	start := time.Date(2026, 12, 4, 12, 5, 0, 0, time.Local)
	return &stats.LoadSegment{
		Start:  start,
		End:    start.Add(2*time.Hour + 13*time.Minute),
		Points: 41,
		Apps: []stats.AppLoad{
			{Name: "compileall", Points: 41, MaxCPUPct: 190, MeanCPUPct: 120},
			{Name: "Google Chrome", Points: 30, MaxCPUPct: 40},
		},
	}
}

func TestHighLoadRule(t *testing.T) {
	cases := []struct {
		name         string
		agg          *stats.WindowLoad
		err          string
		wantStatus   string
		wantContains []string
	}{
		{"正常（偶发不算长压）", loadAgg(300, 9, 3, 100, pressSeg(), 0), "", StatusOK,
			[]string{"3%", "9 拍高负载", "300 拍", "25%"}},
		{"高负载（三成时间被按住）", loadAgg(300, 100, 33.3, 100, pressSeg(), 0), "", StatusWarn,
			[]string{"33%", "2 小时 13 分", "12:05", "41 拍", "compileall", "在榜 41 拍", "峰值 190%"}},
		{"数据不足（机器新装）", loadAgg(5, 5, 100, 2, nil, 0), "", StatusUnread,
			[]string{"5 拍", "12 拍", "刚装上"}},
		{"覆盖不足（分片缺失）", loadAgg(60, 60, 100, 11, nil, 1), "", StatusUnread,
			[]string{"11%", "25%"}},
		{"没装常驻服务", nil, "这台机器上还没有采样历史目录", StatusUnread,
			[]string{"读不到", "采样历史目录"}},
		{"高负载但段内榜全缺", loadAgg(300, 100, 33.3, 100, &stats.LoadSegment{Points: 41,
			Start: time.Date(2026, 12, 4, 12, 5, 0, 0, time.Local),
			End:   time.Date(2026, 12, 4, 14, 18, 0, 0, time.Local)}, 0), "", StatusWarn,
			[]string{"没抓到进程榜"}},
		{"占比线上要紧并给缺口", loadAgg(300, 75, 25, 100, pressSeg(), 2), "", StatusWarn,
			[]string{"25%", "2 处采样缺口", "40 分"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := HighLoadRule(tc.agg, tc.err)
			if it.Status != tc.wantStatus {
				t.Fatalf("判成 %s（要 %s）：%s", it.Status, tc.wantStatus, it.Value)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(it.Value, want) {
					t.Errorf("文案里没有 %q：%s", want, it.Value)
				}
			}
			if it.Source == "" {
				t.Error("来源空着：用户没法核这个数是从哪来的")
			}
			if tc.wantStatus == StatusWarn && (it.Fix == "" || it.Group != "B") {
				t.Errorf("判紧要要带去 B 组，得 fix=%q group=%q", it.Fix, it.Group)
			}
			if tc.wantStatus != StatusWarn && it.Fix != "" {
				t.Errorf("没判出病不许开药方：%s", it.Fix)
			}
		})
	}
}

// 排行第一的那家必须进文案：归因这条的价值全在「是谁」，只报占比不给名字是半句真话。
func TestHighLoadRuleNamesTheCulprit(t *testing.T) {
	it := HighLoadRule(loadAgg(300, 100, 33.3, 100, pressSeg(), 0), "")
	if !strings.Contains(it.Value, "compileall") {
		t.Errorf("要点出是谁在压：%s", it.Value)
	}
}
