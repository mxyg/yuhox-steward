package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/keepawake"
	"github.com/yuhox/steward/internal/lid"
)

// holderStub 故意做成「数得出调用次数」的真状态机：
// 断言不该每次巡检都叠一条，所以 Hold 的计数本身就是被测性质。
type holderStub struct {
	modes   []keepawake.Mode
	rel     int
	cur     keepawake.Mode
	failErr error
}

func (h *holderStub) Hold(m keepawake.Mode) error {
	if h.failErr != nil {
		return h.failErr
	}
	h.modes = append(h.modes, m)
	h.cur = m
	return nil
}

func (h *holderStub) Release() error {
	h.rel++
	h.cur = keepawake.ModeNone
	return nil
}

func (h *holderStub) Held() bool           { return len(h.modes) > h.rel }
func (h *holderStub) Mode() keepawake.Mode { return h.cur }

type fakeRead struct {
	flag   int
	closed bool
}

func (f fakeRead) SleepDisabled(context.Context) int    { return f.flag }
func (f fakeRead) LidClosed(context.Context) bool       { return f.closed }
func (f fakeRead) Power(context.Context) (bool, int)    { return true, 90 }
func (f fakeRead) Thermal(context.Context) (bool, bool) { return false, false }

// flagRead 是"写了就真的变"的那台机器；stuck=true 时模拟非 root 的 pmset：
// 命令跑起来、stderr 报错、退码 0，值一动不动。daemon 必须靠回读把这两种分开。
type flagRead struct {
	mu     sync.Mutex
	flag   int
	stuck  bool
	closed bool
}

func (f *flagRead) write(v int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.stuck {
		f.flag = v
	}
}

func (f *flagRead) SleepDisabled(context.Context) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flag
}

func (f *flagRead) LidClosed(context.Context) bool       { return f.closed }
func (f *flagRead) Power(context.Context) (bool, int)    { return true, 90 }
func (f *flagRead) Thermal(context.Context) (bool, bool) { return false, false }

func openStore(t *testing.T, dir string) *action.Store {
	t.Helper()
	st, err := action.Open(filepath.Join(dir, "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func fixedNow() func() time.Time {
	return func() time.Time { return time.Unix(1700000000, 0) }
}

func TestStartupRestoresUnsettled(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	if err := st.Append(action.Record{ID: "x", Capability: lid.Capability, State: action.Applied}); err != nil {
		t.Fatal(err)
	}

	cmds := []int{}
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	r := &flagRead{flag: 1}
	d := New(Deps{
		Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: r,
		Set: func(_ context.Context, v int) error {
			cmds = append(cmds, v)
			r.write(v)
			return nil
		},
		Hold: &holderStub{},
		Now:  fixedNow(),
	})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(cmds) == 0 || cmds[0] != 0 {
		t.Fatalf("启动第一步就得把标志写回 0：%v", cmds)
	}
	if !d.Status.LidRecoveryRolledBack {
		t.Fatal("必须告诉界面「上次没闭合、已自动还原」")
	}
	// 记录必须真的闭合，否则下次启动又当作欠账重来一遍，日志里的「已还原」永远是空的。
	st.Close()
	reopened, err := action.Open(filepath.Join(dir, "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if u := reopened.Unsettled(); len(u) != 0 {
		t.Fatalf("还原成功后不该留未闭合记录：%+v", u)
	}
}

// 还原写了 0，回读仍是 1（非 root 的 pmset 就是这种：报错打到 stderr、退码 0）。
// 这时候绝不许把记录闭合掉——那是把「机器还欠着」擦干净。
func TestStartupDoesNotClaimRestoreWithoutReadback(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	if err := st.Append(action.Record{ID: "y", Capability: lid.Capability, State: action.Applied}); err != nil {
		t.Fatal(err)
	}
	setRan := 0
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	r := &flagRead{flag: 1, stuck: true}
	d := New(Deps{
		Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: r,
		Set: func(context.Context, int) error {
			setRan++
			return nil // 命令跑起来了，值没进去
		},
		Hold: &holderStub{},
		Now:  fixedNow(),
	})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if setRan != 1 {
		t.Fatalf("该试一次还原，got %d", setRan)
	}
	if d.Status.LidRecoveryRolledBack {
		t.Fatal("回读还是 1，不许报「已还原」")
	}
	if !d.Status.LidRecoveryPending {
		t.Fatal("必须报「还原没落实，标志仍为 1」")
	}
	st.Close()
	reopened, err := action.Open(filepath.Join(dir, "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if u := reopened.Unsettled(); len(u) != 1 || u[0].ID != "y" {
		t.Fatalf("没确认就欠着，记录必须留在未闭合：%+v", u)
	}
}

// 值已经是 0 的欠账不需要再写一次 0（每次写都是 root 命令，白写还会污染电源日志）。
func TestStartupSkipsWriteWhenFlagAlreadyZero(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	if err := st.Append(action.Record{ID: "z", Capability: lid.Capability, State: action.Intent}); err != nil {
		t.Fatal(err)
	}
	setRan := 0
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set: func(context.Context, int) error {
			setRan++
			return nil
		},
		Hold: &holderStub{},
		Now:  fixedNow()})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if setRan != 0 {
		t.Fatal("已经是 0 还写一次 0，是在制造无人要求的 root 命令")
	}
	if !d.Status.LidRecoveryRolledBack {
		t.Fatal("机器侧已经是安全态，该报「本次启动把账平了」")
	}
}

// 重启之后：意图还是开的，实时值没了——不许自动再弹一次窗，
// 也不许显示「保护中」。只能是需要重新开启。
func TestStartupAfterRebootShowsNeedsAction(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.Lid = config.Switch{Enabled: true, Until: time.Now().Add(time.Hour)}
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	setRan := 0
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set: func(context.Context, int) error {
			setRan++
			return nil
		},
		Hold: &holderStub{},
		Now:  func() time.Time { return time.Now() }})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := d.Tick(context.Background()).Lid; got != lid.StateNeedsAction {
		t.Fatalf("重启后该是需要重新开启，got %s", got)
	}
	if setRan != 0 {
		t.Fatal("没有欠账就不许动标志")
	}
}

