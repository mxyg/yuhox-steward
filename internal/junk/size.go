package junk

import "os"

// statBytes 取一个文件位置的字节数，同时给两个口径。
//
// 为什么非要两个：du 报的是**实占块数**，lstat 的 st_size 报的是**表观大小**，
// 而 Docker.raw 这类 APFS 稀疏文件表观 64G、实占可能只有 6G。
// 只报表观等于向用户许诺一块根本腾不出来的空间，所以这里把两个都拿回来，
// 由调用方在 note 里说清差了多少。
func statBytes(path string) (allocated uint64, apparent uint64, err error) {
	st, err := os.Lstat(path)
	if err != nil {
		return 0, 0, err
	}
	apparent = uint64(st.Size())
	if blocks, ok := allocatedBytes(path, st); ok && blocks > 0 {
		allocated = blocks
	} else {
		allocated = apparent
	}
	return allocated, apparent, nil
}
