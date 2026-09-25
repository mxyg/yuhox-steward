// Package daemon 是常驻核心的那口气：启动先把上一轮欠的账平掉，之后持续对账。
//
// 它不含任何"我以为状态如此"的缓存。界面看到的每个字都来自这一轮的实时读值——
// 老板的验收口径就是这一条：标志读出来是 0，界面就不许写"保护中"。
package daemon

import (
	"context"
	"log"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/keepawake"
	"github.com/yuhox/steward/internal/lid"
)

type Deps struct {
	Store      *action.Store
	ConfigPath string
	Read       lid.Reader
	// Set 写 SleepDisabled。非 root 时 pmset 会报错到 stderr 但仍然退 0，
	// 所以这个 error 只代表"命令没跑起来"，值有没有进去一律靠 Read 回读判定。
	Set   func(ctx context.Context, v int) error
	Hold  keepawake.Holder
	Paths config.Paths
	Now   func() time.Time
	Log   *log.Logger
}

type Status struct {
	Lid    lid.State `json:"lid"`
	Reason string    `json:"reason,omitempty"`
	// Flag 是实时值，不是意图值。界面任何一句话都得能从这两个字里推出来。
	Flag      int       `json:"sleepDisabled"`
	Resets    int       `json:"resets,omitempty"`
	Until     time.Time `json:"until,omitempty"`
	LidClosed bool      `json:"lidClosed,omitempty"`

	// 上次有登记没闭合，本次启动已经确认机器侧回到 0。
	LidRecoveryRolledBack bool `json:"lidRecoveryRolledBack,omitempty"`
	// 上次有登记没闭合，试了还原但回读仍是 1 —— 机器此刻真的不休眠，必须直说。
	LidRecoveryPending bool `json:"lidRecoveryPending,omitempty"`

	KeepAwake       bool `json:"keepAwake"`       // 开关意图
	KeepAwakeActive bool `json:"keepAwakeActive"` // 断言真的挂在这个进程上
}

type Daemon struct {
	deps   Deps
	Status Status
	svc    *lid.Service
}

func New(d Deps) *Daemon {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Paths.Run == "" {
		d.Paths = config.DataDir()
	}
	return &Daemon{deps: d, svc: lid.NewService(lid.ServiceDeps{
		Store: d.Store, ConfigPath: d.ConfigPath, Read: d.Read, Paths: d.Paths, Now: d.Now,
	})}
}

// Startup 的顺序是安全相关的，不许调换：
// ① 扫未闭合登记 → ② 把标志还原到 0 并回读确认 → ③ 才谈开任何新东西。
//
// 这里不弹窗：核心可能刚在登录时被 LaunchAgent 起来，那时没人点得到按钮。
// 还原没落实就留下未闭合记录 + 把 LidRecoveryPending 摆进状态，让界面去要求一次授权。
func (d *Daemon) Startup(ctx context.Context) error {
	records := d.deps.Store.Unsettled()
	d.Status.LidRecoveryRolledBack = false
	d.Status.LidRecoveryPending = false
	for _, r := range records {
		if r.Capability != lid.Capability {
			continue
		}
		if v := d.deps.Read.SleepDisabled(ctx); v != 0 {
			if err := d.deps.Set(ctx, 0); err != nil {
				d.logf("未闭合记录 %s 的还原命令没跑起来：%v", r.ID, err)
			}
			// 回读是唯一凭据。写了就算成了，是这个设计里最不能犯的错。
			if after := d.deps.Read.SleepDisabled(ctx); after != 0 {
				d.Status.LidRecoveryPending = true
				d.logf("未闭合记录 %s：已试还原但回读仍为 %d，标志还留在 1（需要一次授权才能归零）", r.ID, after)
				continue
			}
		}
		if err := d.deps.Store.Settle(r.ID, action.RolledBack); err != nil {
			d.logf("未闭合记录 %s 还原成功但登记闭合失败：%v", r.ID, err)
			d.Status.LidRecoveryPending = true
			continue
		}
		d.Status.LidRecoveryRolledBack = true
		d.logf("上次登记未闭合（%s），SleepDisabled 已确认为 0", r.ID)
	}
	d.Tick(ctx)
	return nil
}

// Tick 是唯一的对账入口：每次都重新读文件、重新读系统。
func (d *Daemon) Tick(ctx context.Context) Status {
	cfg, err := config.Load(d.deps.ConfigPath)
	if err != nil {
		d.logf("配置读不出，按默认值对账：%v", err)
		cfg = config.Default()
	}
	st, v := d.svc.Status(ctx)
	d.Status.Lid = st
	d.Status.Flag = v.Flag
	d.Status.Resets = v.Resets
	d.Status.Until = v.Until
	if v.LidClosed != nil {
		d.Status.LidClosed = *v.LidClosed
	}
	// 每次覆盖，不许留着上一轮的原因：原因是会消失的，界面不能显示一件已经不存在的事。
	d.Status.Reason = v.Reason
	// 启动欠账的口径优先于运行中的原因：那是"现在这台机器不休眠"，别的都靠后。
	if d.Status.LidRecoveryPending {
		d.Status.Reason = "上次登记未闭合，本次还原未落实（标志仍为 1）"
	}

	wanted := cfg.KeepAwake.WantOn(d.deps.Now())
	d.Status.KeepAwake = wanted
	d.applyKeepAwake(cfg)
	return d.Status
}

// 开关说了要常亮才建断言；开关说没开就撤。断言挂在活进程上，进程没了苹果自己收——
// 所以核心崩溃不会留下一台永不休眠的机器，这里也就不需要任何"退出清理"的承诺。
func (d *Daemon) applyKeepAwake(cfg config.Config) {
	if d.deps.Hold == nil {
		return
	}
	if !cfg.KeepAwake.WantOn(d.deps.Now()) {
		if d.deps.Hold.Held() {
			if err := d.deps.Hold.Release(); err != nil {
				d.logf("撤断言失败：%v（句柄仍留着，下次巡检继续试）", err)
			}
		}
		d.Status.KeepAwakeActive = d.deps.Hold.Held()
		return
	}
	m := keepawake.ModeSystemIdle
	if cfg.KeepAwake.KeepDisplay {
		m = keepawake.ModeDisplayAndSystem
	}
	// 幂等由 Holder 保证，但巡检重复调 Hold 一样是噪声（每次都是一条 IOKit 调用），
	// 所以这里也挡一道：只有没持有、或持有的模式不对，才动手。
	if !d.deps.Hold.Held() || d.deps.Hold.Mode() != m {
		if err := d.deps.Hold.Hold(m); err != nil {
			d.logf("建常亮断言失败：%v", err)
		}
	}
	d.Status.KeepAwakeActive = d.deps.Hold.Held() && d.deps.Hold.Mode() == m
}

func (d *Daemon) Loop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.Tick(ctx)
		}
	}
}

func (d *Daemon) logf(f string, a ...any) {
	if d.deps.Log != nil {
		d.deps.Log.Printf(f, a...)
	}
}
