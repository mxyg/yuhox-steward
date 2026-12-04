//go:build windows

package move

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// isLink 认两样：符号链接与 junction（reparse point）。
// Go 的 os.Lstat 不把 junction 报成 symlink，只能问 Windows 要属性位：
// FILE_ATTRIBUTE_REPARSE_POINT（0x400）。问不出来的按「不是链接」走 ——
// 动手前的 Plan 还有一道 writable 与守卫，不靠这一处单防。
func isLink(p string) bool {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("GetFileAttributesW")
	ptr, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	attrs, _, _ := proc.Call(uintptr(unsafe.Pointer(ptr)))
	if attrs == ^uintptr(0) { // INVALID_FILE_ATTRIBUTES
		return false
	}
	return attrs&0x400 != 0
}

// drives 问 PowerShell 要盘单：locale 无关（JSON 数字），中文系统也不跑偏。
// 没问回来就给空单 + 上层 Scope 里说「盘单读不到」，不编一块 C 出来。
func drives(ctx context.Context) []Drive {
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
		`Get-PSDrive -PSProvider FileSystem | ForEach-Object { [ordered]@{ letter=$_.Name; free=$_.Free; used=$_.Used; root=$_.Root } } | ConvertTo-Json -Compress`,
	).Output()
	if err != nil {
		return nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(out, &rows); err != nil {
		// 单盘机器 ConvertTo-Json 会出一个对象而不是数组，补一刀。
		var one map[string]any
		if json.Unmarshal(out, &one) != nil {
			return nil
		}
		rows = []map[string]any{one}
	}
	var ds []Drive
	for _, r := range rows {
		letter, _ := r["letter"].(string)
		if letter == "" {
			continue
		}
		d := Drive{Letter: strings.ToUpper(letter)}
		if v, ok := r["free"].(float64); ok {
			d.FreeGB = round1(v / (1 << 30))
		}
		if v, ok := r["used"].(float64); ok {
			d.TotalGB = round1(d.FreeGB + v/(1<<30))
		}
		d.System = d.Letter == "C"
		ds = append(ds, d)
	}
	return ds
}

// RunMove 搬一家：先复制、回读验数、原目录留备份、原位建 junction、删备份。
// 任何一步失败：拆链接（建过的话）、把名字改回去、清掉复制过去的半成品，
// 返回的报告如实说回滚过。Ok 只认全部回读通过。
func RunMove(ctx context.Context, src, target string) (*RunReport, error) {
	start := time.Now()
	rep := &RunReport{Path: src, Target: target}
	// rolledBack 记「动过原位之后又退回去了」：没动原位就失败的（复制阶段），
	// 不算回滚 —— 原件从头到尾没被碰过。
	rolledBack := false
	fail := func(format string, a ...any) (*RunReport, error) {
		rep.Error = fmt.Sprintf(format, a...)
		rep.RolledBack = rolledBack
		rep.TookMs = time.Since(start).Milliseconds()
		return rep, nil
	}
	step := func(s string) { rep.Steps = append(rep.Steps, s) }

	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return fail("要搬的目录不存在或不是目录：%s", scrubHome(src))
	}
	if _, err := os.Stat(target); err == nil {
		return fail("目标位置已有同名目录（%s），换个目标盘或先清走它，没动手", scrubHome(target))
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fail("目标盘上建不了目录：%v", err)
	}

	// 1) robocopy 整树复制。rc 0-7 都是「复制成了」（robocopy 的约定），
	//    8 以上才是真失败。
	step("复制（robocopy /E，原件不动）")
	rc := exec.CommandContext(ctx, "robocopy", src, target,
		"/E", "/COPY:DAT", "/DCOPY:DAT", "/R:1", "/W:1", "/NFL", "/NDL", "/NP")
	if out, err := rc.CombinedOutput(); err != nil {
		if rcErr, ok := err.(*exec.ExitError); !ok || rcErr.ExitCode() < 0 || rcErr.ExitCode() > 7 {
			removeTree(target)
			return fail("robocopy 没搬成（码 %v）：%.160s", exitCode(err), strings.TrimSpace(string(out)))
		}
	}

	// 2) 回读验数：文件数与字节数两边一致才算复制成。
	step("回读验数（文件数 + 字节数）")
	if ok, why := verifyTree(src, target); !ok {
		removeTree(target)
		return fail("复制完回读没对上（%s），半成品已清掉，原件没动", why)
	}
	if _, bytes, err := countTree(target); err == nil {
		rep.Bytes = bytes
	}

	// 3) 原目录改名留备份 —— 这一步开始才真正动原位，出事随时改回来。
	step("原目录改名留备份")
	rolledBack = true
	bak := src + ".steward-bak"
	if err := os.Rename(src, bak); err != nil {
		removeTree(target)
		return fail("原目录改名失败（多半有程序正占着它）：%.160v，半成品已清掉", err)
	}

	// 4) 原位建 junction 指向新家，并回读确认它真是链接。
	step("原位置建链接（mklink /J）")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", src, target).CombinedOutput(); err != nil {
		rollbackRename(bak, src)
		removeTree(target)
		return fail("建链接没成：%s —— 已把原目录改回原名，半成品已清掉", strings.TrimSpace(string(out)))
	}
	if !isLink(src) {
		rollbackRename(bak, src)
		removeTree(target)
		return fail("链接建了但回读不是链接，已还原；这台机器对 junction 的表现要在真机上查")
	}

	// 5) 全部确认，删备份。删前再确认一次原位链接可用（Stat 能穿过链接读到目标）。
	step("确认链接可用，删备份")
	if _, err := os.Stat(filepath.Join(src, ".")); err != nil {
		rollbackRemoveLink(src)
		rollbackRename(bak, src)
		return fail("链接建好但读不通（%v），已还原", err)
	}
	if err := os.RemoveAll(bak); err != nil {
		// 备份删不掉不回滚：链接与数据都是好的，只是旧原件还躺在 .steward-bak 里。
		rep.Error = "搬是搬成了，但旧原件备份删不掉（" + err.Error() + "）；它还在 " + scrubHome(bak) + "，确认一切正常后可手动删"
		rep.Ok = true
		rep.TookMs = time.Since(start).Milliseconds()
		return rep, nil
	}
	rep.Ok = true
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

func rollbackRename(bak, src string) { _ = os.Rename(bak, src) }
func rollbackRemoveLink(src string)  { _ = os.Remove(src) }
func removeTree(p string)            { _ = os.RemoveAll(p) }

func exitCode(err error) string {
	if ee, ok := err.(*exec.ExitError); ok {
		return fmt.Sprintf("%d", ee.ExitCode())
	}
	return "?"
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }
