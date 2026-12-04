//go:build linux

package caps

import (
	"bufio"
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// Linux 的版本读法各是各的：发行版那句在 /etc/os-release 的 PRETTY_NAME
// （各家都守这条约定），内核版本走 `uname -r`。两路都读不到就照实空着，
// 不许拿 0 或猜的数顶上（与 darwin 同一条规矩）。
func Detect(ctx context.Context, r execx.Runner) Platform {
	kernel := ""
	if out, _, _ := r.Run(ctx, "uname", "-r"); out != "" {
		kernel = strings.TrimSpace(out)
	}
	return Platform{
		GOOS:      runtime.GOOS,
		OSName:    distroName(),
		OSVersion: kernel,
		Arch:      runtime.GOARCH,
		Shell:     "桌面托盘（视桌面环境）+ 主窗口；形态与 macOS 的菜单栏不是一回事",
	}
}

// distroName 读 /etc/os-release 的 PRETTY_NAME（如 "Ubuntu 24.04 LTS"）；
// 读不到就只说 Linux，不猜发行版。
func distroName() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "Linux"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			v := strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
			if v != "" {
				return v
			}
		}
	}
	return "Linux"
}
