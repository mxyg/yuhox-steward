//go:build darwin

package netaudit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/junk"
	"github.com/yuhox/steward/internal/stats"
)

// privilegeCaveat 是本包最容易被忽略的一条真话：macOS 上非 root 的 lsof 只列得出发给
// 当前用户的 socket。本机实测（uid=501/tester）`lsof -nP -i` 的 231 行 USER 全是 tester，
// 一条 root 进程都没有。所以"这张表里没有 sshd"不是"sshd 没开连接"，是我们看不见。
// 提权之后这一句会自动变成"以 root 身份读"，措辞不用改。
func privilegeCaveat() string {
	if uid := os.Getuid(); uid == 0 {
		return "本轮以 root 身份读，所有用户的连接都在表里"
	}
	return fmt.Sprintf("本轮以当前用户身份读（uid=%d），root 与其他用户的连接/端口不在这张表里——要看得全就提权", os.Getuid())
}

// Connections 出「谁连到哪」那张表。
//
// 首选 lsof（有 pid/用户），lsof 那一路交不出表时退回 netstat -an（没有 pid/用户，
// 但照样能看到端口与状态），两路都空才返回 error。**绝不返回空表**：
// 空表在界面上就是"没有进程在用网络"这句假话。
func Connections(ctx context.Context, r execx.Runner) (ConnTable, error) {
	t := ConnTable{Source: CmdLsof + " -nP -i +c 0", Errors: []string{}}
	if r == nil {
		return t, errors.New("没有可用的命令执行器，连接表这一路压根没跑")
	}
	if err := ctx.Err(); err != nil {
		return t, err
	}
	// +c 0：本机实测 lsof 默认把 COMMAND 截到 9 个字符（identitys、ControlCe），
	// 客户看着就是两个不认识的单词。加了这个参数才给全名，列形状不变（空白被 lsof 自己转义成 \x20）。
	out, stderr, runErr := r.Run(ctx, CmdLsof, "-nP", "-i", "+c", "0")
	rows, skipped, perr := ParseLsofConns(out)
	if perr == nil {
		if runErr != nil {
			t.Errors = append(t.Errors, fmt.Sprintf(
				"lsof 进程返回了错误（%v，stderr：%s），但表解出了 %d 条 —— 表看着短就先怀疑这一路",
				runErr, firstLine(stderr), len(rows)))
		}
		if skipped > 0 {
			t.Errors = append(t.Errors, fmt.Sprintf(
				"lsof 输出里有 %d 行形状不认识，没进表（见 skipped）——它们不是「没有连接」，是我们解不出那一行", skipped))
		}
		t.Errors = append(t.Errors, privilegeCaveat())
		t.Rows, t.Skipped = rows, skipped
		t.Line = connLine(t.Source, rows, skipped)
		return t, nil
	}

	// lsof 没解出东西：记下它到底怎么个不行法，再走退路。
	if runErr != nil {
		t.Errors = append(t.Errors, fmt.Sprintf("lsof 跑失败了（%v / stderr：%s）", runErr, firstLine(stderr)))
	} else {
		t.Errors = append(t.Errors, fmt.Sprintf("lsof 退出码正常却交不出可解析的表：%v", perr))
	}
	out2, stderr2, runErr2 := r.Run(ctx, CmdNetstat, "-an")
	rows2, skipped2, perr2 := parseNetstatAn(out2)
	if perr2 != nil {
		return ConnTable{}, fmt.Errorf("连接表两路都读不到：lsof（%v）、netstat -an（%v / %s / 进程：%v）"+
			"—— 这一格只能写读不到，不能写「没有连接」", perr, perr2, firstLine(stderr2), runErr2)
	}
	t.Source = CmdNetstat + " -an（lsof 读不到时的退路）"
	t.Rows, t.Skipped = rows2, skipped2
	t.Errors = append(t.Errors,
		"这张表来自 netstat -an：它压根没有 pid 与用户两列，所以 User/Command 是空的、Pid 是 0 —— 那是来源的缺失，不是「没人连网」",
		privilegeCaveat())
	if skipped2 > 0 {
		t.Errors = append(t.Errors, fmt.Sprintf("netstat -an 里有 %d 行认不出（已计入 skipped）", skipped2))
	}
	t.Line = fmt.Sprintf("连接表：lsof 那一路读不到，改用 netstat -an 读到 %d 条互联网连接（入/出地址与状态，没有 pid 与用户）；%s",
		len(rows2), privilegeCaveat())
	return t, nil
}

