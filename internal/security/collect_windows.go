//go:build windows

package security

// Windows 侧 J 组「安全」的采集层：只读盘点，一颗 Windows 开关都不实现。
//
// 五路来源，塌一路不带走其余（与 darwin 的 Scan 同一口径）：
//  1. Defender：一次 PowerShell（Get-MpComputerStatus + Get-MpThreat），预算 30 秒；
//  2. 防火墙三档：netsh advfirewall show allprofiles，预算 10 秒；
//  3. UAC：注册表 EnableLUA 原生读，不进进程；
//  4. 常驻账：复用 internal/bootitem 三路扫描（与 B 组同一趟口径）；
//  5. hosts + 浏览器主页：文件直读（hosts 在 drivers/etc，浏览器走 %LOCALAPPDATA%）。
//
// 退出码不作证据：命令塌了靠「输出里有没有认得的内容」判，与 darwin 同一条铁律。
// 签名异常（Get-AuthenticodeSignature）与对外监听口两路 Windows 没接，
// 在 Scope 与对应格如实说，不假装有这一格。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/healthcheck"
)

// 预算。防线这一路里 PowerShell 最贵（CIM 冷启动），单独 30 秒；
// netsh 快但偶尔在域机器上慢，10 秒。整页没有 darwin 那把 25 秒的闸——
// Windows 侧没有「等人在弹窗上打字」的那一路，页面预算就是各路预算之和的上限，
// 界面调核心给的 120 秒是按最坏形状给的。
const (
	winDefenderBudget = 30 * time.Second
	winNetshBudget    = 10 * time.Second
	winBootBudget     = 30 * time.Second
)

// Scan 跑一趟 Windows 安全盘点。签名与 darwin 一字不差（出口不分平台）。
// btmCachePath 与 refreshBTM 在 Windows 侧用不上：常驻账走 bootitem 三路扫描，
// 不需要系统授权，也就没有「活读是显式动作」那回事——参数留着只为编译对齐。
func Scan(ctx context.Context, r execx.Runner, now time.Time,
	btmCachePath string, refreshBTM bool) (Report, error) {
	started := time.Now()
	if r == nil {
		return Report{}, errors.New("没有可用的命令执行器：这一趟安全盘点一路都没跑")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, fmt.Errorf("上下文已经取消（%v）：这一趟一路都没跑，这份空报告不该拿去显示", err)
	}

	var (
		defenderRaw Cmd
		netshRaw    Cmd
		hostsRaw    Cmd
		browsers    []BrowserRead
		bootRep     bootitem.Report
		bootErr     error
		uacVal      uint64
		uacOK       bool
		uacErr      string
	)
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		defenderRaw = runCmdCtx(ctx, r, winDefenderBudget, "powershell",
			"-NoProfile", "-NonInteractive", "-Command", winDefenderScript)
	}()
	go func() {
		defer wg.Done()
		netshRaw = runCmdCtx(ctx, r, winNetshBudget, "netsh", "advfirewall", "show", "allprofiles")
		uacVal, uacOK, uacErr = readUAC()
	}()
	go func() {
		defer wg.Done()
		hostsRaw = readWinHosts()
		browsers = collectBrowsersWin()
	}()
	go func() {
		defer wg.Done()
		cctx, cancel := context.WithTimeout(ctx, winBootBudget)
		defer cancel()
		home, _ := os.UserHomeDir()
		uid := os.Getuid()
		bootRep, bootErr = bootitem.Scan(cctx, r, home, uid)
	}()
	wg.Wait()

	items := []healthcheck.Item{}
	items = append(items, judgeDefender(defenderRaw)...)
	items = append(items, judgeFirewallWin(netshRaw))
	items = append(items, judgeUAC(uacVal, uacOK, uacErr))
	items = append(items, judgeBootAccounts(bootRep, bootErr))
	items = append(items, JudgeHostsWin(hostsRaw.Out, hostsRaw.Err))
	items = append(items, JudgeBrowsers(browsers)...)
	// 签名异常那一路 Windows 没接：以 unread 在场，不许从列表里悄悄消失。
	items = append(items, healthcheck.Item{
		Key: "signatures", Title: "签名异常检测",
		Source: "（Windows 侧这一版没接）",
		Status: healthcheck.StatusUnread,
		Value: "读不到：Windows 的签名核验要走 Get-AuthenticodeSignature 那一路，这一版还没接" +
			"——不是「这台机器的签名都没问题」",
	})

	rep := Report{
		GeneratedAt: now.Format(time.RFC3339),
		TookMs:      time.Since(started).Milliseconds(),
		Items:       items,
		Errors:      []string{},
		Scope:       winScopeNote,
	}
	rep.Total = len(rep.Items)
	rep.Line = lineOf(rep.Items)
	return rep, nil
}

// runCmdCtx 一路一跑，并把这一路的预算自己上紧：到点写成「这一路预算用尽」，
// 不许写成「这台机器没有这道防线」，也不许留一句 "signal: killed" 让人去猜
// 是谁杀的（与 darwin 侧同名函数同一条规矩，Windows 侧没有进程组那层，
// CommandContext 自己会掀掉子进程）。
func runCmdCtx(ctx context.Context, r execx.Runner, budget time.Duration,
	name string, args ...string) Cmd {
	cctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	out, stderr, err := r.Run(cctx, name, args...)
	if err != nil {
		msg := cmdFailure(cctx, budget, err)
		if strings.TrimSpace(stderr) != "" {
			msg += "；stderr：" + strings.TrimSpace(stderr)
		}
		return Cmd{Err: msg}
	}
	return Cmd{Out: out}
}

