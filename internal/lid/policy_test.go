package lid

import (
	"testing"
	"time"

	"github.com/yuhox/steward/internal/config"
)

func th() config.Thresholds { return config.Default().Guards }

func base() Sample {
	return Sample{Now: time.Now(), SinceEnabled: time.Minute, LidClosed: false,
		SleepDisabled: 1, OnAC: true, BatteryPct: 88, ThermalReadable: true}
}

func TestKeepWhenNothingWrong(t *testing.T) {
	v := Decide(base(), th())
	if !v.Keep || v.Restore {
		t.Fatalf("%+v", v)
	}
}

// 三重守卫逐条：温度告警 / 低电量未接电 / 到期。每条都要"无条件还原"。
func TestGuardsAllRestore(t *testing.T) {
	cases := []struct {
		name   string
		mut    func(*Sample)
		reason string
	}{
		{"热告警", func(s *Sample) { s.ThermalWarned = true }, "thermal"},
		{"低电量未接电", func(s *Sample) { s.OnAC = false; s.BatteryPct = 15 }, "battery"},
		{"电量读不到且不接电", func(s *Sample) { s.OnAC = false; s.BatteryPct = -1 }, "battery"},
		{"到期", func(s *Sample) { s.SinceEnabled = 9 * time.Hour }, "expiry"},
	}
	for _, c := range cases {
		s := base()
		c.mut(&s)
		v := Decide(s, th())
		if v.Keep || !v.Restore {
			t.Errorf("%s: 该还原 %+v", c.name, v)
		}
		if v.Reason != c.reason {
			t.Errorf("%s: reason=%s 想要 %s", c.name, v.Reason, c.reason)
		}
	}
}

// 接了电就不该因为电量还原；低于阈值但接着电也不该。
func TestOnACIgnoresBatteryGuard(t *testing.T) {
	s := base()
	s.OnAC = true
	s.BatteryPct = 3
	if v := Decide(s, th()); !v.Keep {
		t.Fatalf("接着电，电量低不是理由：%+v", v)
	}
	// 未接电但电量还高：继续持有
	s.OnAC = false
	s.BatteryPct = 55
	if v := Decide(s, th()); !v.Keep {
		t.Fatalf("未接电但电量充足：%+v", v)
	}
}

// 本机实测（21:27 那轮）：还原成 0 之后盖子还合着，苹果不会补睡，机器会醒着待在包里。
// 所以"还原"在合盖状态下必须自带一次 sleepnow。
func TestRestoreWhileLidClosedMustSleepNow(t *testing.T) {
	s := base()
	s.LidClosed = true
	s.OnAC = false
	s.BatteryPct = 5
	v := Decide(s, th())
	if !v.Restore || !v.ThenSleepNow {
		t.Fatalf("合盖状态下还原必须补睡：%+v", v)
	}
	// 开着的时候不许补睡（那等于把用户正在跑的活睡掉）
	s.LidClosed = false
	if Decide(s, th()).ThenSleepNow {
		t.Fatal("开盖不许 sleepnow")
	}
}

// 这台机器 pmset -g therm 读不到（三行 No … recorded）。
// 读不到热压力时不许当作"凉快"，必须用更短的时长上限兜底。
func TestBlindThermalShortensWindow(t *testing.T) {
	s := base()
	s.ThermalReadable = false
	if v := Decide(s, th()); !v.Keep {
		t.Fatalf("2 小时以内还允许：%+v", v)
	}
	s.SinceEnabled = 3 * time.Hour
	v := Decide(s, th())
	if v.Keep || v.Reason != "thermal-blind-expiry" {
		t.Fatalf("读不到温度却跑了 3 小时，必须还原：%+v", v)
	}
}

// 值早就是 0：没有东西要还原，但也不算"在保护"。这一支故意 Restore=false，
// 因为对已经是 0 的系统再写一次 0 只会把"谁改的"搅浑。
func TestAlreadyOffIsNotArestore(t *testing.T) {
	s := base()
	s.SleepDisabled = 0
	v := Decide(s, th())
	if v.Keep || v.Restore || v.Reason != "already-off" {
		t.Fatalf("%+v", v)
	}
}

// 对账三态：这是界面的唯一真相来源。
func TestReconcileThreeStates(t *testing.T) {
	on := switchLike{want: true}
	off := switchLike{want: false}
	if got := Reconcile(on, 1); got != StateProtecting {
		t.Fatalf("%s", got)
	}
	// 登记为开、实时为 0（重启后、被系统重置、或 root 半边死了）：
	// 只能显示"未生效，需要重新开启"，最禁止的是显示"保护中"。
	if got := Reconcile(on, 0); got != StateNeedsAction {
		t.Fatalf("登记开+实时 0 必须是 needs-action，got %s", got)
	}
	if got := Reconcile(off, 0); got != StateOff {
		t.Fatalf("%s", got)
	}
	// 开关说没开，实时却是 1 —— 别人（或上一轮没还原干净的我们）留的，必须如实报
	if got := Reconcile(off, 1); got != StateUnknown {
		t.Fatalf("off+1 必须报 unknown（好让界面直说），got %s", got)
	}
}

type switchLike struct{ want bool }

func (s switchLike) WantOn(time.Time) bool { return s.want }

// 不限时长那一档：到点不再是理由，但低电量与热告警仍然是。
// 这一条是本产品最容易被做错的地方 —— "不限"两个字只撤掉时长这一把闸，
// 不许顺手把安全那两把一起撤了（撤了就是一台在包里跑到没电的机器）。
func TestUnlimitedSkipsExpiryButNotSafety(t *testing.T) {
	on := func(mut func(*Sample)) Verdict {
		s := base()
		s.Unlimited = true
		mut(&s)
		return Decide(s, th())
	}
	if v := on(func(s *Sample) { s.SinceEnabled = 30 * 24 * time.Hour }); !v.Keep || v.Restore {
		t.Fatalf("不限时长：持有多久都不该因为到点还原 %+v", v)
	}
	// 读不到热压力时那条更短的盲上限，同样不该在不限时长这一档生效
	if v := on(func(s *Sample) { s.ThermalReadable = false; s.SinceEnabled = 5 * time.Hour }); !v.Keep || v.Restore {
		t.Fatalf("不限时长：热压力读不到不该按时长收口 %+v", v)
	}
	// 但这两条不许跟着失效
	if v := on(func(s *Sample) { s.OnAC = false; s.BatteryPct = 5 }); !v.Restore || v.Reason != "battery" {
		t.Fatalf("不限时长不豁免低电量：%+v", v)
	}
	if v := on(func(s *Sample) { s.ThermalWarned = true }); !v.Restore || v.Reason != "thermal" {
		t.Fatalf("不限时长不豁免热告警：%+v", v)
	}
	// 定时那一档必须照旧按到点收口（别把 Unlimited 的豁免漏给定时档）
	if v := Decide(func() Sample { s := base(); s.SinceEnabled = 9 * time.Hour; return s }(), th()); !v.Restore || v.Reason != "expiry" {
		t.Fatalf("定时档的到期被改坏了：%+v", v)
	}
}
