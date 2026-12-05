//go:build windows

package stats

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// DiskUsage 用 GetDiskFreeSpaceEx 直接问文件系统，不起进程。
//
// free 取的是**给调用者**的那份（freeBytesAvailableToCaller）：
// 有磁盘配额时它比真空闲小 —— 与 darwin 侧取 Bavail（留给普通用户那份）同一族口径，
// 拿整盘空闲报「还剩 800G」、用户写两个 G 就满，同一条谎。
// 路径收 "/" 也能用：Windows API 会把 "/" 摆到当前盘的根上。
func DiskUsage(path string) (total, free uint64, err error) {
	var callerAvail, totalBytes, freeBytes uint64
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, fmt.Errorf("路径 %q 拼不成 Windows 宽字符串：%w", path, err)
	}
	if err := windows.GetDiskFreeSpaceEx(p, &callerAvail, &totalBytes, &freeBytes); err != nil {
		return 0, 0, fmt.Errorf("问不到 %s 的容量：%w", path, err)
	}
	// 与 darwin 侧一致：给「普通用户实际可写」的那份。
	total, free = totalBytes, callerAvail
	if total == 0 || free > total {
		return 0, 0, fmt.Errorf("%s 的容量对不上（total=%d free=%d）", path, total, free)
	}
	return total, free, nil
}
