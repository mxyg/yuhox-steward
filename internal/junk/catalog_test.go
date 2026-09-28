//go:build darwin

package junk

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Catalog 的编排测试：假 home + 命令桩。
//
// 这里刻意**不**用真机的 du：测的是「读不到的怎么归因、不存在的怎么说、
// 没找到的位置出不出行、编目的 Why 全不全」这些编排逻辑，
// 数字本身在 parse_test.go 的真机 fixture 上测。

func runCatalog(t *testing.T, home string, s *stub) Map {
	t.Helper()
	lookupsFor(t)
	m, err := Catalog(context.Background(), s, home)
	if err != nil {
		t.Fatalf("Catalog 失败：%v（errors=%v）", err, m.Errors)
	}
	return m
}

func TestCatalog_读不到的不归零(t *testing.T) {
	home, s := tempHome(t)
	m := runCatalog(t, home, s)

	// 1) 根：Caches 本体量到了，但下面七个（桩里三个）被 TCC 挡住
	//    → measured=false、bytes 非 0、note 带原文。
	e := entryBy(t, m, "root.caches")
	if e.Measured {
		t.Fatalf("du 明确被挡，root.caches 还宣布 measured=true：%+v", e)
	}
	if e.Bytes == 0 {
		t.Fatal("读到的下界不许抹成 0")
	}
	for _, want := range []string{"读不到（权限）", "Operation not permitted", "com.apple.HomeKit"} {
		if !strings.Contains(e.Note, want) {
			t.Fatalf("note 里没有 %q：%q", want, e.Note)
		}
	}
	if e.Reclaim != ReclaimReportOnly {
		t.Fatalf("缓存区总量不该给按钮：%s", e.Reclaim)
	}

	// 2) 整个位置都读不到：bytes=0 是可以的，因为 measured=false 已经说明
	//    「这个 0 不是量出来的 0」。
	trash := entryBy(t, m, "root.trash")
	if trash.Measured {
		t.Fatalf("本机 ~/.Trash 连 opendir 都被挡，桩里也一样：%+v", trash)
	}
	if !strings.Contains(trash.Note, "读不到（权限）") {
		t.Fatalf("note=%q", trash.Note)
	}

	// 3) 空的和读不到是两句话。
	dd := entryBy(t, m, "dev.deriveddata")
	if !dd.Measured {
		t.Fatalf("DerivedData 不存在是一次成功读数：%+v", dd)
	}
	if dd.Bytes != 0 || dd.Note != EmptyNote {
		t.Fatalf("got bytes=%d note=%q，期望 0 + %q", dd.Bytes, dd.Note, EmptyNote)
	}

	// 4) 多候选里只有一部分存在：存在的照常计入，不存在的要说明，别静默。
	edge := entryBy(t, m, "browser.edge-cache")
	if !edge.Measured || edge.Bytes != 0 || edge.Note != EmptyNote {
		t.Fatalf("没装的浏览器要说成读不到：%+v", edge)
	}
	chrome := entryBy(t, m, "browser.chrome-cache")
	if !chrome.Measured || chrome.Bytes == 0 {
		t.Fatalf("Chrome 缓存该量到：%+v", chrome)
	}
	if !strings.Contains(chrome.Note, "不存在") {
		t.Fatalf("第二个候选不存在却没说明：%q", chrome.Note)
	}

	// 5) Safari：被挡的那一条不许有按钮。
	safari := entryBy(t, m, "browser.safari-cache")
	if safari.Measured || safari.Reclaim != ReclaimReportOnly {
		t.Fatalf("Safari 缓存在本机读不到也不许动：%+v", safari)
	}

	whyNotEmpty(t, m)
}

