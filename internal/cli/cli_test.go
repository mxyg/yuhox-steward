package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/lid"
	"github.com/yuhox/steward/internal/sysinfo"
)

// needs-action 的人读文案必须写"未生效，需要重新开启"，
// 最禁止的是显示"保护中"——这条测试盯的就是那一次误判。
func TestHumanCopyForNeedsAction(t *testing.T) {
	s := Human(lid.StateNeedsAction, Result{Flag: 0, Until: time.Now().Add(time.Minute)})
	for _, bad := range []string{"保护中", "已开启", "正在保护"} {
		if strings.Contains(s, bad) {
			t.Fatalf("needs-action 不许出现 %q：%s", bad, s)
		}
	}
	if !strings.Contains(s, "未生效") || !strings.Contains(s, "重新开启") {
		t.Fatalf("文案不对：%s", s)
	}
}

func TestHumanCopyForProtecting(t *testing.T) {
	s := Human(lid.StateProtecting, Result{Flag: 1, Resets: 2})
	if !strings.Contains(s, "保护中") {
		t.Fatalf("%s", s)
	}
	// 被系统重置过要如实报出来，不许悄悄替用户重设
	if !strings.Contains(s, "重置 2 次") {
		t.Fatalf("%s", s)
	}
	if !strings.Contains(s, "SleepDisabled=1") {
		t.Fatalf("保护中必须带上实测凭据：%s", s)
	}
}

func TestUnknownMeansSomeoneElseLeftItOn(t *testing.T) {
	s := Human(lid.StateUnknown, Result{Flag: 1})
	if !strings.Contains(s, "不是我们开的") {
		t.Fatalf("开关说没开而实时为 1，必须直说：%s", s)
	}
	if strings.Contains(s, "保护中") {
		t.Fatalf("不是我们开的不许说保护中：%s", s)
	}
}

func TestHumanCopyForOff(t *testing.T) {
	s := Human(lid.StateOff, Result{Flag: 0})
	if s != "合盖保护：未开启（系统实测 SleepDisabled=0）" {
		t.Fatalf("%q", s)
	}
}

// 老板定的那条硬口径：只要实时值是 0，任何态的文案都不许出现"保护中"。
// StateProtecting 不在这张表里——它成立的前提就是值为 1，由 lid.Reconcile 保证。
func TestNeverClaimsProtectingWhenFlagIsZero(t *testing.T) {
	for _, st := range []lid.State{lid.StateOff, lid.StateNeedsAction, lid.StateUnknown} {
		s := Human(st, Result{Flag: 0})
		if strings.Contains(s, "保护中") {
			t.Fatalf("%s 在实测 0 的情况下说了保护中：%s", st, s)
		}
	}
	if s := HumanKeepAwake(Result{Flag: 0}); strings.Contains(s, "保护中") {
		t.Fatalf("常亮那行不许替合盖下判断：%s", s)
	}
}

// 还原没落实是"此刻这台机器真的不会休眠"，文案必须比别的原因更靠前、更直白。
func TestHumanRecoveryPending(t *testing.T) {
	s := Human(lid.StateUnknown, Result{Flag: 1, LidRecoveryPending: true})
	if !strings.Contains(s, "仍为 1") || !strings.Contains(s, "授权") {
		t.Fatalf("要说清没归零、且需要一次授权：%s", s)
	}
	if strings.Contains(s, "保护中") {
		t.Fatalf("欠账没还不该说保护中：%s", s)
	}
	if !strings.Contains(s, "0") {
		t.Fatalf("得给出用户能照着做的归零办法：%s", s)
	}
}

func TestHumanRecoveryRolledBack(t *testing.T) {
	s := Human(lid.StateOff, Result{Flag: 0, LidRecoveryRolledBack: true})
	if !strings.Contains(s, "上次") || !strings.Contains(s, "已还原") {
		t.Fatalf("%s", s)
	}
}

// 常亮的口径同理：开关意图和系统里真有无断言是两回事，必须分开说。
func TestHumanKeepAwake(t *testing.T) {
	on := Result{KeepAwake: true, KeepAwakeActive: true,
		Assertions: []sysinfo.Assertion{{PID: 4321, Process: "steward",
			Type: "PreventUserIdleSystemSleep", Named: "Yuhox Steward - prevent idle sleep"}}}
	s := HumanKeepAwake(on)
	if !strings.Contains(s, "已生效") || !strings.Contains(s, "4321") {
		t.Fatalf("生效里要带归属 pid：%s", s)
	}
	// 开着但系统里认不到断言 = 核心没在跑，这句必须说"未生效"
	off := HumanKeepAwake(Result{KeepAwake: true})
	if !strings.Contains(off, "未生效") {
		t.Fatalf("开关开着而断言不在，必须直说未生效：%s", off)
	}
	none := HumanKeepAwake(Result{})
	if strings.Contains(none, "已生效") {
		t.Fatalf("开关没开不许说生效：%s", none)
	}
	// 显示档单独认：勾了屏幕常亮就得两条断言都在，否则界面不能一句"已生效"糊过去
	mixed := HumanKeepAwake(Result{KeepAwake: true, KeepAwakeActive: true, KeepDisplay: true,
		Assertions: []sysinfo.Assertion{{PID: 1, Type: "PreventUserIdleSystemSleep",
			Named: "Yuhox Steward - prevent idle sleep"}}})
	if strings.Contains(mixed, "已生效") && !strings.Contains(mixed, "屏幕") {
		t.Fatalf("勾了屏幕常亮而系统里没有显示断言，不能只报已生效：%s", mixed)
	}
}

