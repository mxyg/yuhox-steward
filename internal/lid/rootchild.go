package lid

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

// ErrFlagNotSet：授权点了"好"，但值没进去（非 root、被策略挡、或命令办砸了却退 0）。
var ErrFlagNotSet = errors.New("写进去之后回读不是 1，没开成")

var ErrRestoreNotConfirmed = errors.New("还原后回读仍不是 0：标志还留在 1，请手动执行 /usr/bin/pmset -a disablesleep 0")

type Commander interface {
	Set(ctx context.Context, v int) error
	SleepNow(ctx context.Context) error
}

// SysCommander 是真的那一条路。
//
// 注意：这里的 error 只代表"命令没能跑起来"，不代表"值改对了"——这台机器上
// pmset 非 root 时报错打到 stderr 仍然退 0。判定一律由调用方回读。
type SysCommander struct{ R execx.Runner }

func (c SysCommander) Set(ctx context.Context, v int) error {
	_, _, err := c.R.Run(ctx, sysinfo.Pmset, "-a", "disablesleep", strconv.Itoa(v))
	return err
}

func (c SysCommander) SleepNow(ctx context.Context) error {
	_, _, err := c.R.Run(ctx, sysinfo.Pmset, "sleepnow")
	return err
}

// Reader 把 sysinfo.Probe 收窄成 root 半边需要的四个读数。
type Reader interface {
	SleepDisabled(context.Context) int
	LidClosed(context.Context) bool
	Power(context.Context) (bool, int)
	Thermal(context.Context) (bool, bool)
}

type ProbeReader struct{ P sysinfo.Probe }

func (p ProbeReader) SleepDisabled(ctx context.Context) int {
	v, _ := p.P.SleepDisabledNow(ctx)
	return v
}

func (p ProbeReader) LidClosed(ctx context.Context) bool {
	c, _ := p.P.LidClosed(ctx)
	return c
}

func (p ProbeReader) Power(ctx context.Context) (bool, int) {
	ac, pct, _ := p.P.Power(ctx)
	return ac, pct
}

func (p ProbeReader) Thermal(ctx context.Context) (bool, bool) {
	w, r, _ := p.P.ThermalStatus(ctx)
	return w, r
}

// 阶段与理由。另一半边（未提权的主进程）只靠这个文件判断 root 那半边在干什么，
// 所以每一次状态变化都要落盘，且文件必须永远可解析。
const (
	PhaseSetting   = "setting"
	PhaseHolding   = "holding"
	PhaseRestoring = "restoring"
	PhaseDone      = "done"
	PhaseFailed    = "failed"
)

const (
	ReasonCancel   = "cancel"
	ReasonDuration = "duration"
	ReasonContext  = "context"
	// ReasonNoKeeper：不限时长那一档的心跳断了 —— 界面和常驻核心都不在了，
	// 没人能替这一趟还原，所以自己收。status 里留着它，是为了下次开界面能答
	// "上次为什么睡了"，而不是让人对着一个开关猜。
	ReasonNoKeeper = "no-keeper"
	// 失败那四条同样是给人看的字：它们落进 status.json 的 reason，
	// 界面那一层要翻成人话 —— 尤其最后一条，那意味着机器现在合盖不会睡。
	ReasonSetFailed       = "set-failed"
	ReasonReadbackNot1    = "readback-not-1"
	ReasonRestoreFailed   = "restore-failed"
	ReasonRestoreReadback = "restore-readback-not-0"
)

type Status struct {
	Phase     string    `json:"phase"`
	Reason    string    `json:"reason,omitempty"`
	Flag      int       `json:"flag"`
	Resets    int       `json:"resets"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"startedAt"`
	Until     time.Time `json:"until"`
	// Unlimited：这一趟没有到期时间。另一半边靠它决定印"到点自动还原"还是印"不限时长"。
	// 不许拿"Until 是零值"去猜：零串在 JSON 里既可能是"没有到期"，也可能是没写进去过，
	// 而这两种话在用户屏幕上印成同一个意思就是说谎。
	Unlimited bool `json:"unlimited,omitempty"`
}

