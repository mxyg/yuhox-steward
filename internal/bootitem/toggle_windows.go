//go:build windows

package bootitem

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Windows 侧的启停开关。口径与 darwin 完全同族，三条红线一条不少：
//
//  1. 只动用户域：HKCU 的 Run/RunOnce 键值（kind=runKey && scope=user）。
//     HKLM、服务、\Microsoft 计划任务一律拒绝并且**一个写入都不发** ——
//     那些要管理员授权，本产品没有提权通道。
//  2. 先备份再动手：停用 = 把现值（类型+原始字节）写进台账再删键值；
//     启用 = 从台账里那条备份原样恢复。删一个没有备份的键值等于把用户的
//     自启动项永久抹掉，这种事没有「失败」可言，只有「没做」。
//  3. 只从回读定态：停用后重读键值确认它不在了；启用后重读确认类型与字节一致。
//     DeleteValue/Set*Value 的返回值不参与判态 —— 发出去不等于做成了。
//
// 启用依赖台账里能查到备份：反查与编解码在 parse_win.go（无构建标签，
// 真机夹具/往返可以直接在 darwin 开发机上测）。

func Disable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return runKeyDisable(ctx, r, led, it)
}

func Enable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return runKeyEnable(ctx, r, led, it)
}

// Capability 与 darwin 的 scan_darwin.go 同名同值（那边带 darwin 标签，跨不过来）。
const Capability = "bootitem-toggle"

// closeRecord 与 darwin 的 toggle_darwin.go 同一实现（那边带 darwin 标签，跨不过来）。
func closeRecord(led *action.Store, rec action.Record, st action.State) {
	rec.State = st
	_ = led.Append(rec)
}

