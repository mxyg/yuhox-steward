package junk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/stats"
)

// missingPath 是「这个候选位置在这台机器上不存在」的内部记号（不会印到界面）。
//
// 为什么要记号而不是直接写人话：折叠时要区分三种情况——
//   - 所有候选都不存在 → measured=true、bytes=0、note=EmptyNote（这是一次成功的读数）；
//   - 存在但 du 读不到 → measured=false；
//   - 存在且读到了 → measured=true、bytes 是实数。
//
// 混在一起就会把「没装 Xcode」印成「读不到」，或把「读不到」印成「0 字节」。
const missingPath = "\x00missing"

// duTimeout 是一次批量 du 的墙钟上限。
//
// 本机实测：~/Library/Containers（197 GiB）15s、Application Support + Group Containers
// 合计 17s。留 3 分钟是为了让「正在做全量同步的 Docker」也能量完，
// 但到点必须放弃并把半截数标成 measured=false——一个转圈不放的清理工具
// 在客户机器上就是卡死。
//
// 用 var 而不是 const：测试要把这个上限调到几十毫秒才能真的验到「到点放弃」那条分支，
// 而不是信它写得好。生产代码不改它。
var duTimeout = 3 * time.Minute

// duParallel 是同时在跑的 du 进程数。
//
// 并发而不是串行：五个组串行跑本机要 60s 以上。但也不放开：du 是 IO 密集型，
// 同时十个进程会把磁盘打成瓶颈，反而更慢，还会让客户以为电脑被这个软件拖卡了。
const duParallel = 3

// reading 是一个位置的一次实测。
type reading struct {
	bytes    uint64
	measured bool
	note     string // 空 = 一切正常
}

// specDef 是编目表里的一行（声明式：见 specs_darwin.go）。
type specDef struct {
	Key       string
	Name      string
	Paths     []string // 候选位置；多个时要么相加（不同部分），要么只量第一个存在的（FirstOnly）
	Why       string
	Reclaim   string
	Group     int
	FirstOnly bool

	// AbsentMeansUnknown：Paths 为空（或展开失败）时，这一格算「没量到」而不是「空位置」。
	// brew/npm 这类要问命令本身的位置用 true；静态目录不用（不存在就是不存在，那是读数）。
	AbsentMeansUnknown bool
	AbsentNote         string

	// Solo：这一条自己占一组（自己一次 du），不跟同组别的路径合批。
	// 合批省下的进程数是有代价的：du 的输出块缓冲，一条没读完就把进程掀掉，
	// 同批里**已经读完的那些**的行也一起没了——见 specs_darwin.go 里实测那一段。
	Solo bool
}

// soloGroup 是 Solo 那些条目的组号起点：按编目表里的下标各给一个，不与上面那五组相撞。
const soloGroup = 1000

