package stats

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// fixtureResults 是真机输出按命令键摊平的一份表（键与 execx.key 的形状一致：
// 绝对路径 + 空格分隔的参数）。测试跑的是同一套解析与算式，只有 IO 是假的。
func fixtureResults() map[string]execx.Result {
	res := map[string]execx.Result{}
	for k, f := range map[string]string{
		CmdVmStat:                              "vm_stat.txt",
		CmdNetstat + " -ibn":                   "netstat_ibn.txt",
		CmdNetstat + " -rn":                    "netstat_rn.txt",
		CmdPS + " -Aceo pid,pcpu,pmem,comm -r": "ps.txt",
		CmdSysctl + " -n vm.swapusage":         "swap.txt",
		CmdSysctl + " -n hw.memsize":           "hw_memsize.txt",
	} {
		b, err := fixture(f)
		if err != nil {
			panic(err)
		}
		res[k] = execx.Result{Stdout: strings.TrimSpace(b)}
	}
	return res
}

func withFixtureRunner() execx.Runner {
	return &execx.Fake{Results: fixtureResults()}
}

func TestBusyPct(t *testing.T) {
	prev := Ticks{100, 50, 800, 50}
	cur := Ticks{200, 100, 1500, 100}
	pct, _, err := BusyPct(prev, cur)
	if err != nil {
		t.Fatal(err)
	}
	// Δbusy = user+system+nice = 100+50+50 = 200，Δidle = 700 → 200/900。
	// 漏掉 nice 会得到 17.6%：活动监视器把 nice 算进占用，我们跟它一个口径。
	if pct < 22.1 || pct > 22.3 {
		t.Fatalf("占用率算错：got %v want ≈22.2", pct)
	}
	// 只有 nice 在动 = 全压在低优先级任务上，也是满载，不是空闲。
	onlyNice, _, err := BusyPct(Ticks{0, 0, 0, 0}, Ticks{0, 0, 0, 500})
	if err != nil {
		t.Fatal(err)
	}
	if onlyNice != 100 {
		t.Fatalf("nice 没算进 busy：got %v want 100", onlyNice)
	}
	if _, _, err := BusyPct(cur, prev); err == nil {
		t.Fatal("tick 只会往前走，变小必须报错（取绝对值就得到一个假占用）")
	}
	if _, _, err := BusyPct(cur, cur); err == nil {
		t.Fatal("窗口内没有增量：报读不出，不许报 0%")
	}
}

// 第一次采样只有基线，没有速度。这里必须显式区分，界面才会写「正在采第 2 个点」而不是「网速 0 B/s」。
func TestCollector第一点没有窗口(t *testing.T) {
	c := New(withFixtureRunner())
	if _, err := c.Sample(context.Background()); !errors.Is(err, ErrNoWindow) {
		t.Fatalf("第一点应返回 ErrNoWindow，got %v", err)
	}
	if _, err := c.Sample(context.Background()); err != nil {
		t.Fatalf("第二点应能出数：%v", err)
	}
}

func TestCollector内存口径带在Stats里(t *testing.T) {
	c := New(withFixtureRunner())
	_, _ = c.Sample(context.Background())
	s, err := c.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Mem.Total == 0 || s.Mem.PageSize != 16384 {
		t.Fatalf("内存这块没带着：%+v", s.Mem)
	}
	if len(s.Procs) != 5 {
		t.Fatalf("默认前 5 名，got %d", len(s.Procs))
	}
	if s.Net.Iface == "" {
		t.Fatal("网速这块要说明算的是哪块口（本机 en0）")
	}
}

// 取不到就是取不到：Error 必须带话，BusyPct 不许留一个看起来像「机器闲着」的 0。
func TestCPU取不到时报错不报零(t *testing.T) {
	c := New(withFixtureRunner())
	c.Ticks = func() (Ticks, int, error) { return Ticks{}, 0, errors.New("未实现") }
	_, _ = c.Sample(context.Background())
	s2, _ := c.Sample(context.Background())
	if s2.CPU.Error == "" || s2.CPU.BusyPct != 0 {
		t.Fatalf("取不到时 BusyPct 必须是 0 且 Error 非空（界面按 Error 判断读不到）：%+v", s2.CPU)
	}
}

// 每一块自己咽自己的失败，别的块照常出数：vm_stat/netstat/ps 集体读不到时，
// 内存与网速这两格必须带话出去，不许留一串 0 让界面印成「占用 0%、网速 0 B/s」。
func Test读不到的块各自带话出去(t *testing.T) {
	r := fixtureResults()
	for _, k := range []string{CmdVmStat, CmdNetstat + " -ibn"} {
		r[k] = execx.Result{Stdout: "Mach kernel statistics:\n  lookups  sendups  hits"} // 认不出任何一项
	}
	c := New(&execx.Fake{Results: r})
	_, _ = c.Sample(context.Background())
	s, err := c.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.Mem.Error == "" || s.Mem.Total != 0 || s.Mem.Used != 0 {
		t.Fatalf("内存读不到时必须只留下话：%+v", s.Mem)
	}
	if s.Net.Error == "" || s.Net.TotalIn != 0 {
		t.Fatalf("网速读不到时必须只留下话：%+v", s.Net)
	}
}

