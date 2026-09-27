//go:build !darwin && !linux

package junk

import (
	"errors"
	"os"
)

// 非类 Unix 平台没有 EXDEV/EPERM 这套 errno 语义（Windows 是另一套错误码）。
//
// isCrossDevice 在这里一律返回 false：**不确定就不许走复制兜底**，
// 因为兜底路径的末尾有一次 RemoveAll。认不准时最多是这次没搬成、如实报错——
// 搬不成可以重试，删错源不能。真正的 Windows 错误码映射属于跨平台批次，
// 不在这里假装已经做了。
func isCrossDevice(err error) bool { return false }

// isPermissionError 只认 Go 自己跨平台给的哨兵 os.ErrPermission：
// Windows 上的「访问被拒绝」会被映射到它，这一条不需要平台知识。
func isPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission)
}
