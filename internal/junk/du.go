package junk

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/yuhox/steward/internal/execx"
)

// EmptyNote 是「确实去看过了，那儿没有东西」这句话。
//
// 它和「读不到」必须分开：路径不存在是一次**成功**的测量（measured=true, bytes=0），
// 而 measured=false 只能留给「东西在，但我打不开」。混起来的后果是界面上一堆
// 「读不到」，用户以为程序坏了，其实是这台机器没装 Xcode。
const EmptyNote = "这个位置是空的（这些路径当前不存在）"

// duRows 把 `du -sk a b c` 的 stdout 摊成 路径→KB。
//
// 为什么按路径摊而不是直接求和：~/Library/Caches 下面一百多个条目是一次 du 调用批量量的，
// 而 du 对被 TCC 挡住的那几个**只在 stderr 骂一句、stdout 里根本不出这一行**。
// 只要求和就会把「没量到」静默算成 0，摊成表之后「这一条没出现」才是能被抓到的证据。
//
// du 的行形状是 `<KB>\t<路径>`，路径里可以有空格（"Group Containers"）、制表符按第一个切。
func duRows(out string) map[string]uint64 {
	rows := map[string]uint64{}
	for _, ln := range strings.Split(out, "\n") {
		i := strings.IndexByte(ln, '\t')
		if i <= 0 {
			continue
		}
		kbStr, path := strings.TrimSpace(ln[:i]), ln[i+1:]
		if path == "" || !digitsOnly(kbStr) {
			continue // 表头、被截断的半行、别的工具混进来的东西
		}
		var kb uint64
		if _, err := fmt.Sscanf(kbStr, "%d", &kb); err != nil {
			continue
		}
		rows[path] = kb
	}
	return rows
}

func digitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// ParseDuByPath 是带 stderr 的版本：measured 只在「至少量到一行」且「stderr 全空」时为 true。
//
// 第二个条件是这条包最硬的一条：du 撞上 "Operation not permitted" 时退出码还是 0，
// 光看 stdout 有数字就宣布可信，等于把「扫到一半」报成「扫完了」。
// 此时 bytes 仍然原样返回（它是个真实的下界，用来排序、用来告诉用户这坨有多大方向感），
// 但 measured=false，界面必须印「读不到」。
func ParseDuByPath(out, errOut string) (byPath map[string]uint64, measured bool, note string) {
	byPath = duRows(out)
	errNote := readFailNote(errOut)
	switch {
	case errNote != "" && len(byPath) > 0:
		return byPath, false, errNote
	case errNote != "":
		return byPath, false, errNote
	case len(byPath) == 0:
		return byPath, false, "du 一行都没吐出来——按读不到处理，不是 0 字节"
	}
	return byPath, true, ""
}

// ParseDu 是要紧的那两个纯函数之一：整坨求和。
//
// 单位是 KB（du -sk 的口径），调用方自己乘 1024；不在这里偷偷换算成字节，
// 是因为测试要能一眼看出「4096 和 1 差了多少」。
func ParseDu(out, errOut string) (kb uint64, measured bool, note string) {
	rows, measured, note := ParseDuByPath(out, errOut)
	for _, v := range rows {
		kb += v
	}
	return kb, measured, note
}

// briefDuLine 把 `du: /很长的一段路径: 原因` 折成 `最后一段: 原因`。
//
// 整条路径 Entries.Paths 那一栏已经给了；note 里留全路径的后果是「被挡的目录一多，
// 预算先被路径吃光，系统的原话反而被掐掉」——用户看到的是半条路径而不是「为什么读不到」。
// 认不出 `du: <路径>: <原因>` 这个形状的行原样留着：那是我们看不懂的话，重写就等于编。
func briefDuLine(ln string) string {
	p := duErrPath(ln)
	if p == "" {
		return ln
	}
	why := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(ln, "du: "+p), ":"))
	return filepath.Base(p) + ": " + why
}

