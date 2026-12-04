package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/junk"
)

// C 组「空间与垃圾」的出口。
//
// 这一趟为什么默认不查重复：找重复要把整棵树走一遍再哈希同大小的那几份，
// 本机 ~/Library 单卷就 197 GiB —— 让它跟着每次「重新扫」跑，
// 等于每次刷新都在客户机器上开一趟分钟级的 IO。所以要一个显式的 --dupes，
// 界面上也单独一颗按钮；没跑的那一格必须显示"这一趟没查"，不许显示成"没有重复文件"。

// 大文件那一格的两条界：下限 256 MiB（再小的文件就算找到也不值得为它开一趟扫描）、
// 只列前 20 条（排序后砍显示，砍掉的条数在 Errors 里留话）。
const (
	largeMinBytes = 256 << 20
	largeTop      = 20
	largeBudget   = 20 * time.Second
	// 重复文件：只配同大小 128 MiB 以上的候选，最多哈希 24 份。
	dupMinBytes     = 128 << 20
	dupMaxCandidate = 24
)

type diskReport struct {
	Entries   []junk.Entry          `json:"entries"`
	Large     []junk.LargeFile      `json:"large"`
	Dupes     [][]junk.DupCandidate `json:"dupes"`
	Snapshots []string              `json:"snapshots"`
	SnapNote  string                `json:"snapNote"`
	// 三路各自的原始读数。它们存进缓存、也参与每次拼 errors——
	// 拼的话只许在 diskFinalize 那一处，新扫和读缓存才印得出同一句话。
	LargeNote string `json:"largeNote"`
	DupNote   string `json:"dupNote"`
	// 卷读数四件套：volumeMeasured=false 时那两个字节的数是 0，但 0 会被界面读成"盘满了"，
	// 所以必须带着 measured 与 err 一起走。
	VolumeTotal    uint64   `json:"volumeTotal"`
	VolumeFree     uint64   `json:"volumeFree"`
	VolumeMeasured bool     `json:"volumeMeasured"`
	VolumeErr      string   `json:"volumeErr"`
	Errors         []string `json:"errors"`
	DupRan         bool     `json:"dupRan"`
	// 这份数是什么时候的：进页读的是上一趟扫描的实测，不把这四样印出去，
	// 客户就会拿三天前的垃圾表当"这台盘现在的样子"。
	HasScan   bool      `json:"hasScan"`
	FromCache bool      `json:"fromCache"`
	ScannedAt time.Time `json:"scannedAt"`
	// 「敢动手的那一堆到底多少」——界面那颗大数字直接吃这几个字段。
	// 界面不许自己再把 Entries 加一遍：那是第二处口径，去重规则一改就印出两个数。
	ReclaimBytes    uint64 `json:"reclaimBytes"`
	ReclaimKept     int    `json:"reclaimKept"`
	ReclaimNonEmpty int    `json:"reclaimNonEmpty"`
	// 日期在这一层排好版：界面再格式化一次就是两处口径，早晚印出两个"几点扫的"。
	ScanAtText string `json:"scannedAtText"`
	ScanAge    string `json:"scanAge"`
	ScanNote   string `json:"scanNote"` // 没扫过/缓存塌了时的原话
	Line       string `json:"line"`
	TookMs     int64  `json:"tookMs"`
}

func (c *core) diskCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "trash":
		return c.diskTrash(ctx, argv)
	case "", "status", "list":
		// 进页那一路：只读上一趟的实测，绝不在这儿现开一趟分钟级的 du。
		// 本机满载实测一趟完整扫描 230 秒，而界面等不起的那条线是 25 秒。
		return emitDisk(c.diskFromCache(), argv)
	case "scan":
		rep, err := c.diskScan(ctx, hasFlag(argv, "--dupes"))
		if err != nil {
			return err
		}
		return emitDisk(rep, argv)
	default:
		return fmt.Errorf("disk 不认这个子命令：%s（可用：status / scan / trash）", subArg(argv))
	}
}

func emitDisk(rep *diskReport, argv []string) error {
	if hasFlag(argv, "--json") {
		return outJSON(rep)
	}
	fmt.Println(rep.Line)
	for _, e := range rep.Entries {
		fmt.Printf("%12s  %-28s  %s\n", diskSize(e), e.Name, e.Key)
	}
	return nil
}

