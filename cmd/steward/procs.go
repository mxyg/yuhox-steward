package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/procs"
)

// B 组「进程与启动项」里进程那一半的出口。
//
// 为什么 procs 单成一趟而不是并进 status：status 每两秒就被界面读一次，
// 而 `ps -axww` 全表加归组是另一量级的开销 —— 把它塞进心跳等于让守护面板
// 替「谁在烧」这张表持续付钱（口径与 stats 那一批相同：贵的读只在要时跑）。

// appView 给归组结果补一句「为什么按不动」。
// 界面自己不编理由（上一批的教训：按钮灰着却不说话，人只会当成这个功能没做）；
// 话从 procs.Protected/IsCritical 那张代码里的白名单出，才压得住「用户能不能关掉保护」这个问题。
type appView struct {
	procs.App
	GuardNote string `json:"guardNote"`
	// primaryPid 是这一组里"退出它就等于退出这个应用"的那一个：证据是它的父进程不在这组里。
	// 0 表示判不出来（一组里好几个这样的、或一个都没有 —— helper 互相收养的情况真存在），
	// 判不出来时界面那颗按钮不许亮，理由写在 primaryNote 里给人看。
	// 为什么要核心来判而不是界面拿 pids.first：归组按名字、pids 的顺序是 ps 给的行序，
	// 拿行序第一个当"主进程"等于把一个 helper 的死亡说成是整个应用退了。
	PrimaryPid  int    `json:"primaryPid"`
	PrimaryNote string `json:"primaryNote"`
}

// residualView 给残留条目补一个名字：核心那侧只认 pid，界面上要让人看懂是哪家的进程。
type residualView struct {
	procs.Residual
	Name string `json:"name"`
}

type procsReport struct {
	Apps     []appView      `json:"apps"`
	Procs    []procs.Proc   `json:"procs"`
	Residual []residualView `json:"residual"`
	Errors   []string       `json:"errors"`
	// 内存压力拆成三个字段：读数、口径、以及读不到时的原话。
	// 只给一个数的话，"0%" 会被读成"内存紧张"，而真相可能是"这一路根本没读到"。
	PressureFreePct int    `json:"pressureFreePct"`
	PressureNote    string `json:"pressureNote"`
	PressureErr     string `json:"pressureErr"`
	CountLine       string `json:"countLine"`
	TookMs          int64  `json:"tookMs"`
}

func (c *core) procsCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "kill":
		return c.procsKill(ctx, argv)
	case "", "status", "list", "scan":
		rep, err := c.procsScan(ctx)
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		// 不带 --json 时给人看的是扁表：命令行上没人要 700 行 JSON。
		fmt.Println(rep.CountLine)
		fmt.Print(procsTreeText(rep.Procs))
		return nil
	default:
		return fmt.Errorf("procs 不认这个子命令：%s（可用：status / kill）", subArg(argv))
	}
}

// procsScan 跑一趟全表采集：读、归组、找残留、量内存压力，四路各论各的。
// 任何一路读不到只写进 Errors，不把整页塌成"什么都没跑"。
func (c *core) procsScan(ctx context.Context) (*procsReport, error) {
	start := time.Now()
	r := execx.Real{}
	snap, err := procs.Scan(ctx, r)
	if err != nil {
		return nil, err
	}
	reg, err := procs.OpenRegistry(c.paths.Procs)
	if err != nil {
		// 登记处开不了不等于进程表读不到：这一趟照样出表，只是"残留"那一栏
		// 只能给出孤儿，registered 那一路必须显形为读不到。
		snap.Errors = append(snap.Errors, "登记处打不开，残留那一栏只能报孤儿："+err.Error())
		reg = nil
	}
	outs := procs.GroupByApp(snap.Procs)
	apps := make([]appView, 0, len(outs))
	for _, a := range outs {
		v := appView{App: a}
		if a.Critical {
			v.GuardNote = fmt.Sprintf(
				"%s 落在系统关键进程白名单里（那张表写死在代码里，用户配置清不掉、界面也灰不掉它），这一组 %d 个进程一律不许我们动手",
				a.Name, a.Count)
		}
		v.PrimaryPid, v.PrimaryNote = primaryOf(snap.Procs, a.Pids)
		apps = append(apps, v)
	}
	res := procs.DetectResiduals(snap, reg)
	// 空数组不是 null：界面把 null 读成"这一路没答话"，而"没有残留"是一句答了的话。
	rvs := make([]residualView, 0, len(res))
	for _, x := range res {
		rvs = append(rvs, residualView{Residual: x, Name: residualName(snap, x.Pid)})
	}
	pct, note, perr := procs.MemoryPressure(ctx, r)
	if perr != nil {
		pct = -1 // 界面对 -1 的说法是"读不到"，绝不印成 0
		note = ""
	}
	criticalCount := 0
	for _, a := range apps {
		if a.Critical {
			criticalCount++
		}
	}
	line := fmt.Sprintf("进程 %d 条、归成 %d 组，其中 %d 组在白名单里不许动；残留 %d 条（能回收 %d 条）",
		len(snap.Procs), len(apps), criticalCount, len(rvs), countReclaimable(rvs))
	if perr != nil {
		line += "；内存压力读不到"
	} else {
		line += fmt.Sprintf("；内存剩余口径 %d%%", pct)
	}
	if snap.Errors == nil {
		snap.Errors = []string{} // 空数组与 null 在界面侧不是一回事：null 是"这一路没答话"
	}
	return &procsReport{
		Apps:            apps,
		Procs:           snap.Procs,
		Residual:        rvs,
		Errors:          snap.Errors,
		PressureFreePct: pct,
		PressureNote:    note,
		PressureErr:     errText(perr),
		CountLine:       line,
		TookMs:          time.Since(start).Milliseconds(),
	}, nil
}