// connLine 是界面原样印的那一句：读了什么、没读到什么，一次说完。
func connLine(source string, rows []Conn, skipped int) string {
	var tcp, udp, established int
	users := map[string]bool{}
	procs := map[int]bool{}
	for _, c := range rows {
		switch {
		case strings.HasPrefix(c.Proto, "tcp"):
			tcp++
		case strings.HasPrefix(c.Proto, "udp"):
			udp++
		}
		if c.State == "ESTABLISHED" {
			established++
		}
		if c.User != "" {
			users[c.User] = true
		}
		if c.Pid > 0 {
			procs[c.Pid] = true
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "连接表：%s 读到 %d 条（TCP %d / UDP %d，其中已建立 %d 条），来自 %d 个进程、%d 个用户",
		source, len(rows), tcp, udp, established, len(procs), len(users))
	if skipped > 0 {
		fmt.Fprintf(&sb, "；%d 行形状不认识没计入（见 skipped）", skipped)
	}
	sb.WriteString("；" + privilegeCaveat() + "。")
	return sb.String()
}

// Ports 出端口占用与冲突诊断。命令本身不提权也能列出当前用户的监听端口，
// 但"这台机器上一个端口都没有"这种结论必须由回读支持：解不出行就返回 error。
func Ports(ctx context.Context, r execx.Runner) (PortReport, error) {
	rep := PortReport{Errors: []string{}}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器，端口这一路压根没跑")
	}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	out, stderr, runErr := r.Run(ctx, CmdLsof, "-nP", "-iTCP", "-sTCP:LISTEN", "+c", "0")
	ls, perr := ParseLsofListen(out)
	if perr != nil {
		if runErr != nil {
			return PortReport{}, fmt.Errorf("端口读不到：lsof 跑失败（%v / stderr：%s），输出也解不出（%v）",
				runErr, firstLine(stderr), perr)
		}
		return PortReport{}, perr
	}
	if runErr != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf(
			"lsof 进程返回了错误（%v，stderr：%s），但端口表解出了 %d 条", runErr, firstLine(stderr), len(ls)))
	}
	conflicts := 0
	var conflictPorts []string
	for _, l := range ls {
		if l.Conflict {
			conflicts++
			conflictPorts = append(conflictPorts, fmt.Sprintf("%d（pid %s）", l.Port, joinInts(l.Pids, "、")))
		}
	}
	rep.Listeners, rep.Conflicts = ls, conflicts
	// 冲突数为 0 是我们读出来的结论，不是没读；但可见性那一半必须一起说，否则"0 个冲突"
	// 会被读成"整台机器没有端口打架"，而实际只看了当前用户。
	var sb strings.Builder
	fmt.Fprintf(&sb, "端口体检：%s 读到 %d 个 TCP 监听端口，其中 %d 个端口上有两个以上不同进程",
		CmdLsof+" -nP -iTCP -sTCP:LISTEN +c 0", len(ls), conflicts)
	if conflicts > 0 {
		fmt.Fprintf(&sb, "（冲突端口：%s）", strings.Join(conflictPorts, "、"))
	}
	sb.WriteString("；" + privilegeCaveat() + "。")
	rep.Line = sb.String()
	if conflicts == 0 {
		rep.Errors = append(rep.Errors, privilegeCaveat())
	}
	return rep, nil
}

// nettop 两种列选择写法的实测结论（macOS 15.6，见 parse_nettop.go 与本文件注释）：
//
//	-k time,interface,bytes_in,bytes_out → 退 0，但把我们点名的四列**排除**掉了（man：-k Exclude columns）
//	-J time,interface,bytes_in,bytes_out → 正常给出四列，实测 apsd 60637/49887、mDNSResponder 104929604/30898808
const (
	nettopWithinDefault = 8 * time.Second
	// nettopArgsExclude 是能力矩阵里点名的那条；保留它不是因为它好用，而是因为
	// 「命令退 0 却把要的列删了」这台机器的行为必须被代码路径与测试钉住，不能靠记忆。
	nettopArgsExclude = "-k"
	nettopArgsInclude = "-J"
)

