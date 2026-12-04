//go:build darwin

package tray

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/windows"
)

// 隐藏：2026-11-15 本机实测，只挪辅助功能位置看起来等于没藏。
// 对控制中心的 Wi-Fi / 电池，走 ByHost 模块整数 + NSStatusItem Visible，再重启 ControlCenter。
// 聚焦 / VPN / 密码 / 输入法菜单走各自的系统显隐键；没有官方开关的系统格由界面收起来。
// 关闭：第三方走优雅退出；苹果自带的不从这里关（关它等于动系统组件）。
// 能不能动手由 Annotate 按这一趟的格子当场说，不再写死"动不了手"。

// scopeNote 是这一格故意没做的事，跟着 scope 出去（界面上不另起一套说法）。
const scopeNote = "「看得见的那几格」不判 —— 本机实测格子横坐标推不出可见性（x=0、259、297 三格都在清单里，截图上一个都没画出来）；" +
	"苹果自带的格子不从这里关（关它等于动系统组件）；隐藏：Wi-Fi / 电池走控制中心显隐键（2026-11-15 本机已验证）；聚焦、VPN、密码、输入法菜单走各自的系统显隐键；没有官方开关的系统格和主程序图标由管家收进菜单栏收纳区（图标真消失，2026-11-26 起），不再用盖板遮挡。"

// Audit 跑一趟菜单栏图标的只读盘点。
//
// 材料两路，各塌各的：清单来自 CGWindowList（复用 internal/windows 那一份取数，
// 免得两个页面各跑一遍 cgo 数出两个"这台机器有几扇窗"），归属来自 ps 的 comm 列。
// 清单那路整个失败才返 error；归属那路塌了只是让每一格落到"读不到归属"，
// 屏幕上的数依然真，只是分不出是谁家的。
func Audit(ctx context.Context, r execx.Runner, now time.Time) (Report, error) {
	return AuditAt(ctx, r, now, "")
}

// AuditAt 与 Audit 同一趟盘点，额外读 hiddenPath 里的隐藏名单（空路径就当名单是空的）。
func AuditAt(ctx context.Context, r execx.Runner, now time.Time, hiddenPath string) (Report, error) {
	started := time.Now()
	s, err := windows.List(ctx)
	if err != nil {
		return Report{}, err
	}
	in := Input{
		Raw:       s.Windows,
		RawTotal:  len(s.Windows),
		Notes:     s.Notes,
		ScopeNote: scopeNote,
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
	rep := Build(in, time.Since(started).Milliseconds(), now.Format(time.RFC3339))
	hidden := HiddenList{}
	if hiddenPath != "" {
		if h, herr := LoadHidden(hiddenPath); herr == nil {
			hidden = h
		}
	}
	opt := AnnotateOpts{Hidden: hidden.Set(), HiddenItems: hidden.Items, AxTrusted: AxTrusted()}
	if opt.AxTrusted {
		opt.Extras = listExtrasFor(rep)
	}
	Annotate(&rep, opt)
	return rep, nil
}

// listExtrasFor 在已经放行时才问辅助功能，不弹窗。一家只问一次。
func listExtrasFor(rep Report) map[int][]Extra {
	out := map[int][]Extra{}
	for _, it := range rep.Items {
		if it.Shape != ShapeIcon || it.Pid <= 0 {
			continue
		}
		if _, seen := out[it.Pid]; seen {
			continue
		}
		xs, err := ListExtras(it.Pid)
		if err != nil {
			out[it.Pid] = []Extra{}
			continue
		}
		out[it.Pid] = xs
	}
	return out
}

func trim(s string) string {
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}