// Catalog 一次产出磁盘空间地图 + 开发垃圾编目。
//
// 流程：展开编目表（含 brew/npm/node_modules 这类动态查询）→ 按组各起一次
// `du -sk 一批路径`（组间并行）→ 把 stderr 归因到具体哪一条 → 折叠成 Entry →
// 长清单按体积截断但把「截掉了多少条、合计多少字节」留在 Errors 里。
//
// 出错时不返回部分结果以外的东西：只有「一条都没编目到」才算失败，
// 单条读不到是 measured=false，那是产品要的信息，不是错误。
func Catalog(ctx context.Context, r execx.Runner, home string) (Map, error) {
	if r == nil {
		return Map{}, errors.New("没有可用的命令执行器，这一趟一条都量不到")
	}
	if home == "" {
		return Map{}, errors.New("没给主目录，编目里的路径无从展开")
	}
	started := time.Now()
	m := Map{Entries: []Entry{}, Errors: []string{}}
	m.Volume.Total, m.Volume.Free, m.Volume.Measured, m.Volume.Err = volumeReading(home)

	specs, notes, err := specsFor(ctx, r, home)
	if err != nil {
		return Map{}, err
	}
	m.Errors = append(m.Errors, notes...)

	// 按组攒路径：同一组一次 du 进程全量；标了 Solo 的那几条各占一组（原因见 specs_darwin.go）。
	byGroup := map[int][]string{}
	groupOf := make([]int, len(specs))
	groupWho := map[int]string{}
	for i, s := range specs {
		g := s.Group
		if s.Solo {
			g = soloGroup + i
			groupWho[g] = "空间地图「" + s.Key + "」"
		}
		groupOf[i] = g
		byGroup[g] = append(byGroup[g], s.Paths...)
	}
	groups := make([]int, 0, len(byGroup))
	for g := range byGroup {
		groups = append(groups, g)
	}
	sort.Ints(groups)

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		readings = map[int]map[string]reading{}
		groupLog = map[int]string{}
	)
	sem := make(chan struct{}, duParallel)
	for _, g := range groups {
		paths := uniq(byGroup[g])
		if len(paths) == 0 {
			continue
		}
		wg.Add(1)
		go func(g int, paths []string) {
			defer wg.Done()
			// ctx 已经没了就别再起进程：让这一组空着，折叠阶段会写成「没量到」。
			if ctx.Err() != nil {
				return
			}
			sem <- struct{}{}
			defer func() { <-sem }()
			rd, note := measureGroup(ctx, r, paths)
			mu.Lock()
			readings[g] = rd
			if note != "" {
				groupLog[g] = note
			}
			mu.Unlock()
		}(g, paths)
	}
	wg.Wait()
	for _, g := range groups {
		if n := groupLog[g]; n != "" {
			who := groupWho[g]
			if who == "" {
				who = fmt.Sprintf("批量 du 第 %d 组", g)
			}
			m.Errors = append(m.Errors, who+"："+n)
		}
	}

	for i, s := range specs {
		m.Entries = append(m.Entries, buildEntry(s, readings[groupOf[i]]))
	}

	// Time Machine 本地快照：单独一条，只报「有几个、叫什么」。
	if e := snapshotEntry(ctx, r); e.Key != "" {
		m.Entries = append(m.Entries, e)
	}

	// 长清单截断（数字仍然全量，只砍行数）。
	m.Entries = trimList(m.Entries, "cache.", maxCacheEntries, &m.Errors,
		"缓存条目共 %d 项，按体积只列了前 %d 项；没列出的 %d 项合计 %s，所以「缓存总量」那一行仍是对的总数")
	m.Entries = trimList(m.Entries, "nodemodules.", maxModuleEntries, &m.Errors,
		"node_modules 树共 %d 个，按体积只列了前 %d 个；没列出的 %d 个合计 %s")

	if len(m.Entries) == 0 {
		return m, errors.New("一条都没编目到——按失败处理，不能给用户看一张空地图")
	}
	m.TookMs = time.Since(started).Milliseconds()
	return m, nil
}

// volumeReading 走 internal/stats 的 Statfs 口径，不起进程。
//
// 量 home 所在卷而不是 "/"：macOS 上 "/" 是只读系统卷，它的 available 不是用户能写的空间。
// 用户在界面上看到的「还剩多少」必须是他真能用的那份。
func volumeReading(home string) (total, free uint64, measured bool, errStr string) {
	t, f, err := stats.DiskUsage(home)
	if err != nil {
		return 0, 0, false, err.Error() // 量不到时 measured=false：0 会被读成「盘满了」
	}
	return t, f, true, ""
}

// VolumeReading 是 volumeReading 的门面：给"不扫盘也要能报卷上剩多少"那一路用。
//
// 为什么单独开一个口：卷余量走的是 statfs，跟 du 不是一个量级的贵。C 页即使还没有
// 一份扫描缓存，这一条照样能当场读；而那张垃圾表必须等扫完，两者不许混成一句"读不到"。
func VolumeReading(home string) (total, free uint64, measured bool, errStr string) {
	return volumeReading(home)
}