var nettopFields = "time,interface,bytes_in,bytes_out"

// PerProcess 出每进程流量。note 是给人看的口径说明（累计字节、不是速率、接口列空），
// 界面上必须跟数字一起印，否则 104 MB 会被读成"这一秒 104 MB"。
//
// 两路都拿不到列时返回 error，并在里面附上我们真能看到的半截（每进程连接数）。
// 空列表 + nil error 是不许存在的形状：那等于说"没有进程在用网络"。
func PerProcess(ctx context.Context, r execx.Runner, within time.Duration) ([]PerProc, string, error) {
	if r == nil {
		return nil, "", errors.New("没有可用的命令执行器，每进程流量这一路压根没跑")
	}
	if within <= 0 {
		within = nettopWithinDefault
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	cctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()

	out1, stderr1, err1 := r.Run(cctx, CmdNettop, "-P", "-L", "1", "-x", nettopArgsExclude, nettopFields)
	rows1, skipped1, perr1 := parseNettop(out1)
	if perr1 == nil && len(rows1) > 0 {
		return rows1, perProcNote(skipped1, nettopArgsExclude), nil
	}

	out2, stderr2, err2 := r.Run(cctx, CmdNettop, "-P", "-L", "1", "-x", nettopArgsInclude, nettopFields)
	rows2, skipped2, perr2 := parseNettop(out2)
	if perr2 == nil && len(rows2) > 0 {
		// 走到这里说明 -k 那一路没给出字节列：本机实测这台 macOS 的 `-k` 是「排除列」
		// 不是「只留这几列」，点名的四列被它自己删掉了、命令却退 0 —— 退 0 不算读到，
		// 所以我们按行能不能解析决定用哪一路。取到数了，就不给客户念这段过程：
		// 「取数」那一行印的是 -J，工程上一眼能看出走的哪条通道。
		return rows2, perProcNote(skipped2, nettopArgsInclude), nil
	}

	// 两路都不行：这是真发现，不是"没有进程在用网络"。
	e1, e2 := "", ""
	if perr1 != nil {
		e1 = perr1.Error()
	}
	if perr2 != nil {
		e2 = perr2.Error()
	}
	why := "nettop 两路都没交出可解析的字节列"
	if cctx.Err() != nil {
		why = fmt.Sprintf("nettop 在 %s 的窗口内没跑完（-k：%v / %s；-J：%v / %s；上下文：%v）",
			within, err1, firstLine(stderr1), err2, firstLine(stderr2), cctx.Err())
	} else if e1 == e2 {
		why += "：" + e1 // 两路同样失败时只说一遍：这句是要给客户读的，不是日志
	} else {
		why += fmt.Sprintf("（-k：%s；-J：%s）", e1, e2)
		if err2 != nil && strings.TrimSpace(out2) == "" {
			why += fmt.Sprintf("；-J 那一路进程返回 %v，stderr：%s", err2, firstLine(stderr2))
		}
	}
	fallback := connCountFallback(ctx, r)
	return nil, "", fmt.Errorf("每进程流量读不到：%s —— 这个要提权或系统给不了。"+
		"我们能看到的半截是每进程连接数：%s", why, fallback)
}

func perProcNote(skipped int, usedFlag string) string {
	b := strings.Builder{}
	fmt.Fprintf(&b, "口径：这一列是各进程自建立连接以来的累计字节，不是每秒速率；"+
		"它按进程汇总，实测给不出网卡那一列，所以分不清某个进程走的是哪块网卡。"+
		"要看这台机器现在多少 KB/s，看上面「网卡累计」那一格和台面那条折线。")
	fmt.Fprintf(&b, "取数：nettop %s %s。", usedFlag, nettopFields)
	if skipped > 0 {
		fmt.Fprintf(&b, "另有 %d 行没解出来，没进表。", skipped)
	}
	return b.String()
}

// connCountFallback 是 nettop 塌掉时"我们能看到的那半截"：lsof 的每进程连接数。
// 它不是流量，但它是同一次读里唯一还能落地的进程级事实，所以必须一起交出去。
func connCountFallback(ctx context.Context, r execx.Runner) string {
	out, _, err := r.Run(ctx, CmdLsof, "-nP", "-i", "+c", "0")
	rows, _, perr := ParseLsofConns(out)
	if perr != nil {
		return fmt.Sprintf("每进程连接数也读不到（lsof：%v；进程：%v）——两半都是空的，这一整格只能写读不到", perr, err)
	}
	type c struct {
		name string
		pid  int
		n    int
	}
	by := map[int]*c{}
	for _, row := range rows {
		e := by[row.Pid]
		if e == nil {
			e = &c{name: row.Command, pid: row.Pid}
			by[row.Pid] = e
		}
		e.n++
	}
	list := make([]c, 0, len(by))
	for _, e := range by {
		list = append(list, *e)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].n != list[j].n {
			return list[i].n > list[j].n
		}
		return list[i].pid < list[j].pid
	})
	if len(list) > 6 {
		list = list[:6]
	}
	parts := make([]string, 0, len(list))
	for _, e := range list {
		parts = append(parts, fmt.Sprintf("%s(pid %d) %d 条", e.name, e.pid, e.n))
	}
	return fmt.Sprintf("%d 个进程共 %d 条连接，最多的是：%s；%s",
		len(by), len(rows), strings.Join(parts, "、"), privilegeCaveat())
}

