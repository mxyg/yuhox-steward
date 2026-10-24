package lid

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/config"
)

func defTh() config.Thresholds { return config.Default().Guards }

// sim 是一个假的"系统 + 命令器"：写进去的值就是接下来读到的值。
//
// 原来那份计划把写和读拆成两个假对象，读的那个永远返回 0 —— 于是"写进去必须回读到 1"
// 这一步在任何测试里都过不去，测试和实现对不上。合到一个对象上才有真回读。
type sim struct {
	mu sync.Mutex

	sets     []int
	sleeps   int
	flag     int
	lid      bool
	ac       bool
	pct      int
	warn     bool
	readable bool

	ignoreSet   bool // 模拟"pmset 报错仍退 0、值根本没进去"
	ignoreUnset bool // 模拟"还原没还原掉，回读还是 1"
	dropsLeft   int  // 已经保护起来之后，假装被系统自己改回 0 的次数
	dropsSeen   int
	armed       bool // 第一次读到 1 之后才允许掉（掉的是"保护中被重置"，不是"开不成"）
}

func (s *sim) Set(_ context.Context, v int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sets = append(s.sets, v)
	if s.ignoreSet && v == 1 {
		return nil // 退 0，但值没进去
	}
	if s.ignoreUnset && v == 0 {
		return nil
	}
	s.flag = v
	return nil
}

func (s *sim) SleepNow(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sleeps++
	return nil
}

func (s *sim) SleepDisabled(context.Context) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.armed {
		if s.flag == 1 {
			s.armed = true
		}
		return s.flag
	}
	if s.dropsLeft > 0 {
		s.dropsLeft--
		s.flag = 0
		s.dropsSeen++
	}
	return s.flag
}

func (s *sim) LidClosed(context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lid
}

func (s *sim) Power(context.Context) (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ac, s.pct
}

func (s *sim) Thermal(context.Context) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warn, s.readable
}

func (s *sim) lastSet() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sets) == 0 {
		return -99
	}
	return s.sets[len(s.sets)-1]
}

func (s *sim) currentFlag() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flag
}

func (s *sim) sleepCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sleeps
}

func newSim() *sim {
	return &sim{ac: true, pct: 88, readable: true}
}

type harness struct {
	dir    string
	status string
}

func (h harness) read(t *testing.T) Status {
	t.Helper()
	b, err := os.ReadFile(h.status)
	if err != nil {
		t.Fatal(err)
	}
	var s Status
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("status.json 必须永远可解析（另一半边靠它判活）：%v", err)
	}
	return s
}

func newHarness(t *testing.T) harness {
	dir := t.TempDir()
	return harness{dir: dir, status: filepath.Join(dir, "status.json")}
}

func (h harness) cancel() string { return filepath.Join(h.dir, "cancel") }

// 核心安全性质：Set 回读不是 1 就当失败，绝不"报了成功就算开好了"。
func TestRefusesToReportSuccessWithoutReadback(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	s.ignoreSet = true // 值进不去
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 30 * time.Second, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	err := rc.Run(context.Background())
	if err == nil {
		t.Fatal("值没进去必须报错")
	}
	if s.lastSet() != 0 {
		t.Fatalf("失败也要走还原那一步（别把系统留在写了一半的状态），Set 序列=%v", s.sets)
	}
	if st := h.read(t); st.Phase != PhaseFailed {
		t.Fatalf("status 要留下失败痕迹给人看：%+v", st)
	}
}

// 取消标记一出现就该停手还原 —— 这是未提权半边唯一的控制通道。
func TestCancelFileTriggersRestore(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: time.Hour, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	go func() {
		for i := 0; i < 2000 && s.currentFlag() != 1; i++ {
			time.Sleep(time.Millisecond)
		}
		os.WriteFile(h.cancel(), []byte("user asked to stop"), 0o600)
	}()
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.lastSet() != 0 {
		t.Fatalf("取消后必须还原：%v", s.sets)
	}
	if st := h.read(t); st.Reason != ReasonCancel {
		t.Fatalf("取消要能在 status 里看出来：%+v", st)
	}
	if s.sleepCount() != 0 {
		t.Fatalf("盖子开着，取消之后不许补睡（那等于把用户正在跑的活睡掉）")
	}
}

// 到期 + 盖子还合着 → 还原之后必须补一次 sleepnow（本机实测：还原不补睡）。
func TestExpiryWhileClosedSleepsNow(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	s.lid = true
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 20 * time.Millisecond, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.sleepCount() != 1 {
		t.Fatalf("合盖到期该补睡一次，got %d", s.sleepCount())
	}
}

// 开着的时候不许补睡（那等于把用户正在跑的活睡掉）。
func TestNoSleepNowWhileLidOpen(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 20 * time.Millisecond, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.sleepCount() != 0 {
		t.Fatalf("got %d", s.sleepCount())
	}
}

