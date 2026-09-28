package junk

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 这一组测试钉的是 C 页那条走不通的路：一趟完整扫描在这台机器上就是分钟级
// （2026-09-28 本机满载实测 `steward disk` 230 秒，~/Library/Containers 单独一条 du
// 在机器忙时要 5 分钟以上），而界面等不起的那条线是 25 秒。
// 唯一的诚实解法不是把预算调小（那会把大半张表读成"没量到"），而是
// 把上一趟的实测结果存下来、页面读它、并把它是什么时候扫的印出来。

func sampleScan() ScanResult {
	return ScanResult{
		FinishedAt: time.Date(2026, 9, 28, 7, 30, 0, 0, time.FixedZone("CST", 8*3600)),
		TookMs:     230411,
		DupRan:     true,
		Dupes: [][]DupCandidate{{
			{Path: "/tmp/a.bin", Bytes: 1 << 30, Sha256: "aa"},
			{Path: "/tmp/b.bin", Bytes: 1 << 30, Sha256: "aa"},
		}},
		Map: Map{
			Entries: []Entry{{Key: "root.caches", Name: "用户缓存", Bytes: 38273276 * 1024, Measured: true}},
			Errors:  []string{},
		},
		Large:     []LargeFile{{Path: "/tmp/big.iso", Bytes: 1 << 30}},
		Snapshots: []string{"com.apple.macbackuproot-2026-09-27_22-00-00Z-500GB"},
	}
}

// 存进去的必须原样读得回来——缓存最坏的错法是"读回来一半"。
func Test扫描结果存回去读得回来(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk-scan.json")
	want := sampleScan()
	if err := SaveScan(path, want); err != nil {
		t.Fatalf("SaveScan：%v", err)
	}
	got, found, why := LoadScan(path)
	if !found {
		t.Fatalf("刚存的东西读不回来（原因：%s）", why)
	}
	if !got.FinishedAt.Equal(want.FinishedAt) {
		t.Errorf("扫描时间存成 %v，存的却是 %v", got.FinishedAt, want.FinishedAt)
	}
	if len(got.Map.Entries) != 1 || got.Map.Entries[0].Bytes != want.Map.Entries[0].Bytes {
		t.Errorf("编目条目丢了或数变了：%+v", got.Map.Entries)
	}
	if len(got.Large) != 1 || len(got.Snapshots) != 1 {
		t.Errorf("大文件/快照没存全：large=%d snap=%d", len(got.Large), len(got.Snapshots))
	}
	if !got.DupRan {
		t.Error("这一趟查过重复没记下来：读缓存时界面就无法区分「0 组」和「没查」")
	}
	if len(got.Dupes) != 1 || len(got.Dupes[0]) != 2 {
		t.Errorf("重复候选没存全：%+v", got.Dupes)
	}
}

// 缓存文件是私人的（里面全是这台机器的路径），权限必须是 0600/0700，不许世界可读。
func Test扫描缓存的权限只给本用户(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "disk-scan.json")
	if err := SaveScan(path, sampleScan()); err != nil {
		t.Fatalf("SaveScan：%v", err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("缓存文件权限 %v，应为 0600（这份东西里有这台机器的全部路径）", st.Mode().Perm())
	}
	dsi, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dsi.Mode().Perm() != 0o700 {
		t.Errorf("缓存所在目录权限 %v，应为 0700", dsi.Mode().Perm())
	}
}

// 没有缓存不是错误，是这一页的状态。它必须回"没扫过"，而不是回一份空表让界面印"0 字节可回收"。
func Test没有缓存时说没扫过(t *testing.T) {
	_, found, why := LoadScan(filepath.Join(t.TempDir(), "不存在.json"))
	if found {
		t.Error("文件都不在却报读到了缓存")
	}
	if why == "" {
		t.Error("没读到必须有原因，界面要印它")
	}
}

// 缓存塌了（半截文件、被人改坏、版本不对）时必须说"这份缓存不能用，为什么"，
// 并且不许把塌了的它当成一份空扫描——那等于告诉用户这台机器一点垃圾都没有。
func Test缓存塌了不当成扫过(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", "{", "{\"finishedAt\":\"不是时间\"}", "null"} {
		path := filepath.Join(dir, "c.json")
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		got, found, why := LoadScan(path)
		if found {
			t.Errorf("这份内容是 %q，居然算读到了（got %+v）", bad, got)
		}
		if why == "" {
			t.Errorf("%q 塌了却没说为什么", bad)
		}
	}
}

// 存过一次再存第二次必须盖掉旧的，且中途不留半个文件：
// 界面读到旧的那份不算错，读到半截的新那份才是错。
func Test存第二次不留脏文件(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "disk-scan.json")
	if err := SaveScan(path, sampleScan()); err != nil {
		t.Fatal(err)
	}
	deep := sampleScan()
	deep.DupRan = false
	deep.Dupes = [][]DupCandidate{}
	if err := SaveScan(path, deep); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 1 {
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		t.Errorf("目录里剩下 %v，应只有那一份缓存（临时文件没清）", names)
	}
	got, found, why := LoadScan(path)
	if !found || got.DupRan {
		t.Errorf("第二次存的档没盖掉旧的：found=%v dupRan=%v why=%s", found, got.DupRan, why)
	}
}

// 作废缓存是"动了盘之后必须说的话"：用户刚回收完，那份数就不再是真的。
func Test作废缓存(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disk-scan.json")
	if err := SaveScan(path, sampleScan()); err != nil {
		t.Fatal(err)
	}
	if err := InvalidateScan(path); err != nil {
		t.Fatalf("InvalidateScan：%v", err)
	}
	if _, found, _ := LoadScan(path); found {
		t.Error("作废之后还读得到缓存")
	}
	// 没有缓存时作废不是错误：它本来就是"没有"这个状态。
	if err := InvalidateScan(path); err != nil {
		t.Errorf("对着没有的缓存作废不该报错：%v", err)
	}
}