func TestDiskUsage不是零(t *testing.T) {
	total, free, err := DiskUsage("/")
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || free == 0 || free > total {
		t.Fatalf("本机根卷：total=%d free=%d", total, free)
	}
}

// 窗口必须等于两次 Now 的真实差：命令本身要跑多久不由我们决定，写死 1 秒在
// 慢机器上会把网速整体算快几倍。这里故意用 2.5 秒，写死 1 的实现会当场红。
func Test采样时间可注入(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	c := New(withFixtureRunner())
	c.Now = func() time.Time { base = base.Add(2500 * time.Millisecond); return base }
	_, _ = c.Sample(context.Background())
	s, err := c.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.WindowSec != 2.5 {
		t.Fatalf("窗口秒数应等于两次 Now 的差：got %v want 2.5", s.WindowSec)
	}
}

func TestSampleWithin出数(t *testing.T) {
	c := New(withFixtureRunner())
	s, err := c.SampleWithin(context.Background(), 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if s.WindowSec <= 0 {
		t.Fatalf("SampleWithin 必须自己等出一个窗口：got %v", s.WindowSec)
	}
}

func psCalls(f *execx.Fake) int {
	n := 0
	psKey := CmdPS + " -Aceo pid,pcpu,pmem,comm -r"
	for _, k := range f.Calls {
		if k == psKey {
			n++
		}
	}
	return n
}

// 进程榜单独一档节奏：`ps -r` 这一台机器上一次要摊 961 行、0.03 秒（2026-09-29 实测五次都是
// 0.03），而球是 1 秒一个点连着一整天跑的——每个点都重取，等于每秒起一个进程陪跑，
// 为一列 5 秒都不会变的排行榜。ProcsEvery 把它降一档，别的块照常 1 秒一个点。
// 榜降档了但内容不许跟着掉：沿用上一份并把年龄如实报出去，界面才说得出这是几秒前的。
func Test进程榜按ProcsEvery重取且带年龄(t *testing.T) {
	fake := &execx.Fake{Results: fixtureResults()}
	base := time.Unix(1_700_000_000, 0)
	c := New(fake)
	c.Now = func() time.Time { base = base.Add(time.Second); return base }
	c.ProcsEvery = 5 * time.Second

	first, _ := c.Sample(context.Background()) // 第一个点只播种，但榜是真取的
	if got := psCalls(fake); got != 1 {
		t.Fatalf("第一个点该取一次榜：got %d", got)
	}
	if first.ProcsAgeSec != 0 {
		t.Fatalf("刚取的榜年龄该是 0：got %v", first.ProcsAgeSec)
	}
	want := first.Procs
	for i := 2; i <= 5; i++ {
		s, err := c.Sample(context.Background())
		if err != nil {
			t.Fatalf("第 %d 个点：%v", i, err)
		}
		if got := psCalls(fake); got != 1 {
			t.Fatalf("第 %d 个点不该重取榜（ProcsEvery=5s，才过了 %d 秒）：ps 跑了 %d 次", i, i-1, got)
		}
		if len(s.Procs) != len(want) || s.Procs[0].PID != want[0].PID {
			t.Fatalf("第 %d 个点的榜掉了：got %+v", i, s.Procs)
		}
		if s.ProcsAgeSec < 1 || s.ProcsAgeSec > 4 {
			t.Fatalf("第 %d 个点的榜年龄不对（该是 1~4 秒）：got %v", i, s.ProcsAgeSec)
		}
		if s.WindowSec != 1 {
			t.Fatalf("降档不许动别的块：窗口该还是 1 秒，got %v", s.WindowSec)
		}
	}
	s6, err := c.Sample(context.Background()) // 第 6 个点：距上次取榜满 5 秒
	if err != nil {
		t.Fatal(err)
	}
	if got := psCalls(fake); got != 2 {
		t.Fatalf("满 5 秒该重取一次：ps 跑了 %d 次", got)
	}
	if s6.ProcsAgeSec != 0 {
		t.Fatalf("重取之后年龄归零：got %v", s6.ProcsAgeSec)
	}
}

// 不给 ProcsEvery 就是每个点都取：`steward stats --json` 那种一次性的命令走这条，
// 拿一份 5 秒前的榜答"现在谁在烧"是假话。
func Test不设ProcsEvery每个点都重取(t *testing.T) {
	fake := &execx.Fake{Results: fixtureResults()}
	base := time.Unix(1_700_000_000, 0)
	c := New(fake)
	c.Now = func() time.Time { base = base.Add(time.Second); return base }
	_, _ = c.Sample(context.Background())
	if _, err := c.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := psCalls(fake); got != 2 {
		t.Fatalf("默认每个点各取一次：got %d want 2", got)
	}
}