// diskScan 是那颗「扫一趟」按钮背后的一趟：真走 du/find，跑完把实测存下来。
//
// 这一路慢是设计的一部分（本机 230 秒），所以它只跟显式动作走；
// 界面那边要给它一句"正在扫"，别让人以为屏幕上的数是这一趟的。
func (c *core) diskScan(ctx context.Context, withDupes bool) (*diskReport, error) {
	start := time.Now()
	r := execx.Real{}
	m, err := junk.Catalog(ctx, r, c.home)
	if err != nil {
		return nil, err
	}
	rep := rawDiskReport(m)
	// 大文件：读不到只在这一格里留话，别的路照原样留着。
	large, lerr := junk.FindLarge(ctx, r, c.home, largeMinBytes, largeTop, largeBudget)
	rep.Large = large
	if lerr != nil {
		rep.LargeNote = "大文件那一趟：" + lerr.Error()
	}
	if withDupes {
		groups, note, derr := junk.FindDuplicates(ctx, c.home, dupMinBytes, dupMaxCandidate)
		rep.Dupes = groups
		rep.DupRan = true
		switch {
		case derr != nil:
			rep.DupNote = "重复文件没查成：" + derr.Error()
		case note != "":
			rep.DupNote = "重复文件这一趟：" + note
		}
	}
	names, snapNote, serr := junk.TmSnapshots(ctx, r)
	rep.Snapshots = names
	switch {
	case serr != nil:
		rep.SnapNote = "本地快照读不到：" + serr.Error()
	default:
		rep.SnapNote = snapNote
	}
	res := scanOf(rep)
	res.FinishedAt = time.Now()
	res.TookMs = time.Since(start).Milliseconds()
	rep.ScannedAt = res.FinishedAt
	rep.TookMs = res.TookMs
	rep.HasScan = true
	if serr := junk.SaveScan(c.paths.DiskScan, res); serr != nil {
		// 存不住不是"这趟白跑"，但必须说：下一次进页还得再扫一遍，
		// 而这一句要是悄悄咽下去，用户会以为自己按过的那颗按钮没生效。
		rep.Errors = append(rep.Errors, "这一趟扫完了但没存住（下次进页还要重扫）："+serr.Error())
	}
	diskFinalize(rep, time.Now())
	return rep, nil
}

// diskFromCache 出的是「上一趟的实测」，没有就老实说没扫过。
//
// 卷上剩多少是当场读的（statfs，不要钱），垃圾表是上一趟的——这两句必须分开说，
// 合在一起就会变成「盘上还剩 412 G，可回收 0 B」这种看起来像结论的谎。
func (c *core) diskFromCache() *diskReport {
	res, found, why := junk.LoadScan(c.paths.DiskScan)
	if !found {
		rep := rawDiskReport(junk.Map{})
		rep.ScanNote = why
		diskVolumeFresh(rep, c.home)
		rep.Line = volumePhrase(rep) + "；但那张垃圾表还没有数：" + why +
			"。按「扫一趟」跑完才敢报能腾多少——现在报 0 是假的。"
		return rep
	}
	rep := reportOfScan(res, true)
	// 卷余量每次都当场读：这一条不要钱，而它正是"要不要现在清"最关心的那个数。
	diskVolumeFresh(rep, c.home)
	diskFinalize(rep, time.Now())
	return rep
}

// rawDiskReport 把编目那份原始结果铺成报告，顺手把所有数组补齐成 []——
// nil 切片 marshal 出来是 null，界面会解成"这一栏不存在"。
func rawDiskReport(m junk.Map) *diskReport {
	rep := &diskReport{
		Entries:        m.Entries,
		Errors:         append([]string{}, m.Errors...),
		VolumeTotal:    m.Volume.Total,
		VolumeFree:     m.Volume.Free,
		VolumeMeasured: m.Volume.Measured,
		VolumeErr:      m.Volume.Err,
	}
	if rep.Entries == nil {
		rep.Entries = []junk.Entry{}
	}
	if rep.Errors == nil {
		rep.Errors = []string{}
	}
	rep.Large, rep.Dupes, rep.Snapshots = []junk.LargeFile{}, [][]junk.DupCandidate{}, []string{}
	return rep
}

// scanOf / reportOfScan 是缓存的两面：存的时候拆成什么样、读的时候就得拼回什么样。
// 只许这一处知道字段怎么对应——两边各写一遍迟早漏一个，漏掉的那个就是界面上的空白。
func scanOf(rep *diskReport) junk.ScanResult {
	return junk.ScanResult{
		Map: junk.Map{
			Entries: rep.Entries,
			Errors:  rep.Errors,
			Volume: struct {
				Total    uint64 `json:"total"`
				Free     uint64 `json:"free"`
				Measured bool   `json:"measured"`
				Err      string `json:"err"`
			}{rep.VolumeTotal, rep.VolumeFree, rep.VolumeMeasured, rep.VolumeErr},
		},
		Large:     rep.Large,
		LargeNote: rep.LargeNote,
		Dupes:     rep.Dupes,
		DupRan:    rep.DupRan,
		DupNote:   rep.DupNote,
		Snapshots: rep.Snapshots,
		SnapNote:  rep.SnapNote,
	}
}