// primaryOf 在一组同名 pid 里找"退出它就等于退出这个应用"的那一个。
// 判据只用这一趟实测到的父子关系：组里那些父也在这组里的（被同组收养的 helper）不算，
// 剩下的就是挂在组外的根。恰好一个才给号；
// 零个（整组互相收养，环）或多个（同一个应用名下的几个独立根，比如分开起的两个实例，
// 也包括表里读不到父、父只能按"组外"处理的那类）都返回 0 加一句原因 ——
// 这时候界面上的按钮会灰掉，因为选哪个都是我们替用户猜。
func primaryOf(all []procs.Proc, group []int) (int, string) {
	inGroup := make(map[int]bool, len(group))
	for _, pid := range group {
		inGroup[pid] = true
	}
	parent := make(map[int]int, len(all))
	for _, p := range all {
		parent[p.Pid] = p.Ppid
	}
	var roots []int
	for _, pid := range group {
		if !inGroup[parent[pid]] {
			roots = append(roots, pid)
		}
	}
	switch len(roots) {
	case 1:
		return roots[0], ""
	case 0:
		return 0, fmt.Sprintf("这一组 %d 个进程互相收养（读不到挂在组外的那个根），判不出哪个是主进程 —— 不动手，也不替你猜", len(group))
	default:
		sort.Ints(roots)
		return 0, fmt.Sprintf("同一个名字下有 %d 个各自独立的根（%v），不确定你要退哪一个 —— 请展开进程树按单个进程动手",
			len(roots), roots)
	}
}

func countReclaimable(rs []residualView) int {
	n := 0
	for _, r := range rs {
		if r.Reclaimable {
			n++
		}
	}
	return n
}

