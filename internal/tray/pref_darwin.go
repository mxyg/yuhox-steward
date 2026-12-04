//go:build darwin

package tray

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const ccDomain = "com.apple.controlcenter"
const helperVisibleKey = "NSStatusItem Visible Item-0"
const ccMenuBarOff = "8" // 2026-11-15 本机：8 = 不在菜单栏（Wi-Fi / 电池实测成立）

func defaults(args ...string) (string, error) {
	cmd := exec.Command("/usr/bin/defaults", args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func defaultsOK(args ...string) error {
	_, err := defaults(args...)
	return err
}

func writeControlCenterHidden(module, visKey string) error {
	visName := "NSStatusItem Visible " + visKey
	if err := defaultsOK("-currentHost", "write", ccDomain, module, "-int", ccMenuBarOff); err != nil {
		return fmt.Errorf("写下 %s 的 ByHost 开关失败：%w", module, err)
	}
	_ = defaultsOK("-currentHost", "write", ccDomain, visName, "-bool", "false")
	if err := defaultsOK("write", ccDomain, visName, "-bool", "false"); err != nil {
		return fmt.Errorf("写下 %s 的显示开关失败：%w", visKey, err)
	}
	return nil
}

func writeControlCenterShown(module, visKey string) error {
	visName := "NSStatusItem Visible " + visKey
	_ = defaultsOK("-currentHost", "delete", ccDomain, module)
	_ = defaultsOK("-currentHost", "delete", ccDomain, visName)
	if err := defaultsOK("write", ccDomain, visName, "-bool", "true"); err != nil {
		return fmt.Errorf("写回 %s 的显示开关失败：%w", visKey, err)
	}
	return nil
}

func bounceControlCenter() error {
	if err := exec.Command("/usr/bin/killall", "ControlCenter").Run(); err != nil {
		return fmt.Errorf("请控制中心重新打开失败：%w", err)
	}
	time.Sleep(1500 * time.Millisecond)
	return nil
}

// SetControlCenterVisible 按本机已验证的写法显示或隐藏控制中心的一格。
// 已经在目标状态时不重启 ControlCenter，免得每次回到前台菜单栏闪一下。
func SetControlCenterVisible(module, visKey string, show bool) error {
	if module == "" || visKey == "" {
		return fmt.Errorf("控制中心模块名是空的，不动")
	}
	if show {
		if controlCenterShown(visKey) {
			return nil
		}
		if err := writeControlCenterShown(module, visKey); err != nil {
			return err
		}
	} else {
		if controlCenterHidden(module, visKey) {
			return nil
		}
		if err := writeControlCenterHidden(module, visKey); err != nil {
			return err
		}
	}
	return bounceControlCenter()
}

// ApplyControlCenterHides 把若干控制中心格子一次写下，最多重启一次 ControlCenter。
func ApplyControlCenterHides(routes []HideRoute, hide bool) error {
	need := false
	for _, r := range routes {
		if r.Module == "" || r.VisKey == "" {
			continue
		}
		if hide {
			if controlCenterHidden(r.Module, r.VisKey) {
				continue
			}
			if err := writeControlCenterHidden(r.Module, r.VisKey); err != nil {
				return err
			}
			need = true
		} else {
			if controlCenterShown(r.VisKey) {
				continue
			}
			if err := writeControlCenterShown(r.Module, r.VisKey); err != nil {
				return err
			}
			need = true
		}
	}
	if !need {
		return nil
	}
	return bounceControlCenter()
}

func controlCenterHidden(module, visKey string) bool {
	v, err := defaults("read", ccDomain, "NSStatusItem Visible "+visKey)
	if err != nil {
		return false
	}
	if v != "0" && !strings.EqualFold(v, "false") {
		return false
	}
	hv, err := defaults("-currentHost", "read", ccDomain, module)
	return err == nil && hv == ccMenuBarOff
}

func controlCenterShown(visKey string) bool {
	v, err := defaults("read", ccDomain, "NSStatusItem Visible "+visKey)
	if err != nil {
		return false
	}
	return v == "1" || strings.EqualFold(v, "true")
}

// SetHelperVisible 写下小助手的 NSStatusItem 显隐键并重启该小助手（不碰主程序）。
func SetHelperVisible(it Item, show bool) error {
	app := helperAppPath(it.Exe)
	if app == "" {
		return fmt.Errorf("%s 找不到对应的 .app，重启不了小助手", it.Owner)
	}
	bid, err := helperBundleID(app)
	if err != nil || bid == "" {
		return fmt.Errorf("%s 读不出 bundle id：%v", it.Owner, err)
	}
	if show {
		if err := defaultsOK("write", bid, helperVisibleKey, "-bool", "true"); err != nil {
			_ = defaultsOK("delete", bid, helperVisibleKey)
		}
	} else {
		if err := defaultsOK("write", bid, helperVisibleKey, "-bool", "false"); err != nil {
			return fmt.Errorf("写下 %s 的显示开关失败：%w", it.Owner, err)
		}
	}
	if it.Pid > 0 {
		_ = syscall.Kill(it.Pid, syscall.SIGTERM)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if err := syscall.Kill(it.Pid, 0); err != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if err := exec.Command("/usr/bin/open", "-a", app).Run(); err != nil {
		if err2 := exec.Command("/usr/bin/open", app).Run(); err2 != nil {
			return fmt.Errorf("重新打开 %s 失败：%v", it.Owner, err2)
		}
	}
	time.Sleep(800 * time.Millisecond)
	return nil
}

func helperAppPath(exe string) string {
	if exe == "" {
		return ""
	}
	dir := exe
	for dir != "/" && dir != "." && dir != "" {
		if strings.HasSuffix(dir, ".app") {
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				return dir
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func helperBundleID(app string) (string, error) {
	plist := filepath.Join(app, "Contents", "Info.plist")
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", plist).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// ApplyHideRoute 按路线藏或显示一格。失败时返回可读的中文错误。
func ApplyHideRoute(it Item, route HideRoute, hide bool) error {
	switch route.Kind {
	case HideControlCenter:
		return SetControlCenterVisible(route.Module, route.VisKey, !hide)
	case HideHelper:
		return SetHelperVisible(it, !hide)
	case HideSpotlight:
		return SetSpotlightVisible(!hide)
	case HideVPN:
		return SetVPNVisible(!hide)
	case HidePasswords:
		return SetPasswordsVisible(it, !hide)
	case HideTextInput:
		return SetTextInputVisible(it, !hide)
	case HideCover, HideStash:
		// 收纳区与盖板都是壳的活：收纳区由壳把图标拖进收纳格并扩格（真消失），
		// 盖板是拖拽失败的兜底。核心只把格子记进或移出隐藏名单，动不了别人的窗口。
		return nil
	default:
		note := route.Note
		if note == "" {
			note = "这一格这一版不能藏"
		}
		return fmt.Errorf("%s", note)
	}
}

const (
	spotlightDomain    = "com.apple.Spotlight"
	spotlightHiddenKey = "MenuItemHidden"
	vpnDomain          = "com.apple.systemuiserver"
	vpnVisKey          = "NSStatusItem Visible com.apple.menuextra.vpn"
	passwordsDomain    = "com.apple.Passwords"
	textInputDomain    = "com.apple.TextInputMenu"
	passwordsExtraApp  = "/System/Applications/Passwords.app/Contents/Library/LoginItems/PasswordsMenuBarExtra.app"
	textInputApp       = "/System/Library/CoreServices/TextInputMenuAgent.app"
)

func prefIsFalse(v string) bool {
	return v == "0" || strings.EqualFold(v, "false")
}

func prefIsTrue(v string) bool {
	return v == "1" || strings.EqualFold(v, "true")
}

// SetSpotlightVisible 用本机系统设置同一套钥匙藏或显示聚焦。一般不用重启进程。
func SetSpotlightVisible(show bool) error {
	if show {
		if spotlightShown() {
			return nil
		}
		_ = defaultsOK("-currentHost", "write", spotlightDomain, spotlightHiddenKey, "-int", "0")
		if err := defaultsOK("write", spotlightDomain, helperVisibleKey, "-bool", "true"); err != nil {
			return fmt.Errorf("写回聚焦的显示开关失败：%w", err)
		}
		return nil
	}
	if spotlightHidden() {
		return nil
	}
	if err := defaultsOK("-currentHost", "write", spotlightDomain, spotlightHiddenKey, "-int", "1"); err != nil {
		return fmt.Errorf("写下聚焦的隐藏开关失败：%w", err)
	}
	_ = defaultsOK("write", spotlightDomain, helperVisibleKey, "-bool", "false")
	return nil
}

func spotlightHidden() bool {
	v, err := defaults("-currentHost", "read", spotlightDomain, spotlightHiddenKey)
	return err == nil && v == "1"
}

func spotlightShown() bool {
	v, err := defaults("-currentHost", "read", spotlightDomain, spotlightHiddenKey)
	if err != nil || v == "" || v == "0" {
		return true
	}
	return false
}

// SetVPNVisible 写 SystemUIServer 的显隐键并重启 SystemUIServer（不碰用户的应用）。
func SetVPNVisible(show bool) error {
	if show {
		if vpnShown() {
			return nil
		}
		_ = defaultsOK("-currentHost", "delete", vpnDomain, vpnVisKey)
		if err := defaultsOK("write", vpnDomain, vpnVisKey, "-bool", "true"); err != nil {
			return fmt.Errorf("写回 VPN 的显示开关失败：%w", err)
		}
	} else {
		if vpnHidden() {
			return nil
		}
		_ = defaultsOK("-currentHost", "write", vpnDomain, vpnVisKey, "-bool", "false")
		if err := defaultsOK("write", vpnDomain, vpnVisKey, "-bool", "false"); err != nil {
			return fmt.Errorf("写下 VPN 的显示开关失败：%w", err)
		}
	}
	return bounceSystemUIServer()
}

func vpnHidden() bool {
	v, err := defaults("read", vpnDomain, vpnVisKey)
	return err == nil && prefIsFalse(v)
}

func vpnShown() bool {
	v, err := defaults("read", vpnDomain, vpnVisKey)
	return err == nil && prefIsTrue(v)
}

func bounceSystemUIServer() error {
	if err := exec.Command("/usr/bin/killall", "SystemUIServer").Run(); err != nil {
		return fmt.Errorf("请系统菜单栏服务重新打开失败：%w", err)
	}
	time.Sleep(800 * time.Millisecond)
	return nil
}

// ApplyVPNHides 若干 VPN 格最多重启一次 SystemUIServer。
func ApplyVPNHides(hide bool) error {
	if hide {
		if vpnHidden() {
			return nil
		}
		return SetVPNVisible(false)
	}
	if vpnShown() {
		return nil
	}
	return SetVPNVisible(true)
}

// SetPasswordsVisible 关苹果密码菜单栏附加项，并重启这个小助手（不是密码主程序）。
func SetPasswordsVisible(it Item, show bool) error {
	if show {
		_ = defaultsOK("write", passwordsDomain, "EnableMenuBarExtra", "-bool", "true")
		_ = defaultsOK("write", passwordsDomain, "showMenuBarExtra", "-bool", "true")
		if err := defaultsOK("write", passwordsDomain, helperVisibleKey, "-bool", "true"); err != nil {
			return fmt.Errorf("写回密码图标的显示开关失败：%w", err)
		}
		return reopenPasswordsExtra()
	}
	if passwordsWantHidden() {
		return terminatePasswordsExtra(it.Pid)
	}
	if err := defaultsOK("write", passwordsDomain, "EnableMenuBarExtra", "-bool", "false"); err != nil {
		return fmt.Errorf("写下密码图标的隐藏开关失败：%w", err)
	}
	_ = defaultsOK("write", passwordsDomain, "showMenuBarExtra", "-bool", "false")
	_ = defaultsOK("write", passwordsDomain, helperVisibleKey, "-bool", "false")
	return terminatePasswordsExtra(it.Pid)
}

func passwordsWantHidden() bool {
	v, err := defaults("read", passwordsDomain, "EnableMenuBarExtra")
	return err == nil && prefIsFalse(v)
}

func passwordsWantShown() bool {
	v, err := defaults("read", passwordsDomain, "EnableMenuBarExtra")
	return err == nil && prefIsTrue(v)
}

func reopenPasswordsExtra() error {
	if _, err := os.Stat(passwordsExtraApp); err != nil {
		return fmt.Errorf("找不到密码菜单栏小助手：%w", err)
	}
	if err := exec.Command("/usr/bin/open", "-a", passwordsExtraApp).Run(); err != nil {
		if err2 := exec.Command("/usr/bin/open", passwordsExtraApp).Run(); err2 != nil {
			return fmt.Errorf("重新打开密码菜单栏小助手失败：%v", err2)
		}
	}
	time.Sleep(800 * time.Millisecond)
	return nil
}

func terminatePasswordsExtra(pid int) error {
	if pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if err := syscall.Kill(pid, 0); err != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	_ = exec.Command("/usr/bin/killall", "PasswordsMenuBarExtra").Run()
	_ = exec.Command("/usr/bin/killall", "com.apple.Passwords.MenuBarExtra").Run()
	time.Sleep(300 * time.Millisecond)
	return nil
}

// SetTextInputVisible 写输入法菜单的官方 visible 开关，并重启 TextInputMenuAgent。
func SetTextInputVisible(it Item, show bool) error {
	if show {
		if textInputShown() {
			return nil
		}
		if err := defaultsOK("write", textInputDomain, "visible", "-bool", "true"); err != nil {
			return fmt.Errorf("写回输入法菜单的显示开关失败：%w", err)
		}
	} else {
		if textInputHidden() {
			return nil
		}
		if err := defaultsOK("write", textInputDomain, "visible", "-bool", "false"); err != nil {
			return fmt.Errorf("写下输入法菜单的隐藏开关失败：%w", err)
		}
	}
	return bounceTextInputPid(it.Pid)
}

func textInputHidden() bool {
	v, err := defaults("read", textInputDomain, "visible")
	return err == nil && prefIsFalse(v)
}

func textInputShown() bool {
	v, err := defaults("read", textInputDomain, "visible")
	return err == nil && prefIsTrue(v)
}

func bounceTextInput() error {
	return bounceTextInputPid(0)
}

func bounceTextInputPid(pid int) error {
	if pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if err := syscall.Kill(pid, 0); err != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	} else {
		_ = exec.Command("/usr/bin/killall", "TextInputMenuAgent").Run()
		time.Sleep(300 * time.Millisecond)
	}
	if err := exec.Command("/usr/bin/open", "-a", textInputApp).Run(); err != nil {
		if err2 := exec.Command("/usr/bin/open", textInputApp).Run(); err2 != nil {
			return fmt.Errorf("重新打开输入法菜单失败：%v", err2)
		}
	}
	time.Sleep(600 * time.Millisecond)
	return nil
}
