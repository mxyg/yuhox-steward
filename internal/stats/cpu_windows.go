//go:build windows

package stats

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetSystemTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")

type Ticks [4]uint64

// ReadTicks 用 GetSystemTimes 取全系统 CPU tick 的四个档位。
//
// GetSystemTimes 只给三只 Filetime，Windows 没有独立 nice 这一格：
//
//	idle   = lpIdleTime
//	kernel = lpKernelTime —— 注意它【含】idle，要减掉才是真 system
//	user   = lpUserTime
//
// 映射到 darwin 侧的四格布局（user, system, idle, nice）：nice 恒为 0 ——
// 这是「这一格 Windows 读不到」，不是「没有低优先级任务在跑」。
// BusyPct 的式子（busy = user+system+nice）对 0 天然成立，不需要聚合层改一个字。
// kernel < idle（不该发生）时按读不出处理，绝不把负差值洗成 0%。
func ReadTicks() (Ticks, int, error) {
	var idle, kernel, user windows.Filetime
	r, _, callErr := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return Ticks{}, 0, fmt.Errorf("GetSystemTimes 失败（%v），CPU tick 这一路读不到", callErr)
	}
	raw := func(ft windows.Filetime) uint64 {
		return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
	}
	i, k, u := raw(idle), raw(kernel), raw(user)
	if k < i {
		return Ticks{}, 0, fmt.Errorf(
			"GetSystemTimes 的 kernel（含 idle=%d）比 idle 本身还小（kernel=%d），system 差不出，读不到", i, k)
	}
	return Ticks{u, k - i, i, 0}, runtime.NumCPU(), nil
}