// AggregateThroughput 把网卡累计收发一起给出，**全部转手 internal/stats 的解析与选口函数**
// （ParseNetIBN / DefaultIfaces / NetIfaces / SumNet），一行都不重新实现。
// 它存在的唯一理由：E 组的界面上既要"哪个进程在用网络"也要"这台机器一共收发了多少"，
// 两边必须出自同一份 netstat 输出、同一个口径。这里只有累计值，没有速率——
// 速率需要两个采样点，那是 stats.Collector 的事，不在这里假装算得出。
func AggregateThroughput(ctx context.Context, r execx.Runner) (Aggregate, error) {
	a := Aggregate{}
	if r == nil {
		return a, errors.New("没有可用的命令执行器，网卡计数这一路压根没跑")
	}
	outIB, stderrIB, errIB := r.Run(ctx, CmdNetstat, "-ibn")
	counters, err := stats.ParseNetIBN(outIB)
	if err != nil {
		return a, fmt.Errorf("网卡计数器读不到（netstat -ibn：%v；进程：%v / stderr：%s）", err, errIB, firstLine(stderrIB))
	}
	outRN, _, errRN := r.Run(ctx, CmdNetstat, "-rn")
	if errRN != nil && strings.TrimSpace(outRN) == "" {
		return a, fmt.Errorf("默认路由读不到（netstat -rn：%v）", errRN)
	}
	ifaces := stats.NetIfaces(counters, stats.DefaultIfaces(outRN))
	pair, err := stats.SumNet(counters, ifaces)
	if err != nil {
		return a, fmt.Errorf("网卡累计收发算不出（%v）", err)
	}
	a.Ifaces, a.In, a.Out = ifaces, pair.In, pair.Out
	// 这一句是要印给客户看的，所以只说"哪几块网卡、什么口径"，不说我们内部哪个包算的。
	// 取数那一条命令仍然带上：它是可核对的出处（口径对不上时，人得能顺着这句话查到命令）。
	// 挑卡的规则（排除 lo0、默认路由落在隧道时退回有动静的物理口）写在 stats.SumNet 的注释里。
	a.Line = fmt.Sprintf("网卡累计收发（%s，取自 netstat -ib）：入 %s / 出 %s。"+
		"这是这台机器自开机以来的累计，不是现在的速率；现在多少 KB/s 看主窗口那条折线。",
		strings.Join(ifaces, ","), junk.HumanBytes(pair.In), junk.HumanBytes(pair.Out))
	return a, nil
}
