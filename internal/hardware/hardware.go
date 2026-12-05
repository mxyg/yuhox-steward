// Package hardware 回答能力矩阵 I 组「硬件与外设」：这台机器是什么、电池怎么样、
// 盘是什么盘、半夜为什么自己醒、插了什么东西。
//
// 和 stats / bootitem 一样，这个包最要紧的不是"取到数"而是**取不到时说真话**：
// 这台机器上一批命令办砸了却退 0（pmset 非 root、powermetrics 直接拒），
// 退出码在这里不作证据。每一个 Fact 自带 Measured 与 Note：
//
//	Measured=false ⇒ Value 必须是空，Note 必须写成「读不到（原因）」，界面原样印
//	Measured=true  ⇒ Value 是我们真从某条命令的输出里读出来的那串
//
// 五块（System/Power/Disks/Wakes/Periphs）**各自塌各自的**：温度读不到不许把电池健康一起带走，
// system_profiler 挂了不许 diskutil 那几行也消失。这是只读审计：
// 全包没有一处写系统状态、没有一处 unmount/repair，也不调用 pmset 的设置形式。
package hardware

import (
	"fmt"
	"strings"
)

// Fact 是一条硬件事实。Key 给程序看（稳定、点分层），Label 和 Value 给客户看。
//
// Source 必填：客户有权知道"64 GB"是从 sysctl 来的还是从 system_profiler 来的——
// 两边不一致时（升级后没重启之类），只有带着来源才判得清该信谁。
type Fact struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	Measured bool   `json:"measured"`
	Source   string `json:"source"`
	Note     string `json:"note,omitempty"`
}

// Wake 是一次唤醒事件。When 用日志自己印的那串时间（含时区），不转换——
// 转换要猜本机时区，猜错就把"半夜三点醒"排到别的时间段上。
type Wake struct {
	When   string `json:"when"`
	Kind   string `json:"kind"`   // DarkWake（后台醒）/ FullWake（真醒了）/ Wake
	Reason string `json:"reason"` // due to 后面那段原始触发源
}

// Report 是一次硬件审计的全部内容，界面上直接 --json 打印的就是它。
//
// Errors 装的是"这一趟整体少了什么"（某条命令整段失败、某个来源压根没跑），
// 单个字段读不到不进 Errors——它已经在对应 Fact 的 Note 里了，重复一遍会让界面数错数。
type Report struct {
	System  []Fact   `json:"system"`  // 1 机器身份与硬件概况
	Power   []Fact   `json:"power"`   // 2 电池健康与充电
	Disks   []Fact   `json:"disks"`   // 3 磁盘与 SMART
	Wakes   []Fact   `json:"wakes"`   // 4 唤醒源与睡眠历史
	Periphs []Fact   `json:"periphs"` // 5 外设清单
	Errors  []string `json:"errors"`
	Line    string   `json:"line"`   // 一句中文，界面直接印
	TookMs  int64    `json:"tookMs"` // 整趟耗时：唤醒历史那一路单独开花（满载时它一个人就要 39.9 秒）
}

// BatteryStateNone 是 ParsePmsetBatt/ParsePowerData 给"这台机器根本没有电池"用的状态值。
//
// 它必须和"读不到"分开：Mac mini / Studio 这类常年头台跑的桌面机正是本产品的主要客户，
// 把"没有电池"印成"读不到（原因不明）"会让人以为我们的软件在这台机器上坏了。
const BatteryStateNone = "none"

// unread 造一条"读不到"的 Fact：Value 一定留空，Note 一定是「读不到（原因）」这个形状。
func unread(key, label, source, reason string) Fact {
	return Fact{Key: key, Label: label, Measured: false, Source: source, Note: unreadNote(reason)}
}

// unreadNote 统一"读不到"的措辞，免得五块各写一种说法。
func unreadNote(reason string) string {
	if reason == "" {
		reason = "来源没给出这一项"
	}
	return "读不到（" + reason + "）"
}

// measured 造一条读到了的 Fact。value 为空是调用方的 bug，这里兜一层说明，
// 好让界面上至少看得见"这格我们认为是读到了但值是空的"。
func measuredFact(key, label, value, source string) Fact {
	f := Fact{Key: key, Label: label, Value: value, Measured: true, Source: source}
	if value == "" {
		f.Measured = false
		f.Note = unreadNote("这一项命令跑完了但值是空的，按读不到处理")
	}
	return f
}

// withNote 给一条已经读到的 Fact 补一句说明（不动 Measured/Value）。
// 原先长在 audit_darwin.go：Windows 侧（audit_windows.go）也要用，挪进共用文件。
func (f Fact) withNote(note string) Fact {
	f.Note = note
	return f
}

// lineOf 生成界面直接印的那一句中文：读到几项、哪几项读不到。
// 原先长在 audit_darwin.go：两块平台共用这一句，挪进共用文件。
func lineOf(rep Report) string {
	var ok, bad int
	var badLabels []string
	for _, s := range [][]Fact{rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs} {
		for _, f := range s {
			if f.Measured {
				ok++
				continue
			}
			bad++
			badLabels = append(badLabels, f.Label)
		}
	}
	if len(badLabels) > 6 {
		badLabels = append(append([]string{}, badLabels[:6]...), "…")
	}
	tail := ""
	if len(rep.Errors) > 0 {
		tail = fmt.Sprintf("；另有 %d 处整段来源没跑成（逐条列在下面）", len(rep.Errors))
	}
	if bad == 0 {
		return fmt.Sprintf("硬件与外设：%d 项全部读到，0 项读不到%s。", ok, tail)
	}
	return fmt.Sprintf("硬件与外设：%d 项读到、%d 项读不到（读不到：%s）%s。",
		ok, bad, strings.Join(badLabels, "、"), tail)
}
