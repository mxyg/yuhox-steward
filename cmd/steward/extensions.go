package main

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/extensions"
)

// 「扩展中心」的出口：浏览器扩展只读盘点一趟，一条设置都不写。
//
// 与 security 那一趟分开单跑，理由同源：它讲究便宜随手（扩展目录几个
// manifest.json，毫秒到秒级），安全页那趟背着签名与系统授权两件贵东西。
// 界面进扩展页才调它，不混进别的路。
//
// 单家浏览器塌了不进 Errors：那一句已经在这一家的 Note / 条目的 Enabled 里
// 说清了。Errors 只装「这一趟整体少了哪一路采集」。

func (c *core) extensionsCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := extensions.Scan(ctx, time.Now())
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, b := range rep.Browsers {
			fmt.Printf("  %-10s %s\n", b.Browser, b.Note)
		}
		fmt.Println()
		for _, it := range rep.Items {
			broad := ""
			if it.BroadHosts {
				broad = "·全站读写"
			}
			if it.NativeMsg {
				broad += "·原生通信"
			}
			fmt.Printf("  %-10s %-28s v%-10s %s%s\n", it.Browser, it.Name, it.Version, it.Enabled, broad)
			fmt.Printf("       出处 %s\n", it.Where)
			if len(it.Hosts) > 0 {
				fmt.Printf("       主机权限 %v\n", it.Hosts)
			}
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("这一趟少了一路：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("extensions 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}
