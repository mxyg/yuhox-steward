//go:build darwin

package apps

import "syscall"

// writableByUser 用 access(2) 问内核「当前用户能不能往这个目录写」——
// 比看模式位靠谱：/Applications 在本机是 root:admin 775，光看 uid 会误判。
func writableByUser(dir string) (bool, error) {
	err := syscall.Access(dir, 0x2) // W_OK
	if err != nil {
		return false, nil // EACCES/ENOENT 都是一次成功的读取：写不动就是写不动
	}
	return true, nil
}
