//go:build !darwin

package tray

import "fmt"

func SetControlCenterVisible(module, visKey string, show bool) error {
	return fmt.Errorf("只在 macOS 上能藏菜单栏图标")
}

func SetHelperVisible(it Item, show bool) error {
	return fmt.Errorf("只在 macOS 上能藏菜单栏图标")
}

func ApplyHideRoute(it Item, route HideRoute, hide bool) error {
	return fmt.Errorf("只在 macOS 上能藏菜单栏图标")
}

func ApplyControlCenterHides(routes []HideRoute, hide bool) error {
	return fmt.Errorf("只在 macOS 上能藏菜单栏图标")
}

func ApplyVPNHides(hide bool) error {
	return fmt.Errorf("只在 macOS 上能藏菜单栏图标")
}