// 开着的时候值自己掉回 0：记一次"被重置"，并继续按用户意图重设回去。
func TestCountsSelfResetsAndReasserts(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	s.dropsLeft = 2
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 200 * time.Millisecond, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.dropsSeen < 1 {
		t.Fatalf("测试自己没造出重置：dropsSeen=%d", s.dropsSeen)
	}
	if st := h.read(t); st.Resets < 1 {
		t.Fatalf("status 里必须带被重置次数给用户看：%+v", st)
	}
	// 每一次被重置都要有一次重设：Set(1) 的次数至少比初始那一次多
	var on int
	for _, v := range s.sets {
		if v == 1 {
			on++
		}
	}
	if on < 2 {
		t.Fatalf("被重置后没有重设回去：%v", s.sets)
	}
}

// 热压力告警必须走还原，并且把理由留在 status 里。
func TestThermalWarningRestoresWithReason(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	s.warn = true
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: time.Hour, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := h.read(t)
	if st.Reason != "thermal" {
		t.Fatalf("理由必须留在 status 里：%+v", st)
	}
	if st.Phase != PhaseDone {
		t.Fatalf("守卫触发的正常收尾算 done：%+v", st)
	}
}

// 还原没还原掉，是最需要喊出来的一种失败（机器会醒着待在包里）。
func TestRestoreReadbackNotZeroIsAnError(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	s.ignoreUnset = true
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 20 * time.Millisecond, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	err := rc.Run(context.Background())
	if err == nil {
		t.Fatal("还原后回读仍为 1 必须报错")
	}
	if st := h.read(t); st.Phase != PhaseFailed {
		t.Fatalf("%+v", st)
	}
	if s.sleepCount() != 0 {
		t.Fatal("标志还在 1 的时候不许补睡（那就不是还原）")
	}
}

// ctx 取消（进程要退了）也必须走还原那一步，绝不裸退。
func TestContextCancelStillRestores(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: time.Hour, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for i := 0; i < 2000 && s.currentFlag() != 1; i++ {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	if err := rc.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if s.lastSet() != 0 {
		t.Fatalf("退出前必须还原：%v", s.sets)
	}
}

// 补睡那一步的两个前提，单独钉住：盖子还合着、标志确实已经回到 0。
// 第二个前提是防"取消后立刻又开一次"的竞态：新一轮把标志写回 1 了，
// 这一轮再补睡就等于把用户刚要起的活睡掉。
func TestShouldSleepNowNeedsBothPreconditions(t *testing.T) {
	for _, tc := range []struct {
		lid  bool
		flag int
		want bool
	}{
		{true, 0, true},
		{false, 0, false},
		{true, 1, false},
		{false, 1, false},
	} {
		if got := shouldSleepNow(tc.lid, tc.flag); got != tc.want {
			t.Errorf("lid=%v flag=%d got %v want %v", tc.lid, tc.flag, got, tc.want)
		}
	}
}

// 不限时长这一档的全部安全性压在"还有个管家活着"这句话上：
// 凭据（claim 文件的时间戳）一断，root 半边必须自己还原，不许留着一个没人认领的 1。
// 这条替代了时长上限在定时档里干的那个活 —— 上限防的是"忘了关"，
// 而不限时长把"忘了关"换成了"没人看着就自己收"，防的是同一件事。
func TestUnlimitedRestoresWhenClaimGoesStale(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	claim := filepath.Join(h.dir, "lid.claim")
	if err := TouchClaim(claim, 0); err != nil {
		t.Fatal(err)
	}
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Unlimited: true, ClaimFile: claim, ClaimWindow: 40 * time.Millisecond,
		Thresholds: defTh(), Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	stop := make(chan struct{})
	go func() { // 管家活着 80 毫秒，然后退：之后再没人摸过这份凭据
		for {
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
				_ = TouchClaim(claim, 0)
			}
		}
	}()
	// 心跳自己到点停，不留待办：Run 可能在凭据过期那一刻就返回，
	// 到那时还挂着一个会 close(stop) 的定时器，就是测试自己造出来的二次 close。
	time.AfterFunc(80*time.Millisecond, func() {
		select {
		case <-stop:
		default:
			close(stop)
		}
	})
	defer func() {
		select {
		case <-stop:
		default:
			close(stop)
		}
	}()
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.lastSet() != 0 {
		t.Fatalf("凭据断了必须还原：%v", s.sets)
	}
	if st := h.read(t); st.Reason != ReasonNoKeeper {
		t.Fatalf("要能看出来是没管家了才收的手，而不是到期：%+v", st)
	}
	if st := h.read(t); st.Until.IsZero() != true {
		t.Fatalf("不限时长没有到期时间：%+v", st)
	}
}

