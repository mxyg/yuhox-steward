//go:build !darwin && !linux && !windows

package stats

import "errors"

// Linux 以外的磁盘容量走另一套（Windows 是 GetDiskFreeSpaceEx），属跨平台批次。
// 这里返回错误而不是 0：0 会被界面读成「盘满了」。
func DiskUsage(path string) (total, free uint64, err error) {
	return 0, 0, errors.New("这个平台的磁盘实采还没做")
}
