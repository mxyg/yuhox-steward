//go:build darwin || linux

package procs

import (
	"errors"
	"syscall"
)

// sendSignal 是发信号的唯一出口。它只回答「内核收没收到这个信号」，
// 不回答「进程死没死」—— 后者只有回读能回答（见 dispose.go）。
// ESRCH 翻译成 errNoProcess：那是「这桌已经没人」的实测事实，不是失败。
func sendSignal(pid int, force bool) error {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	err := syscall.Kill(pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return errNoProcess
	}
	return err
}
