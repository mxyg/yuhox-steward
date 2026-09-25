// Package launchd 管本体那半条常驻路：用户级 LaunchAgent。
//
// 规格明令：本体不许从终端里起来，也不许装成 /Library/LaunchDaemons 那种常驻 root 服务。
// 登录即起（RunAtLoad）、异常退出才拉起（KeepAlive 限定条件）——正常退出说明是人停的，不复活。
package launchd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

const label = config.BundleID // com.yuhox.steward

type Mgr struct {
	R    execx.Runner
	Home string
	UID  int
}

// Current 是真的那一个：当前用户、当前 HOME、真的 launchctl。
func Current() (Mgr, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Mgr{}, err
	}
	return Mgr{R: execx.Real{}, Home: home, UID: os.Getuid()}, nil
}

func (m Mgr) PlistPath() string {
	return filepath.Join(m.Home, "Library", "LaunchAgents", label+".plist")
}

func (m Mgr) LogDir() string {
	return filepath.Join(m.Home, "Library", "Logs", label)
}

func (m Mgr) domain() string { return fmt.Sprintf("gui/%d", m.UID) }

func (m Mgr) target() string { return m.domain() + "/" + label }

// Render 出 plist。日志路径由调用方给：launchd 写不进不存在的目录，而"日志丢了、
// 服务看起来在跑"是排查时最误导人的组合。
func Render(binPath, logPath string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + xmlString(label) + `</string>
  <key>ProgramArguments</key>
  <array>
    <string>` + xmlString(binPath) + `</string>
    <string>run</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key><false/>
    <key>Crashed</key><true/>
  </dict>
  <key>StandardOutPath</key><string>` + xmlString(logPath) + `</string>
  <key>StandardErrorPath</key><string>` + xmlString(logPath) + `</string>
</dict>
</plist>
`
}

// HOME 里带 & 的用户名不是传说；一个未转义的 & 会让整份 plist 变成坏 XML，
// 而 launchd 对此的表现是静默不加载。
func xmlString(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

// Install 渲染到用户级 LaunchAgents，bootstrap 进 gui/<uid>，然后回读确认。
//
// 回读是必需的一步，不是保险：launchctl 在若干失败路径上仍然退 0（比如 plist 语法坏了），
// 而"以为装上了、其实每次登录都没起来"这种故障只能靠日志才能发现——用户手上没有日志。
func (m Mgr) Install(ctx context.Context, binPath string) error {
	if binPath == "" {
		return fmt.Errorf("没有可执行文件路径，LaunchAgent 无从指认本体")
	}
	fi, err := os.Stat(binPath)
	if err != nil {
		return fmt.Errorf("本体不在那儿（%s）：%v", binPath, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("%s 是目录，不是本体", binPath)
	}
	agents := filepath.Dir(m.PlistPath())
	if err := os.MkdirAll(agents, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(m.LogDir(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(m.PlistPath(), []byte(Render(binPath, filepath.Join(m.LogDir(), "agent.log"))), 0o644); err != nil {
		return err
	}
	// 重装：旧的先踢掉，否则 bootstrap 会报"already loaded"，而那份报错误导人以为没装成。
	_, _, _ = m.R.Run(ctx, sysinfo.Launchctl, "bootout", m.target())
	stdout, stderr, err := m.R.Run(ctx, sysinfo.Launchctl, "bootstrap", m.domain(), m.PlistPath())
	if m.waitLoaded(ctx) {
		return nil
	}
	return fmt.Errorf("bootstrap 之后回读没有 %s（plist=%s）：%s %s %v",
		label, m.PlistPath(), strings.TrimSpace(stderr), strings.TrimSpace(stdout), err)
}

func (m Mgr) Uninstall(ctx context.Context) error {
	// 没装过时 bootout 会报错，这是幂等删除的正常一半，不看它的返回码。
	_, _, _ = m.R.Run(ctx, sysinfo.Launchctl, "bootout", m.target())
	if err := os.Remove(m.PlistPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Loaded 回答"本体现在是不是由 launchd 管着"。
func (m Mgr) Loaded(ctx context.Context) bool {
	out, _, _ := m.R.Run(ctx, sysinfo.Launchctl, "print", m.target())
	return parsed(out)
}

// parsed 里那个坑是真的：未加载时 launchctl 印 "Could not find service com.yuhox.steward
// in domain for user: 501" —— 它包含 label。光 grep 名字会把"没装上"读成"装上了"。
func parsed(out string) bool {
	if out == "" {
		return false
	}
	for _, no := range []string{"Could not find", "Not found:", "Nothing matched specified filter"} {
		if strings.Contains(out, no) {
			return false
		}
	}
	return strings.Contains(out, label)
}

// bootstrap 生效到 print 可见之间可能有极短的窗口，真机上不给这一等就会偶发误报安装失败。
func (m Mgr) waitLoaded(ctx context.Context) bool {
	for i := 0; i < 6; i++ {
		if m.Loaded(ctx) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
	return false
}
