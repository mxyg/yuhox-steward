//go:build !darwin

package tray

import (
	"errors"

	"github.com/yuhox/steward/internal/windows"
)

func AxTrusted() bool { return false }

func AxPrompt() {}

func ListExtras(pid int) ([]Extra, error) {
	return nil, errors.New("这个平台还没做把托盘图标藏起来")
}

func HideItem(pid int, b windows.Rect) error {
	return errors.New("这个平台还没做把托盘图标藏起来")
}

func ShowItem(pid int, match, dest windows.Rect) error {
	return errors.New("这个平台还没做把托盘图标显示回来")
}

func ShowByKey(pid int, key, exe string, dest windows.Rect) error {
	return errors.New("这个平台还没做把托盘图标显示回来")
}

func RestoreOffscreenExtras(items []Item, homes []HiddenItem) {}
