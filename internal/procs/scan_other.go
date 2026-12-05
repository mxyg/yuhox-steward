//go:build !darwin && !windows

package procs

import (
	"context"
	"errors"

	"github.com/yuhox/steward/internal/execx"
)

// 非 darwin 的进程采集走另一套（/proc 直读、WMIC 已死），属跨平台批次。
// 这里返回错误而不是空表 —— 空表会被界面读成「这台机器没跑东西」，那是假话。
func Scan(ctx context.Context, r execx.Runner) (Snapshot, error) {
	return Snapshot{}, errors.New("这个平台的进程采集还没做")
}
