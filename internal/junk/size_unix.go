//go:build darwin || linux

package junk

import (
	"os"
	"syscall"
)

// allocatedBytes 用 st_blocks*512 拿实占，和 du 同一个口径。
//
// 走 stat 而不是起一个 du 进程：编目里有一批单文件（Docker.raw、大 dmg），
// 为它们每个起一次 du 会把整趟扫描拖成分钟级，而数字是一样的。
func allocatedBytes(path string, st os.FileInfo) (uint64, bool) {
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(sys.Blocks) * 512, true
}
