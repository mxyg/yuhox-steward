package main

import (
	"context"
	"fmt"

	"github.com/yuhox/steward/internal/caps"
	"github.com/yuhox/steward/internal/execx"
)

// 「不同系统、不同界面与功能」的出口（老板 2026-11-26 定的原则）。
// 核心按运行平台如实报出能力档位，任何一端的界面吃这一份来决定摆什么：
// 未做的不摆动手控件，平台做不到的照实说 —— 界面不许硬编码平台假设。
// 选哪张组表也归 caps 包管：这里的代码一个 GOOS 判断都不写。
func (c *core) capsCmd(ctx context.Context, argv []string) error {
	p := caps.Detect(ctx, execx.Real{})
	rep := caps.Build(p, caps.Groups())
	if hasFlag(argv, "--json") {
		return outJSON(rep)
	}
	fmt.Println(rep.Line)
	fmt.Println("== 各组档位 ==")
	for _, g := range rep.Groups {
		line := fmt.Sprintf("  %-2s %-14s %s", g.Code, g.Name, g.Level)
		if g.Note != "" {
			line += "（" + g.Note + "）"
		}
		fmt.Println(line)
	}
	return nil
}
