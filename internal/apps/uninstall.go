package apps

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Result 是一项「移到废纸篓」的最终读数。Verified=true 只会在
// 「源路径确认消失且废纸篓里确认出现」时给出——rename 返回 nil 不算。
type Result struct {
	Path     string `json:"path"`
	MovedTo  string `json:"movedTo,omitempty"`
	Bytes    uint64 `json:"bytes"`
	Verified bool   `json:"verified"`
	Error    string `json:"error,omitempty"`
}

// reportOnlyPrefixes 是碰都不许碰的位置：/System 下的应用删不掉也不该删，
// /Library、/usr 属 root，管家只报告、不代删（宁可让用户多敲一次 sudo，
// 也不许程序拿着 root 的路径静默移文件）。
var reportOnlyPrefixes = []string{"/System", "/Library", "/usr", "/bin", "/sbin", "/private/var"}

// Uninstall 把选中的路径逐一移到 trashDir（生产环境传 ~/.Trash）。
// 一项失败绝不中断其余——批量卸载最怕的是第 3 项卡住、剩下 20 项没试，
// 用户却看到「失败」或（更糟）「成功」。第二返回值是给界面直接印的一句线。
func Uninstall(ctx context.Context, r execx.Runner, led *action.Store, home, trashDir string, paths []string) ([]Result, string) {
	results := make([]Result, 0, len(paths))
	var moved, refused, movedUnmeasured uint64
	var movedBytes uint64
	for i, p := range paths {
		res := uninstallOne(ctx, r, led, home, trashDir, i, p)
		if res.Verified {
			moved++
			if res.Bytes == 0 {
				movedUnmeasured++ // 移走是事实，体积没量到也是事实；合计里不含它
			} else {
				movedBytes += res.Bytes
			}
		} else {
			refused++
		}
		results = append(results, res)
	}
	return results, uninstallLine(len(paths), moved, refused, movedUnmeasured, movedBytes)
}

func uninstallLine(total int, moved, refused, movedUnmeasured, bytes uint64) string {
	if total == 0 {
		return "没有选中任何一项，什么都没动。"
	}
	line := fmt.Sprintf("共 %d 项：%d 项已移到废纸篓并回读确认", total, moved)
	if refused > 0 {
		line += fmt.Sprintf("，%d 项没动（拒绝或失败，逐项原因见 error）", refused)
	}
	if moved > 0 {
		line += fmt.Sprintf("，本次确认移走 %s", fmtMB(bytes))
		if movedUnmeasured > 0 {
			line += fmt.Sprintf("（另有 %d 项体积没量到，不计入合计）", movedUnmeasured)
		}
	} else {
		line += "，没有一项真正移走，机器未被改动"
	}
	return line + "。"
}

func uninstallOne(ctx context.Context, r execx.Runner, led *action.Store, home, trashDir string, idx int, raw string) Result {
	res := Result{Path: raw}
	// .. 在展开/规整之前先拒：Clean 会把 ".." 折叠掉，折叠后的路径看不出
	// 调用方原本想指哪。原始串里有 ".." 就不接。
	switch {
	case containsDotDot(raw):
		res.Error = "拒绝：路径里有 ..，指向哪说不清"
		return res
	}
	p := expandHome(home, raw)
	res.Path = p
	if !filepath.IsAbs(p) {
		res.Error = "拒绝：路径不是绝对路径，不敢猜它在哪"
		return res
	}
	for _, pre := range reportOnlyPrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			res.Error = fmt.Sprintf("拒绝：%s 属于只报告不代删的位置（root 管理）", pre)
			return res
		}
	}
	if _, err := os.Stat(p); err != nil {
		res.Error = "源路径读不到，没动：" + err.Error()
		return res
	}
	// 体积是动手前的既有事实，先量再移。判断以回读的数字为准而不是退出码：
	// du 会退非 0 但数是对的（子目录被拒），也会退 0 却一行不出。
	// du 拒了就 Bytes=0，台账 Before 一栏原样记下这次失败，而不是留空。
	before := "体积未量到"
	{
		out, se, derr := r.Run(ctx, "/usr/bin/du", "-sk", p)
		if n, perr := ParseDU(out); perr == nil {
			res.Bytes, before = n, fmt.Sprintf("du -sk=%d KB", n/1024)
		} else {
			before = "du 失败：" + oneLine(firstNonEmpty(se, errError(derr), "du 输出不认识："+oneLine(out)))
		}
	}

	dst, derr := uniqueDest(trashDir, filepath.Base(p))
	if derr != nil {
		res.Error = "废纸篓目录准备失败：" + derr.Error()
		return res
	}

	id := fmt.Sprintf("uninstall-%d-%d-%s", time.Now().Unix(), idx, filepath.Base(p))
	if led != nil {
		// 意图必须先落账再动手：进程死在 rename 之后、回读之前时，
		// 台账里那条未闭合的 intent 就是下次开机唯一的真相来源。
		_ = led.Append(action.Record{
			ID: id, Capability: "uninstall",
			Intent:   fmt.Sprintf("把 %s 移到废纸篓（不 rm，可还原）", p),
			Before:   before,
			Cmd:      fmt.Sprintf("rename %s -> %s", p, dst),
			Verify:   "回读：源路径消失且废纸篓里出现同名条目",
			Rollback: fmt.Sprintf("rename %s -> %s", dst, p),
			State:    action.Intent,
		})
	}

	if err := os.Rename(p, dst); err != nil {
		if led != nil {
			_ = led.Settle(id, action.Abandoned) // rename 失败 = 机器没被改，欠账清零
		}
		res.Error = "移动失败，源文件应还在原处：" + err.Error()
		return res
	}

	// 收尾必须回读：rename 返回 nil 也不许直接算成功。
	srcGone := !exists(p)
	dstThere := exists(dst)
	if srcGone && dstThere {
		res.MovedTo, res.Verified = dst, true
		if led != nil {
			_ = led.Settle(id, action.Verified)
		}
		return res
	}
	// 移了但回读对不上：这是整个包里最需要人接手的一格，台账必须停在未闭合的
	// applied 状态（Settle 不许洗它），界面上的话也要说满。
	res.Error = fmt.Sprintf("已移走但回读对不上（源还在=%v，废纸篓有=%v），请人工检查", !srcGone, !dstThere)
	res.MovedTo = dst
	if led != nil {
		_ = led.Append(action.Record{
			ID: id, Capability: "uninstall",
			Intent: "回读异常标记", Before: before,
			Cmd:      fmt.Sprintf("rename %s -> %s", p, dst),
			Verify:   fmt.Sprintf("源还在=%v，目标存在=%v", !srcGone, dstThere),
			Rollback: fmt.Sprintf("rename %s -> %s", dst, p),
			State:    action.Applied,
		})
	}
	return res
}

// uniqueDest 撞名就加 -1、-2 后缀（保留 .app 尾巴）。返回的是最终真正用的
// 名字——MovedTo 记的必须是它，不能是「本打算用的名字」。
func uniqueDest(trashDir, base string) (string, error) {
	if err := os.MkdirAll(trashDir, 0o700); err != nil {
		return "", err
	}
	cand := filepath.Join(trashDir, base)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; exists(cand); i++ {
		if i > 999 {
			return "", fmt.Errorf("废纸篓里 %s 的同名条目超过 999 个，停手", stem)
		}
		cand = filepath.Join(trashDir, fmt.Sprintf("%s-%d%s", stem, i, ext))
	}
	return cand, nil
}

func containsDotDot(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}