type RootDeps struct {
	Cmd              Commander
	Read             Reader
	CancelFile       string
	StatusFile       string
	Duration         time.Duration // 这一次授权愿意持有的时长，由主进程按用户意图+阈值算出来
	Thresholds       config.Thresholds
	Sleep            time.Duration // 巡检间隔，生产用 2s，测试压小
	ReconsiderWindow time.Duration // 补睡前的反悔窗，生产用 10s
	// Unlimited：时长那两把闸不生效，改由下面这把心跳守。
	// 为什么要有这把：时长上限防的是"开了忘了关"，撤掉它就必须换一个顶得上的东西，
	// 否则 root 半边死了、标志留在 1，机器会在包里跑到没电。
	Unlimited   bool
	ClaimFile   string        // "还有管家活着"的凭据，判据是 mtime
	ClaimWindow time.Duration // 多久没被摸过就算没人认领
}

type RootChild struct {
	d      RootDeps
	status Status
}

func NewRootChild(d RootDeps) *RootChild {
	if d.Sleep <= 0 {
		d.Sleep = 2 * time.Second
	}
	if d.ReconsiderWindow <= 0 {
		d.ReconsiderWindow = 10 * time.Second
	}
	if d.ClaimWindow <= 0 {
		d.ClaimWindow = DefaultClaimWindow
	}
	now := time.Now()
	st := Status{PID: os.Getpid(), StartedAt: now, Flag: -1, Unlimited: d.Unlimited}
	if !d.Unlimited {
		// 不限时长没有"到几点"可印，也不许印一个"一万年以后"骗界面。
		st.Until = now.Add(d.Duration)
	}
	return &RootChild{d: d, status: st}
}

// Run 必须在同一次授权里把"开 → 回读 → 盯梢 → 还原 → 必要时补睡"全部办完。
//
// 这条不许拆：收尾再弹一次窗 = 人已经合盖走开 = 没人点 = 标志永久留在 1。
// 所以失败路径也要走完还原，唯一可以不带还原就返回的是"值压根没进去"。
//
// 一个关键约定：status/cancel 都放在用户自己的目录里（root 写出来的文件用户读得到、
// 也删得掉，删的权限看目录），因此不需要 chown，也绝不能让 root 去写
// config.json/actions.jsonl —— 那会留下用户改不动的文件。
func (r *RootChild) Run(ctx context.Context) error {
	r.write(ctx, PhaseSetting, "")
	if err := r.d.Cmd.Set(ctx, 1); err != nil {
		r.write(ctx, PhaseFailed, ReasonSetFailed)
		return err
	}
	if v := r.d.Read.SleepDisabled(ctx); v != 1 {
		// 点了"好"但值没进去。这一步之后没有东西需要还原（值本来就不是 1），
		// 但仍然写一次 0：把"也许值是 2/别的怪东西"这种边角扫平，别留下半成品。
		_ = r.d.Cmd.Set(ctx, 0)
		r.write(ctx, PhaseFailed, ReasonReadbackNot1)
		return ErrFlagNotSet
	}

	resets := 0
	reason := r.hold(ctx, &resets)
	r.status.Resets = resets

	r.write(ctx, PhaseRestoring, reason)
	if err := r.d.Cmd.Set(ctx, 0); err != nil {
		r.write(ctx, PhaseFailed, ReasonRestoreFailed)
		return err
	}
	if v := r.d.Read.SleepDisabled(ctx); v != 0 {
		r.write(ctx, PhaseFailed, ReasonRestoreReadback)
		return ErrRestoreNotConfirmed
	}

	// 还原成功了，还要看盖子：本机实测苹果清标志但不重算合盖事件，
	// 不补睡机器就会醒着待在包里跑到没电。留一个反悔窗，让人有机会开盖或重开。
	r.sleepIfStillClosed(ctx)

	r.write(ctx, PhaseDone, reason)
	return nil
}