// 常亮的开关同样要落断言：开着 → Hold 一次；关掉 → Release 一次。
func TestKeepAwakeFollowsIntent(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.KeepAwake = config.Switch{Enabled: true}
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	h := &holderStub{}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set:  func(context.Context, int) error { return nil },
		Hold: h,
		Now:  func() time.Time { return time.Now() }})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(h.modes) != 1 {
		t.Fatalf("开关开着该建一次断言，got %d", len(h.modes))
	}
	if h.modes[0] != keepawake.ModeSystemIdle {
		t.Fatalf("没勾屏幕常亮就该是防空闲休眠，got %v", h.modes[0])
	}
	if !d.Tick(context.Background()).KeepAwakeActive {
		t.Fatal("断言挂着就该报 active")
	}
	d.Tick(context.Background())
	if len(h.modes) != 1 {
		t.Fatalf("巡检不许重复建（Holder.Hold 自身幂等，这里也不许多调）：%d", len(h.modes))
	}

	c.KeepAwake.Enabled = false
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	d.Tick(context.Background())
	if h.rel == 0 {
		t.Fatal("开关关了该撤断言")
	}
	if d.Tick(context.Background()).KeepAwakeActive {
		t.Fatal("撤掉了还报 active 就是在骗界面")
	}
}

// 勾了屏幕常亮 → 断言模式要跟着换。"换模式先撤后建"是 Holder 自己的不变量
// （keepawake 包内已测），这里只测核心的那一条：模式跟着开关走，且一次换档只叫一次 Hold。
func TestKeepAwakeModeSwitchFollowsSwitch(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.KeepAwake = config.Switch{Enabled: true}
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	h := &holderStub{}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set:  func(context.Context, int) error { return nil },
		Hold: h,
		Now:  func() time.Time { return time.Now() }})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.KeepAwake.KeepDisplay = true
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	d.Tick(context.Background())
	if len(h.modes) != 2 || h.modes[1] != keepawake.ModeDisplayAndSystem {
		t.Fatalf("换模式该再建一次显示档：%v", h.modes)
	}
	if h.cur != keepawake.ModeDisplayAndSystem {
		t.Fatalf("持有的模式必须跟着开关走，got %v", h.cur)
	}
	if !d.Tick(context.Background()).KeepAwakeActive {
		t.Fatal("模式已换成显示档，状态必须跟着认它")
	}
	d.Tick(context.Background())
	if len(h.modes) != 2 {
		t.Fatalf("模式没再变就不许继续建：%v", h.modes)
	}
}

