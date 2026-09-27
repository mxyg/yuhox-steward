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
	// 卷读数四件套：volumeMeasured=false 时那两个字节的数是 0，但 0 会被界面读成"盘满了"，
	// 所以必须带着 measured 与 err 一起走。
	VolumeTotal    uint64   `json:"volumeTotal"`
	VolumeFree     uint64   `json:"volumeFree"`
	VolumeMeasured bool     `json:"volumeMeasured"`
	VolumeErr      string   `json:"volumeErr"`
	Errors         []string `json:"errors"`
	DupRan         bool     `json:"dupRan"`
	Line           string   `json:"line"`
	TookMs         int64    `json:"tookMs"`
}

func (c *core) diskCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "trash":
		return c.diskTrash(ctx, argv)
	case "", "status", "list", "scan":
		rep, err := c.diskScan(ctx, hasFlag(argv, "--dupes"))
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, e := range rep.Entries {
			fmt.Printf("%12s  %-28s  %s\n", diskSize(e), e.Name, e.Key)
		}
		return nil
	default:
		return fmt.Errorf("disk 不认这个子命令：%s（可用：status / trash）", subArg(argv))
	}
}

// diskScan 出 C 页要的那一份：编目（含卷读数）+ 大文件 + 快照 +（可选）重复候选。
// 三路各论各的：任何一路读不到只进 Errors，不把别的路的结果一起抹掉。
func (c *core) diskScan(ctx context.Context, withDupes bool) (*diskReport, error) {
	start := time.Now()
	r := execx.Real{}
	m, err := junk.Catalog(ctx, r, c.home)
	if err != nil {
		return nil, err
	}
	rep := &diskReport{
		Entries:        m.Entries,
		Errors:         m.Errors,
		VolumeTotal:    m.Volume.Total,
		VolumeFree:     m.Volume.Free,
		VolumeMeasured: m.Volume.Measured,
		VolumeErr:      m.Volume.Err,
		Dupes:          [][]junk.DupCandidate{},
		Snapshots:      []string{},
	}
	if rep.Entries == nil {
		rep.Entries = []junk.Entry{}
	}
	// 大文件：ErrPartial 是"半截但有用"，列表和这句话都要带上，不许只留一个。
	large, lerr := junk.FindLarge(ctx, r, c.home, largeMinBytes, largeTop, largeBudget)
	rep.Large = large
	if rep.Large == nil {
		rep.Large = []junk.LargeFile{}
	}
	if lerr != nil {
		rep.Errors = append(rep.Errors, "大文件那一趟："+lerr.Error())
	}
	if withDupes {
		groups, note, derr := junk.FindDuplicates(ctx, c.home, dupMinBytes, dupMaxCandidate)
		rep.Dupes = groups
		if rep.Dupes == nil {
			rep.Dupes = [][]junk.DupCandidate{}
		}
		rep.DupRan = true
		switch {
		case derr != nil:
			rep.Errors = append(rep.Errors, "重复文件没查成："+derr.Error())
		case note != "":
			rep.Errors = append(rep.Errors, "重复文件这一趟："+note)
		}
	} else {
		rep.Dupes = [][]junk.DupCandidate{}
		rep.Errors = append(rep.Errors,
			"重复文件这一趟没查（要先把整棵树走一遍，只在点「查一次重复」那颗按钮时跑）—— 没查不等于没有")
	}
	names, snapNote, serr := junk.TmSnapshots(ctx, r)
	rep.Snapshots = names
	if rep.Snapshots == nil {
		rep.Snapshots = []string{}
	}
	rep.SnapNote = snapNote
	if serr != nil {
		rep.SnapNote = ""
		rep.Errors = append(rep.Errors, "本地快照读不到："+serr.Error())
	}
	t := reclaimTotals(rep)
	if t.Skipped > 0 {
		// 去重这件事必须留在 errors 里：界面只印合并后的总数，
		// 用户回头对不上「我勾了 30 格怎么只腾出 20 G」时，这里是有话的。
		rep.Errors = append(rep.Errors, fmt.Sprintf(
			"有 %d 格和已计入的位置是同一坨（同一个目录被两节各列了一次），总数里只加了一次：%s",
			t.Skipped, strings.Join(t.SkippedKeys, " ")))
	}
	rep.Line = diskLine(rep, t)
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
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
func diskLine(rep *diskReport, t totals) string {
	var b strings.Builder
	if rep.VolumeMeasured {
		fmt.Fprintf(&b, "卷上还剩 %s（%d 格编目实测）", junk.HumanBytes(rep.VolumeFree), len(rep.Entries))
	} else {
		fmt.Fprintf(&b, "卷上剩余读不到（%s），%d 格编目照实测列出", rep.VolumeErr, len(rep.Entries))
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
	return outJSON(map[string]any{
		"results":  results,
		"okCount":  okCount,
		"asked":    len(keys),
		"trashDir": trashPath,
		"note":     trashNote,
		// ok 只在"每条都真的验成了"时为真：动了一半绝不能报成成了，
		// 那会让人以为剩下的也已经进废纸篓而再去清原位置。
		"ok":   okCount == len(keys) && len(results) == len(keys),
		"line": strings.Join(lines, "；"),
	})
}
