//go:build !darwin

package caps

// 非 darwin 平台的组表入口。分文件放是因为表本身跟着平台走：
// darwin 的表在 caps_darwin.go（GOOS 标签内），这里给其余平台兜底。
func Groups() []Group { return OtherGroups() }
