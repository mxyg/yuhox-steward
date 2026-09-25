package sysinfo

import (
	"reflect"
	"testing"
)

// 2026-09-26 本机 /usr/bin/pmset -g assertions 原样输出（M4 Max / macOS 15.6）。
// 逐字节贴进来，不许"整理"：尾部那两个空格、方括号里的句柄、108 小时那种时长都是格式的一部分。
const realAssertions = `2026-09-26 00:21:27 +0800 
Assertion status system-wide:
   BackgroundTask                 0
   ApplePushServiceTask           0
   UserIsActive                   1
   PreventUserIdleDisplaySleep    1
   PreventSystemSleep             0
   ExternalMedia                  0
   InternalPreventDisplaySleep    1
   PreventUserIdleSystemSleep     1
   NetworkClientActive            0
Listed by owning process:
   pid 109(powerd): [0x00042c63000180d2] 02:11:53 PreventUserIdleSystemSleep named: "Powerd - Prevent sleep while display is on"  
   pid 109(powerd): [0x000040070009916d] 01:38:51 UserIsActive named: "com.apple.powermanagement.lidopen"  
   pid 109(powerd): [0x0000002300098007] 108:38:49 UserIsActive named: "com.apple.powerd.ws.initialize"  
   pid 109(powerd): [0x00044786001086a4] 00:01:23 InternalPreventDisplaySleep named: "com.apple.powermanagement.delayDisplayOff"  
	Timeout will fire in 216 secs Action=TimeoutActionTurnOff
   pid 88028(Qoder CN): [0x0004370700019960] 01:26:29 NoIdleSleepAssertion named: "Electron"  
   pid 75374(Electron): [0x0004426a00058034] 00:37:54 NoDisplaySleepAssertion named: "Blink Wake Lock"  
   pid 165(WindowServer): [0x0000003000098116] 00:07:33 UserIsActive named: "com.apple.iohideventsystem.queue.tickle serviceID:100000c16 service:AppleHIDKeyboardEventDriverV2 product:Apple Internal Keyboard / Trackpad eventType:3"  
Kernel Assertions: 0x100=MAGICWAKE
   id=580  level=255 0x100=MAGICWAKE creat=2026/9/21 11:42  mod=2026/9/25 18:08 description=en0 owner=IOSkywalkNetworkBSDClient
`

// Task 9 真机跑出来的那一条（当时 named 是空的，正是"非 ASCII 会被吞"的第一手证据）。
const oursAssertions = `Listed by owning process:
   pid 27961(keepawake.test): [0x00044799000180f1] 00:00:03 PreventUserIdleSystemSleep named: "Yuhox Steward - prevent idle sleep"  
`

func TestAssertionsParseRealOutput(t *testing.T) {
	got := Assertions(realAssertions)
	if len(got) != 7 {
		t.Fatalf("逐行对不上，got %d：%+v", len(got), got)
	}
	if got[0] != (Assertion{PID: 109, Process: "powerd", Elapsed: "02:11:53",
		Type: "PreventUserIdleSystemSleep", Named: "Powerd - Prevent sleep while display is on"}) {
		t.Fatalf("%+v", got[0])
	}
	// 进程名带空格（Qoder CN）不能把它切坏
	if got[4].Process != "Qoder CN" {
		t.Fatalf("带空格的进程名读错：%+v", got[4])
	}
	if got[2].Elapsed != "108:38:49" {
		t.Fatalf("超过 99 小时的时长：%+v", got[2])
	}
	// Kernel Assertions 那一段不是进程断言，混进来会让计数虚高
	for _, a := range got {
		if a.Process == "IOSkywalkNetworkBSDClient" || a.Type == "MAGICWAKE" {
			t.Fatalf("把内核断言当进程断言了：%+v", a)
		}
	}
}

func TestAssertionsFindsOurs(t *testing.T) {
	got := Assertions(oursAssertions)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	want := []Assertion{{PID: 27961, Process: "keepawake.test", Elapsed: "00:00:03",
		Type: "PreventUserIdleSystemSleep", Named: "Yuhox Steward - prevent idle sleep"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

// "named: \"\""（断言被匿名化）时不能读成"我们的"——那是 Task 9 真机踩到 red 的那条形。
func TestAssertionsEmptyNameIsNotOurs(t *testing.T) {
	out := `Listed by owning process:
   pid 27961(keepawake.test): [0x00044799000180f1] 00:00:03 PreventUserIdleSystemSleep named: ""  
`
	a := Assertions(out)
	if len(a) != 1 || a[0].Named != "" {
		t.Fatalf("%+v", a)
	}
}

func TestAssertionsGarbageIsIgnored(t *testing.T) {
	for _, s := range []string{"", "\n\n", "pid (nope): named: \"x\"", "Assertion status system-wide:\n"} {
		if got := Assertions(s); len(got) != 0 {
			t.Fatalf("读出了东西：%q -> %+v", s, got)
		}
	}
}
