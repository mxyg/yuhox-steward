package apps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// Residue 是一个残留位置的一次读数。Exists=false 和 Measured=false 是两件
// 完全不同的事：前者是「看了，没有」（一次真读数），后者是「有，但 du 拒了」，
// 后者绝不允许在界面上被读成「0 字节」。
type Residue struct {
	Key      string `json:"key"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Bytes    uint64 `json:"bytes"`
	Measured bool   `json:"measured"`
	Why      string `json:"why"`
	Reclaim  string `json:"reclaim"` // "trash" | "report-only"
	Note     string `json:"note,omitempty"`
}

const (
	reclaimTrash      = "trash"
	reclaimReportOnly = "report-only"
)

// residueSpec 描述一个残留位置：候选文件名的 glob 模式 + 删了会少什么的一句话。
// glob 而不是死拼路径，因为真机上沙盒容器的 Group Containers 带 Team ID 前缀
// （如 "243LU875E5.groups.com.apple.podcasts"），只拼精确路径会把真实存在的
// 残留读成不存在——那是这行代码能犯的最贵的错。
type residueSpec struct {
	key     string
	dir     func(home string) string
	glob    string
	note    string
	reclaim string
}

func residueSpecs(home string) []residueSpec {
	lib := filepath.Join(home, "Library")
	user := func(sub string) func(string) string {
		return func(string) string { return filepath.Join(lib, sub) }
	}
	sys := func(sub string) func(string) string {
		return func(string) string { return filepath.Join("/Library", sub) }
	}
	return []residueSpec{
		{"caches", user("Caches"), "%s", "删了缓存会重建，只会让下次打开慢一会儿", reclaimTrash},
		{"preferences", user("Preferences"), "%s.plist", "删了设置会回到出厂", reclaimTrash},
		{"app-support", user("Application Support"), "%s", "删了应用自己存的数据（账号、工程、词库等），多半找不回来", reclaimTrash},
		{"containers", user("Containers"), "%s", "沙盒应用的老家：删了登录状态和本地文档全没", reclaimTrash},
		{"group-containers", user("Group Containers"), "*.%s", "和其他应用共享的数据（常含订阅与账号状态）会没", reclaimTrash},
		{"group-containers", user("Group Containers"), "%s", "和其他应用共享的数据（常含订阅与账号状态）会没", reclaimTrash},
		{"saved-state", user("Saved Application State"), "%s.savedState", "下次打开不再恢复上次没关的窗口", reclaimTrash},
		{"logs", user("Logs"), "%s", "历史日志没了，出事后想自查就没有线索了", reclaimTrash},
		{"httpstorages", user("HTTPStorages"), "%s", "网页存储与 cookie 数据会没，网站登录要重登", reclaimTrash},
		{"launchagents", user("LaunchAgents"), "%s.plist", "开机/登录自启会停", reclaimTrash},
		{"webkit", user("WebKit"), "%s", "内嵌网页的缓存与数据会没", reclaimTrash},
		{"app-scripts", user("Application Scripts"), "%s", "自动化脚本（AppleScript/js）会没", reclaimTrash},
		{"cookies", user("Cookies"), "%s.binarycookies", "登录用的 cookie 会没", reclaimTrash},
		{"sys-app-support", sys("Application Support"), "%s", "root 拥有的共享数据，管家不代删，请人工处理", reclaimReportOnly},
		{"sys-launchagents", sys("LaunchAgents"), "%s.plist", "root 的登录自启项，管家不代删", reclaimReportOnly},
		{"sys-launchdaemons", sys("LaunchDaemons"), "%s.plist", "root 的系统级自启项，管家不代删", reclaimReportOnly},
		{"sys-preferences", sys("Preferences"), "%s.plist", "root 的设置档，管家不代删", reclaimReportOnly},
	}
}

// Residues 编目一个 bundle id 的所有标准残留位置。
// 每个位置都会有一条（包括不存在的），Exists=false 是读数不是缺数。
func Residues(ctx context.Context, r execx.Runner, home string, bundleID string) ([]Residue, error) {
	bundleID = strings.TrimSpace(bundleID)
	if bundleID == "" || strings.ContainsAny(bundleID, "*/") {
		return nil, errors.New("没有可用的 bundle id，谈不上残留")
	}
	var out []Residue
	for _, sp := range residueSpecs(home) {
		dir := sp.dir(home)
		pattern := filepath.Join(dir, fmt.Sprintf(sp.glob, bundleID))
		matches, _ := filepath.Glob(pattern) // glob 没匹配到不是错误：位置本来就可以没有
		if len(matches) == 0 {
			// 把「本该在的名字」也列出来，让用户看得见查过哪里。
			matches = []string{filepath.Join(dir, fmt.Sprintf(sp.glob, bundleID))}
			res := Residue{Key: sp.key, Path: matches[0], Exists: false,
				Why: "这个位置没有它的东西（一次真实读取，不是没查）", Reclaim: sp.reclaim, Note: sp.note}
			out = append(out, res)
			continue
		}
		for _, m := range matches {
			res := Residue{Key: sp.key, Path: m, Exists: true, Reclaim: sp.reclaim, Note: sp.note}
			measureResidue(ctx, r, &res)
			out = append(out, res)
		}
	}
	out = append(out, varFolders(ctx, r, bundleID))
	return out, nil
}

func measureResidue(ctx context.Context, r execx.Runner, res *Residue) {
	out, se, err := r.Run(ctx, "/usr/bin/du", "-sk", res.Path)
	if n, perr := ParseDU(out); perr == nil {
		res.Bytes, res.Measured = n, true
		res.Why = "du 量到的实际占用"
		return
	}
	res.Measured = false
	res.Why = "存在，但体积读不到：" + oneLine(duFailReason(out, se, err))
}

func errError(err error) string {
	if err == nil {
		return ""
	}
	// Go 的 "exit status 1" 是进程错误串，不是给人读的一句话：这一串会进 Note，
	// 界面原样印到屏幕上，所以在这里翻成「返回码 1」。
	if code := strings.TrimPrefix(err.Error(), "exit status "); code != err.Error() {
		return "返回码 " + code
	}
	return err.Error()
}

// varFolders 是 /private/var/folders（系统给每个用户每 app 的临时袋）。
// 目录名是随机哈希，只能有界地扫一遍；扫不动（find 失败/超时/没有 find）
// 就明说扫不动，绝不报「没有残留」。
func varFolders(ctx context.Context, r execx.Runner, bundleID string) Residue {
	res := Residue{Key: "var-folders", Path: "/private/var/folders",
		Reclaim: reclaimReportOnly,
		Note:    "系统临时袋，root 管理；就算扫到也请人工处理，别批量清"}
	out, se, err := r.Run(ctx, "/usr/bin/find", "/private/var/folders", "-maxdepth", "5", "-name", bundleID+"*")
	if err != nil || (strings.TrimSpace(out) == "" && strings.TrimSpace(se) != "") {
		reason := oneLine(firstNonEmpty(se, errError(err), "find 没有回答"))
		res.Exists, res.Measured = false, false
		res.Why = "扫不动（" + reason + "）"
		return res
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var existing []string
	for _, ln := range lines {
		if strings.TrimSpace(ln) != "" {
			existing = append(existing, ln)
		}
	}
	if len(existing) == 0 {
		res.Exists, res.Measured = false, true
		res.Why = "有界扫描（maxdepth 5）扫过了，没有它的东西"
		return res
	}
	res.Exists = true
	res.Path = existing[0]
	res.Why = fmt.Sprintf("扫到 %d 处（只列第一处：%s）", len(existing), existing[0])
	measureResidue(ctx, r, &res)
	return res
}

// os.Stat 只读，用于 Uninstall 前的存在性回读；这里顺带保证 home 展开一致。
func expandHome(home, p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	return filepath.Clean(p)
}

// exists 给回读用：只 Stat，不碰内容。

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
