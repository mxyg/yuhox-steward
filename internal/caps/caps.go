// Package caps 是「这台机器上这个核心能给界面什么」的那一份契约。
//
// 立包的理由（老板 2026-11-26 定）：有些功能是对不同系统的，不是所有系统
// 都是一样的界面或者功能 —— 电脑、手机各是各的。能力矩阵（docs/能力矩阵.md）
// 是对外文案的真源，这一包是它落到代码里的那一半：核心按运行平台如实报出
// 「我是谁、跑在什么系统上、哪几组能力编进了这一版、哪几组这一版没做」，
// 任何一端的界面（macOS 壳、Windows 壳、手机端）都吃这一份来决定摆什么、不摆什么，
// 不许在界面里硬编码「我是 macOS 所以有菜单栏」这类假设。
//
// 分工与仓库别处一致：platform_*.go 只搬系统给的原话，groups_*.go 只列
// 编译期就定了的表，所有结论在 Build 这个纯函数里算 —— 任何机器上都能考。
package caps

import (
	"fmt"
	"sort"
	"strings"
)

// Level 是一组能力在这一版、这个平台上的档位。四档各说各的话，不许并档：
// 「平台做不到」和「我们还没做」混成一句，对外就会把没做说成不支持、
// 或者反过来把做不到吹成待办。
type Level string

const (
	// Built：代码在这一版里、跟着这个平台编出来了（做没做过验收看能力矩阵的 ★ 行）。
	LevelBuilt Level = "已编进这一版"
	// Partial：做了一半，哪半截在 Note 里写清。
	LevelPartial Level = "部分"
	// Absent：平台做得到，这一版没做。界面上不摆动手控件，只摆说明。
	LevelAbsent Level = "未做"
	// Unsupported：平台不给公开手段，做不到。界面上连说明都可以直接写死。
	LevelUnsupported Level = "平台做不到"
)

// Group 是一组能力（对应主窗口侧栏的那一格）在这一平台上的档位。
type Group struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Key 是核心命令组的名字（steward <key> …），界面取数用它，不是给人看的装饰。
	Key   string `json:"key,omitempty"`
	Level Level  `json:"level"`
	Note  string `json:"note,omitempty"`
}

// Platform 是核心自己是谁、跑在哪。OSVersion 读不到就空着，不拿 0 顶。
type Platform struct {
	GOOS      string `json:"goos"`
	OSName    string `json:"osName"`
	OSVersion string `json:"osVersion,omitempty"`
	Arch      string `json:"arch"`
	// Shell 是这一端界面长成什么形态的那句话。各平台各是各的：
	// macOS 菜单栏常驻 + 主窗口，Windows 托盘 + 主窗口，手机端是 App —— 不许混用一套假设。
	Shell string `json:"shell"`
}

// Report 是 steward capabilities --json 的那份契约。
type Report struct {
	Platform Platform `json:"platform"`
	Groups   []Group  `json:"groups"`

	Built   int `json:"built"`
	Partial int `json:"partial"`
	Absent  int `json:"absent"`
	// Unsupported 不进计数也不进 line 的主句：它是平台性格，不是进度。
	Unsupported int    `json:"unsupported"`
	Line        string `json:"line"`
}

// Build 把平台信息与编进这一版的组表算成报告。纯函数，任何机器都能考。
func Build(p Platform, groups []Group) Report {
	rep := Report{Platform: p, Groups: []Group{}}
	for _, g := range groups {
		switch g.Level {
		case LevelBuilt:
			rep.Built++
		case LevelPartial:
			rep.Partial++
		case LevelAbsent:
			rep.Absent++
		case LevelUnsupported:
			rep.Unsupported++
		}
		rep.Groups = append(rep.Groups, g)
	}
	sort.SliceStable(rep.Groups, func(i, j int) bool { return rep.Groups[i].Code < rep.Groups[j].Code })
	rep.Line = line(rep)
	return rep
}

// line 是人话那句。它只报三件事：这是什么系统、几组编进来了、
// 别的平台各是各的 —— 最后一件事就是立这一包的理由，少这一句，
// 界面就会把「这一版没做」读成「这台机器不支持」，或者拿 macOS 的样子去套别家。
func line(rep Report) string {
	v := rep.Platform.OSVersion
	if v != "" {
		v = " " + v
	}
	var b strings.Builder
	fmt.Fprintf(&b, "本机是 %s%s（%s），界面形态：%s。",
		rep.Platform.OSName, v, rep.Platform.Arch, rep.Platform.Shell)
	fmt.Fprintf(&b, "这一版编进了 %d 组能力", rep.Built)
	if rep.Partial > 0 {
		fmt.Fprintf(&b, "、%d 组只做了部分", rep.Partial)
	}
	if rep.Absent > 0 {
		fmt.Fprintf(&b, "；另有 %d 组平台做得到、这一版没做（界面上不摆动手控件）", rep.Absent)
	}
	if rep.Unsupported > 0 {
		fmt.Fprintf(&b, "；%d 组平台不给公开手段", rep.Unsupported)
	}
	b.WriteString("。别的系统各是各的界面与功能，对外口径以 docs/能力矩阵.md 为真源。")
	return b.String()
}
