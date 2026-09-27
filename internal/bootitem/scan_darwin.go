//go:build darwin

package bootitem

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/yuhox/steward/internal/execx"
)

// 一律绝对路径：本体将来可能被 launchd 或提权脚本起来，那时 PATH 里没有 homebrew/pyenv 那一串。
const (
	plutil     = "/usr/bin/plutil"
	launchctl  = "/bin/launchctl"
	osascript  = "/usr/bin/osascript"
	crontabBin = "/usr/bin/crontab"
)

// loginItemScript 本机实测不需要授权就能出名单（2026-09-27 亲测，见 testdata/login_items.txt）。
// 但它随时可能因为「自动化」权限被收回而失败——失败必须落成读不到，不是空列表。
const loginItemScript = `tell application "System Events" to get the name of every login item`

// Capability 是台账桌上本能力的名字。
const Capability = "bootitem-toggle"

// Scan 走四条独立来源，任何一条塌了都不许把另外三条带走：
// 目录读不到 → Unread；命令失败 → Errors；plist 坏 → 一条带 Note 的 Item。
//
// home 是用户主目录（由调用方给，不在这儿偷偷 os.UserHomeDir，好让测试能拿真机家目录跑）；
// uid 是当前用户的 uid，launchctl 的 gui/<uid> 域要用。
//
// 返回的 error 只在"根本没能力去读"（runner 为空 / 上下文已取消）时非空：
// 来源自己失败是数据，不是错误，它已经在 Unread/Errors 里了。
func Scan(ctx context.Context, r execx.Runner, home string, uid int) (Report, error) {
	rep := Report{Source: sourceTag}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器，四路来源一路都没跑")
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}

	loaded, loadErr := launchctlStates(ctx, r)
	if loadErr != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf(
			"%v —— 这一趟所有条目的「现在在不在跑」都只能留空，不拿猜补", loadErr))
	}

	if home == "" {
		// HOME 没传进来不是"用户域没有启动项"，是"用户域这一趟压根没看"。
		rep.Unread = append(rep.Unread, "用户域目录没读（home 传进来是空的，~/Library/LaunchAgents 这一路整趟缺失）")
	}

	for _, d := range launchDirs(home) {
		items, unread := scanLaunchDir(ctx, r, d.path, d.kind, d.scope, loaded, loadErr != nil)
		rep.Items = append(rep.Items, items...)
		rep.Unread = append(rep.Unread, unread...)
	}

	scanLoginItems(ctx, r, &rep)
	scanCrontab(ctx, r, &rep)

	if len(rep.Items) == 0 && len(rep.Unread) == 0 && len(rep.Errors) == 0 {
		// 走到这里意味着四路都"成功读到空"。真实机器上这几乎不可能；
		// 真出现了也要留一句话，免得界面把一个啥都没说的空表当成"这台机器很干净"。
		rep.Errors = append(rep.Errors, "四路来源都跑完了，一条都没列出：请当作读不到复核，不要当作「没有启动项」")
	}
	return rep, nil
}

type launchDir struct{ path, kind, scope string }

// systemDirs 是系统域的两个目录。写成变量只为一件事：单元测试能把它们指到临时目录上去，
// 从而不必真去跑 40 次 plutil 就能验「一个来源塌了不许带走另外三条」。生产路径永远是这两个。
var systemDirs = []launchDir{
	{"/Library/LaunchAgents", "launchAgent", "system"},
	{"/Library/LaunchDaemons", "launchDaemon", "system"},
}

func launchDirs(home string) []launchDir {
	// 顺序即优先级：用户域在最前，因为那是唯一改得动的一域。
	if home == "" {
		return systemDirs
	}
	return append([]launchDir{{filepath.Join(home, "Library", "LaunchAgents"), "launchAgent", "user"}}, systemDirs...)
}

func launchctlStates(ctx context.Context, r execx.Runner) (map[string]RunState, error) {
	stdout, stderr, err := r.Run(ctx, launchctl, "list")
	if err != nil && strings.TrimSpace(stdout) == "" {
		return nil, fmt.Errorf("launchctl list 跑失败了（%v / %s）", err, firstLine(stderr))
	}
	states, perr := ParseLaunchctlList(stdout)
	if perr != nil {
		return nil, perr
	}
	return states, nil
}

