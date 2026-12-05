//go:build windows

package bootitem

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/yuhox/steward/internal/execx"
)

// Windows 侧的「开机启动项 / 后台常驻 / 计划任务」审计，三条独立来源，
// 任何一条塌了都不许把另外三条带走（与 darwin 的 Scan 同一口径）：
//
//  1. 注册表 Run / RunOnce：HKCU 是用户域（后面开关动它），HKLM 是系统域只读。
//     走 x/sys/windows/registry 原生读，不起进程。
//  2. 用户级计划任务：schtasks /query /fo csv（唯一公开的枚举面），
//     失败如实报读不到。解析在 parse_win.go（纯函数，真机夹具可直接测）。
//  3. 服务：sc query type= own state= all —— 服务全挂系统域，只报告不动手。
//
// 返回的 error 只在「根本没能力去读」时非空：来源自己失败是数据，
// 已经落在 Unread/Errors 里了。
// winSourceTag 与 WinSourceTag 在 parse_win.go（无构建标签，跨包跨平台取用）。

type winRunKey struct {
	root     registry.Key
	rootName string // HKCU / HKLM，给界面看的
	relPath  string
	scope    string
}

var winRunKeys = []winRunKey{
	{registry.CURRENT_USER, "HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "user"},
	{registry.CURRENT_USER, "HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`, "user"},
	{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "system"},
	{registry.LOCAL_MACHINE, "HKLM", `SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`, "system"},
}

func Scan(ctx context.Context, r execx.Runner, home string, uid int) (Report, error) {
	rep := Report{Source: winSourceTag}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器，schtasks 与 sc 两路都没跑")
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}

	for _, k := range winRunKeys {
		values, err := readRunKeyValues(k.root, k.relPath)
		full := k.rootName + `\` + k.relPath
		if err != nil {
			rep.Unread = append(rep.Unread, fmt.Sprintf(
				"注册表键 %s 读不到（%v）——这不等于「这一域没有启动项」", full, err))
			continue
		}
		rep.Items = append(rep.Items, BuildRunItems(full, k.scope, values)...)
	}

	scanSchtasks(ctx, r, &rep)
	scanServices(ctx, r, &rep)

	if len(rep.Items) == 0 && len(rep.Unread) == 0 && len(rep.Errors) == 0 {
		rep.Errors = append(rep.Errors,
			"三路来源都跑完了，一条都没列出：请当作读不到复核，不要当作「这台机器很干净」")
	}
	return rep, nil
}

// readRunKeyValues 打开一个 Run 键，把它的每个值读成「值名 → 命令文本」。
// 值类型各自解码；解不出的类型留给一条「值名 → 空串 + 类型号」，BuildRunItems
// 会把空值的 Note 说清 —— 键值存在本身就是事实，不能因为解码失败就整条丢掉。
func readRunKeyValues(root registry.Key, relPath string) (map[string]string, error) {
	k, err := registry.OpenKey(root, relPath, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, fmt.Errorf("值名列表读不出：%v", err)
	}
	out := make(map[string]string, len(names))
	for _, name := range names {
		out[name] = decodeRunValue(k, name)
	}
	return out, nil
}

// decodeRunValue 单个值按类型解码成给人看的命令文本。
// 解不出时返回空串（BuildRunItems 的空值 Note 会把类型号带出来）。
func decodeRunValue(k registry.Key, name string) string {
	buf := make([]byte, 64)
	n, typ, err := k.GetValue(name, buf)
	if err != nil {
		if errors.Is(err, registry.ErrShortBuffer) && n > 0 {
			buf = make([]byte, n)
			n, typ, err = k.GetValue(name, buf)
		}
		if err != nil {
			return ""
		}
	}
	data := buf[:n]
	switch typ {
	case windows.REG_SZ:
		return utf16ToString(data, false)
	case windows.REG_EXPAND_SZ:
		s := utf16ToString(data, false)
		if ex, e := registry.ExpandString(s); e == nil {
			return s + "（展开后 " + ex + "）"
		}
		return s
	case windows.REG_MULTI_SZ:
		return strings.Join(strings.FieldsFunc(utf16ToString(data, true),
			func(r rune) bool { return r == 0 }), " | ")
	case windows.REG_DWORD:
		if len(data) < 4 {
			return ""
		}
		return strconvUint(uint64(binary.LittleEndian.Uint32(data)))
	case windows.REG_QWORD:
		if len(data) < 8 {
			return ""
		}
		return strconvUint(binary.LittleEndian.Uint64(data))
	case windows.REG_BINARY:
		// 二进制值未必是命令，原样十六进制给前 32 字节，多的截断并标注。
		const capBytes = 32
		part := data
		tail := ""
		if len(part) > capBytes {
			part = part[:capBytes]
			tail = "…（共 " + fmt.Sprintf("%d", len(data)) + " 字节）"
		}
		return fmt.Sprintf("二进制值：% x%s", part, tail)
	default:
		return ""
	}
}

// utf16ToString 把 REG_SZ 一族解码成字符串。multi=true 时保留内嵌的 \0 分隔
// （REG_MULTI_SZ 用它分条）。REG_SZ 的结尾按 Windows 惯例带一个 \0，截掉。
func utf16ToString(data []byte, multi bool) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1] // 宽字符必是偶数字节，尾巴半个字是读串了
	}
	u16 := make([]uint16, len(data)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	s := utf16.Decode(u16)
	end := len(s)
	for i, r := range s {
		if r == 0 && !multi {
			end = i
			break
		}
	}
	return string(s[:end])
}

func strconvUint(v uint64) string {
	return fmt.Sprintf("%d", v)
}

func scanSchtasks(ctx context.Context, r execx.Runner, rep *Report) {
	stdout, stderr, err := r.Run(ctx, "schtasks", "/query", "/fo", "csv")
	if strings.TrimSpace(stdout) == "" {
		msg := "计划任务名单读不到（schtasks /query /fo csv 没有任何输出"
		if err != nil {
			msg += fmt.Sprintf("，%v / %s", err, firstLine(stderr))
		}
		rep.Unread = append(rep.Unread, msg+")——这不等于「没有计划任务」")
		return
	}
	items, perr := ParseSchtasksCSV(stdout)
	if perr != nil {
		rep.Unread = append(rep.Unread,
			fmt.Sprintf("计划任务名单读不到（schtasks 有输出但解析不出：%v）", perr))
		return
	}
	rep.Items = append(rep.Items, items...)
}

func scanServices(ctx context.Context, r execx.Runner, rep *Report) {
	stdout, stderr, err := r.Run(ctx, "sc", "query", "type=", "own", "state=", "all")
	if strings.TrimSpace(stdout) == "" {
		msg := "服务清单读不到（sc query 没有任何输出"
		if err != nil {
			msg += fmt.Sprintf("，%v / %s", err, firstLine(stderr))
		}
		rep.Unread = append(rep.Unread, msg+")——这不等于「这台机器没有服务」")
		return
	}
	items, perr := ParseScQuery(stdout)
	if perr != nil {
		rep.Unread = append(rep.Unread,
			fmt.Sprintf("服务清单读不到（sc query 有输出但解析不出：%v）", perr))
		return
	}
	rep.Items = append(rep.Items, items...)
}