func TestCatalog_编目覆盖(t *testing.T) {
	home, s := tempHome(t)
	m := runCatalog(t, home, s)

	// 空间地图的九个根，一个都不能缺席（缺一条等于界面上一格空白）。
	for _, k := range []string{
		"root.caches", "root.developer", "root.containers", "root.groupcontainers",
		"root.appsupport", "root.downloads", "root.documents", "root.trash", "root.logstore",
	} {
		entryBy(t, m, k)
	}
	// 开发垃圾那几行。
	for _, k := range []string{
		"dev.deriveddata", "dev.ios-devicesupport", "dev.watchtvos-devicesupport",
		"dev.ios-devicestores", "sim.caches", "sim.devices", "dev.archives", "dev.userdata",
		"dev.diskimages", "dev.xctestdevices", "dev.pip-cache",
		"browser.chrome-cache", "browser.safari-cache", "browser.edge-cache", "browser.arc-cache",
		"tool.brew-cache", "tool.npm-cache", "tool.docker-image", "tm.snapshots",
	} {
		entryBy(t, m, k)
	}

	// 敢动手的那几条，必须都带「删了会少什么」。
	for _, k := range []string{"dev.deriveddata", "sim.caches", "tool.brew-cache", "tool.npm-cache", "dev.pip-cache"} {
		e := entryBy(t, m, k)
		if e.Reclaim != ReclaimTrash {
			t.Errorf("%s 应该是 trash，got %s", k, e.Reclaim)
		}
		if len([]rune(e.Why)) < 20 {
			t.Errorf("%s 的 Why 太短，挡不住误删：%q", k, e.Why)
		}
	}

	// 逐条缓存：苹果自己那批只报数，第三方那批才给按钮。
	if !hasEntry(m, "cache.Yarn") {
		t.Fatalf("缓存条目没摊开：%s", keysOf(m))
	}
	y := entryBy(t, m, "cache.Yarn")
	if y.Reclaim != ReclaimTrash || !y.Measured {
		t.Fatalf("cache.Yarn：%+v", y)
	}
	hk := entryBy(t, m, "cache.com.apple.HomeKit")
	if hk.Reclaim != ReclaimReportOnly || hk.Measured {
		t.Fatalf("HomeKit 该是只报数且读不到：%+v", hk)
	}

	// node_modules：两棵都该在，且不是编辑器扩展那种。
	alpha := entryBy(t, m, "nodemodules."+filepath.Join("proj", "alpha", "node_modules"))
	if alpha.Reclaim != ReclaimTrash || !alpha.Measured || alpha.Bytes == 0 {
		t.Fatalf("node_modules 条目不对：%+v", alpha)
	}

	// 快照：只报个数，不猜字节，而且必须说明要管理员。
	snap := entryBy(t, m, "tm.snapshots")
	if snap.Reclaim != ReclaimNeedsAdmin {
		t.Fatalf("快照必须 needs-admin：%+v", snap)
	}
	if snap.Measured {
		t.Fatal("tmutil 不给每个快照占多少字节，宣布 measured=true 就是没量过")
	}
	for _, want := range []string{"3 个", "com.apple.os.update", "管理员"} {
		if !strings.Contains(snap.Note, want) {
			t.Fatalf("快照 note 缺 %q：%q", want, snap.Note)
		}
	}

	// 卷：这条是真实 Statfs（假 home 也在真卷上），必须读到且数字可信。
	if !m.Volume.Measured {
		t.Fatalf("卷容量读不到：%s", m.Volume.Err)
	}
	if m.Volume.Total < 100_000_000_000 {
		t.Fatalf("本机是 2TB 卷，总量读成 %d 说明口径错了", m.Volume.Total)
	}
	if m.Volume.Free > m.Volume.Total {
		t.Fatal("可用比总量还多")
	}

	// 两节是包含关系，不写这句用户会加出一个虚高的总数。
	if !anyContains(m.Errors, "包含关系") {
		t.Fatalf("Errors 里没提重叠计数：%v", m.Errors)
	}

	// JSON 形状是界面吃的东西，键名不能漂。
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"key"`, `"measured"`, `"reclaim"`, `"tookMs"`, `"volume"`, `"paths"`, `"why"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("JSON 少了 %s", want)
		}
	}
}

