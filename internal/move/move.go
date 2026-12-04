// Package move 是「C 盘搬家」的后半截：盘点 + 搬 + 链接回原位。
//
// 边界钉死在这一版的产品原则上（项目不花钱、不签名、用户级起家）：
// 只搬**当前用户自己写得动**的大头（下载 / 文档 / 桌面 / 视频这类用户文件夹、
// 聊天数据、AppData 下的应用与缓存）。Program Files 下的软件搬家要管理员
// 授权、涉及注册信息，这一版不做 —— Scope 里如实说，不画饼。
//
// 搬的原理（先复制、后链接、再清理，断电不丢）：
//  1. robocopy 整树复制到目标盘（不动原件）；
//  2. 回读两边：文件数与字节数一致才算复制成；
//  3. 原目录改名成 *.steward-bak（原件还在，出事随时改名回来）；
//  4. 在原位置建 junction 指向新家，回读确认它是链接；
//  5. 全部确认后才删备份。任何一步失败：拆链接、把名字改回去、清掉半成品，
//     机器回到动手前的样子，并如实报错。
//
// 台账：动手前先落 intent（改前体积量在 Before 里），收尾闭合 —— 与废纸篓
// 回收同一套规矩。
package move

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Candidate 是一条可搬项。
type Candidate struct {
	Path     string `json:"path"`     // 绝对路径
	Kind     string `json:"kind"`     // 用户文件 | 聊天数据 | 应用与缓存
	Bytes    uint64 `json:"bytes"`
	Measured bool   `json:"measured"` // Bytes 真量完了吗；false 时 Bytes 是量到一半的
	Link     bool   `json:"link"`     // 已经是链接（多半以前搬过或别的工具动过）
	Movable  string `json:"movable"`  // 可以 | 不行（原因） | 要管理员（这一版不动）
	Note     string `json:"note,omitempty"`
}

// Drive 是一块盘。
type Drive struct {
	Letter  string  `json:"letter"` // "C" "D" …
	Label   string  `json:"label"`
	FreeGB  float64 `json:"freeGB"`
	TotalGB float64 `json:"totalGB"`
	System  bool    `json:"system"` // 装系统那块（搬家源头的所在）
}

// Report 是一趟盘点的产出。
type Report struct {
	Line       string      `json:"line"`
	Drives     []Drive     `json:"drives"`
	Candidates []Candidate `json:"candidates"`
	Scope      string      `json:"scope"`
	Errors     []string    `json:"errors"`
	TookMs     int64       `json:"tookMs"`
}

// RunReport 是搬一家的收尾交代。Ok 只认回读验成；回滚过就如实说回滚过。
type RunReport struct {
	Ok         bool     `json:"ok"`
	Path       string   `json:"path"`
	Target     string   `json:"target"`
	Bytes      uint64   `json:"bytes"`
	Steps      []string `json:"steps"`
	Error      string   `json:"error,omitempty"`
	RolledBack bool     `json:"rolledBack"`
	TookMs     int64    `json:"tookMs"`
}

// scopeLine 是对外的边界声明，报告与界面同一句话。
const scopeLine = "只盘点当前用户写得动的大头（用户文件夹、聊天数据、AppData 下的应用与缓存）；" +
	"Program Files 下的软件搬家要管理员授权、涉及注册信息，这一版不做。搬家＝先复制到目标盘、" +
	"回读验数、原目录留备份、原位置建链接（junction），全部确认后才删备份；任何一步失败自动还原。"

// userRoots 是点名要盘的用户文件夹（相对家目录）。
// 不撒网扫整个家目录：那是「清理瘦身」编目的活，这一页只要「能搬的大头」。
var userRoots = []struct{ Rel, Kind, Note string }{
	{"Documents", "用户文件", ""},
	{"Downloads", "用户文件", ""},
	{"Desktop", "用户文件", "桌面在用的文件多，搬之前把开着的程序存一存"},
	{"Videos", "用户文件", ""},
	{"Pictures", "用户文件", ""},
	{"Music", "用户文件", ""},
	{"Documents/WeChat Files", "聊天数据", "搬之前退出微信、QQ"},
	{"Documents/xwechat_files", "聊天数据", "新版微信的文件账；搬之前退出微信"},
	{"AppData/Roaming/Tencent", "聊天数据", "QQ/微信的账；搬之前退出它们"},
}

// appDataRoots 是「往里看一层」的应用与缓存目录：孩子各自可搬，父目录本身不许搬。
var appDataRoots = []struct{ Rel string; Kind string }{
	{"AppData/Local", "应用与缓存"},
	{"AppData/Roaming", "应用与缓存"},
}

