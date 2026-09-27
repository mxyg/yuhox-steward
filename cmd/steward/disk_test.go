package main

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/junk"
)

// 本机真实存在的一种编目形状：同一个目录被两节各列了一次。
// 逐条相加等于把 pip 那 1.2 GiB 许诺两遍，用户照着清会发现腾不出那么多。
func TestReclaimTotals_同一坨只加一次(t *testing.T) {
	rep := &diskReport{Entries: []junk.Entry{
		{Key: "dev.pip-cache", Paths: []string{"/Users/x/Library/Caches/pip"}, Bytes: 121 << 20, Measured: true, Reclaim: junk.ReclaimTrash},
		{Key: "cache.pip", Paths: []string{"/Users/x/Library/Caches/pip"}, Bytes: 121 << 20, Measured: true, Reclaim: junk.ReclaimTrash},
		{Key: "cache.Google", Paths: []string{"/Users/x/Library/Caches/Google"}, Bytes: 2 << 30, Measured: true, Reclaim: junk.ReclaimTrash},
		{Key: "browser.chrome-cache", Paths: []string{"/Users/x/Library/Caches/Google/Chrome"}, Bytes: 1 << 30, Measured: true, Reclaim: junk.ReclaimTrash},
	}}
	got := reclaimTotals(rep)
	want := uint64((121 << 20) + 2<<30) // pip 一次 + Google 整包；Chrome 在 Google 里面，不再加
	if got.Bytes != want {
		t.Fatalf("合计 %d，期望 %d（naive 相加会是 %d）", got.Bytes, want, 121<<20*2+3<<30)
	}
	if got.NonEmpty != 2 || got.Skipped != 2 {
		t.Fatalf("计入 %d 格、跳过 %d 格，期望 2 / 2", got.NonEmpty, got.Skipped)
	}
	line := diskLine(rep, got)
	if !strings.Contains(line, "按路径去重") || !strings.Contains(line, "另有 2 格") {
		t.Fatalf("总结句没把去重说出去：%q", line)
	}
}

// 空的和读不到的都不许进许诺：前者腾不出东西，后者连有多大都不知道。
func TestReclaimTotals_空与读不到不进许诺(t *testing.T) {
	rep := &diskReport{Entries: []junk.Entry{
		{Key: "dev.deriveddata", Paths: []string{"/Users/x/Library/Developer/Xcode/DerivedData"}, Measured: true, Reclaim: junk.ReclaimTrash},
		{Key: "root.caches", Paths: []string{"/Users/x/Library/Caches"}, Bytes: 30 << 30, Measured: false, Reclaim: junk.ReclaimReportOnly},
		{Key: "tool.npm-cache", Paths: []string{"/Users/x/.npm"}, Bytes: 5 << 30, Measured: true, Reclaim: junk.ReclaimTrash},
	}}
	got := reclaimTotals(rep)
	if got.Bytes != 5<<30 {
		t.Fatalf("got %d，只该有 npm 那 5 GiB", got.Bytes)
	}
	if got.NonEmpty != 1 {
		t.Fatalf("非空格数 %d，期望 1", got.NonEmpty)
	}
	// 0 字节那一格仍然是「敢动手」的一格（点它没坏处），但不能冒充体积。
	if got.Kept != 2 {
		t.Fatalf("格数 %d，期望 2（含那格空的）", got.Kept)
	}
	if !strings.Contains(diskLine(rep, got), "非空 1 格") {
		t.Fatalf("总结句把空格算成了体积：%q", diskLine(rep, got))
	}
}

func TestPathOverlap(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/Users/x/.npm", "/Users/x/.npm", true},
		{"/Users/x/.npm", "/Users/x/.npm/_npx/a/node_modules", true},
		{"/Users/x/Library/Caches/pip", "/Users/x/Library/Caches/pipcache", false}, // 前缀像不是包含
		{"/Users/x/a", "/Users/x/b", false},
	}
	for _, c := range cases {
		if got := pathOverlap(c.a, c.b); got != c.want {
			t.Errorf("pathOverlap(%q, %q)=%v，期望 %v", c.a, c.b, got, c.want)
		}
	}
}
