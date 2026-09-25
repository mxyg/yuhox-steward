//go:build !darwin

package keepawake

import (
	"errors"
	"runtime"
)

// New 在 Windows/Linux 上明确返回"未实现"，而不是假装建了断言。
// 常亮本身在这两个平台是能做的（SetThreadExecutionState / systemd-inhibit），
// 属 S1-b 之后的跨平台批次；在那之前界面必须能显示"这台机器上还没做"。
func New() (Holder, error) {
	return &holder{
		create: func(Mode) (uint32, error) {
			return 0, errors.New(runtime.GOOS + " 平台尚未实现常亮")
		},
		destroy: func(uint32) error { return nil },
	}, nil
}
