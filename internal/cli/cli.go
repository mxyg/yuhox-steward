// Package cli 只装两件事：状态的结构化出口（--json，下一批界面直接吃它），
// 和三态的人读文案。文案是判断句，不是装饰——"保护中"三个字只有在系统实测为 1 时才许出现。
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/lid"
	"github.com/yuhox/steward/internal/sysinfo"
)

type Result struct {
	State     lid.State `json:"state"`
	Flag      int       `json:"sleepDisabled"`
	Resets    int       `json:"resets,omitempty"`
	Until     time.Time `json:"until,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	LidClosed bool      `json:"lidClosed"`

	// 启动欠账的两面：还上了 / 没还上。没还上比任何运行中原因都优先。
	LidRecoveryRolledBack bool `json:"lidRecoveryRolledBack"`
	LidRecoveryPending    bool `json:"lidRecoveryPending"`

	KeepAwake       bool `json:"keepAwake"`       // 开关意图
	KeepAwakeActive bool `json:"keepAwakeActive"` // 系统实测：断言在不在
	KeepDisplay     bool `json:"keepDisplay"`
	// Assertions 是从 `pmset -g assertions` 里认出来的、属于本产品的那几条。
	// 界面上"已生效"三个字只能由它撑着，不许由配置里的开关撑着。
	Assertions []sysinfo.Assertion `json:"assertions"`
	// AssertionsError：读不出跟"读到了、确实一条没有"是两样东西，缺席必须只表示后者。
	AssertionsError string `json:"assertionsError,omitempty"`

	AgentLoaded bool `json:"agentLoaded"`
	// MaxMinutes 是守卫的单次最长持有，界面靠它把超档的按钮置灰，不许自己编上限。
	MaxMinutes int `json:"maxMinutes"`
	// LidUnlimited：这一趟是不限时长那一档。界面不许从"until 键缺席"去反推它 ——
	// 键缺席同时意味着"没有到期"和"这一趟没写进来"，而这两句话在屏幕上不一样。
	LidUnlimited bool `json:"lidUnlimited,omitempty"`
}

func JSON(r Result) (string, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}

// MarshalJSON 存在只为两件事：
// ① 零值的 time.Time 会序列化成 "0001-01-01T00:00:00Z"，而界面会把这串当成一个真实存在的
//
//	1 年到期时间 —— 没有窗口时这个键就不该出现（omitempty 对结构体字段无效）。
//
// ② nil 切片默认写成 null，界面得先判 null 再判空；统一成 [] —— 读到了且一条没有。
func (r Result) MarshalJSON() ([]byte, error) {
	type alias Result
	out := struct {
		alias
		Until string `json:"until,omitempty"`
	}{alias: alias(r)}
	if out.alias.Assertions == nil {
		out.alias.Assertions = []sysinfo.Assertion{}
	}
	if !r.Until.IsZero() {
		out.Until = r.Until.Format(time.RFC3339Nano)
	}
	return json.Marshal(out)
}

func Human(st lid.State, r Result) string {
	if r.LidRecoveryPending {
		return "合盖保护：上次退出有登记没闭合，系统实测 SleepDisabled 仍为 1 —— 这台机器现在合盖不会睡。" +
			"把它归零需要一次授权：执行 `steward lid off`，或手动 /usr/bin/pmset -a disablesleep 0"
	}
	var s string
	switch st {
	case lid.StateProtecting:
		s = "合盖保护：保护中（系统实测 SleepDisabled=1）"
		if r.Resets > 0 {
			s += fmt.Sprintf("，期间被系统重置 %d 次，已重新生效", r.Resets)
		}
		if r.LidUnlimited {
			// 这一句里"管家退出后自动归零"不是客套话，是那档安全性的全部来源：
			// 时限撤掉了，顶上去的是心跳凭据（见 internal/lid/claim.go）。
			s += "，不限时长（管家退出后自动归零）"
		} else if !r.Until.IsZero() {
			s += "，本次窗口到 " + r.Until.Format("15:04") + "（到点自动还原）"
		}
	case lid.StateNeedsAction:
		s = "合盖保护：未生效，需要重新开启（开关是开着的，但系统实测 SleepDisabled=0；重启、或被系统改回都会这样）"
	case lid.StateUnknown:
		s = "合盖保护：系统实测 SleepDisabled=1，但不是我们开的 —— 可能来自别的工具，或上一次没还原干净。" +
			"执行 `steward lid off` 会弹一次授权把它写回 0"
	case lid.StateOff:
		s = "合盖保护：未开启（系统实测 SleepDisabled=0）"
	default:
		s = "合盖保护：状态读不出来"
	}
	if r.Reason != "" {
		s += "；原因：" + reasonText(r.Reason)
	}
	if r.LidRecoveryRolledBack {
		s += "（上次有登记未闭合，本次启动已还原为 0）"
	}
	return s
}

// reasonText 把守卫与盯梢那一路的理由 token 翻成人话。
//
// 翻在这一层是因为这些字是 root 半边落盘的读数字（status.json 的 reason），
// 屏幕上印 "no-keeper" 没人读得懂。认不出来的 token 一律原样带出 ——
// 我们不认识它，不等于它不该被人看见；把它吞掉才是真事故。
func reasonText(r string) string {
	switch r {
	case lid.ReasonExpiry, lid.ReasonDuration:
		return "到点了，已自动还原"
	case lid.ReasonThermalBlindExpiry:
		return "读不到机器温度，按时长上限收了手"
	case lid.ReasonThermal:
		return "系统报了温度告警，先让机器能睡"
	case lid.ReasonBattery:
		return "没接电源且电量低（或电量读不到），先让机器能睡"
	case lid.ReasonCancel:
		return "按您按下的那颗按钮还原"
	case lid.ReasonNoKeeper:
		return "管家不在跑了（界面退了、常驻核心也没了），没人认领的标志已自动归零"
	case lid.ReasonContext:
		return "这一趟被中止了"
	case lid.ReasonAlreadyOff:
		return "系统里本来就不是 1，没有要还原的东西"
	case lid.ReasonSetFailed:
		return "写入命令没跑起来"
	case lid.ReasonReadbackNot1:
		return "授权点了、值却没进去（不是 root，或被策略挡住）"
	case lid.ReasonRestoreFailed:
		return "还原命令没跑起来：标志可能还留在 1"
	case lid.ReasonRestoreReadback:
		return "还原没落实：系统实测仍不是 0，这台机器现在合盖不会睡"
	}
	return r
}

// HumanKeepAwake 把"开关开着"和"系统里真有断言"分开说。
// 这两件事在核心没跑、被 kill -9、或者非 macOS 平台上会分叉，界面必须看得见分叉。
func HumanKeepAwake(r Result) string {
	if !r.KeepAwake {
		return "常亮：未开启"
	}
	var hasSystem, hasDisplay bool
	pids := make([]int, 0, len(r.Assertions))
	for _, a := range r.Assertions {
		switch a.Type {
		case sysinfo.AssertPreventUserIdleSystemSleep:
			hasSystem = true
		case sysinfo.AssertPreventUserIdleDisplaySleep:
			hasDisplay = true
		}
		pids = append(pids, a.PID)
	}
	if !hasSystem && !hasDisplay {
		return "常亮：未生效（开关是开着的，但系统里认不到本产品的断言 —— 常驻核心没在跑，或它刚被杀掉）"
	}
	if r.KeepDisplay && !hasDisplay {
		return "常亮：防空闲休眠已生效（pid " + fmt.Sprint(pids) + "），屏幕常亮那条系统里没有 —— 重开一次开关试试"
	}
	if !r.KeepDisplay && hasDisplay {
		return "常亮：已生效（pid " + fmt.Sprint(pids) + "，含屏幕常亮 —— 与开关不一致，重开一次开关对齐）"
	}
	return "常亮：已生效（pid " + fmt.Sprint(pids) + "）"
}
