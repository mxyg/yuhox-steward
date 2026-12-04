package tray

import "testing"

func TestHideRouteOf按钥匙分流(t *testing.T) {
	cc := "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter"
	cases := []struct {
		key   string
		exe   string
		owner string
		kind  Kind
		want  HideKind
		note  string
	}{
		{"com.apple.menuextra.wifi", cc, "控制中心", KindApple, HideControlCenter, ""},
		{"com.apple.menuextra.battery", cc, "控制中心", KindApple, HideControlCenter, ""},
		{"com.apple.menuextra.clock", cc, "控制中心", KindApple, HideStash, NoteStash},
		{"com.apple.menuextra.controlcenter", cc, "控制中心", KindApple, HideStash, NoteStash},
		{"com.apple.menuextra.audiovideo", cc, "控制中心", KindApple, HideStash, NoteStash},
		{"/System/Library/CoreServices/Spotlight.app/Contents/MacOS/Spotlight",
			"/System/Library/CoreServices/Spotlight.app/Contents/MacOS/Spotlight", "聚焦", KindApple, HideSpotlight, ""},
		{"/System/Library/CoreServices/SystemUIServer.app/Contents/MacOS/SystemUIServer",
			"/System/Library/CoreServices/SystemUIServer.app/Contents/MacOS/SystemUIServer", "SystemUIServer", KindApple, HideVPN, ""},
		{"com.apple.Passwords.MenuBarExtra",
			"com.apple.Passwords.MenuBarExtra", "PasswordsMenuBarExtra", KindApple, HidePasswords, ""},
		{"/System/Library/CoreServices/TextInputMenuAgent.app/Contents/MacOS/TextInputMenuAgent",
			"/System/Library/CoreServices/TextInputMenuAgent.app/Contents/MacOS/TextInputMenuAgent", "TextInputMenuAgent", KindApple, HideTextInput, ""},
		{"/Applications/WeChat.app/Contents/MacOS/WeChat",
			"/Applications/WeChat.app/Contents/MacOS/WeChat", "微信", KindThirdParty, HideStash, NoteStash},
		{"/Applications/Postgres.app/Contents/MacOS/PostgresMenuHelper",
			"/Applications/Postgres.app/Contents/MacOS/PostgresMenuHelper", "PostgresMenuHelper", KindThirdParty, HideHelper, ""},
		{"/Applications/LemonMonitor.app/Contents/MacOS/LemonMonitor",
			"/Applications/LemonMonitor.app/Contents/MacOS/LemonMonitor", "LemonMonitor", KindThirdParty, HideHelper, ""},
		{"/Applications/Steward.app/Contents/MacOS/steward-ui",
			"/Applications/Steward.app/Contents/MacOS/steward-ui", "昱弘设备管家", KindThirdParty, HideUnavailable, NoteSelfHide},
	}
	for _, c := range cases {
		it := Item{Key: c.key, Exe: c.exe, Owner: c.owner, Kind: c.kind, Shape: ShapeIcon}
		got := HideRouteOf(it)
		if got.Kind != c.want || (c.note != "" && got.Note != c.note) {
			t.Errorf("%s：kind=%v note=%q，期望 %v %q", c.key, got.Kind, got.Note, c.want, c.note)
		}
		if c.want == HideControlCenter && (got.Module == "" || got.VisKey == "") {
			t.Errorf("%s 应当带上控制中心模块名，实际 module=%q vis=%q", c.key, got.Module, got.VisKey)
		}
	}
}