func reportOfScan(res junk.ScanResult, fromCache bool) *diskReport {
	rep := rawDiskReport(res.Map)
	rep.Large, rep.LargeNote = res.Large, res.LargeNote
	rep.Dupes, rep.DupRan, rep.DupNote = res.Dupes, res.DupRan, res.DupNote
	rep.Snapshots, rep.SnapNote = res.Snapshots, res.SnapNote
	rep.HasScan, rep.FromCache = true, fromCache
	rep.ScannedAt, rep.TookMs = res.FinishedAt, res.TookMs
	return rep
}

func diskVolumeFresh(rep *diskReport, home string) {
	rep.VolumeTotal, rep.VolumeFree, rep.VolumeMeasured, rep.VolumeErr = junk.VolumeReading(home)
}

// diskFinalize 把散在各路的读数拼成界面吃的那一份：errors 的次序、去重后的总数、总结句。
// 新扫和读缓存都只走这一处，两条路的差别就只剩下「这数是几点扫的」。
func diskFinalize(rep *diskReport, now time.Time) {
	if rep.LargeNote != "" {
		rep.Errors = append(rep.Errors, rep.LargeNote)
	}
	if rep.DupNote != "" {
		rep.Errors = append(rep.Errors, rep.DupNote)
	}
	if !rep.DupRan {
		rep.Errors = append(rep.Errors,
			"重复文件这一趟没查（要先把整棵树走一遍，只在点「查一次重复」那颗按钮时跑）—— 没查不等于没有")
	}
	t := reclaimTotals(rep)
	rep.ReclaimBytes, rep.ReclaimKept, rep.ReclaimNonEmpty = t.Bytes, t.Kept, t.NonEmpty
	if t.Skipped > 0 {
		// 去重这件事必须留在 errors 里：界面只印合并后的总数，
		// 用户回头对不上「我勾了 30 格怎么只腾出 20 G」时，这里是有话的。
		rep.Errors = append(rep.Errors, fmt.Sprintf(
			"有 %d 格和已计入的位置是同一坨（同一个目录被两节各列了一次），总数里只加了一次：%s",
			t.Skipped, strings.Join(t.SkippedKeys, " ")))
	}
	rep.ScanAge = humanSince(rep.ScannedAt, now)
	if !rep.ScannedAt.IsZero() {
		rep.ScanAtText = rep.ScannedAt.In(time.Local).Format("01-02 15:04")
	}
	rep.Line = scanHead(rep) + diskLine(rep, t)
}

// scanHead 一句抬头：这份数是几点扫的、隔了多久、是不是刚扫的。
func scanHead(rep *diskReport) string {
	if !rep.HasScan || rep.ScannedAt.IsZero() {
		return ""
	}
	when := rep.ScannedAt.In(time.Local).Format("01-02 15:04")
	if rep.FromCache {
		return "上一趟扫描（" + when + "，" + humanSince(rep.ScannedAt, time.Now()) + "）的实测："
	}
	return "这一趟刚扫完（" + when + "，用时 " + humanDur(rep.TookMs) + "）："
}

func humanSince(t time.Time, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 0:
		return "时间对不上（这台机的钟往回走过）"
	case d < 2*time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	default:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
}

func humanDur(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	return fmt.Sprintf("%d 分 %d 秒", int(d.Minutes()), int(d.Seconds())%60)
}

// totals 是「敢动手的那一堆到底多少」的去重结果。
type totals struct {
	Bytes       uint64
	Kept        int
	NonEmpty    int
	Skipped     int
	SkippedKeys []string
}