// hold 返回"为什么停"的理由字符串；空串表示没人喊停（不该发生，循环总会 return）。
func (r *RootChild) hold(ctx context.Context, resets *int) string {
	start := time.Now()
	for {
		select {
		case <-ctx.Done():
			return ReasonContext
		default:
		}
		if _, err := os.Stat(r.d.CancelFile); err == nil {
			// 取消文件由主进程负责删除：新一轮起跑前一定会先清掉它，
			// 否则下一轮刚起来就看见旧的取消标记。
			return ReasonCancel
		}
		if r.d.Unlimited && !claimFresh(r.d.ClaimFile, time.Now(), r.d.ClaimWindow) {
			// 不限时长换掉的是"到点自己收"，顶上它的是"没人看着就收"。
			// 心跳断了＝界面退了、常驻核心也不在＝这一趟没人认领，标志不许留在 1。
			return ReasonNoKeeper
		}

		flag := r.d.Read.SleepDisabled(ctx)
		if flag == 0 {
			// 被系统自己改回 0（电源/显示拓扑变化时会发生）。按用户意图重设，
			// 并把次数计给用户看——"还是睡过去了"要能区分是被重置还是挡不住。
			*resets++
			_ = r.d.Cmd.Set(ctx, 1)
			flag = r.d.Read.SleepDisabled(ctx)
		}

		if d := r.d.Duration; !r.d.Unlimited && d > 0 && time.Since(start) >= d {
			return ReasonDuration
		}

		warn, readable := r.d.Read.Thermal(ctx)
		ac, pct := r.d.Read.Power(ctx)
		v := Decide(Sample{
			Now: time.Now(), SinceEnabled: time.Since(start), LidClosed: r.d.Read.LidClosed(ctx),
			SleepDisabled: flag, OnAC: ac, BatteryPct: pct,
			ThermalWarned: warn, ThermalReadable: readable, Unlimited: r.d.Unlimited,
		}, r.d.Thresholds)
		r.status.Reason = v.Reason
		r.status.Resets = *resets
		if v.Restore {
			return v.Reason
		}
		if !v.Keep && v.Reason != ReasonAlreadyOff {
			return v.Reason
		}
		r.write(ctx, PhaseHolding, "")
		select {
		case <-ctx.Done():
			return ReasonContext
		case <-time.After(r.d.Sleep):
		}
	}
}

func (r *RootChild) sleepIfStillClosed(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(r.d.ReconsiderWindow):
	}
	if !shouldSleepNow(r.d.Read.LidClosed(ctx), r.d.Read.SleepDisabled(ctx)) {
		return
	}
	_ = r.d.Cmd.SleepNow(ctx)
}

// shouldSleepNow 的两个前提：盖子还合着，且标志确实回到 0。
// 后一个前提是防"取消后立刻又开一次"的竞态——新一轮已经把标志写回 1 了，
// 这一轮再补睡就等于把用户刚要起的活睡掉。
func shouldSleepNow(lidClosed bool, flag int) bool {
	return lidClosed && flag == 0
}

// write 落一次状态。原子替换：另一半边随时在读，半份 JSON 会被读成"不知道"。
func (r *RootChild) write(ctx context.Context, phase, reason string) {
	r.status.Phase = phase
	if reason != "" {
		r.status.Reason = reason
	}
	r.status.Flag = r.d.Read.SleepDisabled(ctx)
	b, err := json.Marshal(r.status)
	if err != nil {
		return
	}
	tmp := r.d.StatusFile + ".tmp"
	if err := os.MkdirAll(filepath.Dir(r.d.StatusFile), 0o700); err != nil {
		return
	}
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, r.d.StatusFile)
}
