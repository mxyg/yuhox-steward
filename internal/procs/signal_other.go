//go:build !(darwin || linux)

package procs

import "errors"

// Windows 的进程终止走 TerminateProcess，语义和 POSIX 信号不对齐
// （没有「优雅退出」那一档，发不去 SIGTERM），单独排期。
// 这里返回错误而不是假装发掉了 —— 「Attempted=true 但其实什么都没干」
// 是这个包最不能出现的假话。
func sendSignal(pid int, force bool) error {
	return errors.New("这个平台的杀进程还没做")
}
