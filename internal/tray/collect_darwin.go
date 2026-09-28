//go:build darwin

package tray

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/windows"
)

// manageNote 是平台那句"这台机器上我们动不了手"的原话。它由采集层给，界面只照抄。
//
// 三条都是本机 2026-09-28 实测出来的，不是从文档读来的：
//  1. 往 com.apple.controlcenter 的偏好里写 `NSStatusItem Visible Battery`=0，
//     读回来还是 1；把 cfprefsd 也 killall 一遍重读，还是 1；
//  2. 菜单栏上那颗电池图标整趟没动过（截图对比同一坐标）；
//  3. 苹果没有公开的"改别人的状态项显隐"接口 —— NSStatusBarButton 属于别人的进程，
//     我们的进程碰不到它的 cell。
//
// 所以 macOS 这一半交付的是**看清 + 分家**（哪一格是谁家的、哪一条把图标挤走了），
// 不是"一键收起"。写成"不能"而不是"还没做"，是因为我们已经拿真写入验过它不成立。
const manageNote = "macOS 收起图标没有我们能用的口子（写进系统偏好的显隐键当场被改回原样）"

// scopeNote 是这一格故意没做的事，跟着 scope 出去（界面上不另起一套说法）。
const scopeNote = "这一版只看不动：不替别人点菜单、不挪图标位置、不改系统的显隐设置；" +
	"「看得见的那几格」也不判 —— 本机实测格子横坐标推不出可见性（x=0、259、297 三格都在清单里，截图上一个都没画出来）"

// Audit 跑一趟菜单栏图标的只读盘点。
//
// 材料两路，各塌各的：清单来自 CGWindowList（复用 internal/windows 那一份取数，
// 免得两个页面各跑一遍 cgo 数出两个"这台机器有几扇窗"），归属来自 ps 的 comm 列。
// 清单那路整个失败才返 error；归属那路塌了只是让每一格落到"读不到归属"，
// 屏幕上的数依然真，只是分不出是谁家的。
func Audit(ctx context.Context, r execx.Runner, now time.Time) (Report, error) {
	started := time.Now()
	s, err := windows.List(ctx)
	if err != nil {
		return Report{}, err
	}
	in := Input{
		Raw:        s.Windows,
		RawTotal:   len(s.Windows),
		Notes:      s.Notes,
		ManageNote: manageNote,
		ScopeNote:  scopeNote,
	}
	out, stderr, runErr := r.Run(ctx, "/bin/ps", "-axww", "-o", "pid=,comm=")
	exe, skipped, perr := ParsePsComm(out)
	in.Exe = exe
	switch {
	case runErr != nil:
		// 命令本身没跑成。这时候哪怕 stdout 有空格残留也不许当"全都读不到"用，
		// 那句得说清是我们的那一路断了。
		in.ExeErr = fmt.Sprintf("ps 这一路没跑成（%v，stderr：%s）：归属全部按读不到处理",
			runErr, trim(stderr))
	case perr != nil:
		in.ExeErr = perr.Error()
	case skipped > 0:
		in.ExeErr = fmt.Sprintf("ps 输出里有 %d 行形状不认识，已跳过：那几家的归属按读不到处理，"+
			"别当成「这台机器没挂这几家」", skipped)
	}
	return Build(in, time.Since(started).Milliseconds(), now.Format(time.RFC3339)), nil
}

func trim(s string) string {
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}
