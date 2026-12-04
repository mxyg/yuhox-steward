package tray

import (
	"testing"

	"github.com/yuhox/steward/internal/windows"
)

// liveCCExtras 是本机控制中心那几格的辅助功能身份，用来把钥匙拆开。
func liveCCExtras() map[int][]Extra {
	return map[int][]Extra{
		1: {
			{X: 1907, Y: 10.5, W: 143, H: 22, ID: "com.apple.menuextra.clock"},
			{X: 1869, Y: 10.5, W: 26, H: 22, ID: "com.apple.menuextra.controlcenter"},
			{X: 1803, Y: 10.5, W: 22, H: 22, ID: "com.apple.menuextra.wifi"},
			{X: 1761, Y: 10.5, W: 26, H: 22, ID: "com.apple.menuextra.battery"},
		},
	}
}

func Test第三方能关苹果不能关管家不能关(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(), RawTotal: 30})
	Annotate(&rep, AnnotateOpts{AxTrusted: true, Extras: liveCCExtras()})
	if !rep.Manageable {
		t.Fatalf("这份夹具里有第三方图标，应当能动手：note=%q", rep.ManageNote)
	}
	if rep.ManageNote != NoteReadyHide {
		t.Errorf("总述那句应对上原话：%q", rep.ManageNote)
	}
	var wechat, clock, wifi, battery, self *Item
	for i := range rep.Items {
		it := &rep.Items[i]
		switch {
		case it.Owner == "微信":
			wechat = it
		case it.Key == "com.apple.menuextra.clock":
			clock = it
		case it.Key == "com.apple.menuextra.wifi":
			wifi = it
		case it.Key == "com.apple.menuextra.battery":
			battery = it
		case it.Owner == "昱弘设备管家":
			self = it
		}
	}
	if wechat == nil || clock == nil || wifi == nil || battery == nil || self == nil {
		t.Fatalf("夹具少了微信/时钟/Wi-Fi/电池/管家：wechat=%v clock=%v wifi=%v battery=%v self=%v",
			wechat, clock, wifi, battery, self)
	}
	if !wechat.CanClose {
		t.Errorf("微信应当能关：close=%q", wechat.CloseNote)
	}
	if !wechat.CanHide {
		t.Errorf("微信应当能藏（不用退出）：note=%q", wechat.HideNote)
	}
	if clock.CanClose || battery.CanClose || wifi.CanClose {
		t.Errorf("苹果自带不该能从这里关：clock=%q wifi=%q battery=%q", clock.CloseNote, wifi.CloseNote, battery.CloseNote)
	}
	if !clock.CanHide {
		t.Errorf("时钟没有官方开关，也应当能用收纳藏起来：note=%q", clock.HideNote)
	}
	if !wifi.CanHide || !battery.CanHide {
		t.Errorf("Wi-Fi 和电池应当能藏：wifi=%v/%q battery=%v/%q",
			wifi.CanHide, wifi.HideNote, battery.CanHide, battery.HideNote)
	}
	if self.CanClose {
		t.Errorf("管家自己不该能从这里关：note=%q", self.CloseNote)
	}
	if self.CanHide || self.HideNote != NoteSelfHide {
		t.Errorf("管家自己这一版不该从这里藏：canHide=%v note=%q", self.CanHide, self.HideNote)
	}
	if wechat.Key != "/Applications/WeChat.app/Contents/MacOS/WeChat" {
		t.Errorf("微信的 key 应当是 exe：%q", wechat.Key)
	}
}

func Test没放行辅助功能时只能关不能藏(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(), RawTotal: 30})
	Annotate(&rep, AnnotateOpts{AxTrusted: false, Extras: liveCCExtras()})
	if !rep.Manageable {
		t.Fatal("没放行时仍然应当能关第三方，不该整台标成动不了")
	}
	if rep.ManageNote != NoteReadyHide {
		t.Errorf("总述不再依赖辅助功能：%q", rep.ManageNote)
	}
	for _, it := range rep.Items {
		if it.Owner == "微信" {
			if !it.CanClose {
				t.Errorf("没放行时微信也应当能关")
			}
			if !it.CanHide {
				t.Errorf("没放行时微信也应当能藏（不用退出）：note=%q", it.HideNote)
			}
		}
		if it.Key == "com.apple.menuextra.wifi" || it.Key == "com.apple.menuextra.battery" {
			if !it.CanHide {
				t.Errorf("%s 不该再等辅助功能才能藏：note=%q", it.Key, it.HideNote)
			}
		}
	}
}

