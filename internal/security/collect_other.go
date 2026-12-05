//go:build !darwin && !windows

// 别的平台上这一格交付什么。
//
// 判据里那五路（csrutil / fdesetup / spctl / socketfilterfw / sfltool）全是苹果的，
// 一个都不在 Linux 上。这一版不在别的平台上假装有答案 ——
// 直接说这一版只做了 macOS 与 Windows（见 collect_windows.go），界面上那一格
// 就不该出现"读不到"那种让人去查权限的话。
package security

import (
	"context"
	"errors"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// ErrUnsupported 由 Scan 原样返回给出口，出口把它印成人话。
var ErrUnsupported = errors.New(
	"安全这一格目前只在 macOS 与 Windows 上有判据（Linux 侧的防线与常登记都是另一套接口）")

// 这一路的 execx.Runner / 缓存路径 / 活读开关三个参数都用不上，但签名必须和
// darwin 那一版一字不差 —— 出口那边不分平台，两边签名不同就编译不过。
func Scan(ctx context.Context, r execx.Runner, now time.Time,
	btmCachePath string, refreshBTM bool) (Report, error) {
	return Report{}, ErrUnsupported
}
