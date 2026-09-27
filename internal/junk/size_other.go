//go:build !darwin && !linux

package junk

import "os"

// 非类 Unix 平台没有 st_blocks 这个字段可问，实占口径拿不到。
//
// 这里返回 ok=false 而不是 0：0 会被 statBytes 当成「一个字节都没占」，
// 那是假话。ok=false 表示这一路没量到，退回表观大小并在 note 里说明——
// 表观大小本身是一次真实测量，只是口径不同。
func allocatedBytes(path string, st os.FileInfo) (uint64, bool) {
	return 0, false
}