// 不许整树搬的目录（搬了等于拔机器的电源线）：
// AppData 三个根、家目录本身。里面的小目录可以，根不行。
var protectedBases = map[string]bool{
	"appdata": true, "local": true, "locallow": true, "roaming": true,
}

// Scan 跑一趟只读盘点。预算（budget）只管量体积：到点没量完的如实写
// 「没量完」，不拿半截数冒充全量。
func Scan(ctx context.Context, home string, budget time.Duration) (*Report, error) {
	if home == "" {
		return nil, fmt.Errorf("拿不到家目录（HOME 没设）")
	}
	start := time.Now()
	deadline := start.Add(budget)
	rep := &Report{Scope: scopeLine}

	rep.Drives = drives(ctx)

	add := func(c Candidate) {
		if c.Link {
			c.Movable = "不行（已经是链接）"
			if c.Note == "" {
				c.Note = "可能以前搬过，或别的工具链接过；再动它等于动两层的账"
			}
		} else if w, why := writable(c.Path); !w {
			c.Movable = "不行（写不进去：" + why + "）"
		} else {
			c.Movable = "可以"
		}
		rep.Candidates = append(rep.Candidates, c)
	}

	for _, r := range userRoots {
		p := filepath.Join(home, filepath.FromSlash(r.Rel))
		if _, err := os.Stat(p); err != nil {
			continue // 没这个文件夹的机器不摆这一行
		}
		link := isLink(p)
		bytes, measured, note := sizeDir(ctx, p, deadline)
		if note != "" && r.Note != "" {
			note = r.Note + "；" + note
		} else if r.Note != "" {
			note = r.Note
		}
		add(Candidate{Path: p, Kind: r.Kind, Bytes: bytes, Measured: measured, Link: link, Note: note})
	}

	for _, a := range appDataRoots {
		base := filepath.Join(home, filepath.FromSlash(a.Rel))
		fs2, err := os.ReadDir(base)
		if err != nil {
			// 这个平台压根没有 AppData（苹果/Linux）：不进 Errors，那不是「读不到」，
			// 是「本来就没有」。真读不了（存在但打不开）才记一句。
			if !os.IsNotExist(err) {
				rep.Errors = append(rep.Errors, scrubHome(base)+"读不到："+err.Error())
			}
			continue
		}
		var kids []Candidate
		for _, e := range fs2 {
			if ctx.Err() != nil {
				break
			}
			// 链接条目（junction / symlink）的 DirEntry.IsDir() 是 false，
			// 要按类型位先认出来：占一行、判「已是链接」，不进树里量。
			if e.Type()&os.ModeSymlink != 0 {
				kids = append(kids, Candidate{Path: filepath.Join(base, e.Name()), Kind: a.Kind, Link: true})
				continue
			}
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(base, e.Name())
			link := isLink(p)
			if link {
				kids = append(kids, Candidate{Path: p, Kind: a.Kind, Link: true})
				continue // 链接的不再进去量
			}
			bytes, measured, note := sizeDir(ctx, p, deadline)
			if bytes < 200<<20 && measured {
				continue // 量完也不到 200 MB 的，不进「大头」名单
			}
			if !measured {
				note = strings.TrimSpace("太大没量完（预算用尽）；" + note)
			}
			kids = append(kids, Candidate{Path: p, Kind: a.Kind, Bytes: bytes, Measured: measured, Note: note})
		}
		sort.SliceStable(kids, func(i, j int) bool { return kids[i].Bytes > kids[j].Bytes })
		if n := 12; len(kids) > n {
			kids = kids[:n]
		}
		for _, k := range kids {
			add(k)
		}
	}

	rep.Line = lineFor(rep.Candidates)
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

func lineFor(cs []Candidate) string {
	var sum uint64
	measuredAll := true
	for _, c := range cs {
		if c.Movable != "可以" {
			continue
		}
		if !c.Measured {
			measuredAll = false
			continue
		}
		sum += c.Bytes
	}
	var okCount int
	for _, c := range cs {
		if c.Movable == "可以" {
			okCount++
		}
	}
	if measuredAll && sum > 0 {
		return fmt.Sprintf("盘出 %d 项可以搬，合计 %s（都量完了）；要管理员授权的软件搬家这一版不做", okCount, humanBytes(sum))
	}
	if !measuredAll {
		return fmt.Sprintf("盘出 %d 项可以搬，其中有大块头没量完（预算用尽）；要管理员授权的软件搬家这一版不做", okCount)
	}
	return fmt.Sprintf("这一趟没盘出可以搬的大头（%d 项里多数是链接或写不进去的）", len(cs))
}

// Plan 是动手前的守卫：src 必须在家目录之下、不是根/受保护的父目录、
// 不是链接、写得动；target 必须不在 src 里头。全过才许动手。
func Plan(src, target, home string) error {
	abs, err := filepath.Abs(src)
	if err != nil {
		return fmt.Errorf("路径读不懂：%v", err)
	}
	absHome, err := filepath.Abs(home)
	if err != nil {
		return fmt.Errorf("家目录读不懂：%v", err)
	}
	rel, err := filepath.Rel(absHome, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("只搬家目录里的大头；%s 不在家目录下", scrubHome(abs))
	}
	parts := strings.Split(strings.ToLower(rel), string(filepath.Separator))
	if parts[0] == "appdata" && len(parts) <= 2 {
		return fmt.Errorf("AppData 的根（%s）不许整树搬：里面装着几乎所有程序的账；要搬的是它下面具体某一项", scrubHome(abs))
	}
	if isLink(abs) {
		return fmt.Errorf("这一项已经是链接，不再动它")
	}
	if w, why := writable(abs); !w {
		return fmt.Errorf("写不进去（%s），没动手", why)
	}
	absT, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("目标路径读不懂：%v", err)
	}
	if relT, err := filepath.Rel(abs, absT); err == nil && !strings.HasPrefix(relT, "..") {
		return fmt.Errorf("目标盘的位置在要搬的目录里头，这样搬等于自己套自己")
	}
	return nil
}

