package stats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSampleStore按日切(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSamples(dir)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 9, 26, 10, 0, 0, 0, time.Local)
	if err := s.Write(Stats{Mem: MemStat{Mem: Mem{Total: 1}}}, day); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(Stats{Mem: MemStat{Mem: Mem{Total: 2}}}, day.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(Stats{}, day.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"2026-09-26.jsonl": 2, "2026-09-27.jsonl": 1} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if got := len(strings.Split(strings.TrimSpace(string(b)), "\n")); got != want {
			t.Errorf("%s 行数 got %d want %d", name, got, want)
		}
	}
}

// 一条一行、且每条自己带上写入时刻 —— 回读解不出结构，这条历史日后就没法用来做卡顿归因。
func TestSampleStore一行一份可回读(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenSamples(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.Write(Stats{WindowSec: 1.5, CPU: CPUStat{BusyPct: 12, Cores: 16}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(Stats{WindowSec: 2, CPU: CPUStat{BusyPct: 30, Cores: 16}}, now); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, now.Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		t.Fatalf("两条要成两行，got %d", len(lines))
	}
	for i, ln := range lines {
		var got Stats
		if err := json.Unmarshal([]byte(ln), &got); err != nil {
			t.Fatalf("第 %d 行回读解不出：%v（%q）", i, err, ln)
		}
		if got.CPU.Cores != 16 || got.GeneratedAt == "" {
			t.Fatalf("第 %d 行回读值不对：%+v（每条都得带自己的写入时刻）", i, got)
		}
	}
}

func TestPrune只删过期的日文件(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 9, 26, 12, 0, 0, 0, time.Local)
	for _, d := range []int{0, -3, -6, -7, -9} {
		n := now.AddDate(0, 0, d).Format("2006-01-02") + ".jsonl"
		if err := os.WriteFile(filepath.Join(dir, n), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSamples(dir)
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.Prune(now, 7)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("9 天前与 7 天前那份该删（保留 7 天 = 只留 0/3/6 天），got %d", n)
	}
	for _, keep := range []string{"2026-09-26.jsonl", "2026-09-23.jsonl", "2026-09-20.jsonl", "readme.txt"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Errorf("不该删的被删了：%s", keep)
		}
	}
}

// mtime 会被供应商的复制/同步动作改过来路；按它删会把还有效的历史清掉。
func TestPrune按文件名日期而不是mtime(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 9, 26, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -20)
	p := filepath.Join(dir, old.Format("2006-01-02")+".jsonl")
	if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, now, now); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenSamples(dir)
	n, err := s.Prune(now, 7)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("文件名是 20 天前的就该删，哪怕 mtime 是刚刚")
	}
	// 反过来的那一半：mtime 很旧但文件名是今天的，不许删。
	today := filepath.Join(dir, now.Format("2006-01-02")+".jsonl")
	if err := os.WriteFile(today, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ancient := time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	if err := os.Chtimes(today, ancient, ancient); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Prune(now, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(today); err != nil {
		t.Fatal("今天的这份（文件名说了算）被 mtime 删掉了")
	}
}