// cmdFailure 把「我们掐的」和「它自己跑挂的」分成两句话（与 darwin 同一族）。
func cmdFailure(ctx context.Context, budget time.Duration, err error) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("预算用尽（给这一路 %v，它到点还没跑完，是我们掐的，不是这台机器读不到）", budget)
	case errors.Is(ctx.Err(), context.Canceled):
		return "这一趟被取消（不是这台机器读不到）"
	default:
		return err.Error()
	}
}

// readUAC 读注册表 EnableLUA。键在 / 值不在 / 键打不开三种情形分开：
// 值不在（某些精简系统删了它）按「读不到 + 原因」，不当 UAC 关着报。
func readUAC() (uint64, bool, string) {
	const keyPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return 0, false, "注册表键 HKLM\\" + keyPath + " 打不开（" + err.Error() + "）"
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("EnableLUA")
	if err != nil {
		return 0, false, "键开着，但 EnableLUA 这个值没读到（" + err.Error() + "）"
	}
	return v, true, ""
}

// readWinHosts 读 hosts 文件。SystemRoot 没传（服务环境偶发）就退回 C:\Windows。
func readWinHosts() Cmd {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	b, err := os.ReadFile(filepath.Join(root, "System32", "drivers", "etc", "hosts"))
	if err != nil {
		return Cmd{Err: err.Error()}
	}
	return Cmd{Out: string(b)}
}

// chromiumFamilyWin 与 darwin 同五家，目录约定按 Windows 的
// %LOCALAPPDATA%\<厂商>\<浏览器>\User Data。名单写死在这一处。
var chromiumFamilyWin = []struct{ Name, Rel string }{
	{"Chrome", `Google\Chrome\User Data`},
	{"Edge", `Microsoft\Edge\User Data`},
	{"Chromium", `Chromium\User Data`},
	{"Brave", `BraveSoftware\Brave-Browser\User Data`},
	{"Vivaldi", `Vivaldi\User Data`},
}

// collectBrowsersWin 读 Chromium 五家的偏好（只按白名单字段读，整份不进报告）。
// Windows 上没有 Safari 那一格，也没有 IE/旧 Edge 的那一路——Scope 里说没做。
func collectBrowsersWin() []BrowserRead {
	root := os.Getenv("LOCALAPPDATA")
	var reads []BrowserRead
	for _, b := range chromiumFamilyWin {
		if root == "" {
			reads = append(reads, BrowserRead{Name: b.Name, Exists: false,
				ReadErr: "environment 里没有 LOCALAPPDATA，浏览器偏好在哪都定不了", Where: "%LOCALAPPDATA%（读不到）"})
			continue
		}
		base := filepath.Join(root, b.Rel)
		if _, err := os.Stat(base); err != nil {
			reads = append(reads, BrowserRead{Name: b.Name, Exists: false})
			continue
		}
		profiles := winProfileDirs(base)
		if len(profiles) == 0 {
			reads = append(reads, BrowserRead{Name: b.Name, Exists: true,
				ReadErr: "装了，但 " + scrubLocalAppData(b.Rel) + " 下面找不到任何 profile 目录",
				Where:   scrubLocalAppData(base) + "（一家 profile 目录都没找到）"})
			continue
		}
		for _, p := range profiles {
			label := b.Name
			if len(profiles) > 1 {
				label = b.Name + "/" + filepath.Base(p)
			}
			r := BrowserRead{Name: label, Exists: true,
				Where: scrubLocalAppData(p) + " 下的 Preferences 与 Secure Preferences（只按白名单字段读）"}
			if raw, err := os.ReadFile(filepath.Join(p, "Preferences")); err == nil {
				r.Prefs = string(raw)
			}
			if raw, err := os.ReadFile(filepath.Join(p, "Secure Preferences")); err == nil {
				r.Secure = string(raw)
			}
			if r.Prefs == "" && r.Secure == "" && !anyFileWin(p) {
				r.ReadErr = "两份偏好文件都读不到：" + scrubLocalAppData(p)
			}
			reads = append(reads, r)
		}
	}
	return reads
}

// winProfileDirs 找一家浏览器下的 profile 目录：Default 加上 "Profile N"
// （与 darwin 的 chromeProfiles 同一套形状，User Data 层级不同）。
func winProfileDirs(base string) []string {
	var out []string
	if isDirWin(filepath.Join(base, "Default")) {
		out = append(out, filepath.Join(base, "Default"))
	}
	fs, err := os.ReadDir(base)
	if err != nil {
		return out
	}
	for _, e := range fs {
		name := e.Name()
		if strings.HasPrefix(name, "Profile ") && isDirWin(filepath.Join(base, name)) {
			out = append(out, filepath.Join(base, name))
		}
	}
	return out
}

// scrubLocalAppData 把串里的 %LOCALAPPDATA% 换成 ~（整串与串中出现的都换）。
// 报告里印 C:\Users\某个用户名\… 是把机器身份抄进了给客户看的每一格（与 darwin 的
// scrubHome 同一条规矩）。
func scrubLocalAppData(s string) string {
	root := os.Getenv("LOCALAPPDATA")
	home := os.Getenv("USERPROFILE")
	for _, pair := range [][2]string{{root, "~"}, {home, "~"}} {
		base, rep := pair[0], pair[1]
		if base == "" {
			continue
		}
		if s = strings.ReplaceAll(s, base+"\\", rep+"\\"); s == base {
			s = rep
		}
	}
	return s
}

func isDirWin(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func anyFileWin(dir string) bool {
	fs, err := os.ReadDir(dir)
	return err == nil && len(fs) > 0
}
