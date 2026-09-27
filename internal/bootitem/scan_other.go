//go:build !darwin

package bootitem

import (
	"context"
	"errors"

	"github.com/yuhox/steward/internal/execx"
)

// 开机启动项这件事在 Linux / Windows 上是另外一套来源（systemd unit、注册表 Run 键、
// 任务计划程序），没有一条能复用 plist/launchctl/loginwindow/crontab 这套读法。
//
// 这里返回错误而不是一个空 Report：空表在界面上会被读成「这台机器没有自启动项」，
// 那是彻头彻尾的假话。跨平台批次做之前，这个能力在别的平台上必须是「还没做」。
func Scan(ctx context.Context, r execx.Runner, home string, uid int) (Report, error) {
	return Report{}, errors.New("这个平台的开机启动项审计还没做")
}
