//go:build !darwin && !linux

package stats

import "errors"

// Windows 的磁盘容量走 GetDiskFreeExtentEx（跨平台批次）。
// 这里返回错误而不是 0：0 会被界面读成「盘满了」。
func DiskUsage(path string) (total, free uint64, err error) {
	return 0, 0, errors.New("这个平台的磁盘实采还没做")
}
