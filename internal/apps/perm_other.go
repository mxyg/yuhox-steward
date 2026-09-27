//go:build !darwin

package apps

import "errors"

// 非 darwin 的可写性判断（ACL、POSIX 语义差别）属跨平台批次。
// 返回错误而不是 false——false 会被界面写成「不可卸载」，那是替没做的测量下结论。
func writableByUser(dir string) (bool, error) {
	return false, errors.New("这个平台的权限判断还没做")
}
