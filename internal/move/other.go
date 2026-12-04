//go:build !windows

package move

import (
	"context"
	"os"
)

// 非 Windows 平台的兜底：盘点照跑（测试与本机验证用），动手一律如实拒绝。
// C 盘搬家是 Windows 的能力；苹果没有 C 盘，这一页在苹果机器上整块不出现。

func isLink(p string) bool {
	st, err := os.Lstat(p)
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeSymlink != 0
}

func drives(ctx context.Context) []Drive { return nil }

func RunMove(ctx context.Context, src, target string) (*RunReport, error) {
	return &RunReport{Path: src, Target: target, Error: "搬家动手只在 Windows 上做（苹果没有 C 盘；这一版也不动要管理员授权的软件搬家）"}, nil
}