func Test苹果多格按辅助功能身份拆开钥匙(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(), RawTotal: 30})
	var pid int
	var extras []Extra
	var want []string
	n := 0
	for _, it := range rep.Items {
		if it.Owner != "控制中心" || it.Shape != ShapeIcon {
			continue
		}
		pid = it.Pid
		real := []string{
			"com.apple.menuextra.clock",
			"com.apple.menuextra.controlcenter",
			"com.apple.menuextra.wifi",
			"com.apple.menuextra.battery",
		}
		if n >= len(real) {
			t.Fatalf("夹具里控制中心格子比预期的 4 格多")
		}
		id := real[n]
		// 模拟本机那种 CG 与 AX 的尺寸差：左缘偏几卡、高度只有约一半。
		extras = append(extras, Extra{
			X: float64(it.Bounds.X) + 8, Y: 10.5,
			W: float64(it.Bounds.W) - 16, H: 22,
			ID: id,
		})
		if extras[len(extras)-1].W < 8 {
			extras[len(extras)-1].W = 8
		}
		want = append(want, id)
		n++
	}
	if pid == 0 || n == 0 {
		t.Fatal("夹具里没有控制中心")
	}
	Annotate(&rep, AnnotateOpts{AxTrusted: true, Extras: map[int][]Extra{pid: extras}})
	keys := map[string]int{}
	for _, it := range rep.Items {
		if it.Owner != "控制中心" || it.Shape != ShapeIcon {
			continue
		}
		if it.CanClose {
			t.Errorf("控制中心 %q 不该能关", it.Key)
		}
		switch it.Key {
		case "com.apple.menuextra.wifi", "com.apple.menuextra.battery":
			if !it.CanHide {
				t.Errorf("控制中心 %q 应当能藏：note=%q", it.Key, it.HideNote)
			}
		default:
			if !it.CanHide {
				t.Errorf("控制中心 %q 应当能藏：note=%q", it.Key, it.HideNote)
			}
		}
		keys[it.Key]++
	}
	for _, id := range want {
		if keys[id] != 1 {
			t.Errorf("应当正好有一把钥匙 %s，实际 %d；全部=%v", id, keys[id], keys)
		}
	}
}

func TestCG与AX尺寸差仍能对上本机控制中心(t *testing.T) {
	extras := []Extra{
		{X: 1907, Y: 10.5, W: 143, H: 22, ID: "com.apple.menuextra.clock"},
		{X: 1869, Y: 10.5, W: 26, H: 22, ID: "com.apple.menuextra.controlcenter"},
		{X: 1803, Y: 10.5, W: 22, H: 22, ID: "com.apple.menuextra.wifi"},
		{X: 1761, Y: 10.5, W: 26, H: 22, ID: "com.apple.menuextra.battery"},
		{X: 1180, Y: 9.5, W: 40, H: 24, ID: "com.apple.menuextra.audiovideo"},
	}
	cases := []struct {
		x, w, h int
		id      string
	}{
		{1899, 159, 43, "com.apple.menuextra.clock"},
		{1865, 34, 43, "com.apple.menuextra.controlcenter"},
		{1795, 38, 43, "com.apple.menuextra.wifi"},
		{1753, 42, 43, "com.apple.menuextra.battery"},
		{1176, 48, 43, "com.apple.menuextra.audiovideo"},
	}
	for _, c := range cases {
		i := MatchExtraIndex(c.x, 0, c.w, c.h, extras)
		if i < 0 || extras[i].ID != c.id {
			got := "none"
			if i >= 0 {
				got = extras[i].ID
			}
			t.Errorf("x=%d %d×%d 应对上 %s，实际 %s", c.x, c.w, c.h, c.id, got)
		}
	}
	// 清单里有、辅助功能里没有的那一格，不许误对到别人头上。
	if i := MatchExtraIndex(1638, 0, 33, 43, extras); i >= 0 {
		t.Errorf("x=1638 这一格辅助功能里没有，不该对上 %s", extras[i].ID)
	}
}