// measureGroup 一次 du 量一批路径，并把 stderr **归因到具体哪一条**。
//
// 归因是这一层存在的理由：du 被 TCC 挡住时照样给别的目录吐数字、照样退 0，
// 只把 stderr 当噪音丢掉，~/Library/Caches 那 34G 就会被当成全量报出去，
// 而 HomeKit/CloudKit 那几坨其实根本没算进去。
//
// 行形状固定是 `du: <路径>: <原因>`；取路径段，向上匹配它是哪条候选（或哪条的子项）。
// 认不出形状的行不许丢——挂到全部候选上，宁可多提醒不可漏报。
func measureGroup(ctx context.Context, r execx.Runner, paths []string) (map[string]reading, string) {
	out := make(map[string]reading, len(paths))
	var here []string
	for _, p := range paths {
		if _, err := os.Lstat(p); err != nil {
			out[p] = reading{measured: true, note: missingPath}
			continue
		}
		here = append(here, p)
	}
	if len(here) == 0 {
		return out, ""
	}

	runCtx, cancel := context.WithTimeout(ctx, duTimeout)
	defer cancel()
	started := time.Now()
	args := append([]string{"-sk"}, here...)
	stdout, stderr, runErr := r.Run(runCtx, duBin, args...)
	rows := duRows(stdout)
	denied := attributeDuErrors(stderr, here)

	if runCtx.Err() != nil {
		// 预算到点：留下的半截数仍然按路径摊，但每一条都标 measured=false。
		note := budgetNote(time.Since(started), len(rows), "du")
		for _, p := range here {
			rd := reading{measured: false, note: "这趟在预算内没轮到它（du 被叫停）"}
			if kb, ok := rows[p]; ok {
				rd.bytes = kb * 1024
			}
			out[p] = rd
		}
		return out, note
	}
	for _, p := range here {
		msgs := denied[p]
		kb, has := rows[p]
		switch {
		case has && len(msgs) > 0:
			// 数字是真的，但只是下界：bytes 留着（排序、给个方向感要用），
			// measured=false 逼界面印「读不到」而不是印这个数。
			out[p] = reading{bytes: kb * 1024, measured: false, note: readFailNote(strings.Join(msgs, "\n"))}
		case has:
			out[p] = reading{bytes: kb * 1024, measured: true}
		case len(msgs) > 0 && duAllMissing(msgs):
			out[p] = reading{measured: true, note: missingPath} // stat 之后它消失了：那是没有，不是读不到
		case len(msgs) > 0:
			out[p] = reading{measured: false, note: readFailNote(strings.Join(msgs, "\n"))}
		default:
			out[p] = reading{measured: false, note: "du 没给这一条的数，也没说为什么——按读不到处理"}
		}
	}
	if runErr != nil && len(rows) == 0 {
		return out, "du 没跑起来：" + firstLine(stderr, runErr.Error())
	}
	return out, ""
}

// attributeDuErrors 把 stderr 行摊到候选路径上。一个候选下面挡了十个目录就会拿到十条，
// 由 readFailNote 收成「前 3 条 + 同类还有 N 条」。
func attributeDuErrors(stderr string, candidates []string) map[string][]string {
	res := map[string][]string{}
	if strings.TrimSpace(stderr) == "" {
		return res
	}
	for _, ln := range strings.Split(stderr, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		p := duErrPath(ln)
		if p == "" {
			for _, c := range candidates {
				res[c] = append(res[c], ln)
			}
			continue
		}
		matched := false
		for _, c := range candidates {
			if p == c || strings.HasPrefix(p, c+string(filepath.Separator)) {
				res[c] = append(res[c], ln)
				matched = true
				break
			}
		}
		if !matched {
			// 路径不在候选列表里（比如 du 在候选之外骂了一句）：记到第一条上，别静默丢。
			res[candidates[0]] = append(res[candidates[0]], ln)
		}
	}
	return res
}

// duErrPath 从 `du: /a/b: Operation not permitted` 取 `/a/b`。
// 按**最后一个** ": " 切：路径本身可以含冒号（卷标、Time Machine 备份目录都有）。
func duErrPath(ln string) string {
	if !strings.HasPrefix(ln, "du: ") {
		return ""
	}
	rest := ln[len("du: "):]
	if i := strings.LastIndex(rest, ": "); i > 0 {
		return rest[:i]
	}
	return ""
}

func duAllMissing(msgs []string) bool {
	if len(msgs) == 0 {
		return false
	}
	for _, m := range msgs {
		if !strings.Contains(m, "No such file or directory") {
			return false
		}
	}
	return true
}

