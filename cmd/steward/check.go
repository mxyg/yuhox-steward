package main

import (
	"context"
	"fmt"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/healthcheck"
	"github.com/yuhox/steward/internal/procs"
)

// F 组「体检与修复」的出口：一趟只读判据，什么都不写。
//
// 台账打不开时不报错退出，而是把 nil 递下去：那只会让"残留"那一条自己说读不到，
// 剩下六条照样有下场。整趟塌成一句"体检失败"是最糟的用法——
// "六条读不到、一条要紧"恰恰是最需要被看见的那种结果。

func (c *core) checkCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "run", "scan":
		reg, err := procs.OpenRegistry(c.paths.Procs)
		if err != nil {
			reg = nil
		}
		rep := healthcheck.Audit(ctx, execx.Real{}, healthcheck.Deps{
			Home: c.home, UID: c.uid, Reg: reg, Samples: c.samples,
		})
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, it := range rep.Items {
			fmt.Printf("  %-4s %-10s %s\n", statusWord(it.Status), it.Title, it.Value)
			fmt.Printf("       出处 %s\n", it.Source)
			if it.Fix != "" {
				fmt.Printf("       去哪儿修 %s（%s 组）\n", it.Fix, it.Group)
			}
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("这一趟少了一路：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("check 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}

// statusWord 只翻状态这一格，不翻判据：界面与命令行念的是同一套三态。
func statusWord(s string) string {
	switch s {
	case healthcheck.StatusOK:
		return "没事"
	case healthcheck.StatusWarn:
		return "要紧"
	default:
		return "读不到"
	}
}
