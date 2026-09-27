package procs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openTestRegistry(t *testing.T) *Registry {
	t.Helper()
	g, err := OpenRegistry(filepath.Join(t.TempDir(), "registry.jsonl"))
	if err != nil {
		t.Fatalf("登记处开不了：%v", err)
	}
	return g
}

func TestRegistryNoteAndRead(t *testing.T) {
	g := openTestRegistry(t)
	p := Proc{Pid: 4242, Comm: "/usr/bin/true", Args: "/usr/bin/true", Started: "Mon Sep 21 11:42:12 2026"}
	if err := g.Note(p, SourceSpawned); err != nil {
		t.Fatalf("登记失败：%v", err)
	}
	if err := g.Note(p, SourceGuarded); err != nil {
		t.Fatalf("登记失败：%v", err)
	}
	entries, err := g.Registered()
	if err != nil {
		t.Fatalf("读册失败：%v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("同一 pid 应只留最后一条权威记录，得 %d 条", len(entries))
	}
	if entries[0].Source != SourceGuarded {
		t.Errorf("后登记的口径没赢：%+v", entries[0])
	}
	if entries[0].Started != p.Started {
		t.Error("登记处没存 lstart —— pid 复用将无法拆穿")
	}
}

// TestRegistryRejectsUnknownSource：来源不在这两类，登记失败 ——
// 「来源不可查的东西进不了批量回收名单」就是从这堵门开始的。
func TestRegistryRejectsUnknownSource(t *testing.T) {
	g := openTestRegistry(t)
	for _, src := range []string{"", "guess", "Spawned", "spawned ", "user"} {
		if err := g.Note(Proc{Pid: 1, Started: "x"}, src); err == nil {
			t.Errorf("来源 %q 竟然登记成功了", src)
		} else if !strings.Contains(err.Error(), "spawned") {
			t.Errorf("报错得说清只认哪两类：%v", err)
		}
	}
	entries, err := g.Registered()
	if err != nil || len(entries) != 0 {
		t.Errorf("被拒的登记不该留下任何条目：%v %+v", err, entries)
	}
}

func TestRegistrySkipsBrokenLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.jsonl")
	g, err := OpenRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	good, _ := json.Marshal(Entry{Pid: 7, Comm: "x", Source: SourceSpawned, Started: "s"})
	raw := string(good) + "\n这是半行坏字节{\"pid\":\n" +
		mustJSON(Entry{Pid: 8, Comm: "y", Source: SourceGuarded, Started: "s2"}) + "\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := g.Registered()
	if err != nil {
		t.Fatalf("坏行不该让整本判死：%v", err)
	}
	if len(entries) != 2 || entries[0].Pid != 7 || entries[1].Pid != 8 {
		t.Errorf("想要 pid 7、8 两条，得 %+v", entries)
	}
}

func TestRegistryMissingFileIsNotAnError(t *testing.T) {
	g, err := OpenRegistry(filepath.Join(t.TempDir(), "sub", "r.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := g.Registered()
	if err != nil || len(entries) != 0 {
		t.Errorf("从没登记过应给空册：%v %+v", err, entries)
	}
}

func mustJSON(e Entry) string {
	b, _ := json.Marshal(e)
	return string(b)
}