// residualName 只从这一趟实测的进程表里取名字：查不到就明说查不到。
// 不拿 pid 去猜"大概是某某服务" —— 猜出来的名字会让人对着一条已经换了主人的进程做决定。
func residualName(snap procs.Snapshot, pid int) string {
	for _, p := range snap.Procs {
		if p.Pid != pid {
			continue
		}
		fields := strings.Fields(p.Args)
		if len(fields) == 0 {
			return "名字读不到（这一条 args 是空的）"
		}
		n := path.Base(fields[0])
		if n == "." || n == "/" || n == "" {
			return p.Args
		}
		return n
	}
	return "名字读不到（这条已经不在刚读的表里）"
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// countOrUnknown：事后那一遍全表没读成时给"读不到"，不给 0。
// 0 在这里会被读成"进程被清干净了"，那是最贵的一种假话。
func countOrUnknown(n int, err error) any {
	if err != nil {
		return "读不到（动手后这一遍全表没读成）"
	}
	return n
}

// procsKill 处置一个 pid。成没成只认 Dispose 内部那遍 ps 回读，
// 命令的退出码不参与判断（execx 的立论：这台机器上有一批命令办砸了还退 0）。
func (c *core) procsKill(ctx context.Context, argv []string) error {
	pidArg := strings.TrimSpace(flagVal(argv, "--pid"))
	if pidArg == "" {
		return errors.New("要给 --pid；不给就不动任何进程")
	}
	pid, err := strconv.Atoi(pidArg)
	if err != nil || pid <= 0 {
		return fmt.Errorf("--pid 要是一个正整数，传进来的是 %q", pidArg)
	}
	mode := flagVal(argv, "--mode")
	if mode == "" {
		mode = "grace"
	}
	if mode != "grace" && mode != "force" {
		return fmt.Errorf("--mode 只有 grace（优雅退出）与 force（当场强杀）两档，传进来的是 %q", mode)
	}
	r := execx.Real{}
	reg, regErr := procs.OpenRegistry(c.paths.Procs)
	if regErr != nil {
		reg = nil
	}
	oc := procs.Dispose(ctx, r, reg, c.store, pid, mode)
	// 动手前后各读一次表：释放量用 Dispose 自己带回来的动手前实测值，
	// 而"现在还剩多少进程"这句要由动手之后的那一遍来说，不能说动手之前的。
	// 事后这一遍读不到就不报条数 —— "表里 0 条"和"这条没读到"是两码事。
	after, afterErr := procs.Scan(ctx, r)
	line := disposeLine(oc, len(after.Procs), afterErr)
	return outJSON(map[string]any{
		"pid":        oc.Pid,
		"mode":       oc.Mode,
		"attempted":  oc.Attempted,
		"gone":       oc.Gone,
		"stillThere": oc.StillThere,
		"freedKB":    oc.FreedKB,
		"error":      oc.Error,
		"procCount":  countOrUnknown(len(after.Procs), afterErr),
		// ok 只认回读到的"不在了"：Attempted 为假而 Gone 为真（本来就没这条）也算成，
		// 但那种情况 line 里会照实说"动手前就不在"，不写成我们杀掉的。
		"ok":   oc.Gone,
		"line": line,
	})
}

// disposeLine 把 Outcome 翻成人话。每个分支都只说实测到的那半句：
// Gone 与 StillThere 同假（轮询读不到）时走"读不到"那一支，绝不归到"没掉"。
func disposeLine(oc procs.Outcome, left int, afterErr error) string {
	leftText := fmt.Sprintf("；现在表里 %d 条", left)
	if afterErr != nil {
		leftText = "；动手后这一遍全表没读成，条数不报"
	}
	switch {
	case oc.Error != "" && !oc.Attempted && oc.Gone:
		return fmt.Sprintf("pid %d 不用动手：动手前回读里就没有这条（%s）", oc.Pid, oc.Error)
	case !oc.Attempted && oc.Gone:
		return fmt.Sprintf("pid %d 动手前回读里就不在进程表，没发任何信号%s", oc.Pid, leftText)
	case oc.Error != "" && !oc.Attempted:
		return fmt.Sprintf("没动手：%s", oc.Error)
	case oc.Gone:
		return fmt.Sprintf("回读实测：pid %d 已经不在了（动手前占 %dKB，信号档 %s）%s",
			oc.Pid, oc.FreedKB, oc.Mode, leftText)
	case oc.StillThere:
		return fmt.Sprintf("回读实测：pid %d 还在（%s）", oc.Pid, oc.Error)
	default:
		return fmt.Sprintf("pid %d 这一趟没读出结论：%s", oc.Pid, oc.Error)
	}
}

// procsTreeText 是给人看的那份纯文本进程树（--json 之外的一条出口）。
// 排序按 pid 从小到大：树本身按 ppid 挂，但界面要的只是"父在这份表里找不到"的显形，
// 全量缩进树在 700 条的机器上没人看完，所以这里给的是扁表 + 孤儿标记。
func procsTreeText(list []procs.Proc) string {
	byPid := map[int]bool{}
	for _, p := range list {
		byPid[p.Pid] = true
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Pid < list[j].Pid })
	var b strings.Builder
	for _, p := range list {
		orphan := p.Ppid > 0 && !byPid[p.Ppid]
		fmt.Fprintf(&b, "%7d %7d %-8s %5.1f%% %8dKB  %s",
			p.Pid, p.Ppid, p.User, p.CpuPct, p.RssKB, p.Comm)
		if orphan {
			b.WriteString("   （父进程不在这份表里）")
		}
		b.WriteString("\n")
	}
	return b.String()
}