// buildEntry 把一行编目和它的实测结果折成界面要的那一行。
func buildEntry(s specDef, rd map[string]reading) Entry {
	e := Entry{Key: s.Key, Name: s.Name, Paths: s.Paths, Why: s.Why, Reclaim: s.Reclaim}
	if len(s.Paths) == 0 {
		e.Measured = !s.AbsentMeansUnknown
		if s.AbsentMeansUnknown {
			e.Note = orDefault(s.AbsentNote, "没找到这个位置，这一格没量")
		} else {
			e.Note = EmptyNote
		}
		return e
	}
	if s.FirstOnly {
		// 同一个东西在不同 Xcode/Docker 版本里的几个位置：全加起来等于把一坨数报两三遍。
		if p := firstPresent(s.Paths, rd); p != "" {
			e.Paths = []string{p}
		} else {
			e.Measured = true
			e.Bytes = 0
			e.Note = EmptyNote
			return e
		}
	}
	var notes []string
	var absent []string
	measured := true
	got := 0
	for _, p := range e.Paths {
		r, ok := rd[p]
		switch {
		case !ok:
			measured = false
			notes = append(notes, p+" 没量到（这一组的批量测量没跑成）")
		case r.note == missingPath:
			// 这个候选不存在：不进总和，也不算失败，但必须说出来（见下）。
			absent = append(absent, p)
		case !r.measured:
			// bytes 照样带上（是下界），但 measured 被打成 false。
			measured = false
			got++
			e.Bytes += r.bytes
			// 前缀只带 basename：整条候选路径已经在这行的 Paths 里了，note 的预算
			// 要留给系统原话（"Operation not permitted" 那一句才是用户要看的证据）。
			// 早先写整条路径，在 /var/folders 那种长前缀下会把原话挤出 220 字的截断线，
			// 于是"读不到的原因"被截成了半条路径 —— 那是把假话说成"说不清"。
			notes = append(notes, shorten(filepath.Base(p)+"："+r.note))
		default:
			got++
			e.Bytes += r.bytes
		}
	}
	e.Measured = measured
	if got == 0 && len(notes) == 0 {
		e.Measured = true
		e.Bytes = 0
		e.Note = EmptyNote
		return e
	}
	// 一部分候选不存在、另一部分量到了：那个数字只是「存在的那几个位置的和」。
	// 不写这句，用户会以为这一格把 Chrome 的两个缓存位置都算进去了。
	if len(absent) > 0 {
		notes = append(notes, fmt.Sprintf("另有 %d 个位置在这台机器上不存在（%s），没计入", len(absent), strings.Join(absent, " ")))
	}
	e.Note = strings.Join(dedupStrings(notes), "；")
	return e
}

func firstPresent(paths []string, rd map[string]reading) string {
	for _, p := range paths {
		if r, ok := rd[p]; ok && r.note == missingPath {
			continue
		}
		if Exists(p) {
			return p
		}
	}
	return ""
}

// 这两节一次能列多少行（定义放在无 tag 的文件里：Linux/Windows 那份编目虽然
// 走不到这里，但 catalog.go 要能编译）。
//
// 本机 Caches 有 170 个子条目、node_modules 树三十多个。全列出来界面会变成一堵字，
// 但被砍掉的那些**必须**在 Map.Errors 里留下条数和合计字节——
// 「只列了前 40 个，其余 130 个合计 X」是真的，「一共 40 个」是假话。
// 测量本身是全量的，砍的只是显示，所以那个合计是真数。
const (
	maxCacheEntries  = 40
	maxModuleEntries = 25
)

// trimList 把一个前缀下的长清单按体积截到 keep 行，并把截断事实写进 Errors。
//
// 只截**读到的**行：measured=false 的行（比如那七个被权限挡住的缓存）一条都不许被
// 「按体积排序」挤掉——它们带着「这块没算进去」的证据，挤掉就等于装作量全了。
func trimList(in []Entry, prefix string, keep int, errs *[]string, format string) []Entry {
	var measuredRows, unmeasuredRows []Entry
	for _, e := range in {
		if !strings.HasPrefix(e.Key, prefix) {
			continue
		}
		if e.Measured {
			measuredRows = append(measuredRows, e)
		} else {
			unmeasuredRows = append(unmeasuredRows, e)
		}
	}
	if len(measuredRows)+len(unmeasuredRows) <= keep {
		return in
	}
	sort.SliceStable(measuredRows, func(i, j int) bool {
		if measuredRows[i].Bytes != measuredRows[j].Bytes {
			return measuredRows[i].Bytes > measuredRows[j].Bytes
		}
		return measuredRows[i].Key < measuredRows[j].Key
	})
	// 名额先给读得到的行，剩下的给读不到的（它们一条都不能丢，见函数注释）。
	gap := keep - len(unmeasuredRows)
	if gap < 0 {
		gap = 0
	}
	keepRows := append(append([]Entry{}, measuredRows[:gap]...), unmeasuredRows...)
	keepSet := map[string]bool{}
	for _, e := range keepRows {
		keepSet[e.Key] = true
	}
	dropped := measuredRows[gap:]
	var sum uint64
	for _, d := range dropped {
		sum += d.Bytes
	}
	*errs = append(*errs, fmt.Sprintf(format, len(measuredRows)+len(unmeasuredRows), len(keepRows), len(dropped), humanBytes(sum)))

	// 留下的行按体积排（这是清单该有的读法），非本前缀的行保持编目表原序。
	out := make([]Entry, 0, len(in))
	placed := false
	for _, e := range in {
		if !strings.HasPrefix(e.Key, prefix) {
			out = append(out, e)
			continue
		}
		if !placed {
			out = append(out, keepRows...)
			placed = true
		}
	}
	if !placed {
		out = append(out, keepRows...)
	}
	return out
}
