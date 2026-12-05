//go:build !darwin && !windows

package bootitem

import (
	"context"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

const notDone = "这个平台的启动项开关还没做：不碰机器、不写台账，也不会假装成功。"

// Disable 在 Linux 上没有 launchctl / 注册表 Run 键这条路。返回拒绝而不是空 Change，
// 免得界面把一个零值读成"已经关掉了"。
func Disable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return Change{Label: it.Label, Path: it.Path, State: "未执行", Error: notDone}
}

// Enable 同上。
func Enable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return Change{Label: it.Label, Path: it.Path, State: "未执行", Error: notDone}
}
