//go:build windows

package caps

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// Windows 的版本读法各是各的：`cmd /c ver` 一条命令就有版本号，
// 不碰注册表（那一路要给"读系统项"的页面留口径，这里不混用）。
// 2026-11-26 写下这条解析时没有真机在手：形状取自 Windows 10/11 的
// `ver` 官方输出（Microsoft Windows [Version 10.0.22631.4317]），
// 解不出就照实空着 —— 不许拿 0 或猜的数顶上（与 darwin 同一条规矩）。
func Detect(ctx context.Context, r execx.Runner) Platform {
	arch := archOf()
	shell := os.Getenv("ComSpec")
	if shell == "" {
		shell = "cmd"
	}
	out, _, _ := r.Run(ctx, shell, "/c", "ver")
	return Platform{
		GOOS:      runtime.GOOS,
		OSName:    "Windows",
		OSVersion: parseVer(out),
		Arch:      arch,
		Shell:     "托盘常驻（通知区域）+ 主窗口；形态与 macOS 的菜单栏不是一回事",
	}
}

// parseVer 抽方括号里的版本（Microsoft Windows [Version 10.0.22631.4317]
// → 10.0.22631.4317）。抽不到就原样空着。
func parseVer(out string) string {
	i := strings.Index(out, "[Version ")
	if i < 0 {
		return ""
	}
	rest := out[i+len("[Version "):]
	if j := strings.Index(rest, "]"); j >= 0 {
		return strings.TrimSpace(rest[:j])
	}
	return ""
}

// archOf 认环境的真架构：WOW64 下 PROCESSOR_ARCHITECTURE 会说成 x86，
// PROCESSOR_ARCHITEW6432 才是机器本来的架构 —— 报哪半要报真的那半。
func archOf() string {
	if a := os.Getenv("PROCESSOR_ARCHITEW6432"); a != "" {
		return strings.ToLower(a)
	}
	a := os.Getenv("PROCESSOR_ARCHITECTURE")
	if a == "" {
		return runtime.GOARCH
	}
	switch strings.ToUpper(a) {
	case "AMD64":
		return "amd64"
	case "ARM64":
		return "arm64"
	case "X86":
		return "386"
	default:
		return strings.ToLower(a)
	}
}
