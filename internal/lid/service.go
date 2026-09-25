package lid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/elevate"
)

// Capability 是这张登记桌上本能力的名字。
const Capability = "lid-no-sleep"

var ErrNotInEffect = errors.New("授权给了但值没进到位：合盖保护未生效")

var ErrUntilInPast = errors.New("到期时间已经过去，没有可持有的窗口")

type ServiceDeps struct {
	Store      *action.Store
	ConfigPath string
	Read       Reader
	Elevate    func(ctx context.Context, script string) error
	WaitFlag   func(ctx context.Context, want int) bool
	Paths      config.Paths
	BinPath    func() string
	Now        func() time.Time
}

type Service struct {
	deps     ServiceDeps
	cancelFP string
}

func NewService(d ServiceDeps) *Service {
	if d.Elevate == nil {
		d.Elevate = func(context.Context, string) error { return errors.New("没接提权通道") }
	}
	if d.WaitFlag == nil {
		d.WaitFlag = defaultWaitFlag(d.Read)
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.BinPath == nil {
		d.BinPath = func() string {
			p, err := os.Executable()
			if err != nil {
				return ""
			}
			return p
		}
	}
	return &Service{
		deps:     d,
		cancelFP: filepath.Join(d.Paths.Run, "lid.cancel"),
	}
}

// defaultWaitFlag 给弹窗留人手点击的时间：最多 20 秒，每 500ms 回读一次。
func defaultWaitFlag(r Reader) func(context.Context, int) bool {
	return func(ctx context.Context, want int) bool {
		for i := 0; i < 40; i++ {
			if r.SleepDisabled(ctx) == want {
				return true
			}
			select {
			case <-ctx.Done():
				return false
			case <-time.After(500 * time.Millisecond):
			}
		}
		return false
	}
}

type View struct {
	State     State     `json:"state"`
	Flag      int       `json:"flag"`
	Resets    int       `json:"resets"`
	Until     time.Time `json:"until,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	LidClosed *bool     `json:"lidClosed,omitempty"`
	PID       int       `json:"pid,omitempty"`
}

// Enable 只做未提权这一侧的活：落意图 → 落登记 → 弹一次窗 → 回读定态。
//
// 还原不靠第二次弹窗，靠的是 root 半边自己在同一次授权里盯到期（见 rootchild.go）。
// 这条线是整个设计里最要命的一条：收尾再弹一次窗＝人已经合盖走开＝没人点＝标志永久留在 1。
func (s *Service) Enable(ctx context.Context, until time.Time) (State, error) {
	cfg, err := config.Load(s.deps.ConfigPath)
	if err != nil {
		return StateUnknown, err
	}
	d, err := s.holdDuration(ctx, cfg, until)
	if err != nil {
		return StateUnknown, err
	}
	before := s.deps.Read.SleepDisabled(ctx)
	now := s.deps.Now()
	rec := action.Record{
		ID:         "lid-" + now.UTC().Format("20060102-150405"),
		Capability: Capability,
		Intent:     "SleepDisabled=1",
		Before:     "SleepDisabled=" + strconv.Itoa(before),
		Cmd:        "/usr/bin/pmset -a disablesleep 1",
		Verify:     "回读 /usr/bin/pmset -g 的 SleepDisabled，缺键视为 0",
		Rollback:   "/usr/bin/pmset -a disablesleep 0；若盖子仍合着则再 /usr/bin/pmset sleepnow",
	}

	// 存下来的到期时间必须是守卫按下限收过的那一个：root 半边按 d 归零，
	// 若这里存的是原始请求，窗口一过对账就永远停在"未生效，需要重新开启"。
	cfg.Lid = config.Switch{Enabled: true, Until: now.Add(d), KeepDisplay: cfg.Lid.KeepDisplay}
	if err := config.Save(s.deps.ConfigPath, cfg); err != nil {
		return StateUnknown, err
	}
	// 先落 intent 再动手：进程死在任何一步，下次启动都读得到"这里欠一次还原"。
	rec.State = action.Intent
	if err := s.deps.Store.Append(rec); err != nil {
		return StateUnknown, err
	}

	script := elevate.Script(s.deps.BinPath(), []string{
		"lid-root",
		"--duration", d.String(),
		"--cancel", s.cancelFP,
		"--status", s.statusFP(),
		"--low-battery", strconv.Itoa(cfg.Guards.LowBatteryPct),
		"--max", cfg.Guards.MaxDuration.String(),
		"--max-blind", cfg.Guards.MaxDurationBlind.String(),
	})

	if err := os.MkdirAll(filepath.Dir(s.cancelFP), 0o700); err != nil {
		s.close(rec, action.Abandoned)
		s.unsetIntent()
		return StateUnknown, err
	}
	// 上一轮的取消标记必须清掉，否则新一轮刚起来就看见"该停"，白弹一次窗。
	if err := os.Remove(s.cancelFP); err != nil && !os.IsNotExist(err) {
		s.close(rec, action.Abandoned)
		s.unsetIntent()
		return StateUnknown, err
	}

	rec.State = action.Applied // 不算闭合：值可能正留在 1
	if err := s.deps.Store.Append(rec); err != nil {
		return StateUnknown, err
	}

	if err := s.deps.Elevate(ctx, script); err != nil {
		s.close(rec, action.Abandoned)
		s.unsetIntent()
		return StateNeedsAction, err
	}
	if !s.deps.WaitFlag(ctx, 1) {
		// 点了"好"而值没进去：机器侧不欠还原，登记就地闭合。
		s.close(rec, action.Abandoned)
		s.unsetIntent()
		return StateNeedsAction, ErrNotInEffect
	}
	s.close(rec, action.Verified)
	return StateProtecting, nil
}

// Disable 只写取消标记 + 关意图。第二次弹窗等于"还原永远不会发生"，是禁止的形态。
func (s *Service) Disable(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.cancelFP), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(s.cancelFP, []byte("disabled by user\n"), 0o600); err != nil {
		return err
	}
	s.unsetIntent()
	return nil
}

// Status 每次都实时读值 —— 绝不缓存"我开过"。这是界面唯一的真相来源。
func (s *Service) Status(ctx context.Context) (State, View) {
	cfg, _ := config.Load(s.deps.ConfigPath)
	flag := s.deps.Read.SleepDisabled(ctx)
	st := Reconcile(cfg.Lid, flag)
	lid := s.deps.Read.LidClosed(ctx)
	v := View{State: st, Flag: flag, Until: cfg.Lid.Until, LidClosed: &lid}
	if r, err := readStatusFile(s.statusFP()); err == nil {
		// root 半边活着就把它的口径并进来；不活着就只报实时值，不编。
		if r.Resets > 0 {
			v.Resets = r.Resets
			v.PID = r.PID
			if !r.Until.IsZero() && st == StateProtecting {
				v.Until = r.Until
			}
			if r.Reason != "" {
				v.Reason = r.Reason
			}
		}
	}
	return st, v
}

// holdDuration 算这一次交给 root 半边的持有时长：过去的时间直接拒绝，超上限的压住，
// 读不到热压力的（本机就是）压到更短的兜底上限。
// 传负数或"一万年"进去，root 半边会要么立刻到期、要么永远不到期，两个都是事故。
func (s *Service) holdDuration(ctx context.Context, cfg config.Config, until time.Time) (time.Duration, error) {
	d := cfg.Guards.MaxDuration
	if !until.IsZero() {
		d = until.Sub(s.deps.Now())
		if d <= 0 {
			return 0, ErrUntilInPast
		}
	}
	if d > cfg.Guards.MaxDuration {
		d = cfg.Guards.MaxDuration
	}
	if _, readable := s.deps.Read.Thermal(ctx); !readable {
		if d > cfg.Guards.MaxDurationBlind {
			d = cfg.Guards.MaxDurationBlind
		}
	}
	return d, nil
}

func (s *Service) statusFP() string {
	return filepath.Join(s.deps.Paths.Run, "lid.status.json")
}

// close 把一条动作闭合掉。写不进去只记日志级别的问题——它不影响机器侧安全，
// 真正危险的是"没有任何登记"，那已经由前面的 Append 挡住了。
func (s *Service) close(rec action.Record, st action.State) {
	rec.State = st
	_ = s.deps.Store.Append(rec)
}

func (s *Service) unsetIntent() {
	cfg, _ := config.Load(s.deps.ConfigPath)
	cfg.Lid.Enabled = false
	_ = config.Save(s.deps.ConfigPath, cfg)
}

func readStatusFile(p string) (Status, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(b, &st); err != nil {
		return Status{}, fmt.Errorf("status 文件读不出（root 半边写坏了？）：%w", err)
	}
	return st, nil
}
