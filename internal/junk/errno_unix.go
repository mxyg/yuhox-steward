//go:build darwin || linux

package junk

import (
	"errors"
	"syscall"
)

// isCrossDevice / isPermissionError 用 errno 判，不用错误文案判。
//
// 文案会随系统语言变（本机是中文环境，但客户机上可能是英文），errno 不会。
// 这两个判断决定「rename 失败之后能不能退回复制」，判错的后果是删源还是留源，
// 所以宁可写到系统调用层。
func isCrossDevice(err error) bool {
	return errors.Is(err, syscall.EXDEV)
}

func isPermissionError(err error) bool {
	return errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES)
}
