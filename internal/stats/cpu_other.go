//go:build !darwin && !windows

package stats

import "errors"

type Ticks [4]uint64

// 非 darwin/windows 的 CPU 走另一套（/proc/stat），属跨平台批次。
// 这里返回错误而不是 0 —— 0% 会被界面读成「这台机器闲着」，那是假话。
func ReadTicks() (Ticks, int, error) {
	return Ticks{}, 0, errors.New("这个平台的 CPU 实采还没做")
}