func TestCatalog_没装的工具照样的出这一行(t *testing.T) {
	home, s := tempHome(t)
	// brew 不在桩的答案里 → 命令答不上来 → 这一行必须存在、measured=false、带原因，
	// 而不是整行消失（消失＝界面上一格空白，客户会以为程序漏了）。
	s.cacheDirs = map[string]string{"npm": filepath.Join(home, ".npm")}
	m := runCatalog(t, home, s)

	b := entryBy(t, m, "tool.brew-cache")
	if b.Measured {
		t.Fatalf("brew 没答上来还宣布量到了：%+v", b)
	}
	if b.Bytes != 0 {
		t.Fatalf("没量到就不该有数字：%d", b.Bytes)
	}
	if !strings.Contains(b.Note, "brew") {
		t.Fatalf("note 没说要量的是什么：%q", b.Note)
	}
	if b.Reclaim != ReclaimReportOnly {
		t.Fatalf("没量到的那一条不许给按钮：%s", b.Reclaim)
	}
	if !anyContains(m.Errors, "brew") {
		t.Fatalf("Errors 里没留这句：%v", m.Errors)
	}
	if n := entryBy(t, m, "tool.npm-cache"); !n.Measured {
		t.Fatalf("npm 答上来了却没量到：%+v", n)
	}
}

func TestCatalog_缓存目录清单读不到(t *testing.T) {
	home, s := tempHome(t)
	dir := filepath.Join(home, "Library", "Caches")
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Skipf("这台机器不让 chmod： %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	m := runCatalog(t, home, s)
	// 清单读不出：出一行 measured=false，而不是「这台机器没有缓存条目」。
	l := entryBy(t, m, "cache.listing")
	if l.Measured || l.Reclaim != ReclaimReportOnly {
		t.Fatalf("清单读不到却不像读不到：%+v", l)
	}
	if !strings.Contains(l.Note, "读不出来") {
		t.Fatalf("note=%q", l.Note)
	}
	if !anyContains(m.Errors, "条目清单读不出来") {
		t.Fatalf("Errors 没留这句：%v", m.Errors)
	}
	// 注意 root.caches 那一行仍然在（它是 du 直接量的根，不依赖清单）。
	entryBy(t, m, "root.caches")
}

func TestCatalog_node_modules扫不成(t *testing.T) {
	home, s := tempHome(t)
	s.nodeModules = nil
	s.findErr = "find: /Users/x/Library: Operation not permitted\n"
	s.answersErr = os.ErrPermission
	m := runCatalog(t, home, s)

	l := entryBy(t, m, "nodemodules.listing")
	if l.Measured {
		t.Fatalf("扫描失败却像读数：%+v", l)
	}
	if !strings.Contains(l.Note, "没扫出") {
		t.Fatalf("note=%q", l.Note)
	}
	if !anyContains(m.Errors, "node_modules") {
		t.Fatalf("Errors 没留这句：%v", m.Errors)
	}
}

func TestCatalog_长清单截断但数字全量(t *testing.T) {
	home, s := tempHome(t)
	// 造 maxCacheEntries+15 个能读到的缓存条目，触发截断。
	// 同时保留两个被挡的：截断**不许**把「读不到」的行挤掉。
	var rel []string
	for i := 0; i < maxCacheEntries+15; i++ {
		name := "zzcache" + string(rune('a'+i/26)) + strings.Repeat("x", i%26+1)
		rel = append(rel, "Library/Caches/"+name)
	}
	for _, r := range rel {
		if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(r)), 0o755); err != nil {
			t.Fatal(err)
		}
		s.sizes[filepath.Join(home, filepath.FromSlash(r))] = 2048
	}
	m := runCatalog(t, home, s)

	var cacheRows int
	for _, e := range m.Entries {
		if strings.HasPrefix(e.Key, "cache.") {
			cacheRows++
		}
	}
	if cacheRows > maxCacheEntries {
		t.Fatalf("截断没生效：%d 行", cacheRows)
	}
	// 被挡的两条必须还在（它们是证据，不是清单里最没用的行）。
	for _, k := range []string{"cache.com.apple.HomeKit", "cache.CloudKit", "cache.com.apple.Safari"} {
		if !hasEntry(m, k) {
			t.Fatalf("被权限挡住的 %s 被截掉了——等于装作量全了", k)
		}
	}
	// 截断这件事必须留下条数和合计字节。
	var found string
	for _, s := range m.Errors {
		if strings.Contains(s, "缓存条目共") {
			found = s
		}
	}
	if found == "" {
		t.Fatalf("没留下截断说明：%v", m.Errors)
	}
	for _, want := range []string{"项合计", "MiB"} {
		if !strings.Contains(found, want) {
			t.Fatalf("截断说明缺 %q：%q", want, found)
		}
	}
}

