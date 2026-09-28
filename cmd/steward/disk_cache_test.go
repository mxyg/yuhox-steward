package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/junk"
)

// 这一组钉的是 C 页取数超时的解法本身：进页那一路绝不现扫，读的是上一趟存下来的实测，
// 并且把「这份数是几点扫的」一起交出去。
// 依据是 2026-09-28 本机满载实测：一趟完整扫描 230 秒，而界面等不起的那条线是 25 秒。

func cacheCore(t *testing.T) *core {
	t.Helper()
	dir := t.TempDir()
	return &core{
		home:  dir,
		paths: config.Paths{Dir: dir, DiskScan: filepath.Join(dir, "disk-scan.json")},
	}
}

func cachedScan(when time.Time) junk.ScanResult {
	return junk.ScanResult{
		FinishedAt: when,
		TookMs:     230411,
		Map: junk.Map{
			Entries: []junk.Entry{
				{Key: "root.caches", Name: "用户缓存", Paths: []string{"/Users/x/Library/Caches"}, Bytes: 30 << 30, Measured: true, Reclaim: junk.ReclaimReportOnly},
				{Key: "dev.pip-cache", Name: "pip 缓存", Paths: []string{"/Users/x/Library/Caches/pip"}, Bytes: 121 << 20, Measured: true, Reclaim: junk.ReclaimTrash},
				{Key: "cache.pip", Name: "pip 缓存（重复的一节）", Paths: []string{"/Users/x/Library/Caches/pip"}, Bytes: 121 << 20, Measured: true, Reclaim: junk.ReclaimTrash},
			},
			Errors: []string{"在 3 分钟处只扫到了这些：这个数偏小，不是全量"},
		},
		Large:     []junk.LargeFile{{Path: "/tmp/big.iso", Bytes: 1 << 30}},
		Snapshots: []string{"com.apple.macbackuproot-2026-09-27_22-00-00Z"},
	}
}

// 没有缓存时这一页必须说"没扫过"，而且不许顺手报一个 0 当结论。
func Test没扫过时不报零当结论(t *testing.T) {
	c := cacheCore(t)
	rep := c.diskFromCache()
	if rep.HasScan {
		t.Fatal("一个文件都没写过，却报有实测")
	}
	if rep.ScanNote == "" {
		t.Error("没扫过必须带一句为什么，界面要印它")
	}
	if len(rep.Entries) != 0 {
		t.Errorf("没扫过却有编目条目：%+v", rep.Entries)
	}
	if strings.Contains(rep.Line, "敢动手的 0 格") {
		t.Errorf("总结句把「没扫」印成了「0 格可回收」：%q", rep.Line)
	}
	// 卷余量是当场读的（statfs 不要钱）：这一条即使没扫也该有数或有原因。
	if !rep.VolumeMeasured && rep.VolumeErr == "" {
		t.Error("卷余量既没读到也没留下原因")
	}
	if !strings.Contains(rep.Line, "扫一趟") {
		t.Errorf("总结句没把下一步指出去：%q", rep.Line)
	}
}

// 读缓存那一路：几点扫的、隔了多久、这一趟没查重复——三句都得在，且只出现一次。
func Test读缓存时那份数带着时间(t *testing.T) {
	c := cacheCore(t)
	when := time.Now().Add(-3 * time.Hour)
	if err := junk.SaveScan(c.paths.DiskScan, cachedScan(when)); err != nil {
		t.Fatalf("存缓存：%v", err)
	}
	rep := c.diskFromCache()
	if !rep.HasScan || !rep.FromCache {
		t.Fatalf("HasScan=%v FromCache=%v，读缓存必须两个都真", rep.HasScan, rep.FromCache)
	}
	if !strings.HasPrefix(rep.Line, "上一趟扫描（") {
		t.Errorf("总结句没抬头说这份数是几点扫的：%q", rep.Line)
	}
	if !strings.Contains(rep.Line, "小时前") {
		t.Errorf("三小时前的数没隔多久：%q（scanAge=%q）", rep.Line, rep.ScanAge)
	}
	// pip 那两格是同一坨，只加一次——这条在缓存路径上也得成立，
	// 因为"能腾多少"是要拿去做决定的许诺。
	if !strings.Contains(rep.Line, "另有 1 格与已计入的位置重叠") {
		t.Errorf("读缓存时没做路径去重：%q", rep.Line)
	}
	n := 0
	for _, e := range rep.Errors {
		if strings.Contains(e, "重复文件这一趟没查") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("「没查重复」那句出现 %d 次，应为 1 次（多出来的是每读一遍累加一次的来路）：%v", n, rep.Errors)
	}
	if len(rep.Snapshots) != 1 || len(rep.Large) != 1 {
		t.Errorf("大文件/快照没从缓存里拼回来：%+v / %+v", rep.Large, rep.Snapshots)
	}
}

