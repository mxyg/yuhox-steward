//go:build !darwin && !windows

package procs

import (
	"context"
	"errors"

	"github.com/yuhox/steward/internal/execx"
)

// 非 darwin 的内存压力各有各的口径（MemAvailable、pageout stats…），
// 抄苹果的百分比会说出没做过的事。返回错误而不是 0%。
func MemoryPressure(ctx context.Context, r execx.Runner) (int, string, error) {
	return 0, "", errors.New("这个平台的内存压力实采还没做")
}