// reclaimTotals 按**路径**去重后统计能腾出多少。
//
// 编目是分节的：root.*（空间地图）管全局，dev.*/cache.*/tool.*（开发垃圾）管具体某一坨。
// 同一份字节因此会被两节各列一次——~/Library/Caches/pip 既是 cache.pip 又是 dev.pip-cache，
// ~/Library/Caches/Google 整包 2.2 GiB 里含着 Chrome 那 1.6 GiB。
// 逐条相加就是把一坨数报两遍，而这一句是要拿去做决策的许诺：
// 用户照我们说的「能腾 58 G」去清，实际只有 40 G，那就是我们撒了谎。
//
// 谁先计入按体积从大到小：父目录必然不小于它的子项，先量大的那条，
// 落在它里面的小的那条自然被跳过，总额既不漏也不重。
func reclaimTotals(rep *diskReport) totals {
	cand := make([]junk.Entry, 0, len(rep.Entries))
	empty := 0
	for _, e := range rep.Entries {
		if e.Reclaim != junk.ReclaimTrash || !e.Measured {
			continue
		}
		// 0 也算一格「敢动手」，但它不贡献字节；不分开说就会变成 65 格 58 G 的错觉。
		if e.Bytes == 0 {
			empty++
			continue
		}
		cand = append(cand, e)
	}
	sort.SliceStable(cand, func(i, j int) bool { return cand[i].Bytes > cand[j].Bytes })

	var t totals
	var counted []string
	for _, e := range cand {
		over := false
		for _, p := range e.Paths {
			for _, c := range counted {
				if pathOverlap(p, c) {
					over = true
					break
				}
			}
			if over {
				break
			}
		}
		if over {
			t.Skipped++
			if len(t.SkippedKeys) < 6 {
				t.SkippedKeys = append(t.SkippedKeys, e.Key)
			}
			continue
		}
		counted = append(counted, e.Paths...)
		t.Bytes += e.Bytes
		t.Kept++
		t.NonEmpty++
	}
	t.Kept += empty
	return t
}

// pathOverlap 判断两处是不是同一坨：相等，或一个是另一个的祖先。
func pathOverlap(a, b string) bool {
	return a == b ||
		strings.HasPrefix(a, b+string(filepath.Separator)) ||
		strings.HasPrefix(b, a+string(filepath.Separator))
}

// diskLine 一句总结：每个数都来自实测，读不到的直说读不到。
// 尤其"能腾出多少"这一项——它只统计编目里标 trash 且 measured 的那几条，
// report-only 的那些占着空间但我们不动，把它们算进去就是许诺一个做不到的数；
// 而同一坨字节被两节各列一次的，只计一次（见 reclaimTotals）。
// volumePhrase 是总结句的头一段。单独抽出来是因为「还没扫过」那一档也要报卷余量：
// 卷上剩多少是当场读的，垃圾表是上一趟的，两件事不能因为一张表空了就一起闭嘴。
func volumePhrase(rep *diskReport) string {
	if rep.VolumeMeasured {
		return fmt.Sprintf("卷上还剩 %s", junk.HumanBytes(rep.VolumeFree))
	}
	return "卷上剩余读不到（" + rep.VolumeErr + "）"
}

func diskLine(rep *diskReport, t totals) string {
	var b strings.Builder
	b.WriteString(volumePhrase(rep))
	if rep.VolumeMeasured {
		fmt.Fprintf(&b, "（%d 格编目实测）", len(rep.Entries))
	} else {
		fmt.Fprintf(&b, "，%d 格编目照实测列出", len(rep.Entries))
	}
	fmt.Fprintf(&b, "；敢动手的 %d 格（非空 %d 格）按路径去重合计 %s", t.Kept, t.NonEmpty, junk.HumanBytes(t.Bytes))
	if t.Skipped > 0 {
		fmt.Fprintf(&b, "（另有 %d 格与已计入的位置重叠，没重复加）", t.Skipped)
	}
	fmt.Fprintf(&b, "；大文件 %d 条", len(rep.Large))
	if rep.DupRan {
		fmt.Fprintf(&b, "，重复候选 %d 组", len(rep.Dupes))
	} else {
		b.WriteString("，重复没查")
	}
	fmt.Fprintf(&b, "；本地快照 %d 个", len(rep.Snapshots))
	return b.String()
}

func diskSize(e junk.Entry) string {
	if !e.Measured {
		return "读不到"
	}
	return junk.HumanBytes(e.Bytes)
}

