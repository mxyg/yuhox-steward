package procs

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// criticalNames 是 B 组红线第一条那张「代码里的表」：
// 写死、不读配置、不接受调用方传入 —— 判定入口只认这张表，
// 调用方给的名单只能走 IsCriticalWith 往里【添】，删不掉任何一行。
//
// 收录标准：死了会直接把机器带崩或把界面带没的（launchd 是万进程之父，
// WindowServer 死了所有 GUI 会话连屏幕一起没，logd/securityd/configd/powerd
// 是系统服务与网络配置的底座），不是「看着眼熟的守护进程」。
var criticalNames = map[string]bool{
	"kernel_task":     true, // macOS 上 ps 平时不列它（本机实测 15.6 就不列），进表是为了 pid 0 出现时不被漏掉
	"launchd":         true,
	"WindowServer":    true,
	"logd":            true,
	"configd":         true,
	"securityd":       true,
	"powerd":          true,
	"launchservicesd": true,
	"fseventsd":       true,
	"notifyd":         true,
	"auditd":          true,
	"kernelmanagerd":  true,
}

// baseName 取路径最后一段。分隔符 / 与 \ 都认 —— macOS 上不会出现反斜杠路径
// （行为与旧版 path.Base 完全一致），Windows 侧 Comm 是 C:\… 全路径，
// 按 exe 名归组必须能切开反斜杠。
func baseName(comm string) string {
	return filepath.Base(strings.TrimSpace(comm))
}

// IsCritical 白名单判定：只看代码里那张表。
func IsCritical(p Proc) bool {
	if p.Pid <= 1 {
		return true // pid 0 是内核、1 是 launchd，名字认不认得都在表里
	}
	return criticalNames[baseName(p.Comm)] || criticalNames[p.Comm] || criticalNames[baseName(p.Args)]
}

// CriticalNames 给界面展示这张表用。返回的是副本 —— 改副本动不了判定，
// 这正是红线要的「不可被用户清空」的实现方式：根本没有可清的入口。
func CriticalNames() []string {
	out := make([]string, 0, len(criticalNames))
	for n := range criticalNames {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// IsCriticalWith 是「调用方名单只能添、不能删」的显式形式：
// 内置表照判，extra 只往里加保护名。传空、传乱码、传 false 名单，
// 都删不掉内置表里的任何一行 —— 没有可减的参数通道。
func IsCriticalWith(p Proc, extra []string) bool {
	if IsCritical(p) {
		return true
	}
	for _, e := range extra {
		if e == p.Comm || e == baseName(p.Comm) {
			return true
		}
	}
	return false
}

// Protected 是动手前的闸门。why 是要原样印给用户看的一句话，
// 所以每条都写清「谁拦的、为什么拦」，不写「权限不足」这种糊弄话。
func Protected(p Proc) (reject bool, why string) {
	switch {
	case p.Pid <= 1:
		return true, fmt.Sprintf("pid %d 是内核/launchd（万进程之父），白名单写死在代码里，用户配置清不掉它", p.Pid)
	case IsCritical(p):
		return true, fmt.Sprintf("%s 是系统关键进程，白名单在代码里、不可被清空或覆盖", baseName(p.Comm))
	case p.Pid == os.Getpid():
		return true, "这是设备管家核心自己 —— 自杀不是清理动作"
	case p.Pid == os.Getppid():
		return true, "这是拉起设备管家的父进程（通常是壳/终端），动它会把我们自己也带走"
	case strings.HasPrefix(p.Args, "<defunct>"):
		return true, fmt.Sprintf("pid %d 已是僵尸（<defunct>）：本体已经死了，信号对它无效，只能由它的父进程回收", p.Pid)
	default:
		return false, ""
	}
}
