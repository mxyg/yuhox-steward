//go:build darwin || linux

package stats

import (
	"fmt"
	"syscall"
)

// DiskUsage 用 Statfs 直接问内核，不起进程（`iostat` 只装在 /usr/sbin，且它给的是 IO
// 速率不是剩余空间，本来就不是这个读数的来源）。
//
// 剩余空间给的是 **可用** 那份（Bavail，留给普通用户的），不是 Bfree：
// 文件系统会留一块给 root，拿 Bfree 显示"还剩 800G"，用户写两个 G 就满了。
func DiskUsage(path string) (total, free uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, fmt.Errorf("问不到 %s 的容量：%w", path, err)
	}
	bsize := uint64(st.Bsize)
	total = st.Blocks * bsize
	free = st.Bavail * bsize
	if total == 0 || free > total {
		return 0, 0, fmt.Errorf("%s 的容量对不上（total=%d free=%d）", path, total, free)
	}
	return total, free, nil
}
