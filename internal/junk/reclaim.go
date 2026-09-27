package junk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Reclaim 是本包唯一允许的动手动作：把位置**移到废纸篓**。
//
// 没有 rm，也没有清空废纸篓（EmptyTrash 不在这一版里，将来也不会在：
// 清空是不可逆的，产品只把东西放到还能反悔的地方，反悔的按钮留给用户自己按）。
//
// 三条硬规矩，测试逐条钉住：
//  1. 策略先行：编目里标 report-only / needs-admin 的 key 一律拒绝，调用方点到也不动
//     ——源文件必须原地还在。
//  2. 先记账再动手：每一条要动的位置，在移动之前必须先往 action.Store 里写一条 intent，
//     带着能原样跑回去的 Rollback（废纸篓里的**实际**名字 → 原路径）。
//  3. 动完必须回读：目标位置 stat 得到、原位置 stat 不到，两边都成立才闭合 Verified；
//     任何一边不成立就把证据写全再标 Abandoned，绝不静默。
//
// trashDir 是注入点：生产传空字符串表示用 home/.Trash，测试传一个临时目录。
// 传别的值不会影响除那个目录以外的任何位置——这也是这个函数敢被测试跑的原因。
func Reclaim(ctx context.Context, r execx.Runner, led *action.Store, home string, trashDir string, keys []string, map_ Map) []ReclaimResult {
	if r == nil {
		return []ReclaimResult{{Error: "没有可用的命令执行器，什么都没动"}}
	}
	if led == nil {
		// 没有台账就没有回滚可言，那就一次都不许动：
		// 客户机器上的任何一处改动都必须说得出「谁改的、改前什么样、怎么回去」。
		return []ReclaimResult{{Error: "没有动作台账（action.Store），拒绝在没有回滚记录的情况下动文件"}}
	}
	if len(keys) == 0 {
		return []ReclaimResult{{Error: "没点名要回收什么，什么都没动"}}
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	trash := strings.TrimSpace(trashDir)
	if trash == "" {
		trash = filepath.Join(home, ".Trash")
	}
	var out []ReclaimResult
	for _, k := range keys {
		e, ok := findEntry(map_, k)
		if !ok {
			out = append(out, ReclaimResult{Key: k, Error: "编目里没有这一项，没动任何东西"})
			continue
		}
		if e.Reclaim != ReclaimTrash {
			// 判在碰磁盘之前：这一条不是「试着动然后失败」，是根本不去动。
			out = append(out, ReclaimResult{Key: k, Error: fmt.Sprintf(
				"这一项的策略是 %s，只报数不动手。原因：%s", e.Reclaim, orDefault(e.Why, "里面不是可再生数据"))})
			continue
		}
		for _, p := range e.Paths {
			out = append(out, reclaimOne(ctx, r, led, trash, e, p))
		}
	}
	return out
}

func findEntry(m Map, key string) (Entry, bool) {
	for _, e := range m.Entries {
		if e.Key == key {
			return e, true
		}
	}
	return Entry{}, false
}

// reclaimOne 动一个位置：量 Before → 写 intent → 移 → 回读 → 闭合。
func reclaimOne(ctx context.Context, r execx.Runner, led *action.Store, trash string, e Entry, src string) ReclaimResult {
	res := ReclaimResult{Key: e.Key, Path: src}
	if !Exists(src) {
		res.Error = "这个位置现在不在了，没动任何东西"
		return res
	}
	if err := guardMove(src, trash); err != nil {
		res.Error = err.Error()
		return res
	}

	// 动手之前先量一次 Before：台账要能说清「改前什么样」。
	// 搬完再量就只剩废纸篓里那份了，而且废纸篓里的数字没法证明原位置曾有这么多。
	bytes, measured, mnote := measureOne(ctx, r, src)
	res.Bytes = bytes

	dst, err := pickTrashName(trash, src)
	if err != nil {
		res.Error = "废纸篓里没找到能放的名字，没动任何东西：" + err.Error()
		return res
	}

	id := newActionID()
	intent := action.Record{
		ID:         id,
		Capability: "存储与清理 / 回收（移到废纸篓）",
		Intent:     fmt.Sprintf("把 %s（%s）移到废纸篓 %s", src, e.Name, dst),
		Before:     beforeField(bytes, measured, mnote, src),
		Cmd:        fmt.Sprintf("mv %s %s", src, dst),
		Verify:     fmt.Sprintf("回读：lstat %s 在、lstat %s 不在", dst, src),
		// 回滚就是原样搬回来。带后缀时这里写的必须是**实际**那个名字——
		// 回滚指令里出现一个没落地的路径，等于给了条假的回滚。
		Rollback: fmt.Sprintf("mv %s %s", dst, src),
		State:    action.Intent,
	}
	if err := led.Append(intent); err != nil {
		res.Error = "台账没写进去，因此一律没动手：" + err.Error()
		return res
	}

	movedTo, err := moveToTrash(ctx, src, dst)
	res.MovedTo = movedTo
	if err != nil {
		res.Verified = false
		res.Error = err.Error()
		intent.State = action.Abandoned
		intent.Verify = "动手失败：" + err.Error()
		intent.Rollback = "无需回滚（未动或已按错误说明处理）；证据见本条"
		_ = led.Append(intent) // 闭合态也要带证据入库，所以不用 Settle（Settle 只补状态）
		return res
	}
	res.Verified = true
	intent.State = action.Verified
	intent.Verify = fmt.Sprintf("回读通过：lstat %s 在、lstat %s 不在", movedTo, src)
	_ = led.Append(intent)
	return res
}

// guardMove 拦三种「动了会出事」的组合。
//
// 不是防御性装饰：编目里真有 `~/Library/Caches` 和 `~/Library/Caches/pip` 这种父子关系，
// 用户勾了父项再勾子项，第二次操作的目标已经在废纸篓里了；
// 而「把废纸篓搬进废纸篓」会把用户已经扔进去的东西搅乱。
func guardMove(src, trash string) error {
	abs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	if abs == trash || filepath.Dir(abs) == trash {
		return errors.New("要动的位置就是废纸篓（或在废纸篓里），不动它")
	}
	if isInTree(trash, abs) {
		return errors.New("要动的位置已经在废纸篓里了，不重复搬")
	}
	if isInTree(abs, trash) {
		return errors.New("废纸篓在这个位置里面，搬过去等于自我包含")
	}
	return nil
}

func isInTree(root, p string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// pickTrashName 在废纸篓里挑一个不冲突的名字。
//
// 撞名是常事（用户上周扔过一个同名的）。加 ".1"、".2" 之后**实际落到哪**要一路带回去：
// 台账的 Rollback、结果的 MovedTo 都用这个名字，不能用计划里那个。
func pickTrashName(trash, src string) (string, error) {
	if !IsDirLike(trash) {
		return "", fmt.Errorf("废纸篓 %s 不是一个能写的目录", trash)
	}
	if err := probeWritable(trash); err != nil {
		return "", err
	}
	return collisionName(trash, filepath.Base(filepath.Clean(src)))
}

func probeWritable(dir string) error {
	probe := filepath.Join(dir, fmt.Sprintf(".steward-probe-%d", time.Now().UnixNano()))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("%s 放不进去（这个废纸篓位置不能写）：%w", dir, err)
	}
	_ = f.Close()
	return os.Remove(probe)
}

func beforeField(bytes uint64, measured bool, note, src string) string {
	st, err := os.Lstat(src)
	kind := "文件"
	if err == nil && st.IsDir() {
		kind = "目录"
	}
	if !measured {
		// 量不到也要把「量不到」写进 Before，不许留一个 0 蒙过去。
		return fmt.Sprintf("%s存在；占用读不到：%s", kind, note)
	}
	return fmt.Sprintf("%s存在；占用 %s（du 口径）", kind, humanBytes(bytes))
}

// moveToTrash 先试 rename，撞跨卷/权限就退回「复制 → 回读 → 才删源」。
//
// 为什么不先判卷号再决定走哪条：rename 自己会把 EXDEV 告诉你，少一次 statvfs，
// 也不会因为「两个路径看着在同一卷其实不是」（APFS 卷组、合成挂载）判错。
// 判错的代价只是多绕一次复制；但**先删源再复制**是绝对不能做的，
// 所以退回路径里删源一定排在回读之后。
//
// 返回的是**实际落地名**（撞名时带后缀），调用方拿它写台账与结果。
func moveToTrash(ctx context.Context, src, dst string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	renErr := os.Rename(src, dst)
	if renErr == nil {
		if vErr := verifyMove(src, dst); vErr != nil {
			return dst, vErr
		}
		return dst, nil // 同卷改名：一次原子操作，源即刻消失。
	}
	if !copyFallback(renErr) {
		return "", fmt.Errorf("没能放进废纸篓（rename 失败，且不属于可以用复制绕开的情况）：%w", renErr)
	}
	if err := copyInto(src, dst); err != nil {
		return "", fmt.Errorf("复制到废纸篓失败（源文件原样还在 %s）：%w", src, err)
	}
	if err := verifyCopy(src, dst); err != nil {
		return dst, fmt.Errorf("复制后回读不一致，源没删（%s 仍在）：%w", src, err)
	}
	if err := os.RemoveAll(src); err != nil {
		return dst, fmt.Errorf("目标已经就位，但源删不掉（%s 仍在，等于占了两份）：%w", src, err)
	}
	if Exists(src) {
		return dst, fmt.Errorf("RemoveAll 说成功了但 %s 还在——按没搬成处理", src)
	}
	return dst, nil
}

// copyFallback 只放行两类：跨卷（EXDEV）和权限/操作不支持（EPERM/EACCES）。
// 别的错误（目标已存在、盘满、名字太长）用复制绕过去只会把事情弄得更乱。
//
// 本机实情：往 ~/.Trash 里 rename 会被 TCC 直接挡（EPERM），而复制有时能过，
// 所以这条退回路径不是理论装饰，是主路径之一。
func copyFallback(err error) bool {
	var le *os.LinkError
	if errors.As(err, &le) {
		return isCrossDevice(le.Err) || isPermissionError(le.Err)
	}
	return isCrossDevice(err) || errors.Is(err, os.ErrPermission) ||
		strings.Contains(strings.ToLower(err.Error()), "cross-device")
}

// verifyMove 是那条「以回读为准」的收口：源不在了、且目标在了，两者缺一都不算搬成。
//
// 不看 rename 的返回值：execx 这个包存在的理由就是「办砸了却退 0」，
// 系统调用也一样——只有再 stat 一次才算证据。
func verifyMove(src, dst string) error {
	if Exists(src) {
		return fmt.Errorf("目标已就位，但源还在 %s——没当成搬成", src)
	}
	if !Exists(dst) {
		return fmt.Errorf("%s 不在原位置了，也不在废纸篓的 %s——这一条要去台账里查，不能当没事", src, dst)
	}
	return nil
}

// verifyCopy 逐个对比源和目标的文件份数与大小。
//
// 没做逐字节哈希：这一趟的目的只是「确认废纸篓里有完整一份」，
// 份数 + 每个大小对上已经排除了截断；再哈希一遍等于把清理工具变成第二个备份工具。
func verifyCopy(src, dst string) error {
	var srcFiles, dstFiles int
	var srcBytes, dstBytes uint64
	if err := walkSizes(src, func(_ string, size int64) {
		srcFiles++
		srcBytes += uint64(size)
	}); err != nil {
		return fmt.Errorf("源读不回来了：%w", err)
	}
	if err := walkSizes(dst, func(_ string, size int64) {
		dstFiles++
		dstBytes += uint64(size)
	}); err != nil {
		return fmt.Errorf("目标读不回来了（源还留着）：%w", err)
	}
	if srcFiles != dstFiles || srcBytes != dstBytes {
		return fmt.Errorf("份数或字节对不上：源 %d 份 %s，目标 %d 份 %s",
			srcFiles, humanBytes(srcBytes), dstFiles, humanBytes(dstBytes))
	}
	return nil
}

func walkSizes(root string, fn func(rel string, size int64)) error {
	st, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		fn(".", st.Size())
		return nil
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		fn(rel, info.Size())
		return nil
	})
}

// copyInto 把 src 复制到 dst（dst 必须是还不存在的新名字，见 pickTrashName）。
//
// 用 os.CopyFS 而不是自己写循环：标准库里那份已经把「按目录树复制、带上模式位」处理好了，
// 自己写第三份递归拷贝才是风险来源。符号链接会被跟成实体内容——在废纸篓里这是安全的
// （最多多占点空间），代价写在台账的 Cmd 里，不谎称是一次改名。
func copyInto(src, dst string) error {
	st, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return copyFile(src, dst, st.Mode())
	}
	return os.CopyFS(dst, os.DirFS(src))
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		// 半截副本留在废纸篓里比没有更坏：它会让人以为搬成功了。
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

func newActionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// 随机数拿不到就退回时间戳：id 只要不撞就行，
		// 不许因为拿不到随机数就不记账。
		return fmt.Sprintf("reclaim-%d", time.Now().UnixNano())
	}
	return "reclaim-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}