// scanLaunchDir 列一个分类目录，逐个 plist 读。
// loadedMap 为 nil 表示 launchctl list 这一趟整体没读到 —— 那种情况下 Loaded 只能是 nil，
// 而且必须说明为什么是 nil，否则界面上的空白会被读成"没在跑"。
func scanLaunchDir(ctx context.Context, r execx.Runner, dir, kind, scope string,
	loadedMap map[string]RunState, loadFailed bool) ([]Item, []string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, []string{fmt.Sprintf("目录 %s 读不到（%s）", dir, whyErr(err))}
	}
	var items []Item
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".plist") {
			continue // .DS_Store、嵌套目录不是启动项来源；这不是"漏读"，plist 才是全集
		}
		if strings.HasPrefix(name, ".") {
			// 隐藏 plist（.com.foo.plist）launchd 不加载，但它确实存在于这台机器上：
			// 悄悄跳过就是漏读，收进来并说明。Writable 留 false 并给出理由——
			// 它压根不在 gui 域里，给它一个"停用"按钮等于给用户一个假的开关。
			items = append(items, Item{
				Kind: kind, Scope: scope,
				Label: name, Path: filepath.Join(dir, name),
				Note: "以点开头的隐藏 plist：launchd 不加载隐藏文件，但它确实在这个目录里；没有在跑的进程可关，故不提供开关",
			})
			continue
		}
		path := filepath.Join(dir, name)
		it, labelGuessed := readOnePlist(ctx, r, path, kind, scope)
		applyRunState(&it, labelGuessed, loadedMap, loadFailed)
		items = append(items, it)
	}
	return items, nil
}

// readOnePlist 用 plutil 把一份 plist 转 JSON 再解析。
// 无论成功失败都会回一条 Item —— 文件存在这件事本身就是事实。
// 第二个返回值 labelGuessed 说真话：Label 是我们从文件名猜的（plist 没读出来或没写 Label）。
// 猜出来的名字不许拿去 launchctl 里对号入座 —— 对不上就说"没加载"，那是拿猜测当证据。
func readOnePlist(ctx context.Context, r execx.Runner, path, kind, scope string) (Item, bool) {
	stdout, stderr, runErr := r.Run(ctx, plutil, "-convert", "json", "-o", "-", path)
	it, parseErr := ParsePlistJSON([]byte(stdout), path)
	if scope != "" {
		// 口径以"它在哪个目录"为准：plist 自己不会写着自己属于哪一域。
		it.Scope = scope
	}
	if runErr != nil && parseErr != nil {
		appendNote(&it.Note, "plutil："+firstLine(stderr))
	}
	guessed := false
	if it.Label == "" {
		it.Label = strings.TrimSuffix(filepath.Base(path), ".plist")
		guessed = true
		appendNote(&it.Note, "Label 读不出来，这里显示的是文件名，与 launchd 记的名字可能对不上")
	}
	if fi, err := os.Stat(path); err == nil {
		it.Owner = ownerOf(fi)
		if scope == "user" {
			it.Writable = writableByUs(path, filepath.Dir(path))
			if !it.Writable {
				appendNote(&it.Note, "文件属主/权限让我们改不动它，开关按钮应当禁用")
			}
		}
	} else {
		appendNote(&it.Note, "文件本身 stat 失败（"+whyErr(err)+"），属主与可改性无从判定")
	}
	return it, guessed
}

// applyRunState 把 launchctl 的运行时事实并进来。
//
// 系统域在这里注定判定不了：本机实测 `launchctl list`（用户身份）只覆盖 gui/<uid> 这一域，
// /Library/LaunchDaemons 里的 root 服务根本不出现。那不能当作"没在跑"，只能 Loaded=nil + Note。
func applyRunState(it *Item, labelGuessed bool, loadedMap map[string]RunState, loadFailed bool) {
	switch {
	case loadFailed || loadedMap == nil:
		it.Loaded = nil
		appendNote(&it.Note, "launchctl list 这一趟没读到，是否在跑未判定")
	case labelGuessed:
		it.Loaded = nil
		appendNote(&it.Note, "Label 是猜的，不敢拿它去 launchctl 里对号，是否在跑未判定")
	case it.Scope != "user":
		it.Loaded = nil
		appendNote(&it.Note, "用户身份的 launchctl list 看不见系统域，这条是否在跑判定不了（要 root 域才看得到）")
	default:
		st, ok := loadedMap[it.Label]
		if !ok {
			f := false
			it.Loaded = &f
			appendNote(&it.Note, "plist 在用户域里存在但 launchctl list 没有它，即这一趟没加载（未起或已被 bootout）")
			return
		}
		t := true
		it.Loaded = &t
		it.Pid = st.Pid
		it.LastStatus = st.Status
		if !st.HasPid {
			appendNote(&it.Note, "已注册但这一趟没有进程（PID 列是 -）")
		}
	}
}

