package apps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

func TestResidues(t *testing.T) {
	home := t.TempDir()
	id := "com.example.foo"
	lib := filepath.Join(home, "Library")
	exists := []string{
		filepath.Join(lib, "Caches", id),
		filepath.Join(lib, "Preferences", id+".plist"),
		filepath.Join(lib, "Containers", id),
		filepath.Join(lib, "Group Containers", "TEAM99."+id), // 真机：沙盒应用的组容器带 Team ID 前缀
		filepath.Join(lib, "Saved Application State", id+".savedState"),
	}
	for _, p := range exists {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// /Library 下的位置不创建：真机上不该有 com.example.foo，Exists=false 本身就是读数。
	m := map[string]execx.Result{}
	for _, p := range exists {
		m["/usr/bin/du -sk "+p] = execx.Result{Stdout: fmt.Sprintf("3072\t%s\n", p)}
	}
	// Application Support 存在但 du 拒读：Exists=true、Measured=false，绝不落到 0。
	asDir := filepath.Join(lib, "Application Support", id)
	if err := os.MkdirAll(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	m["/usr/bin/du -sk "+asDir] = execx.Result{Stderr: "du: couldn't read", Err: errors.New("exit status 1")}
	// var/folders：find 挂了就是「扫不动」，不是「没有」。
	m["/usr/bin/find /private/var/folders -maxdepth 5 -name "+id+"*"] = execx.Result{Stderr: "find: FTS Read: Operation not permitted", Err: errors.New("exit status 1")}

	rs, err := Residues(context.Background(), &execx.Fake{Results: m}, home, id)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string][]Residue{}
	for _, r := range rs {
		byKey[r.Key] = append(byKey[r.Key], r)
	}

	caches := byKey["caches"][0]
	if !caches.Exists || !caches.Measured || caches.Bytes != 3072*1024 {
		t.Errorf("Caches 没量到：%+v", caches)
	}
	if caches.Reclaim != reclaimTrash {
		t.Errorf("用户 Library 下的残留该可 trash：%+v", caches)
	}
	if !strings.Contains(caches.Note, "缓存") {
		t.Errorf("每项要有一句话说明删了会少什么：%+v", caches)
	}
	gc := byKey["group-containers"]
	found := false
	for _, g := range gc {
		if strings.HasSuffix(g.Path, "TEAM99."+id) && g.Exists {
			found = true
		}
	}
	if !found {
		t.Errorf("带 Team ID 前缀的组容器必须 glob 得到，不能读成不存在：%+v", gc)
	}
	as := byKey["app-support"][0]
	if !as.Exists || as.Measured || !strings.Contains(as.Why, "体积读不到") {
		t.Errorf("du 拒读要 Exists=true + Measured=false + 原因：%+v", as)
	}
	sysPrefs := byKey["sys-preferences"][0]
	if sysPrefs.Exists {
		t.Error("测试 bundle id 不该真的在 /Library 下存在（ fixture 撞了真机？）")
	}
	if sysPrefs.Reclaim != reclaimReportOnly {
		t.Errorf("/Library 下的位置只能报告：%+v", sysPrefs)
	}
	vf := byKey["var-folders"][0]
	if !strings.Contains(vf.Why, "扫不动") {
		t.Errorf("find 失败要明说扫不动，不许报「没有残留」：%+v", vf)
	}
	if vf.Exists || vf.Measured {
		t.Errorf("扫不动时 Exists/Measured 都不许为真：%+v", vf)
	}
	// 每一项都要有 Why：不许有一格既没数也没解释。
	for _, r := range rs {
		if r.Why == "" {
			t.Errorf("%s 缺 Why：%+v", r.Key, r)
		}
	}
}

func TestResidues_MissingIsAReading(t *testing.T) {
	home := t.TempDir()
	rs, err := Residues(context.Background(), &execx.Fake{Results: map[string]execx.Result{}}, home, "com.example.none")
	if err != nil {
		t.Fatal(err)
	}
	prefs := rs[0]
	for _, r := range rs {
		if r.Key == "preferences" {
			prefs = r
		}
	}
	if prefs.Exists {
		t.Fatal("不存在要如实标 Exists=false——这是一次真读数")
	}
	if !strings.Contains(prefs.Why, "没有它的东西") {
		t.Errorf("要说明查过且没有：%+v", prefs)
	}
	if !strings.Contains(prefs.Path, "com.example.none.plist") {
		t.Errorf("不存在的项也要露出被查的路径：%q", prefs.Path)
	}
}

func TestResidues_BadBundleID(t *testing.T) {
	for _, bad := range []string{"", "  ", "*/..", "a/b"} {
		if _, err := Residues(context.Background(), &execx.Fake{}, "/tmp", bad); err == nil {
			t.Errorf("bundle id %q 该拒", bad)
		}
	}
}

func TestResidues_VarFoldersFound(t *testing.T) {
	home := t.TempDir()
	id := "com.example.tmp"
	hit := "/private/var/folders/ab/cd1234/T/" + id
	m := map[string]execx.Result{
		"/usr/bin/find /private/var/folders -maxdepth 5 -name " + id + "*": execx.Result{Stdout: hit + "\n"},
		"/usr/bin/du -sk " + hit: execx.Result{Stdout: "512\t" + hit + "\n"},
	}
	rs, err := Residues(context.Background(), &execx.Fake{Results: m}, home, id)
	if err != nil {
		t.Fatal(err)
	}
	var vf Residue
	for _, r := range rs {
		if r.Key == "var-folders" {
			vf = r
		}
	}
	if !vf.Exists || !vf.Measured || vf.Bytes != 512*1024 {
		t.Errorf("扫到了就要报出路径和体积：%+v", vf)
	}
	if vf.Reclaim != reclaimReportOnly {
		t.Error("/private/var 下永远只报告不代删")
	}
}