// sizeDir 带预算量一棵树。到点就停，返回量到的字节、量没量完、一句话。
func sizeDir(ctx context.Context, root string, deadline time.Time) (uint64, bool, string) {
	var sum uint64
	measured := true
	note := ""
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil || time.Now().After(deadline) {
			measured = false
			note = "预算用尽，体积只量到一半"
			return fs.SkipAll
		}
		if err != nil {
			note = "有几处读不到：" + err.Error()
			return nil // 单点读不到不塌整棵
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil // 链接不当真身量，免得把同一份算两遍
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				note = "有几处读不到：" + err.Error()
				return nil
			}
			sum += uint64(info.Size())
		}
		return nil
	})
	if err != nil && measured {
		return sum, false, "这棵树读不到：" + err.Error()
	}
	return sum, measured, note
}

// verifyTree 复制后的回读：两边文件数与字节数都要对上，才算复制成。
func verifyTree(src, dst string) (bool, string) {
	sc, sn, se := countTree(src)
	dc, dn, de := countTree(dst)
	if se != nil || de != nil {
		return false, "回读写不到：" + firstErr(se, de)
	}
	if sc != dc {
		return false, fmt.Sprintf("文件数对不上：原来 %d 个，复制完 %d 个", sc, dc)
	}
	if sn != dn {
		return false, fmt.Sprintf("字节数对不上：原来 %s，复制完 %s", humanBytes(sn), humanBytes(dn))
	}
	return true, ""
}

func countTree(root string) (files int, bytes uint64, err error) {
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			files++
			bytes += uint64(info.Size())
		}
		return nil
	})
	return files, bytes, err
}

func firstErr(a, b error) string {
	if a != nil {
		return a.Error()
	}
	if b != nil {
		return b.Error()
	}
	return "没说原因"
}

// writable 在目录里建一个临时文件再删掉：写得动才算数，不看权限位猜。
func writable(dir string) (bool, string) {
	probe := filepath.Join(dir, ".steward-move-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err.Error()
	}
	f.Close()
	if err := os.Remove(probe); err != nil {
		return false, "探针删不掉：" + err.Error()
	}
	return true, ""
}

// scrubHome 把家目录换成 ~：报告是会截图给别人看的。
func scrubHome(s string) string {
	home := os.Getenv("HOME")
	if home == "" {
		return s
	}
	if s = strings.ReplaceAll(s, home+"/", "~/"); s == home {
		return "~"
	}
	return s
}

func humanBytes(n uint64) string {
	const kb, mb, gb, tb = 1 << 10, 1 << 20, 1 << 30, 1 << 40
	switch {
	case n >= tb:
		return fmt.Sprintf("%.1f TB", float64(n)/tb)
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// HumanBytes / ScrubHome 是给出口（CLI / 界面）用的两件小工具：
// 体积一句话、路径折掉用户名 —— 与包内口径一字不差。
func HumanBytes(n uint64) string { return humanBytes(n) }
func ScrubHome(s string) string  { return scrubHome(s) }
