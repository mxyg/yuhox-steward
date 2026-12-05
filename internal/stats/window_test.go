package stats

// 窗口聚合的四档考卷：正常（全窗低负载）、高负载（成片压满）、数据不足
// （点太少）、分片缺失（中段整段没采样）。每档各钉几个读数——聚合层只出数
// 不出结论，所以这里钉的是占比、段起止、排行与缺口，判定归 healthcheck。
//
// 夹具直接写日分片（SampleStore.Write），读走 LoadWindow：测的是真实存取路径，
// 不是内存里的手摆切片。

import (
	"math"
	"testing"
	"time"
)

var winNow = time.Date(2026, 12, 4, 15, 0, 0, 0, time.Local)

const winWindow = 3 * time.Hour

// writeSample 落一拍。busy<0 表示这一拍 CPU 读不到（CPU.Error 非空）。
func writeSample(t *testing.T, s *SampleStore, at time.Time, busy float64, procs []Proc) {
	t.Helper()
	st := Stats{WindowSec: 30, Procs: procs}
	if busy < 0 {
		st.CPU = CPUStat{Error: "CPU tick 往回走了"}
	} else {
		st.CPU = CPUStat{BusyPct: busy, Cores: 10}
	}
	if err := s.Write(st, at); err != nil {
		t.Fatalf("写夹具采样失败：%v", err)
	}
}

// laySeries 从窗口起点起每 step 一拍铺 n 拍，busy 由 pick 决定；
// pick 返回 NaN 表示这一拍干脆没写（缺分片/守护中断的形状）。
func laySeries(t *testing.T, s *SampleStore, n int, step time.Duration, pick func(i int) float64, procs func(i int) []Proc) {
	t.Helper()
	start := winNow.Add(-winWindow)
	for i := 0; i < n; i++ {
		busy := pick(i)
		if math.IsNaN(busy) {
			continue // 这一拍没写：窗口里就该少一拍，不许补
		}
		var ps []Proc
		if procs != nil {
			ps = procs(i)
		}
		writeSample(t, s, start.Add(time.Duration(i)*step), busy, ps)
	}
}

func near(got, want float64) bool { return math.Abs(got-want) < 0.1 }

// 档一：正常 —— 整个窗口都是闲的。占比 0、没有段、没有缺口。
func TestLoadWindowCalm(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSamples(dir)
	if err != nil {
		t.Fatal(err)
	}
	laySeries(t, s, 90, 2*time.Minute, func(int) float64 { return 12 }, nil)

	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.Points != 90 || w.CPUPoints != 90 {
		t.Fatalf("拍数不对：points=%d cpuPoints=%d（要 90/90）", w.Points, w.CPUPoints)
	}
	if w.HighPoints != 0 || !near(w.HighRatio, 0) {
		t.Errorf("闲机器不该有高负载拍：%d 拍、%.1f%%", w.HighPoints, w.HighRatio)
	}
	if w.Longest != nil {
		t.Errorf("没有高负载拍不该出段：%v", *w.Longest)
	}
	if len(w.Gaps) != 0 {
		t.Errorf("节奏均匀不该有缺口：%v", w.Gaps)
	}
	// 首拍恰在窗口起点、末拍离终点差一个间隔：覆盖率按首尾差算 98.9%。
	if !near(w.Coverage, 98.9) {
		t.Errorf("满窗采样覆盖率要 98.9%%，得 %.1f%%", w.Coverage)
	}
}

