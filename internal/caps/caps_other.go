//go:build !darwin && !windows && !linux

package caps

import (
	"context"
	"runtime"

	"github.com/yuhox/steward/internal/execx"
)

// 其余平台的版本路先空着：各平台的版本读法各是各的，
// 哪条路真要接的时候再带实测回来，不许先写一个没验过的解析器充数。
func Detect(ctx context.Context, r execx.Runner) Platform {
	return Platform{
		GOOS:   runtime.GOOS,
		OSName: runtime.GOOS,
		Arch:   runtime.GOARCH,
		Shell:  "这一平台尚未排期；界面形态待定，不借别家的套",
	}
}
