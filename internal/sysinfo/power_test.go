package sysinfo

import (
	"testing"
	"time"
)

// 下面这些字节是 2026-09-25 深夜从本机（M4 Max / macOS 15.6）
// `pmset -g` / `ioreg -r -k AppleClamshellState -d 1` / `pmset -g batt` /
// `pmset -g therm` 原样抓回来的。改测试前先重新抓一遍真机。

const pmsetWithKey = "System-wide power settings:\n SleepDisabled\t\t0\nCurrently in use:\n standby              1\n"
const pmsetMissingKey = "System-wide power settings:\n DestroyFVKeyOnStandby\t\t0\nCurrently in use:\n standby              1\n"

func TestSleepDisabled(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     int
	}{
		{"零值有行", pmsetWithKey, 0},
		{"一", "System-wide power settings:\n SleepDisabled\t\t1\n", 1},
		{"缺键视为0", pmsetMissingKey, 0},
		{"空输出视为0", "", 0},
		{"非数字视为0", " SleepDisabled\t\tyes\n", 0},
	} {
		if got := SleepDisabled(tc.in); got != tc.want {
			t.Errorf("%s: got %d want %d", tc.name, got, tc.want)
		}
	}
}

// 真机 ioreg 在 AppleClamshellState 隔壁就印着 AppleClamshellCausesSleep，
// 而后者在 Apple Silicon 上是不可当依据的残留字段（本机明明记着十几条 Clamshell Sleep）。
// 这条测试锁住：解析器只认 State，别被邻居带跑。
func TestClamshellClosed(t *testing.T) {
	if ClamshellClosed(`      "AppleClamshellState" = No`) {
		t.Fatal("No 是开着")
	}
	if !ClamshellClosed(`      "AppleClamshellState" = Yes`) {
		t.Fatal("Yes 是合上")
	}
	if ClamshellClosed("") {
		t.Fatal("读不到盖子状态不许当作合上 —— 那会误触发补睡，把用户正在跑的活睡掉")
	}
	out := "      \"AppleClamshellCausesSleep\" = Yes\n      \"AppleClamshellState\" = No\n      \"SleepDisabled\" = No\n"
	if ClamshellClosed(out) {
		t.Fatal("CausesSleep=Yes 不许被读成盖子合上")
	}
}

func TestPowerReading(t *testing.T) {
	ac, pct := PowerReading("Now drawing from 'AC Power'\n -InternalBattery-0 (id=7143523)\t100%; charged; 0:00 remaining present: true\n")
	if !ac || pct != 100 {
		t.Fatalf("ac=%v pct=%d", ac, pct)
	}
	ac, pct = PowerReading("Now drawing from 'Battery Power'\n -InternalBattery-0 (id=7143523)\t43%; discharging; 3:12 remaining present: true\n")
	if ac || pct != 43 {
		t.Fatalf("ac=%v pct=%d", ac, pct)
	}
	if _, pct = PowerReading(""); pct != -1 {
		t.Fatal("读不到电量必须返回 -1，让守卫按保守走")
	}
	// 台式机/无电池：接的是交流，但没有电量可读
	if ac, pct = PowerReading("Now drawing from 'AC Power'\n"); !ac || pct != -1 {
		t.Fatalf("ac=%v pct=%d", ac, pct)
	}
}

// 本机 pmset -g therm 真实输出三行都是 No … recorded，等于读不到。
// 这条测试是"温度守卫在这台机器上只能兜底、不许宣称在读"的证据，别改成正面断言。
func TestThermalUnreadableOnThisMachine(t *testing.T) {
	out := "Note: No thermal warning level has been recorded\nNote: No performance warning level has been recorded\nNote: No CPU power status has been recorded\n"
	warned, readable := Thermal(out)
	if warned || readable {
		t.Fatalf("warned=%v readable=%v", warned, readable)
	}
	if w, r := Thermal("Note: Kernel thermal warning level has been recorded\n"); !w || !r {
		t.Fatalf("真出现告警时必须 warned+readable：%v %v", w, r)
	}
	if w, r := Thermal(""); w || r {
		t.Fatalf("空输出不许当作告警：%v %v", w, r)
	}
}

func TestClamshellSleepEventsCountsByInLogTimestamp(t *testing.T) {
	log := "2026-09-25 20:27:57 +0800 Sleep  \tEntering Sleep state due to 'Clamshell Sleep':TCPKeepAlive=active Using AC (Charge:34%) 6 secs\n" +
		"2026-09-25 22:38:10 +0800 Sleep  \tEntering Sleep state due to 'Clamshell Sleep':Using AC\n" +
		"2026-09-25 22:44:10 +0800 Sleep  \tEntering Sleep state due to 'Clamshell Sleep':Using AC\n"
	// 事后重算必须是同一个数：按日志自带时间戳落窗，不用"总数 − 基线"。
	cst := time.FixedZone("CST", 8*3600)
	from := time.Date(2026, 9, 25, 22, 37, 49, 0, cst)
	if got := ClamshellSleepEvents(log, from, from.Add(3*time.Minute)); got != 1 {
		t.Fatalf("got %d want 1（22:44:10 在窗口外）", got)
	}
	if got := ClamshellSleepEvents(log, time.Time{}, time.Time{}); got != 3 {
		t.Fatalf("全窗口应为 3，got %d", got)
	}
	if got := ClamshellSleepEvents("", from, from.Add(time.Hour)); got != 0 {
		t.Fatalf("空日志应为 0，got %d", got)
	}
	// 显示事件不是睡眠事件，别混着数
	notSleep := "2026-09-25 22:09:31 +0800 Notification Display is turned off\n"
	if got := ClamshellSleepEvents(notSleep, time.Time{}, time.Time{}); got != 0 {
		t.Fatalf("Display off 不是睡眠事件，got %d", got)
	}
}
