//go:build windows

package stats

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// x/sys 没包 MEMORYSTATUSEX，自己按 C 侧布局逐字段对齐（dwLength 必须先填结构大小）。
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").
	NewProc("GlobalMemoryStatusEx")

// WindowsMem 是 GlobalMemoryStatusEx 的四个原始档位，原样交出去，不做加工。
type WindowsMem struct {
	TotalPhys     uint64 `json:"totalPhys"`
	AvailPhys     uint64 `json:"availPhys"`
	TotalPageFile uint64 `json:"totalPageFile"`
	AvailPageFile uint64 `json:"availPageFile"`
}

// ReadWindowsMem 读物理内存与提交上限两对原始数。
//
// 为什么不直接映射进 Mem（darwin 的「已用/可回收/Wired/压缩」四档口径）：
// GlobalMemoryStatusEx 给不出 standby cache 的大小，「可回收」这一档没有可信来源；
// 硬填一个 0 会被界面读成「这台机器没有可回收内存」，是编造。
// 所以 Windows 的内存口径先停在原始数上，要接进 Collector 的 Mem 视图
// 必须先回答「可回收怎么算」——那是聚合层的事，这一步不越权。
func ReadWindowsMem() (WindowsMem, error) {
	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	r, _, callErr := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return WindowsMem{}, fmt.Errorf(
			"GlobalMemoryStatusEx 失败（%v），内存这一格读不到", callErr)
	}
	if st.TotalPhys == 0 {
		return WindowsMem{}, fmt.Errorf(
			"GlobalMemoryStatusEx 给的总物理内存是 0，按读不到处理")
	}
	return WindowsMem{
		TotalPhys:     st.TotalPhys,
		AvailPhys:     st.AvailPhys,
		TotalPageFile: st.TotalPageFile,
		AvailPageFile: st.AvailPageFile,
	}, nil
}
