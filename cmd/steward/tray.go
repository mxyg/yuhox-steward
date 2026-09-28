package main

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/tray"
)

// 菜单栏 / 托盘那一格的出口：只读，一格都不动。
//
// 这一路便宜（本机实测 82ms：CGWindowList 那一趟 + 一次 ps）。
// "能不能动手"由核心带出来（manageable / manageNote），出口这里只照抄 ——
// 命令行要是自己判一句"macOS 没法收起图标"，那同一句话就有了第二个出处。
func (c *core) trayCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := tray.Audit(ctx, execx.Real{}, time.Now())
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		fmt.Printf("== 格子（从右往左，跟屏幕上看到的样子同序）==\n")
		for _, it := range rep.Items {
			tail := ""
			if it.Shape != tray.ShapeIcon {
				tail = " ← " + string(it.Shape)
			}
			fmt.Printf("  x=%-5d %-4d×%-3d %-22s %s%s\n",
				it.Bounds.X, it.Bounds.W, it.Bounds.H, it.Owner, it.Kind, tail)
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("少了一处：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("tray 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}