// 反过来：凭据一直新，时长上限就不许生效。这一条是"不限"两个字的正面证据 ——
// 上限被压到 20 毫秒，跑满 100 毫秒还留着 1，才叫没按时长收口。
func TestUnlimitedHoldsPastCapWhileClaimFresh(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	claim := filepath.Join(h.dir, "lid.claim")
	// 和 Enable 那一路一样：动手之前先落一次心跳，否则 root 半边第一眼就看见"没人认领"。
	if err := TouchClaim(claim, 0); err != nil {
		t.Fatal(err)
	}
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Unlimited: true, ClaimFile: claim, ClaimWindow: time.Minute,
		Thresholds: config.Thresholds{LowBatteryPct: 20, MaxDuration: 20 * time.Millisecond, MaxDurationBlind: 10 * time.Millisecond},
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	go func() {
		for i := 0; i < 2000 && s.currentFlag() != 1; i++ {
			time.Sleep(time.Millisecond)
		}
		for i := 0; i < 40; i++ { // 80~100 毫秒：远超 20 毫秒那把上限
			time.Sleep(2 * time.Millisecond)
			if err := TouchClaim(claim, 0); err != nil {
				return
			}
		}
		_ = os.WriteFile(h.cancel(), []byte("stop"), 0o600)
	}()
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := h.read(t); st.Reason != ReasonCancel {
		t.Fatalf("它该是被我们叫停的，不是自己到点的：%+v", st)
	}
	if s.sleepCount() != 0 {
		t.Fatalf("盖子开着不许补睡：%d", s.sleepCount())
	}
}

// 一份压根没摸过的凭据＝当场过期：不限时长不许在"没人认领"的情况下把 1 留下。
func TestUnlimitedWithoutClaimStopsAtOnce(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Unlimited: true, ClaimFile: filepath.Join(h.dir, "never-touched"), ClaimWindow: time.Minute,
		Thresholds: defTh(), Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.lastSet() != 0 {
		t.Fatalf("没凭据就该立刻收手：%v", s.sets)
	}
	if st := h.read(t); st.Reason != ReasonNoKeeper {
		t.Fatalf("%+v", st)
	}
}

// 定时档没这条约束：它靠到期收口，不靠心跳。claim 文件压根不给也不许出事。
func TestTimedModeIgnoresClaim(t *testing.T) {
	h := newHarness(t)
	s := newSim()
	rc := NewRootChild(RootDeps{
		Cmd: s, Read: s, CancelFile: h.cancel(), StatusFile: h.status,
		Duration: 30 * time.Millisecond, ClaimFile: filepath.Join(h.dir, "never-touched"),
		ClaimWindow: time.Millisecond, Thresholds: defTh(),
		Sleep: 5 * time.Millisecond, ReconsiderWindow: time.Millisecond,
	})
	if err := rc.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := h.read(t); st.Reason != ReasonDuration {
		t.Fatalf("定时档该按到期收口：%+v", st)
	}
}

// 凭据这把尺子本身：没文件＝不过期才算新；时间戳超出窗口＝旧。
func TestClaimFreshness(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "lid.claim")
	now := time.Now()
	if claimFresh(p, now, time.Minute) {
		t.Fatal("文件都不在，不许当新")
	}
	if err := TouchClaim(p, 0); err != nil {
		t.Fatal(err)
	}
	if !claimFresh(p, now.Add(time.Second), time.Minute) {
		t.Fatal("刚摸过的该算新")
	}
	old := now.Add(-10 * time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	if claimFresh(p, now, time.Minute) {
		t.Fatal("十分钟没人心跳，该算旧的")
	}
}

// every 这把节流：一秒一趟巡检不该真写一秒一次磁盘（那正好把机器想省的那点电叫醒）。
func TestClaimTouchHonorsThrottle(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lid.claim")
	if err := TouchClaim(p, time.Hour); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := TouchClaim(p, time.Hour); err != nil {
		t.Fatal(err)
	}
	fi2, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !fi2.ModTime().Equal(fi.ModTime()) {
		t.Fatalf("一小时节流内不该真落盘：%v → %v", fi.ModTime(), fi2.ModTime())
	}
	// 节流外（every=0）必须落：不然心跳永远停在第一次，凭据早就旧了却没人续
	if err := TouchClaim(p, 0); err != nil {
		t.Fatal(err)
	}
	if fi3, _ := os.Stat(p); fi3.ModTime().Equal(fi.ModTime()) {
		t.Fatal("不节流时必须写下去")
	}
}

// 时钟往回跳（笔记本睡醒对时、NTP 校正都是常态）不许把刚摸过的心跳算成过期。
// 判成过期的后果是"没人喊停却自己收了手"，而屏幕上只剩一句"未生效"——
// 这种坏法是查不出原因的，所以宁可漏判过期，不可误判过期。
func TestClaimFutureMtimeCountsFresh(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lid.claim")
	if err := TouchClaim(p, 0); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ahead := now.Add(10 * time.Minute)
	if err := os.Chtimes(p, ahead, ahead); err != nil {
		t.Fatal(err)
	}
	if !claimFresh(p, now, time.Minute) {
		t.Fatal("时间戳在未来＝时钟往回跳过，这一份明明刚摸过")
	}
}
