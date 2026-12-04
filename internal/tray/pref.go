package tray

import "strings"

// 2026-11-15 本机实测：把辅助功能里的格子挪到屏外，读回位置已经在 -20000，
// 可菜单栏上的窗口还在原位，看起来等于没藏。对控制中心的 Wi-Fi / 电池，
// 改 ByHost 模块整数（8 = 不在菜单栏）再写 NSStatusItem Visible，然后重启
// ControlCenter，图标会真正消失，也能再显示回来。聚焦走 com.apple.Spotlight 的
// MenuItemHidden（-currentHost）；VPN 走 SystemUIServer 的 NSStatusItem Visible；
// 密码走 com.apple.Passwords 的 EnableMenuBarExtra 并重启 PasswordsMenuBarExtra；
// 输入法菜单走 com.apple.TextInputMenu 的 visible 并重启 TextInputMenuAgent。
// 时钟、控制中心按钮等没有官方开关的系统格，以及微信、钉钉这类主程序：
// 2026-11-26 起走「收纳区」——管家在菜单栏常驻一枚收纳格，壳把这些图标拖到收纳格
// 左边（合成拖拽，Ice 同款原理），藏＝收纳格拉宽把收纳区推出屏幕，图标真消失，
// 不再是盖一块色板假装看不见（盖板只留作拖拽失败的兜底）。

const (
	NoteSystemForced = "系统会一直显示这一格，这边藏不掉。"
	NoteNeedQuit     = "要藏这个图标，需要先退出该应用（可以用「关闭应用」）。"
	NoteSelfHide     = "管家自己的格子这一版先不从这里藏。"
	NoteHiddenStash  = "已经收进管家的收纳区（图标不在菜单栏上了；点菜单栏上的收纳格可以临时显示）。"
	// NoteReadyHide 是「能不能动手」那句总话：官方开关一档照旧说「从菜单栏拿走」，
	// 收纳区一档要说清是「真消失、点收纳格能临时显示」，不许再说成按底色收起来。
	NoteReadyHide = "菜单栏上的图标可以从这里藏起来再显示。Wi-Fi、电池、聚焦、VPN、密码、输入法菜单和部分小助手会从菜单栏拿走；其它应用以及没有官方开关的系统格，会收进管家在菜单栏的收纳区——图标真消失，点收纳格可以临时显示。第三方还可以关掉对应应用。苹果自带的不从这里关。管家自己的格子先不藏，不然窗口会打不开。"
	// NoteStash 是收纳区路线一格的原话：判词由核心说，壳只照做。
	NoteStash = "这格会收进管家在菜单栏的收纳区（图标真消失，点收纳格可临时显示）。"
)

// 两条收纳路线的名单标记。壳按它决定真拖拽还是盖板兜底。
const (
	RouteStash = "stash"
	RouteCover = "cover"
)

// HideKind 是这一格真正能藏起来的办法。由钥匙和归属纯函数判定，不看辅助功能。
type HideKind int

const (
	HideUnavailable HideKind = iota
	HideControlCenter
	HideHelper
	HideCover
	HideSpotlight
	HideVPN
	HidePasswords
	HideTextInput
	// HideStash：没有官方开关的格子（第三方主程序、时钟等系统格）走收纳区，
	// 由壳拖进收纳区并扩格拉宽，图标真消失。盖板（HideCover）只留给
	// 名单里的旧条目和拖拽失败兜底，不再是新隐藏的路线。
	HideStash
)

// HideRoute 是一格的隐藏路线（控制中心模块名、或小助手重启）。
type HideRoute struct {
	Kind   HideKind
	Note   string
	Module string
	VisKey string
}

// HideRouteOf 在 Annotate 写好 Key 之后调用。
func HideRouteOf(it Item) HideRoute {
	if it.Shape != ShapeIcon {
		return HideRoute{Kind: HideUnavailable, Note: NoteNotIcon}
	}
	key := it.Key
	base := key
	if i := strings.LastIndex(key, "#"); i >= 0 {
		base = key[:i]
	}
	switch {
	case key == "com.apple.menuextra.wifi" || strings.HasSuffix(key, "menuextra.wifi"):
		return HideRoute{Kind: HideControlCenter, Module: "WiFi", VisKey: "WiFi"}
	case key == "com.apple.menuextra.battery" || strings.HasSuffix(key, "menuextra.battery"):
		return HideRoute{Kind: HideControlCenter, Module: "Battery", VisKey: "Battery"}
	case looksLike(it, key, base, "Spotlight", "聚焦"):
		return HideRoute{Kind: HideSpotlight}
	case keyHas(key, "menuextra.vpn") || looksLike(it, key, base, "SystemUIServer"):
		return HideRoute{Kind: HideVPN}
	case looksLike(it, key, base, "Passwords", "PasswordsMenuBarExtra"):
		return HideRoute{Kind: HidePasswords}
	case looksLike(it, key, base, "TextInputMenuAgent"):
		return HideRoute{Kind: HideTextInput}
	}
	if IsSelf(it) {
		return HideRoute{Kind: HideUnavailable, Note: NoteSelfHide}
	}
	if isBounceableHelper(it) {
		return HideRoute{Kind: HideHelper}
	}
	if it.Kind == KindUnknown || it.Key == "" {
		return HideRoute{Kind: HideUnavailable, Note: NoteUnknown}
	}
	// 没有官方开关的系统格（时钟、控制中心按钮等），以及微信、钉钉这类主程序：
	// 走收纳区——壳把图标拖进管家收纳格拉宽真藏，不再用盖板挡眼睛。
	return HideRoute{Kind: HideStash, Note: NoteStash}
}

func keyHas(key, needle string) bool {
	return key == needle || strings.Contains(key, needle)
}

func looksLike(it Item, key, base string, needles ...string) bool {
	fields := []string{key, base, it.Exe, it.Owner}
	for _, f := range fields {
		if f == "" {
			continue
		}
		for _, n := range needles {
			if f == n || strings.Contains(f, n) {
				return true
			}
		}
	}
	return false
}

func isBounceableHelper(it Item) bool {
	exe, owner := it.Exe, it.Owner
	if strings.Contains(exe, "/LemonMonitor.app/") || owner == "LemonMonitor" {
		return true
	}
	if strings.Contains(exe, "PostgresMenuHelper") || owner == "PostgresMenuHelper" {
		return true
	}
	return false
}