// 档二：高负载 —— 最后 1 小时被 Foo 压在 95% 以上，前 2 小时闲着。
// 钉死：占比 33.3%（30/90）、最长段 58 分钟（30 拍只有 29 个间隔）、
// 段内排行第一是 Foo 且 Chrome 的十几个 helper 并成一家。
func TestLoadWindowPress(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	laySeries(t, s, 90, 2*time.Minute,
		func(i int) float64 {
			if i >= 60 {
				return 95
			}
			return 12
		},
		func(i int) []Proc {
			if i < 60 {
				return nil
			}
			// 同名多 pid：Google Chrome 与它的 helper 各算一家（basename 不同）；
			// Foo 三条 pid 归成一家，在榜拍数第一。
			return []Proc{
				{PID: 100, CPUPct: 150, Comm: "/Applications/Foo.app/Contents/MacOS/Foo"},
				{PID: 101, CPUPct: 40, Comm: "/Applications/Foo.app/Contents/MacOS/Foo"},
				{PID: 200, CPUPct: 30, Comm: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome Helper (Renderer)"},
				{PID: 201, CPUPct: 20, Comm: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
			}
		})

	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.HighPoints != 30 || !near(w.HighRatio, 33.3) {
		t.Fatalf("占比读数不对：%d 拍高负载、%.1f%%（要 30 拍、33.3%%）", w.HighPoints, w.HighRatio)
	}
	seg := w.Longest
	if seg == nil {
		t.Fatal("有 30 拍连续高负载，最长段不该缺")
	}
	wantStart := winNow.Add(-winWindow).Add(60 * 2 * time.Minute)
	if !seg.Start.Equal(wantStart) || !near(segDur(seg).Minutes(), 58) {
		t.Errorf("段起止/时长不对：%s ~ %s（%.0f 分），要 %s 起、58 分",
			seg.Start.Format("15:04"), seg.End.Format("15:04"), segDur(seg).Minutes(), wantStart.Format("15:04"))
	}
	if seg.Points != 30 {
		t.Errorf("段内拍数要 30，得 %d", seg.Points)
	}
	if len(seg.Apps) == 0 || seg.Apps[0].Name != "Foo" || seg.Apps[0].Points != 30 {
		t.Errorf("排行第一要是 Foo（在榜 30 拍）：%+v", seg.Apps)
	}
	if !near(seg.Apps[0].MaxCPUPct, 190) {
		t.Errorf("Foo 两 pid 同拍 150+40 应并成一家的峰值 190，得 %.0f", seg.Apps[0].MaxCPUPct)
	}
	// Chrome 与 Helper 是两个 basename：两家都在榜，但拍数排在 Foo 后面。
	if len(seg.Apps) < 3 {
		t.Fatalf("段内该有 3 家：%+v", seg.Apps)
	}
	for _, a := range seg.Apps[1:] {
		if a.Points != 30 {
			t.Errorf("Chrome 两家也应各在榜 30 拍：%+v", a)
		}
	}
}

// 两段高负载取长的：中间被一小段闲拍隔开，Longest 必须是前段不是后段。
func TestLoadWindowPicksLongestSegment(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	laySeries(t, s, 90, 2*time.Minute, func(i int) float64 {
		switch {
		case i < 40: // 前 40 拍压满：79 分钟
			return 92
		case i < 45: // 5 拍闲
			return 10
		default: // 后 45 拍压满：88 分钟
			return 94
		}
	}, nil)
	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.Longest == nil || w.Longest.Start != winNow.Add(-winWindow).Add(45*2*time.Minute) {
		t.Errorf("最长段该是后段（88 分钟那一段）：%+v", w.Longest)
	}
	if w.HighPoints != 85 {
		t.Errorf("高负载拍要 85，得 %d", w.HighPoints)
	}
}

// 档三：数据不足 —— 只有 5 拍（机器新装的形状）。拍数如实，
// 覆盖率低到代表不了窗口；判不判读不到是 healthcheck 的事。
func TestLoadWindowTooFewPoints(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	laySeries(t, s, 5, 2*time.Minute, func(int) float64 { return 99 }, nil)

	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.Points != 5 || w.CPUPoints != 5 {
		t.Fatalf("点数要如实：points=%d cpuPoints=%d", w.Points, w.CPUPoints)
	}
	if !near(w.HighRatio, 100) {
		t.Errorf("5 拍全是 99%%，占比要 100%%（如实，不许因为点少打折），得 %.1f%%", w.HighRatio)
	}
	if w.Coverage > 5 {
		t.Errorf("5 拍 8 分钟覆盖不了 3 小时窗口，覆盖率 %.1f%% 太高", w.Coverage)
	}
}

// 档四：分片缺失 —— 节奏照旧但中段整段没写（缺分片/守护中断都长这样）。
// 缺口要如实落进 Gaps（起止取自真实相邻拍），拍数绝不补 0。
func TestLoadWindowMissingShard(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	// 90 拍的节奏，跳过第 20~39 拍（40 分钟）：缺口 42 分钟。
	laySeries(t, s, 90, 2*time.Minute, func(i int) float64 {
		if i >= 20 && i < 40 {
			return math.NaN() // 这一段干脆没写
		}
		return 10
	}, nil)
	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.Points != 70 || w.CPUPoints != 70 {
		t.Fatalf("缺了的 20 拍不能补：points=%d cpuPoints=%d（要 70）", w.Points, w.CPUPoints)
	}
	if len(w.Gaps) != 1 {
		t.Fatalf("缺口要 1 处，得 %d：%+v", len(w.Gaps), w.Gaps)
	}
	g := w.Gaps[0]
	if !near(g.Duration.Minutes(), 42) {
		t.Errorf("缺口时长要 42 分钟，得 %.0f", g.Duration.Minutes())
	}
	if !near(w.HighRatio, 0) || w.HighPoints != 0 {
		t.Errorf("缺口绝不许折成低负载之外的任何数：%.1f%% / %d 拍", w.HighRatio, w.HighPoints)
	}

	// CPU 读不到的拍：不进占比分母，也不算高负载。
	dir2 := t.TempDir()
	s2, _ := OpenSamples(dir2)
	laySeries(t, s2, 90, 2*time.Minute, func(i int) float64 {
		if i%9 == 0 {
			return -1 // 10 拍 CPU 读不到
		}
		return 10
	}, nil)
	w2, err := LoadWindow(s2, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w2.CPUPoints != 80 || w2.Points != 90 {
		t.Fatalf("CPU 读不到的拍要留在 Points、退出 CPUPoints：points=%d cpu=%d", w2.Points, w2.CPUPoints)
	}
	if w2.HighPoints != 0 || !near(w2.HighRatio, 0) {
		t.Errorf("读不到的拍不许折成 0%%：%.1f%%", w2.HighRatio)
	}
}

// 参数化：窗口不是只能 3 小时。30 分钟的窗里铺满负载，占比要按这个窗算。
func TestLoadWindowParametrized(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	laySeries(t, s, 90, 2*time.Minute, func(i int) float64 {
		if i >= 75 { // 最后 30 分钟压满
			return 96
		}
		return 10
	}, nil)
	w, err := LoadWindow(s, winNow, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// 30 分钟窗里是第 75~89 拍（15 拍，每 2 分钟一拍），全在高段 → 占比 100%。
	if w.Points != 15 || w.HighPoints != 15 || !near(w.HighRatio, 100) {
		t.Errorf("30 分钟窗读数不对：points=%d high=%d ratio=%.1f%%", w.Points, w.HighPoints, w.HighRatio)
	}
}

// 段内一拍榜全缺（榜单那一路挂了）：段还在，排行如实空着。
func TestLoadWindowSegmentWithoutProcs(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenSamples(dir)
	laySeries(t, s, 90, 2*time.Minute, func(int) float64 { return 95 }, nil)
	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatal(err)
	}
	if w.Longest == nil || len(w.Longest.Apps) != 0 {
		t.Errorf("榜单全缺时段内排行该空着而不是编名字：%+v", w.Longest)
	}
	if w.Longest.Points != 90 {
		t.Errorf("段内拍数要 90，得 %d", w.Longest.Points)
	}
}

// 门口两条：nil 仓库与坏窗口不许静默通过。
func TestLoadWindowGuards(t *testing.T) {
	if _, err := LoadWindow(nil, winNow, winWindow); err == nil {
		t.Error("nil 仓库要报错")
	}
	s, _ := OpenSamples(t.TempDir())
	if _, err := LoadWindow(s, winNow, 0); err == nil {
		t.Error("窗口 0 要报错")
	}
	if _, err := LoadWindow(s, winNow, -time.Hour); err == nil {
		t.Error("负窗口要报错")
	}
	// 空目录：返回空聚合而不是 error —— 「还没有历史」是合法读数，
	// 判读不到的理由由规则那边说。
	w, err := LoadWindow(s, winNow, winWindow)
	if err != nil {
		t.Fatalf("空目录不该报错：%v", err)
	}
	if w.Points != 0 || w.CPUPoints != 0 {
		t.Errorf("空目录该是 0 拍：%+v", w)
	}
}
