package move

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 造一个假家目录：下载里塞几个文件、AppData/Local 下一大一小两个应用、
// 一条早已是链接的旧搬家项。盘点要如实：大的进名单、小的落选、链接不再量。
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	w := func(rel string, content []byte) {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		w("Downloads/big"+string(rune('a'+i))+".bin", make([]byte, 75<<20)) // 75MB each
	}
	w("AppData/Local/bigapp/data.bin", make([]byte, 250<<20)) // 250MB（大头门槛 200MB 之上）
	w("AppData/Local/tiny/cache.bin", []byte("x"))
	w("Documents/WeChat Files/x.bin", make([]byte, 25<<20))
	// 已是链接的旧搬家项（非 Windows 用符号链接冒充 junction）
	if err := os.MkdirAll(filepath.Join(home, "AppData", "Local", "moved-real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "AppData", "Local", "moved-real"),
		filepath.Join(home, "AppData", "Local", "moved")); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestScanFindsBigKidsAndSkipsLinks(t *testing.T) {
	home := fakeHome(t)
	rep, err := Scan(context.Background(), home, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]Candidate{}
	for _, c := range rep.Candidates {
		byPath[c.Path] = c
	}
	dl, ok := byPath[filepath.Join(home, "Downloads")]
	if !ok || dl.Movable != "可以" || !dl.Measured {
		t.Errorf("Downloads 要在名单且可搬：%+v", dl)
	}
	if dl.Bytes < 200<<20 {
		t.Errorf("Downloads 三个 75MB 文件要量出 225MB 量级：%d", dl.Bytes)
	}
	big, ok := byPath[filepath.Join(home, "AppData", "Local", "bigapp")]
	if !ok || !big.Measured {
		t.Errorf("bigapp（250MB）要进大头名单：%+v", big)
	}
	if _, ok := byPath[filepath.Join(home, "AppData", "Local", "tiny")]; ok {
		t.Errorf("tiny（1 字节）不该进大头名单")
	}
	mv, ok := byPath[filepath.Join(home, "AppData", "Local", "moved")]
	if !ok {
		t.Fatalf("已是链接的那条要在名单里占一行（不装作没看见）")
	}
	if mv.Movable != "不行（已经是链接）" {
		t.Errorf("链接那条要判不行：%q", mv.Movable)
	}
	wc, ok := byPath[filepath.Join(home, "Documents", "WeChat Files")]
	if !ok || wc.Kind != "聊天数据" {
		t.Errorf("微信的账要标成聊天数据：%+v", wc)
	}
}

func TestPlanRejectsRootsAndSelfNesting(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "Downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, src, target string
		want              string // 空串＝应放行
	}{
		{"家目录本身", home, "D:/x", "不在家目录下"},
		{"AppData 根", filepath.Join(home, "AppData"), "D:/x", "不许整树搬"},
		{"AppData/Local 根", filepath.Join(home, "AppData", "Local"), "D:/x", "不许整树搬"},
		{"目标在自己里头", filepath.Join(home, "Downloads"), filepath.Join(home, "Downloads", "new"), "自己套自己"},
		{"正常搬家", filepath.Join(home, "Downloads"), "D:/y", ""},
	}
	for _, c := range cases {
		err := Plan(c.src, c.target, home)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s：不该拦：%v", c.name, err)
			}
			continue
		}
		if err == nil || !containsStr(err.Error(), c.want) {
			t.Errorf("%s：要拦（原因带 %q），来了：%v", c.name, c.want, err)
		}
	}
}

func TestVerifyTreeCountsAndBytes(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	if err := os.WriteFile(filepath.Join(a, "x.bin"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, _ := verifyTree(a, b); ok {
		t.Error("目标少一个文件不该判成")
	}
	if err := os.WriteFile(filepath.Join(b, "x.bin"), make([]byte, 99), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, _ := verifyTree(a, b); ok {
		t.Error("字节数差 1 不该判成")
	}
	if err := os.WriteFile(filepath.Join(b, "x.bin"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, why := verifyTree(a, b); !ok {
		t.Errorf("两边一致要判成：%s", why)
	}
}

func TestSizeDirBudgetHonest(t *testing.T) {
	home := fakeHome(t)
	past := time.Now().Add(-time.Second) // 预算已用尽
	_, measured, note := sizeDir(context.Background(), filepath.Join(home, "Downloads"), past)
	if measured {
		t.Error("预算用尽要如实报没量完")
	}
	if note == "" {
		t.Error("没量完要带一句话")
	}
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
