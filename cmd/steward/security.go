package main

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/security"
)

// J 组「安全」的出口：一趟只读盘点，一条系统状态都不写。
//
// 为什么单成一趟而不并进 check：check 的七条判据讲究"便宜、随时能跑"，
// 而这一趟里签名那一路一家一次最坏十几秒，苹果那本常驻账更要一次系统授权
//（见 internal/security/btmcache.go 那段实测）—— 混进心跳等于让体检每两秒
// 替这些贵东西付一次钱。界面只在人按下这一页时调它。
//
// 单路塌了不进 Errors：那一句已经在塌掉的那格 Value 里说清了，出口再合并一句
// 界面就会数出两个"读不到"。Errors 只装"这一趟整体少了哪一路采集"。

func (c *core) securityCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		// --refresh 是那一颗"重新读苹果那本账"的按钮：它会弹一次系统授权，
		// 要用户点允许。不点这一路就不回来（我们掐掉客户端也带不走那层弹窗），
		// 所以这句在帮助文本里就得写清，不能让人以为按下去只是等一下。
		rep, err := security.Scan(ctx, execx.Real{}, time.Now(),
			c.paths.SecurityBTM, hasFlag(argv, "--refresh"))
		if err != nil {
			// 只有"这个平台压根没有判据"才走到这里；单路塌了不报错。
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, it := range rep.Items {
			fmt.Printf("  %-4s %-24s %s\n", statusWord(it.Status), it.Title, it.Value)
			fmt.Printf("       出处 %s\n", it.Source)
			if it.Fix != "" {
				// 组号只有 B 组那一条给（"想知道某个口是谁在听"）。空的时候印一对
				// 括号进去，屏幕上就是一句「（ 组）」这种半截话。
				if it.Group != "" {
					fmt.Printf("       去哪儿修 %s（%s 组）\n", it.Fix, it.Group)
				} else {
					fmt.Printf("       去哪儿修 %s\n", it.Fix)
				}
			}
		}
		// 签名那一路查了几家、还有几家没查：这两个数只在采集层知道，
		// 不印出来，命令行上的人就只能猜"这一格是不是把这台机器查完了"。
		if rep.SigChecked > 0 || rep.SigSkipped > 0 {
			fmt.Printf("签名那一格：查了 %d 家，预算外用掉 %d 家\n", rep.SigChecked, rep.SigSkipped)
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("这一趟少了一路：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("security 不认这个子命令：%s（可用：status；另有 --json 与 --refresh 两个开关）",
			subArg(argv))
	}
}
