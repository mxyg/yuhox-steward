package main

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/windows"
)

// H 格「桌面与窗口」的出口：只读一趟窗口清单，什么都不写。
//
// 这一路便宜（本机实测 60ms 量级）但**要看权限档**：没给屏幕录制权限时报得出"是哪家的窗"、
// 报不出"窗里开着什么"。那句话由核心自己带在 Items 里，出口这里不替它圆场。

func (c *core) windowsCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := windows.Audit(ctx, time.Now())
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, it := range rep.Items {
			fmt.Printf("  %-4s %-14s %s\n", statusWord(it.Status), it.Title, it.Value)
			fmt.Printf("       出处 %s\n", it.Source)
			if it.Fix != "" {
				fmt.Printf("       怎么说 %s\n", it.Fix)
			}
		}
		if len(rep.Displays) > 0 {
			fmt.Println("== 屏 ==")
			for _, d := range rep.Displays {
				fmt.Printf("  %s\n", d.Name)
			}
		}
		if len(rep.Apps) > 0 {
			fmt.Println("== 窗最多的几家 ==")
			for i, a := range rep.Apps {
				if i >= 8 {
					// 不说「一家一扇」：剩下那些家各有几扇，这一处没数过；
					// 括号里填一个想当然的数就是给人看的一句假话。
					fmt.Printf("  …另外 %d 家没列\n", len(rep.Apps)-i)
					break
				}
				tail := ""
				if a.Offscreen > 0 || a.Ghost > 0 {
					tail = fmt.Sprintf("，屏外 %d 扇 / 画不出 %d 扇", a.Offscreen, a.Ghost)
				}
				fmt.Printf("  %-22s %d 扇（进程 %v）%s\n", a.Owner, a.Windows, a.Pids, tail)
			}
		}
		if bad := badWindows(rep.Windows); len(bad) > 0 {
			fmt.Println("== 有毛病的窗 ==")
			for _, w := range bad {
				why := "在屏外"
				if w.Ghost {
					why = "画不出东西"
				}
				fmt.Printf("  %-20s %-10s %d,%d %d×%d alpha %.2f %s\n", w.Owner, why,
					w.Bounds.X, w.Bounds.Y, w.Bounds.W, w.Bounds.H, w.Alpha, w.Title)
			}
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("少了一处：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("windows 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}

// badWindows 只挑真被判出毛病的窗（屏外或画不出来），顺序沿用核心那份清单：
// 出口这里不重排、不重判，免得CLI 与界面数出两样东西。
func badWindows(ws []windows.Window) []windows.Window {
	out := []windows.Window{}
	for _, w := range ws {
		if w.Offscreen || w.Ghost {
			out = append(out, w)
		}
	}
	return out
}
