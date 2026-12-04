//go:build !darwin

package tray

import (
	"context"
	"errors"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 菜单栏 / 托盘这一格在别的平台上是另外一套来源：
// Windows 要读 HKCU\Control Panel\NotifyIconSettings（每个图标一个 GUID 子键，
// IsPromoted 决定它露不露在外面），Linux 要按桌面环境分（GNOME 走扩展、KDE 走 StatusNotifierItem）。
// 三条没有一条能复用 CGWindowList 那层 25 的读法。
//
// 这里返回错误而不是一份"零个图标"的报告：空清单在屏幕上会被读成
// 「这台机器托盘很干净」，而那是一句假安心。Windows 那一半要做，
// 但必须先在一台真机上把注册表那几键的读法验准（本机没有 Windows，验不了就是不验）。
func Audit(ctx context.Context, r execx.Runner, now time.Time) (Report, error) {
	return AuditAt(ctx, r, now, "")
}

func AuditAt(ctx context.Context, r execx.Runner, now time.Time, hiddenPath string) (Report, error) {
	return Report{}, errors.New("这个平台的托盘审计还没做（本包只实现 macOS 来源）")
}
