//go:build !darwin && !windows

package hardware

import (
	"context"
	"errors"

	"github.com/yuhox/steward/internal/execx"
)

// 硬件与外设这一块在 Linux 上是另外一套来源（/sys/class/dmi、dmidecode、
// udisks2/lsblk、systemd 的 sleep 日志、lsusb/pnputil），
// 没有一条能复用 sysctl / pmset / diskutil / system_profiler 这套读法。
//
// 这里返回错误而不是一个五块全空的 Report：空报告在界面上会被读成
// 「这台机器没有电池、没有外设、没有唤醒记录」，那是一整屏假话。
// Windows 侧走的是另一套（Win32 CIM + registry），在 audit_windows.go；
// 跨平台批次做之前，Linux 上这个能力必须是「还没做」。
func Audit(ctx context.Context, r execx.Runner, home string) (Report, error) {
	return Report{}, errors.New("这个平台的硬件与外设审计还没做（本包只实现 macOS 与 Windows 来源）")
}