// appendNote 把一句新事实接到这条 Item 的说明后面。
//
// 为什么单拿一个函数：原来到处写 `TrimSpace(Note + "；" + s)`，Note 为空时开头就剩一个分号，
// 界面原样印出来像漏了半句话（本机实测有几条就是这么印的）。第一条不许带分隔符。
func appendNote(dst *string, s string) {
	if s == "" {
		return
	}
	if *dst == "" {
		*dst = s
		return
	}
	*dst += "；" + s
}

func ownerOf(fi os.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	uid := strconv.FormatUint(uint64(st.Uid), 10)
	if u, err := user.LookupId(uid); err == nil && u.Username != "" {
		return "uid=" + uid + " user=" + u.Username
	}
	return "uid=" + uid
}

// writableByUs 判断"我们改得动吗"：文件可读写 + 所在目录可写（bootout 后要让 plist 不再回来，
// 重命名/删除都要目录写权限）。两个条件缺一个都不能把按钮点亮。
func writableByUs(path, dir string) bool {
	if syscall.Access(path, 0x06) != nil { // R_OK|W_OK
		return false
	}
	if syscall.Access(dir, 0x02) != nil { // W_OK
		return false
	}
	return true
}

func scanLoginItems(ctx context.Context, r execx.Runner, rep *Report) {
	stdout, stderr, err := r.Run(ctx, osascript, "-e", loginItemScript)
	combined := strings.TrimSpace(stdout)
	if combined == "" {
		combined = strings.TrimSpace(stderr)
	}
	if err != nil && combined == "" {
		rep.Unread = append(rep.Unread, fmt.Sprintf("登录项名单读不到（osascript 无输出且失败：%v）", err))
		return
	}
	items, perr := ParseLoginItems(stdout)
	if perr != nil {
		// 拒绝自动化授权时的输出在 stderr 里，那句话才是用户想知道的。
		msg := firstLine(stderr)
		if msg == "" {
			msg = perr.Error()
		}
		if err != nil {
			msg += fmt.Sprintf("（命令返回：%v）", err)
		}
		rep.Unread = append(rep.Unread, "登录项名单读不到（"+msg+"）")
		return
	}
	rep.Items = append(rep.Items, items...)
}

func scanCrontab(ctx context.Context, r execx.Runner, rep *Report) {
	stdout, stderr, err := r.Run(ctx, crontabBin, "-l")
	// 本机实测这句话在 stderr 上并且退 1：`crontab: no crontab for liuman`。
	// 它是"确实没有"，不是"读不到"，所以先把两路合起来交给解析器判定。
	combined := stdout
	if hasNoCrontabSentinel(stderr) {
		combined = stderr
	}
	if strings.TrimSpace(combined) == "" {
		if err != nil {
			rep.Unread = append(rep.Unread, fmt.Sprintf("crontab 读不到（%v / %s）——这不等于「没有计划任务」", err, firstLine(stderr)))
			return
		}
		rep.Unread = append(rep.Unread, "crontab 读不到（crontab -l 没有任何输出，无法区分「没有条目」和「读失败」）")
		return
	}
	rep.Items = append(rep.Items, ParseCrontab(combined)...)
}

// whyErr 把 Go 的 os 错误短语翻成界面能直接印的说法，同时保留原始短语（不丢信息）。
func whyErr(err error) string {
	if err == nil {
		return "未知原因"
	}
	switch {
	case errors.Is(err, os.ErrPermission):
		return strings.TrimPrefix(err.Error(), "open ") + "（permission）"
	case errors.Is(err, os.ErrNotExist):
		return strings.TrimPrefix(err.Error(), "open ") + "（不存在）"
	default:
		return err.Error()
	}
}
