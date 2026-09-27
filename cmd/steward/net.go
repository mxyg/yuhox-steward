package main

import (
	"context"
	"fmt"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/junk"
	"github.com/yuhox/steward/internal/netaudit"
)

// E 组「网络」的出口。
//
// 四路各走各的：连接表（lsof）、端口占用（同一份 lsof）、DNS 与代理（scutil/networksetup）、
// 谁在真正用带宽（nettop）。任何一路读不到只让它自己带一句话出场，
// 不许把别的路已经读到的东西一起抹掉——那等于把「这台机器连着什么」藏起来。

type netReport struct {
	Conns netaudit.ConnTable  `json:"conns"`
	Ports netaudit.PortReport `json:"ports"`
	Dns   netaudit.DNSReport  `json:"dns"`
	Talk  []netaudit.PerProc  `json:"talk"`
	// talkRan 和 C 页那个 dupRan 一个道理：nettop 没跑成时 talk 是空的，
	// 而空数组会被界面读成「这台机器上没有应用在走流量」。
	TalkRan bool `json:"talkRan"`
	// talkNote 是这一路数字的口径，不是故障。它单独一格：塞进 errors 的话，
	// 界面会把它印成一句橙色告警，客户以为这一路出了问题 —— 而它其实读到了。
	TalkNote string             `json:"talkNote"`
	Agg      netaudit.Aggregate `json:"agg"`
	Errors   []string           `json:"errors"`
	Line     string             `json:"line"`
	TookMs   int64              `json:"tookMs"`
}

func (c *core) netCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := c.netScan(ctx, intFlag(argv, "--budget", 20))
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, r := range rep.Conns.Rows {
			fmt.Printf("%-6s %-9s pid=%-7d %-22s %s\n", r.Proto, truncate(r.Command, 9), r.Pid, r.Remote, r.State)
		}
		for _, l := range rep.Ports.Listeners {
			fmt.Printf("LISTEN %-6d %-6s %v%s\n", l.Port, l.Proto, l.Pids, conflictMark(l))
		}
		return nil
	default:
		return fmt.Errorf("net 不认这个子命令：%s（可用：status）", subArg(argv))
	}
}

func conflictMark(l netaudit.Listen) string {
	if l.Conflict {
		return "  ← 多个进程抢同一端口：" + l.Note
	}
	return ""
}

// truncate 只砍显示用的 COMMAND 列：lsof 自己就把命令截到 9 个字符，
// 这里再砍是因为有的行是别的工具补的长名字。砍了要看得出来（…），不许静默。
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (c *core) netScan(ctx context.Context, budgetSec int) (*netReport, error) {
	start := time.Now()
	r := execx.Real{}
	rep := &netReport{Talk: []netaudit.PerProc{}}

	conns, cerr := netaudit.Connections(ctx, r)
	rep.Conns = conns
	if cerr != nil {
		rep.Errors = append(rep.Errors, "连接表："+cerr.Error())
	}
	ports, perr := netaudit.Ports(ctx, r)
	rep.Ports = ports
	if perr != nil {
		rep.Errors = append(rep.Errors, "端口占用："+perr.Error())
	}
	dns, derr := netaudit.Network(ctx, r, c.home)
	rep.Dns = dns
	if derr != nil {
		rep.Errors = append(rep.Errors, "DNS 与代理："+derr.Error())
	}
	// 这个数是**时限**不是采样窗口：nettop -L 1 出一趟就自己退了，
	// 到点没退才按读不到处理（见 netaudit.PerProcess 里那句"没跑完"）。
	talk, note, terr := netaudit.PerProcess(ctx, r, time.Duration(budgetSec)*time.Second)
	rep.TalkRan = terr == nil
	if terr != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf(
			"谁在走流量这一路没跑成（%s）—— 空列表是「没读到」，不是「没有应用在传数据」", terr))
		rep.Talk = []netaudit.PerProc{}
	} else {
		rep.Talk = talk
		if rep.Talk == nil {
			rep.Talk = []netaudit.PerProc{}
		}
		rep.TalkNote = note
	}
	agg, aerr := netaudit.AggregateThroughput(ctx, r)
	rep.Agg = agg
	if aerr != nil {
		rep.Errors = append(rep.Errors, "网卡累计字节读不到："+aerr.Error())
	}
	rep.Line = netLine(rep, budgetSec)
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

func netLine(rep *netReport, budgetSec int) string {
	line := fmt.Sprintf("连接 %d 条", len(rep.Conns.Rows))
	if rep.Conns.Skipped > 0 {
		line += fmt.Sprintf("（另有 %d 行是别人的进程，没权限看，没算进来）", rep.Conns.Skipped)
	}
	line += fmt.Sprintf("；监听端口 %d 个，其中 %d 个有争用", len(rep.Ports.Listeners), rep.Ports.Conflicts)
	line += fmt.Sprintf("；DNS %d 个解析器", rep.Dns.Resolvers)
	if rep.TalkRan {
		line += fmt.Sprintf("；nettop 这一趟采样里在走流量的进程 %d 个（它给的是各进程自己的累计字节，不是这一秒的速率）", len(rep.Talk))
	} else {
		line += "；谁在走流量这一路没读到"
	}
	if rep.Agg.In+rep.Agg.Out > 0 {
		line += fmt.Sprintf("；网卡累计 收 %s / 发 %s", junk.HumanBytes(rep.Agg.In), junk.HumanBytes(rep.Agg.Out))
	}
	return line
}