// 同一份缓存连读两遍必须一模一样，且**不许把拼出来的话写回缓存**：
// 写回去下一遍就会在旧话上再叠一句，读十遍就是十遍"这一趟没查"。
func Test连读两遍一模一样也不脏写缓存(t *testing.T) {
	c := cacheCore(t)
	if err := junk.SaveScan(c.paths.DiskScan, cachedScan(time.Now().Add(-40*time.Minute))); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(c.paths.DiskScan)
	a := c.diskFromCache()
	b := c.diskFromCache()
	a.Line, b.Line = "", "" // 时间相关的抬头本来就该不同（"40 分钟前"vs 同一分钟，其实相同；这里只比内容）
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	if string(aj) != string(bj) {
		t.Errorf("同一份缓存连读两遍不一样：\n%s\n---\n%s", aj, bj)
	}
	after, _ := os.ReadFile(c.paths.DiskScan)
	if string(before) != string(after) {
		t.Error("读这一路把缓存改了——读不许动手，动了下一次进来的就是被拼过一遍的话")
	}
}

// 塌了的缓存不许当成"扫过了、表是空的"。
func Test缓存塌了说不能用而不是空表(t *testing.T) {
	c := cacheCore(t)
	if err := os.WriteFile(c.paths.DiskScan, []byte("{\"finishedAt\":\"不是时间\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep := c.diskFromCache()
	if rep.HasScan {
		t.Fatal("这份缓存是塌的，不该算有实测")
	}
	// 界面印的那句必须就是核心给出的原话——两处各写一遍，早晚对不上。
	_, _, why := junk.LoadScan(c.paths.DiskScan)
	if rep.ScanNote != why {
		t.Errorf("报告里说的是 %q，LoadScan 给的却是 %q", rep.ScanNote, why)
	}
}

// 回收之后：那几格从表里摘掉、卷余量当场重读，但扫描时间**不许**改成刚刚——
// 剩下的字节数还是那一趟量的，把时间戳抹成现在，界面就会替我们撒一句"这是现在的表"。
func Test回收后摘格但保留扫描时间(t *testing.T) {
	c := cacheCore(t)
	when := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := junk.SaveScan(c.paths.DiskScan, cachedScan(when)); err != nil {
		t.Fatal(err)
	}
	note := c.diskCacheAfterReclaim([]junk.ReclaimResult{
		{Key: "dev.pip-cache", Verified: true, MovedTo: filepath.Join(c.home, ".Trash", "pip")},
		{Key: "cache.pip", Verified: false, Error: "被拒绝"},
	}, filepath.Join(c.home, ".Trash"))
	if strings.Contains(note, "本来就不在") || strings.Contains(note, "没能更新") {
		t.Fatalf("这一趟本该更新成功，却说:%q", note)
	}
	res, found, why := junk.LoadScan(c.paths.DiskScan)
	if !found {
		t.Fatalf("回收后缓存读不回来了：%s", why)
	}
	if !res.FinishedAt.Equal(when) {
		t.Errorf("扫描时间被改成了 %v（原本是 %v）——那等于把旧数标成刚测的", res.FinishedAt, when)
	}
	for _, e := range res.Map.Entries {
		if e.Key == "dev.pip-cache" {
			t.Error("回收验成的那一格还留在表里：下次进页会看到一条已经不存在的位置")
		}
	}
	// 没验成的那条不许被摘掉：它还在原位置，摘了就等于告诉用户"已经清了"。
	kept := false
	for _, e := range res.Map.Entries {
		if e.Key == "cache.pip" {
			kept = true
		}
	}
	if !kept {
		t.Error("没验成回收的那一格被误摘了——它还好好在原位置")
	}
	if len(res.Map.Errors) == 0 || !strings.Contains(res.Map.Errors[len(res.Map.Errors)-1], "只会偏大不会偏小") {
		t.Errorf("表里没留下「这些数还是回收前那趟量的」这句话：%v", res.Map.Errors)
	}
}

func Test时间远近说人话(t *testing.T) {
	now := time.Date(2026, 9, 28, 12, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "刚刚"},
		{45 * time.Minute, "45 分钟前"},
		{5 * time.Hour, "5 小时前"},
		{50 * time.Hour, "2 天前"},
	} {
		if got := humanSince(now.Add(-tc.d), now); got != tc.want {
			t.Errorf("%v 前说成 %q，期望 %q", tc.d, got, tc.want)
		}
	}
	if got := humanSince(now.Add(time.Minute), now); !strings.Contains(got, "钟往回走") {
		t.Errorf("时间往回走必须说出来，got %q", got)
	}
	if got := humanDur(230411); got != "3 分 50 秒" {
		t.Errorf("230411 毫秒说成 %q", got)
	}
}