func Test隐藏名单按钥匙打标同一家两格共用(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(), RawTotal: 30})
	wpsKey := "/Applications/wpsoffice.app/Contents/SharedSupport/wpscloudsvr.app/Contents/MacOS/wpscloudsvr"
	Annotate(&rep, AnnotateOpts{AxTrusted: true, Hidden: map[string]bool{wpsKey: true}})
	n := 0
	for _, it := range rep.Items {
		if it.Owner == "WPS Office Service" && it.Shape == ShapeIcon {
			n++
			if !it.Hidden || it.Key != wpsKey {
				t.Errorf("WPS 的图标格应当标成已隐藏：hidden=%v key=%q", it.Hidden, it.Key)
			}
		}
	}
	if n != 2 {
		t.Errorf("夹具里 WPS 应有 2 格图标，实际 %d", n)
	}
	if rep.HiddenCount != 2 {
		t.Errorf("HiddenCount=%d，应当是 2", rep.HiddenCount)
	}
}

func Test藏到屏外后仍按原位认回并可以再显示(t *testing.T) {
	clockExe := "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter"
	clock := Item{
		Owner: "控制中心", Pid: 558,
		Bounds: windows.Rect{X: 1899, Y: 0, W: 159, H: 43},
		Kind:   KindApple, Shape: ShapeIcon, Exe: clockExe,
	}
	rep := Report{Items: []Item{clock}}
	extras := map[int][]Extra{
		558: {
			{X: -20000, Y: 0, W: 143, H: 22, ID: "com.apple.menuextra.clock"},
			{X: 1332, Y: 9.5, W: 40, H: 24, ID: "com.apple.menuextra.audiovideo"},
		},
	}
	hidden := []HiddenItem{{
		Key: "com.apple.menuextra.clock", Owner: "控制中心", Exe: clockExe,
		X: 1899, Y: 0, W: 159, H: 43,
	}}
	Annotate(&rep, AnnotateOpts{
		AxTrusted: true, Extras: extras,
		Hidden:      map[string]bool{"com.apple.menuextra.clock": true},
		HiddenItems: hidden,
	})
	if len(rep.Items) != 1 {
		t.Fatalf("应当仍是清单里那一格，实际 %d", len(rep.Items))
	}
	it := rep.Items[0]
	if it.Key != "com.apple.menuextra.clock" || !it.Hidden || !it.CanHide || it.HideNote != NoteHidden {
		t.Errorf("屏外后应认回已隐藏并可再显示：key=%q hidden=%v canHide=%v note=%q",
			it.Key, it.Hidden, it.CanHide, it.HideNote)
	}
	if rep.HiddenCount != 1 {
		t.Errorf("HiddenCount=%d，应当是 1", rep.HiddenCount)
	}

	// CG 清单里暂时没有这一格时，名单上的那一格仍要出现，才能点「显示」。
	rep2 := Report{Items: []Item{}}
	wifi := HiddenItem{
		Key: "com.apple.menuextra.wifi", Owner: "控制中心", Exe: clockExe,
		X: 1795, Y: 0, W: 38, H: 43,
	}
	Annotate(&rep2, AnnotateOpts{
		AxTrusted:   true,
		Hidden:      map[string]bool{wifi.Key: true},
		HiddenItems: []HiddenItem{wifi},
	})
	if len(rep2.Items) != 1 {
		t.Fatalf("名单里那一格应当补进报告，实际 %d", len(rep2.Items))
	}
	got := rep2.Items[0]
	if got.Key != wifi.Key || !got.Hidden || !got.CanHide || got.Kind != KindApple {
		t.Errorf("补进的格子应当可显示：key=%q hidden=%v canHide=%v kind=%q",
			got.Key, got.Hidden, got.CanHide, got.Kind)
	}
}