func TestJSONCarriesBothSides(t *testing.T) {
	r := Result{State: lid.StateProtecting, Flag: 1, Resets: 1, KeepAwake: true,
		KeepAwakeActive: true, Until: time.Date(2026, 9, 26, 12, 0, 0, 0, time.Local),
		Assertions: []sysinfo.Assertion{{PID: 7, Type: "PreventUserIdleDisplaySleep"}}}
	s, err := JSON(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{`"state": "protecting"`, `"sleepDisabled": 1`, `"keepAwake": true`,
		`"keepAwakeActive": true`, `"assertions"`} {
		if !strings.Contains(s, k) {
			t.Fatalf("json 缺 %s：%s", k, s)
		}
	}
	var back Result
	if err := json.Unmarshal([]byte(s), &back); err != nil {
		t.Fatal(err)
	}
	if back.State != r.State || back.Flag != r.Flag || len(back.Assertions) != 1 {
		t.Fatalf("读回来不是同一个东西：%+v", back)
	}
}

// 没有窗口时不许出现 "0001-01-01T00:00:00Z"：界面拿到它会当成一个真实存在的到期时间。
func TestJSONOmitsZeroDeadline(t *testing.T) {
	s, err := JSON(Result{State: lid.StateOff, Flag: 0})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(s, "0001-01-01") || strings.Contains(s, `"until"`) {
		t.Fatalf("零值时间漏进 JSON 了：%s", s)
	}
}

// 布尔一旦带 omitempty，false 就整个消失，界面分不出"没加载"和"没读到"。
// 这条盯契约本身：关着的开关必须显式写 false，空断言列表必须是 []。
func TestJSONBooleansAreAlwaysPresent(t *testing.T) {
	s, err := JSON(Result{State: lid.StateOff, Flag: 0})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		`"lidClosed": false`, `"lidRecoveryRolledBack": false`, `"lidRecoveryPending": false`,
		`"keepAwake": false`, `"keepAwakeActive": false`, `"keepDisplay": false`, `"agentLoaded": false`,
		`"assertions": []`,
		// 上限读不出时它是 0，而这个 0 必须照样写出来：键缺席和"核心没读到上限"
		// 是两样东西，界面在后者那里只能给最短档并说明原因。
		`"maxMinutes": 0`,
	} {
		if !strings.Contains(s, key) {
			t.Fatalf("契约要求它恒在，缺 %s：\n%s", key, s)
		}
	}
}

// 界面给"开多久"的档位必须按守卫的上限置灰，所以上限得由核心说，不许界面自己编一个。
func TestJSONCarriesGuardCeiling(t *testing.T) {
	s, err := JSON(Result{State: lid.StateOff, MaxMinutes: 120})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `"maxMinutes": 120`) {
		t.Fatalf("缺 maxMinutes：%s", s)
	}
}

// 断言读不出跟"读到了、确实一条没有"是两样东西，前者必须有地方说。
func TestJSONCarriesAssertionsError(t *testing.T) {
	s, err := JSON(Result{State: lid.StateOff, AssertionsError: "pmset -g assertions 超时"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s, `"assertionsError": "pmset -g assertions 超时"`) {
		t.Fatalf("读不出的原因没地方说：%s", s)
	}
}

// 不限时长那一档在 CLI 上要说清两件事：没有到期时间，以及"谁会把标志收回来"。
// 反证点在这里：不许沿用定时档那句"本次窗口到 HH:MM"—— 没有窗口的时候那串是编的。
func TestHumanUnlimited(t *testing.T) {
	s := Human(lid.StateProtecting, Result{Flag: 1, LidUnlimited: true})
	if !strings.Contains(s, "不限时长") {
		t.Fatalf("没说出这一档：%s", s)
	}
	if strings.Contains(s, "本次窗口") {
		t.Fatalf("没有窗口还报窗口：%s", s)
	}
	// 旧字段没清干净也不许印出窗口：这一档的 Until 一定是零值，但界面不能靠它去猜
	if s2 := Human(lid.StateProtecting, Result{Flag: 1, LidUnlimited: true, Until: time.Now().Add(time.Hour)}); strings.Contains(s2, "本次窗口") {
		t.Fatalf("%s", s2)
	}
	// 定时档照旧：有窗口、且不许多说"不限时长"
	if s3 := Human(lid.StateProtecting, Result{Flag: 1, Until: time.Now().Add(time.Hour)}); !strings.Contains(s3, "本次窗口") || strings.Contains(s3, "不限时长") {
		t.Fatalf("定时档被改坏了：%s", s3)
	}
}

// 守卫理由要翻成人话。这些 token 是 root 半边落盘的字，直接印在屏幕上没人读得懂；
// 而认不出来的 token 必须原样带出来 —— 认不出来不等于没有。
func TestHumanReasonTranslated(t *testing.T) {
	for _, tc := range []struct{ token, want string }{
		{lid.ReasonNoKeeper, "管家"},
		{lid.ReasonCancel, "按钮"},
		{lid.ReasonExpiry, "到点"},
		{lid.ReasonThermal, "温度"},
		{lid.ReasonBattery, "电量"},
	} {
		s := Human(lid.StateOff, Result{Reason: tc.token})
		if !strings.Contains(s, tc.want) {
			t.Errorf("%s 没翻成人话：%s", tc.token, s)
		}
		if strings.Contains(s, tc.token) {
			t.Errorf("%s 还带着内部 token：%s", tc.token, s)
		}
	}
	if s := Human(lid.StateOff, Result{Reason: "brand-new-reason"}); !strings.Contains(s, "brand-new-reason") {
		t.Fatalf("认不出来的理由被吞了：%s", s)
	}
}