// readFailNote 把 du 的 stderr 变成给人看的一句话。
//
// 只留前 3 条 + 同类计数：HomeKit/CloudKit/Safari 那批被挡的目录，全列出来能占二十行，
// 但它们对用户的意义是同一句话——「有几处被系统挡住了，报出来的数是少的」。
// 原文必须带出去（不能只说「出错了」），因为「权限」和「磁盘坏了」是两种处理方式。
func readFailNote(errOut string) string {
	var lines []string
	for _, ln := range strings.Split(errOut, "\n") {
		if s := strings.TrimSpace(ln); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	kind := "没读全"
	low := strings.ToLower(errOut)
	if strings.Contains(low, "operation not permitted") || strings.Contains(low, "permission denied") {
		kind = "读不到（权限）"
	}
	keep := lines
	if len(keep) > 3 {
		keep = keep[:3]
	}
	for i, ln := range keep {
		keep[i] = briefDuLine(ln)
	}
	note := kind + "：" + strings.Join(keep, "；")
	if extra := len(lines) - len(keep); extra > 0 {
		note += fmt.Sprintf("（同类还有 %d 条）", extra)
	}
	return note
}

// DuSum 用 du -sk 实测一批路径，返回字节。
//
// 它复用编目的那条测量通道（measureGroup：存在性预筛 + 把 stderr 归因到具体路径），
// 所以口径和 Catalog 完全一致：
//   - 部分读不到 → measured=false、bytes 是**非 0 的下界**、原文进 note；
//   - 全部不存在 → measured=true、bytes=0、note 是 EmptyNote（这是一次读数，不是失败）；
//   - 一个都没量到 → measured=false，绝不给界面留一个 0。
func DuSum(ctx context.Context, r execx.Runner, paths []string) (bytes uint64, measured bool, note string) {
	if r == nil {
		return 0, false, "没有可用的命令执行器，这一格没量"
	}
	paths = uniq(paths)
	if len(paths) == 0 {
		return 0, false, "没给要量的路径，这一格没量"
	}
	rd, groupNote := measureGroup(ctx, r, paths)
	e := buildEntry(specDef{Key: "du", Name: "du", Paths: paths}, rd)
	if groupNote != "" {
		// 原来写的是 orDefault(e.Note+"；"+groupNote, groupNote)：e.Note 为空时那把刀切不掉
		// 开头的分号（拼完已经不是空串了），界面就印出一句以「；」开头的话。
		if e.Note == "" {
			e.Note = groupNote
		} else {
			e.Note += "；" + groupNote
		}
	}
	return e.Bytes, e.Measured, e.Note
}

// budgetNote 是「这一趟没扫完」的标准说法。
//
// 三种扫描（du/find/hash）共用一个句式：用户看到的必须是一个**带秒数的**放弃声明，
// 而不是一个看起来像完整答案的结果。
func budgetNote(spent time.Duration, got int, what string) string {
	return fmt.Sprintf("这一趟在 %s 处只扫到了这些（%s 到 %d 条），未扫完——这个数偏小，不是全量",
		spent.Round(time.Second), what, got)
}

// measureOne 量单个位置：目录走 du（要递归），文件走 lstat + 实占块数。
//
// 文件不用 du 是为了少起进程，更重要的是口径要对上：du 对稀疏文件给实占，
// lstat 的 st_size 给表观大小，statBytes 两个都拿回来并在 note 里说清差了多少。
func measureOne(ctx context.Context, r execx.Runner, path string) (bytes uint64, measured bool, note string) {
	if !Exists(path) {
		return 0, true, EmptyNote
	}
	st, err := os.Lstat(path)
	if err != nil {
		return 0, false, "打不开这个位置：" + err.Error()
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return 0, true, "这是一条符号链接，没顺着它往外量（量链接指向的东西会把两份空间数两遍）"
	}
	if !IsDirLike(path) {
		alloc, apparent, err := statBytes(path)
		if err != nil {
			return 0, false, "量不到这个文件：" + err.Error()
		}
		if apparent > alloc {
			note = fmt.Sprintf("稀疏文件：表观 %s，实占 %s（报的是实占，那才是能腾出来的）",
				humanBytes(apparent), humanBytes(alloc))
		}
		return alloc, true, note
	}
	return DuSum(ctx, r, []string{path})
}
