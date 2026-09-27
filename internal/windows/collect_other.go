//go:build !darwin

package windows

import (
	"context"
	"errors"
	"time"
)

// 桌面与窗口这一格在 Linux / Windows 上是另外一套来源：
// X11/Wayland 要 _NET_CLIENT_LIST + 各合成的 strut（Wayland 干脆不给跨应用的窗信息）、
// Windows 要 EnumWindows/GetWindowRect/GetWindowText 那一套 Win32。
// 没有一条能复用 CGWindowListCopyWindowInfo 的读法。
//
// 这里返回错误而不是"零扇窗"的报告：空清单在界面上会被读成
// 「这台机器没有窗口在屏外、没有窗画不出来」，那是一屏假安心。
// 跨平台批次做之前，这个能力在别的平台上必须是「还没做」。
func Audit(ctx context.Context, now time.Time) (Report, error) {
	return Report{}, errors.New("这个平台的桌面与窗口审计还没做（本包只实现 macOS 来源）")
}
