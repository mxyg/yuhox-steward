// 这一文件是 §2.2 三重守卫唯一的落点：不碰 IO、不睡、不写系统，
// 只把"采回来的一帧"判成 继续持有 / 该还原 / 没东西可还原。
package lid

import (
	"time"

	"github.com/yuhox/steward/internal/config"
)

// 守卫那一路的理由 token。它们是 root 半边落盘的字，界面那一层要照着翻成人话，
// 所以名字得在外头够得着 —— 翻错了不如不翻，但"认不出来的 token"必须原样带出来。
const (
	ReasonThermal            = "thermal"
	ReasonBattery            = "battery"
	ReasonExpiry             = "expiry"
	ReasonThermalBlindExpiry = "thermal-blind-expiry"
	ReasonAlreadyOff         = "already-off"
)

// Sample 是一帧实时读数。BatteryPct=-1 表示读不到（台式机、或命令没吐数）。
type Sample struct {
	Now             time.Time
	SinceEnabled    time.Duration // 这次授权已经持有多久
	LidClosed       bool
	SleepDisabled   int
	OnAC            bool
	BatteryPct      int
	ThermalWarned   bool
	ThermalReadable bool
	// Unlimited：用户要的是"不限时长"这一档。它只撤掉时长那两把闸（到期、
	// 读不到热压力时的盲上限），低电量与热告警照旧还原 ——
	// 顺手多撤一把，留下的就是一台在包里跑到没电的机器。
	Unlimited bool
}

type Verdict struct {
	Keep         bool
	Restore      bool
	Reason       string
	ThenSleepNow bool
}

// Decide 的 case 顺序就是优先级。任何一条命中都无条件还原。
func Decide(s Sample, th config.Thresholds) Verdict {
	why := ""
	switch {
	case s.SleepDisabled == 0:
		// 值早就是 0：没东西要还原，但也绝不许算"在保护"。故意不再写一次 0——
		// 那只会把"这个 0 是谁留的"搅浑，而这条线的全部价值就在于说得清。
		return Verdict{Reason: ReasonAlreadyOff}
	case s.ThermalWarned:
		why = ReasonThermal
	case !s.OnAC && (s.BatteryPct < 0 || s.BatteryPct <= th.LowBatteryPct):
		// 电量读不到 + 不接电，按最保守处理：宁可不承诺长时间。
		why = ReasonBattery
	case !s.Unlimited && s.SinceEnabled >= th.MaxDuration:
		why = ReasonExpiry
	case !s.Unlimited && !s.ThermalReadable && s.SinceEnabled >= th.MaxDurationBlind:
		// 本机 pmset -g therm 三行全是 "No … recorded"，也就是读不到温度。
		// 读不到不许当作凉快，改用更短的时长上限兜底。不限时长那一档不用这把闸，
		// 顶上去的是"还有个管家活着"那条心跳（见 claim.go）。
		why = ReasonThermalBlindExpiry
	}
	if why == "" {
		return Verdict{Keep: true}
	}
	// 合盖状态下还原必须自带一次 sleepnow：苹果清标志但不重算合盖事件，
	// 不补睡机器就会醒着待在包里跑到没电（本机 21:27 那轮实测）。
	return Verdict{Restore: true, Reason: why, ThenSleepNow: s.LidClosed}
}

type State string

const (
	StateOff         State = "off"          // 没开，机器侧也不是 1
	StateProtecting  State = "protecting"   // 想开 且 实时确认为 1
	StateNeedsAction State = "needs-action" // 想开 但 实时为 0/缺键 —— 未生效，需重新开启
	StateUnknown     State = "unknown"      // 没想开 但实时是 1 —— 别人留的或我们没还原干净
)

// WantOn 由 config.Switch 实现：只回答"用户还想不想开着"。
type WantOn interface{ WantOn(time.Time) bool }

// Reconcile 是界面的唯一真相来源：每次调用都拿刚读回来的实时值重算，绝不缓存"我开过"。
// 最禁止的状态是"标志早就没了界面还写着保护中"，所以 flag 只能来自实时读数。
func Reconcile(w WantOn, flag int) State {
	want := w.WantOn(time.Now())
	switch {
	case want && flag == 1:
		return StateProtecting
	case want && flag == 0:
		return StateNeedsAction
	case !want && flag == 0:
		return StateOff
	default:
		return StateUnknown
	}
}