// Test空间地图每条各占一次du 钉住 Solo 分组。
//
// 为什么要钉这一条：合批看着只是「省几个进程」，但这台机器上 du 的输出是块缓冲的——
// 一批里有一条没扫完就被预算掀掉，**已经扫完的那几条的行也一起没了**。
// 本机 2026-09-28 实测：把 Caches（24 秒）和 Containers（>5 分钟）放一批、25 秒叫停，
// 收回来的行数是 0。表现是整节空间地图永远印「没轮到它」，而数字全在缓存里躺着。
// 这个测试盯的正是「谁和谁合批」，不是数字本身。
func Test空间地图每条各占一次du(t *testing.T) {
	home, s := tempHome(t)
	m := runCatalog(t, home, s)

	owner := map[string]string{}
	var rootKeys []string
	for _, e := range m.Entries {
		if !strings.HasPrefix(e.Key, "root.") {
			continue
		}
		rootKeys = append(rootKeys, e.Key)
		for _, p := range e.Paths {
			owner[p] = e.Key
		}
	}
	if len(rootKeys) < 8 {
		t.Fatalf("空间地图只出了 %d 条，这个测试就没东西可钉（有的键：%s）", len(rootKeys), keysOf(m))
	}

	// 1) 一次 du 里不许出现两条不同的 root.*。同一 key 自己的几个候选（root.logstore
	//    的 /var/log + ~/Library/Logs）算一条，那是同一个东西。
	for _, b := range s.duBatches {
		seen := map[string]bool{}
		for _, p := range b {
			if k, ok := owner[p]; ok {
				seen[k] = true
			}
		}
		if len(seen) > 1 {
			var who []string
			for k := range seen {
				who = append(who, k)
			}
			sort.Strings(who)
			t.Fatalf("一次 du 合进了 %d 条空间地图的根（%s）：合批里慢的那条会把整批的数一起带走\n\t这批参数：%s",
				len(seen), strings.Join(who, "、"), strings.Join(b, " "))
		}
	}

	// 2) 反过来说，修这个不许修成「每条路径各起一次 du」：du 是 IO 密集型，
	//    进程数从十来个变成九十个会把客户机器打成瓶颈（catalog.go 的 duParallel 说的就是这个）。
	//    合批的批数上界 = 固定那四组（dev/tools/caches/modules）各一批；
	//    把 Solo 套到全部条目上时，光是缓存清单和 node_modules 就各占一批，立刻越过上界。
	var merged int
	for _, b := range s.duBatches {
		hasRoot := false
		for _, p := range b {
			if _, ok := owner[p]; ok {
				hasRoot = true
			}
		}
		if !hasRoot {
			merged++
		}
	}
	if merged > 4 {
		t.Fatalf("不含空间地图的合批出现了 %d 批，上界 4（四个固定组各一批）——合批没在工作，等于每条路径各起一个 du 进程", merged)
	}
	if merged == 0 {
		t.Fatal("一批合批都没有：那 groups 那套分组机制是白写的")
	}
}

func anyContains(in []string, sub string) bool {
	for _, s := range in {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