// 建断言失败（比如平台没实现）时，开关是「意图开着」但界面不许看到 active。
func TestKeepAwakeFailureIsVisible(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.KeepAwake = config.Switch{Enabled: true}
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	h := &holderStub{failErr: errors.New("本平台尚未实现常亮")}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set:  func(context.Context, int) error { return nil },
		Hold: h,
		Now:  func() time.Time { return time.Now() }})
	if err := d.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := d.Tick(context.Background())
	if !s.KeepAwake {
		t.Fatal("意图确实开着")
	}
	if s.KeepAwakeActive {
		t.Fatal("断言没建成，不许报 active")
	}
}

func TestLoopStopsWithContext(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0},
		Set:  func(context.Context, int) error { return nil },
		Hold: &holderStub{},
		Now:  func() time.Time { return time.Now() }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Loop(ctx, 5*time.Millisecond); close(done) }()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ctx 取消后 Loop 没停")
	}
}

// 不限时长这一档的安全性压在"还有一个管家活着"上，常驻核心就是那个"管家"之一：
// 每一拍巡检都要摸一次心跳凭据。界面退了（用户关掉 app）而核心还在跑，
// 保护必须照旧不受影响 —— 少了这一笔，装成常驻的机器反而比不装更容易自己收手。
func TestTickRenewsClaimWhenUnlimited(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.Lid = config.Switch{Enabled: true} // 没有到期时间＝不限时长
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 1}, Set: func(context.Context, int) error { return nil },
		Hold: &holderStub{}, Now: func() time.Time { return time.Now() }})
	res := d.Tick(context.Background())
	if !res.Unlimited {
		t.Fatalf("状态里没带出这一档：%+v", res)
	}
	claim := d.ClaimPath()
	fi, err := os.Stat(claim)
	if err != nil {
		t.Fatalf("心跳凭据没落下（常驻核心就是管家，它活着就得让人看得见）：%v", err)
	}
	if time.Since(fi.ModTime()) > 5*time.Second {
		t.Fatalf("凭据时间戳不是刚摸的：%v", fi.ModTime())
	}
	// 路径必须和 lid.Service 用的是同一个：两边各自拼一遍，改一边就静默失联
	if claim != d.svc.ClaimPath() {
		t.Fatalf("daemon=%s service=%s", claim, d.svc.ClaimPath())
	}
}

// 反向：定时档与"根本没开"都不许留心跳文件。这一笔不是无害的写盘 ——
// 它每秒把磁盘从睡眠里叫一次，而省这点电正好是这台机器要干的事。
func TestTickDoesNotRenewClaimOtherwise(t *testing.T) {
	for name, sw := range map[string]config.Switch{
		"定时档":  {Enabled: true, Until: time.Now().Add(time.Hour)},
		"没开":    {},
		"过期了的": {Enabled: true, Until: time.Now().Add(-time.Minute)},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			st := openStore(t, dir)
			cfgP := filepath.Join(dir, "config.json")
			c := config.Default()
			c.Lid = sw
			if err := config.Save(cfgP, c); err != nil {
				t.Fatal(err)
			}
			d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
				Read: fakeRead{flag: 1}, Set: func(context.Context, int) error { return nil },
				Hold: &holderStub{}, Now: func() time.Time { return time.Now() }})
			res := d.Tick(context.Background())
			if res.Unlimited {
				t.Fatalf("%s 被当成了不限时长：%+v", name, res)
			}
			if _, err := os.Stat(d.ClaimPath()); err == nil {
				t.Fatalf("%s 不该写心跳文件", name)
			}
		})
	}
}

// 节流那一笔也要钉住：巡检一秒一拍，凭据窗口是 2 分钟，
// 每拍都真写盘＝每秒叫醒一次磁盘，而叫盘的正是这台机器想省的东西。
func TestTickClaimTouchIsThrottled(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	c := config.Default()
	c.Lid = config.Switch{Enabled: true}
	if err := config.Save(cfgP, c); err != nil {
		t.Fatal(err)
	}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 1}, Set: func(context.Context, int) error { return nil },
		Hold: &holderStub{}, Now: func() time.Time { return time.Now() }})
	d.Tick(context.Background())
	fi, err := os.Stat(d.ClaimPath())
	if err != nil {
		t.Fatal(err)
	}
	first := fi.ModTime()
	for i := 0; i < 5; i++ {
		d.Tick(context.Background())
	}
	fi2, _ := os.Stat(d.ClaimPath())
	if !fi2.ModTime().Equal(first) {
		t.Fatalf("连跑六拍把磁盘叫了六次：%v → %v", first, fi2.ModTime())
	}
}