// diskTrash 把选中的几条移到废纸篓。
//
// 先扫一遍再动手：keys 是界面传来的字符串，直接按它动手就等于让调用方自己宣布
// "这一条我判过是垃圾了"。编目里那条的 reclaim 与 measured 才是唯一依据 ——
// 扫不到的 key、标 report-only/needs-admin 的 key、measured=false 的 key，
// junk.Reclaim 一律拒绝，我们在这里把拒绝的原话带回去。
func (c *core) diskTrash(ctx context.Context, argv []string) error {
	var keys []string
	for i := 0; i < len(argv); i++ {
		if argv[i] == "--key" && i+1 < len(argv) {
			keys = append(keys, argv[i+1])
			i++
		}
	}
	if len(keys) == 0 {
		return errors.New("要至少一个 --key；不给就一条都不动")
	}
	r := execx.Real{}
	m, err := junk.Catalog(ctx, r, c.home)
	if err != nil {
		return fmt.Errorf("动手前那一遍编目没成：%w —— 没看清之前不动任何东西", err)
	}
	// trashDir 留空＝用 home/.Trash；这一颗按钮只往废纸篓放东西，不做清空。
	results := junk.Reclaim(ctx, r, c.store, c.home, "", keys, m)
	okCount := 0
	var lines []string
	for _, x := range results {
		if x.Verified {
			okCount++
			lines = append(lines, fmt.Sprintf("%s：已移到 %s（实测回读到）", x.Key, x.MovedTo))
		} else {
			lines = append(lines, fmt.Sprintf("%s：没动或没验成 —— %s", x.Key, x.Error))
		}
	}
	trashPath := filepath.Join(c.home, ".Trash")
	trashNote := ""
	if fi, serr := os.Stat(trashPath); serr != nil {
		trashNote = "废纸篓位置本身读不到（" + serr.Error() + "）"
	} else if !fi.IsDir() {
		trashNote = "home/.Trash 不是目录，这一趟的落点不对"
	}
	// 动过盘之后，那份缓存就不再是这台机器的现状了。这里不整份作废（那会让 C 页变回空白、
	// 逼人再等一趟 230 秒），而是只改我们**确实知道**的两件事：被验成回收的那几格从表里摘掉、
	// 卷余量当场重读。扫描时间保持原样不动——把它改成"刚刚"就是谎话，
	// 剩下的字节数确实是上一趟量的，父目录那一格里还含着刚腾出来的那些，只会偏大不会偏小，
	// 这一句跟着存进缓存里，界面照印。
	scanNote := "这一趟一条都没验成，缓存原样留着"
	if okCount > 0 {
		scanNote = c.diskCacheAfterReclaim(results, trashPath)
	}
	return outJSON(map[string]any{
		"results":  results,
		"okCount":  okCount,
		"asked":    len(keys),
		"trashDir": trashPath,
		"note":     trashNote,
		"scanNote": scanNote,
		// ok 只在"每条都真的验成了"时为真：动了一半绝不能报成成了，
		// 那会让人以为剩下的也已经进废纸篓而再去清原位置。
		"ok":   okCount == len(keys) && len(results) == len(keys),
		"line": strings.Join(lines, "；"),
	})
}

// diskCacheAfterReclaim 把刚回收的那几格从上一趟实测里摘掉，并当场重读卷余量。
// 返回给人看的那句话；失败不假装成功（缓存没更新成功就得说，否则下次进页拿到的是旧表）。
func (c *core) diskCacheAfterReclaim(results []junk.ReclaimResult, trashPath string) string {
	var moved []string
	for _, x := range results {
		if x.Verified {
			moved = append(moved, x.Key)
		}
	}
	res, found, why := junk.LoadScan(c.paths.DiskScan)
	if !found {
		return "上一趟的实测本来就不在（" + why + "），这次不动缓存"
	}
	keep := make([]junk.Entry, 0, len(res.Map.Entries))
	for _, e := range res.Map.Entries {
		drop := false
		for _, k := range moved {
			if e.Key == k {
				drop = true
				break
			}
		}
		if !drop {
			keep = append(keep, e)
		}
	}
	res.Map.Entries = keep
	res.Map.Errors = append(res.Map.Errors, fmt.Sprintf(
		"这一趟回收了 %d 格（每条都按回读验成，落点在 %s），表里那几格已摘掉；"+
			"其余的字节数仍是 %s 那趟量的，父目录那一格里还含着刚腾出来的这些，只会偏大不会偏小",
		len(moved), trashPath, res.FinishedAt.In(time.Local).Format("01-02 15:04")))
	res.Map.Volume.Total, res.Map.Volume.Free, res.Map.Volume.Measured, res.Map.Volume.Err =
		junk.VolumeReading(c.home)
	if err := junk.SaveScan(c.paths.DiskScan, res); err != nil {
		return "缓存没能更新（" + err.Error() + "）—— 表里的数还是回收前那一趟的，要点「重新扫」才准"
	}
	return fmt.Sprintf("表里已摘掉 %d 格，卷余量当场重读过了；其余那一趟的数没重测", len(moved))
}
