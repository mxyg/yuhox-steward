package procs

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectResiduals(t *testing.T) {
	g, err := OpenRegistry(filepath.Join(t.TempDir(), "r.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	mine := Proc{Pid: 501, Comm: "/opt/me/helper", Args: "/opt/me/helper", Started: "Mon Sep 21 11:42:12 2026", RssKB: 2048}
	if err := g.Note(mine, SourceSpawned); err != nil {
		t.Fatal(err)
	}
	gone := Proc{Pid: 502, Comm: "/opt/me/old", Args: "/opt/me/old", Started: "Mon Sep 21 11:42:12 2026"}
	if err := g.Note(gone, SourceGuarded); err != nil {
		t.Fatal(err)
	}
	reused := Proc{Pid: 503, Comm: "/opt/me/reused", Args: "/opt/me/reused", Started: "Mon Sep 21 11:42:12 2026"}
	if err := g.Note(reused, SourceSpawned); err != nil {
		t.Fatal(err)
	}

	snap := Snapshot{Procs: []Proc{
		{Pid: 1, Ppid: 0, Comm: "launchd"},
		mine,
		// 503 还在表里，但 lstart 换了：登记的那个早死了，现在是顶门牌的无辜者。
		{Pid: 503, Ppid: 1, Comm: "/Applications/Innocent.app/Innocent", Started: "Tue Sep 22 09:00:00 2026"},
		// 孤儿：父 9999 不在表里。
		{Pid: 600, Ppid: 9999, Comm: "/usr/bin/stray", Started: "Mon Sep 21 12:00:00 2026"},
		// ppid=0（本机 launchd 的报法）不算孤儿。
		{Pid: 1, Ppid: 0, Comm: "dup"},
	}}

	res := DetectResiduals(snap, g)
	if len(res) != 2 {
		t.Fatalf("想要 registered(501) + orphan(600) 两条，得 %+v", res)
	}
	if res[0].Pid != 501 || res[0].State != "registered" || !res[0].Reclaimable {
		t.Errorf("registered 那条不对：%+v", res[0])
	}
	if !strings.Contains(res[0].Detail, "spawned") {
		t.Errorf("detail 要写来源：%q", res[0].Detail)
	}
	if res[1].Pid != 600 || res[1].State != "orphan" || res[1].Reclaimable {
		t.Errorf("orphan 那条必须只报告（Reclaimable=false）：%+v", res[1])
	}
	if !strings.Contains(res[1].Detail, "只报告") {
		t.Errorf("orphan 的 detail 要写明白红线：%q", res[1].Detail)
	}
}

func TestDetectResidualsNilRegistryGivesOrphansOnly(t *testing.T) {
	snap := Snapshot{Procs: []Proc{{Pid: 600, Ppid: 9999, Comm: "stray"}}}
	res := DetectResiduals(snap, nil)
	if len(res) != 1 || res[0].State != "orphan" {
		t.Fatalf("%+v", res)
	}
	for _, r := range res {
		if r.State != "registered" && r.State != "orphan" {
			t.Errorf("State 只能这两种，得 %q", r.State)
		}
	}
}

func TestDetectResidualsAllStatesReclaimableOnlyRegistered(t *testing.T) {
	// 红线 2 的穷举断言：任何输出里 Reclaimable=true 的必须 State=="registered"。
	g, _ := OpenRegistry(filepath.Join(t.TempDir(), "r.jsonl"))
	mine := Proc{Pid: 10, Comm: "a", Started: "s"}
	g.Note(mine, SourceSpawned)
	snap := Snapshot{Procs: []Proc{
		{Pid: 10, Ppid: 1, Comm: "a", Started: "s"},
		{Pid: 11, Ppid: 1, Comm: "b", Started: "s"},
		{Pid: 12, Ppid: 8888, Comm: "c", Started: "s"},
		{Pid: 13, Ppid: 8888, Comm: "d", Started: "s"},
	}}
	for _, r := range DetectResiduals(snap, g) {
		if r.Reclaimable && r.State != "registered" {
			t.Fatalf("未登记的 %d 竟被标成可回收", r.Pid)
		}
	}
}
