package main

import (
	"context"
	"fmt"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/hardware"
)

// I 组「硬件与外设」的出口：只读审计，一条系统状态都不写。
//
// 这一趟比别的路贵（system_profiler 一次问七类，pmset -g log 本机实测 10~11 秒），
// 所以界面只在人按下"现在查一次"时才调它；塌了哪一块由 Report.Errors 与 Fact.Note 各自说，
// 出口这里不替它们合并成一句"读不到"。

func (c *core) hwCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := hardware.Audit(ctx, execx.Real{}, c.home)
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, g := range []struct {
			title string
			facts []hardware.Fact
		}{
			{"机器", rep.System}, {"电源", rep.Power}, {"盘", rep.Disks},
			{"唤醒", rep.Wakes}, {"外设", rep.Periphs},
		} {
			fmt.Printf("== %s ==\n", g.title)
			for _, f := range g.facts {
				if !f.Measured {
					fmt.Printf("  %-22s %s\n", f.Label, f.Note)
					continue
				}
				fmt.Printf("  %-22s %s（来源 %s）\n", f.Label, f.Value, f.Source)
			}
		}
		for _, e := range rep.Errors {
			fmt.Println("少了一处：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("hw 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}