func runKeyDisable(ctx context.Context, r execx.Runner, led *action.Store, it Item) Change {
	c := Change{Label: it.Label, Path: it.Path}
	if r == nil || led == nil || ctx.Err() != nil {
		return refuseChange(c, ctx, led, r)
	}
	if reason := refuseWinReason(it, true); reason != "" {
		c.State, c.Error = "未执行", reason
		return c
	}
	key, name, err := splitRunPath(it.Path)
	if err != nil {
		c.State, c.Error = "未执行", "改不动："+err.Error()+" 本次什么都没动。"
		return c
	}
	k, err := openRunKey(key, registry.QUERY_VALUE)
	if err != nil {
		c.State, c.Error = "未执行", fmt.Sprintf(
			"改不动：键 %s 打不开（%v），现值读不到就不删，本次什么都没动。", key, err)
		return c
	}
	backup, berr := readBackedValue(k, name)
	k.Close()
	if berr != nil {
		c.State, c.Error = "未执行", "改不动：键值现值读不到（"+berr.Error()+
			"），没有备份就删等于把这条自启动项永久抹掉，本次什么都没动。"
		return c
	}

	c.Cmd = "registry.DeleteValue(" + key + `\` + name + ")（x/sys 原生调用，无子进程）"
	c.Verify = "回读 " + key + `\` + name + " 是否已不存在；API 返回值不作数。"
	rec := action.Record{
		ID:         fmt.Sprintf("bootitem-runkey-%s-%s", nowStamp(), sanitizeWin(it.Label)),
		Capability: Capability,
		Intent:     fmt.Sprintf("停用用户 Run 键值 %s（先备份后删除）", it.Path),
		Before:     runBackupText(key, name, backup),
		Cmd:        c.Cmd,
		Verify:     c.Verify,
		Rollback:   "恢复键值 " + key + `\` + name + "：原值（类型+字节）存于本条 Before，由 Enable 原样写回",
	}
	rec.State = action.Intent
	if err := led.Append(rec); err != nil {
		c.State, c.Error = "未执行", "意图没能写进台账（"+err.Error()+"），按规矩不动手。"
		return c
	}

	if err := deleteRunValue(key, name); err != nil {
		c.State, c.Error = stateUnconfirmed, "删除写入发不出去（"+err.Error()+
			"），机器侧现在到底什么状态我们不知道；台账留在未闭合（applied）。"
		rec.State = action.Applied
		_ = led.Append(rec)
		return c
	}
	rec.State = action.Applied
	_ = led.Append(rec)

	// 回读定态：键值不在 = 停用成立。
	switch present, perr := runValuePresent(key, name); {
	case perr != nil:
		c.State = stateUnconfirmed
		c.Error = "删除执行了，但回读没给出可判定的结果（" + perr.Error() +
			"）——机器侧现在到底什么状态，我们不知道；台账留在未闭合（applied）。"
	case !present:
		c.State = "off"
		closeRecord(led, rec, action.Verified)
	default:
		c.State = "on"
		c.Error = "删除执行了，但回读里键值还在，实际没停用。"
		closeRecord(led, rec, action.Abandoned)
	}
	return c
}

func runKeyEnable(ctx context.Context, r execx.Runner, led *action.Store, it Item) Change {
	c := Change{Label: it.Label, Path: it.Path}
	if r == nil || led == nil || ctx.Err() != nil {
		return refuseChange(c, ctx, led, r)
	}
	if reason := refuseWinReason(it, false); reason != "" {
		c.State, c.Error = "未执行", reason
		return c
	}
	key, name, err := splitRunPath(it.Path)
	if err != nil {
		c.State, c.Error = "未执行", "改不动："+err.Error()+" 本次什么都没动。"
		return c
	}
	src := findRunBackup(led, key, name)
	if src == nil {
		c.State, c.Error = "未执行", "启用无从下手：台账里没有这条键值的停用备份。"+
			"恢复用的原值（类型+字节）只在停用那次的台账 Before 里，找不回来就不瞎写。本次什么都没动。"
		return c
	}
	backup, ok := parseRunBackup(src.Before)
	if !ok || backup.key != key || backup.name != name {
		c.State, c.Error = "未执行", "台账里的备份读不成可恢复的形状，不拿半个猜测写注册表。本次什么都没动。"
		return c
	}
	c.Cmd = "registry.Set*Value(" + key + `\` + name + "，恢复停用前的原值)（x/sys 原生调用，无子进程）"
	c.Verify = "回读 " + key + `\` + name + " 的类型与字节是否与备份一致；API 返回值不作数。"
	rec := action.Record{
		ID:         fmt.Sprintf("bootitem-runkey-%s-%s", nowStamp(), sanitizeWin(it.Label)),
		Capability: Capability,
		Intent:     fmt.Sprintf("启用用户 Run 键值 %s（恢复停用前的原值，备份来自 %s）", it.Path, src.ID),
		Before:     "停用前原值：" + runBackupText(key, name, backup.val),
		Cmd:        c.Cmd,
		Verify:     c.Verify,
		Rollback:   "再删一次键值 " + key + `\` + name + " 即回到停用态",
	}
	rec.State = action.Intent
	if err := led.Append(rec); err != nil {
		c.State, c.Error = "未执行", "意图没能写进台账（"+err.Error()+"），按规矩不动手。"
		return c
	}

	if err := restoreRunValue(key, name, backup.val); err != nil {
		c.State, c.Error = stateUnconfirmed, "恢复写入发不出去（"+err.Error()+
			"），机器侧现在到底什么状态我们不知道；台账留在未闭合（applied）。"
		rec.State = action.Applied
		_ = led.Append(rec)
		return c
	}
	rec.State = action.Applied
	_ = led.Append(rec)

	// 回读定态：类型与字节都和备份一致才算启用成立。
	switch same, perr := runValueMatches(key, name, backup.val); {
	case perr != nil:
		c.State = stateUnconfirmed
		c.Error = "恢复执行了，但回读没给出可判定的结果（" + perr.Error() +
			"）——机器侧现在到底什么状态，我们不知道；台账留在未闭合（applied）。"
	case same:
		c.State = "on"
		closeRecord(led, rec, action.Verified)
	default:
		c.State = "off"
		c.Error = "恢复执行了，但回读到的值与备份对不上，实际没生效。"
		closeRecord(led, rec, action.Abandoned)
	}
	return c
}

// refuseChange 是开头三道闸（runner / 台账 / 上下文）的公共拒绝形状。
// 三个条件任一成立时：什么都没做，Error 要把原因原话说清。
func refuseChange(c Change, ctx context.Context, led *action.Store, r execx.Runner) Change {
	switch {
	case r == nil:
		c.State, c.Error = "未执行", "没有可用的命令执行器，什么都没做。"
	case led == nil:
		c.State, c.Error = "未执行", "台账打不开（action.Store 为空）：按「先登记再动手」的规矩，这一步不走。"
	default:
		c.State, c.Error = "未执行", "上下文已结束（"+ctx.Err().Error()+"），没有做任何写入。"
	}
	return c
}

// refuseWinReason 非空就代表「这一条一个写入都不发」，且必须在 ledger 之前返回。
func refuseWinReason(it Item, wantOff bool) string {
	if it.Kind != "runKey" {
		return fmt.Sprintf("改不动：Windows 侧的开关只动注册表 Run 键值（kind=runKey），%s 是 %s；"+
			"计划任务要在任务计划程序里禁用，服务要管理员，本次什么都没动。", it.Label, kindNameWin(it.Kind))
	}
	if it.Scope != "user" {
		return "改不动：这是系统域（" + it.Path + "）的注册表键，写它要管理员授权 —— 本产品没有提权通道，" +
			"我们连试都不试，本次什么都没动。"
	}
	if strings.TrimSpace(it.Label) == "" || strings.TrimSpace(it.Path) == "" {
		return "改不动：这条缺键值名或缺键路径，拼不出要删的值，乱写注册表只会删错东西。本次什么都没动。"
	}
	return ""
}

func kindNameWin(k string) string {
	switch k {
	case "service":
		return "Windows 服务（SCM 口径）"
	case "scheduledTask":
		return "计划任务（任务计划程序口径）"
	case "":
		return "这一条（来源未标类）"
	default:
		return k
	}
}

// ---- 注册表读写的小件 ----

// splitRunPath 把 `HKCU\SOFTWARE\...\Run\<name>` 拆成（键路径, 值名）。
func splitRunPath(full string) (string, string, error) {
	i := strings.LastIndexByte(full, '\\')
	if i <= 0 || i == len(full)-1 {
		return "", "", fmt.Errorf("路径 %q 拆不出键与值名", full)
	}
	key, name := full[:i], full[i+1:]
	switch {
	case strings.HasPrefix(key, `HKCU\`), strings.HasPrefix(key, `HKLM\`):
	default:
		return "", "", fmt.Errorf("键路径 %q 不是本产品动得了的域（只认 HKCU\\ 与 HKLM\\ 打头）", key)
	}
	return key, name, nil
}

func openRunKey(full string, access uint32) (registry.Key, error) {
	rel := ""
	var root registry.Key
	switch {
	case strings.HasPrefix(full, `HKCU\`):
		root, rel = registry.CURRENT_USER, strings.TrimPrefix(full, `HKCU\`)
	case strings.HasPrefix(full, `HKLM\`):
		root, rel = registry.LOCAL_MACHINE, strings.TrimPrefix(full, `HKLM\`)
	default:
		return 0, fmt.Errorf("键路径 %q 不认识（只认 HKCU\\ 与 HKLM\\ 打头）", full)
	}
	return registry.OpenKey(root, rel, access)
}

func readBackedValue(k registry.Key, name string) (backedValue, error) {
	buf := make([]byte, 64)
	n, typ, err := k.GetValue(name, buf)
	if err != nil {
		if errors.Is(err, registry.ErrShortBuffer) && n > 0 {
			buf = make([]byte, n)
			n, typ, err = k.GetValue(name, buf)
		}
		if err != nil {
			return backedValue{}, err
		}
	}
	switch typ {
	case windows.REG_SZ, windows.REG_EXPAND_SZ, windows.REG_BINARY, windows.REG_DWORD, windows.REG_QWORD:
		// 都在能原样恢复的清单里
	default:
		return backedValue{}, fmt.Errorf("值类型 %d 不在能恢复的清单里（删了就回不来）", typ)
	}
	return backedValue{typ: typ, data: append([]byte(nil), buf[:n]...)}, nil
}

func deleteRunValue(full, name string) error {
	k, err := openRunKey(full, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue(name)
}

func runValuePresent(full, name string) (bool, error) {
	k, err := openRunKey(full, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	_, _, err = k.GetValue(name, make([]byte, 0))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, registry.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

func restoreRunValue(full, name string, v backedValue) error {
	k, err := openRunKey(full, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	switch v.typ {
	case windows.REG_SZ:
		return k.SetStringValue(name, utf16ToString(v.data, false))
	case windows.REG_EXPAND_SZ:
		return k.SetExpandStringValue(name, utf16ToString(v.data, false))
	case windows.REG_BINARY:
		return k.SetBinaryValue(name, v.data)
	case windows.REG_DWORD:
		if len(v.data) < 4 {
			return errors.New("DWORD 备份不足 4 字节，回不去")
		}
		return k.SetDWordValue(name, binary.LittleEndian.Uint32(v.data))
	case windows.REG_QWORD:
		if len(v.data) < 8 {
			return errors.New("QWORD 备份不足 8 字节，回不去")
		}
		return k.SetQWordValue(name, binary.LittleEndian.Uint64(v.data))
	default:
		return fmt.Errorf("值类型 %d 不能恢复", v.typ)
	}
}

func runValueMatches(full, name string, v backedValue) (bool, error) {
	k, err := openRunKey(full, registry.QUERY_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	cur, rerr := readBackedValue(k, name)
	if rerr != nil {
		return false, rerr
	}
	return cur.typ == v.typ && bytesEqual(cur.data, v.data), nil
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// findRunBackup 在台账里反查「最近一次停用这条键值」的记录。
// 按 Capability 过滤、按 Before 解码、按 TS 取最新 —— Latest() 已经按 id 去过重。
func findRunBackup(led *action.Store, key, name string) *action.Record {
	if led == nil {
		return nil
	}
	var best *action.Record
	for _, r := range led.Latest() {
		if r.Capability != Capability {
			continue
		}
		b, ok := parseRunBackup(r.Before)
		if !ok || b.key != key || b.name != name {
			continue
		}
		if best == nil || r.TS.After(best.TS) {
			rec := r
			best = &rec
		}
	}
	return best
}

func nowStamp() string { return time.Now().UTC().Format("20060102-150405") }

// sanitizeWin 与 darwin 的 sanitize 同一实现（那边带 darwin 标签，跨不过来）。
func sanitizeWin(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}
