//go:build !darwin

package junk

import (
	"context"
	"errors"

	"github.com/yuhox/steward/internal/execx"
)

// 非 macOS 没有 ~/Library 这套目录形状。
//
// 这里返回错误而不是一个空表：空表在界面上就是一张「这台机器什么都没占」的地图，
// 那是假话。做法和 internal/stats 的 cpu_other.go / disk_other.go 一致——
// 平台特有的实采没做就说没做。
func specsFor(ctx context.Context, r execx.Runner, home string) ([]specDef, []string, error) {
	return nil, nil, errors.New("这个平台的存储编目还没做")
}
