package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 这一份测的是"苹果那本账落盘的那一份"能不能当证据用。
// 命门只有一条：**读不出来**与**这台机器没有常驻项**是两句完全不同的话，
// 前者要去看文件与权限，后者要去看机器 —— 混在一起就会把我们的 IO 失败说成机器干净。

func TestBTMCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "security-btm.json")
	body := "#1\n                 Name: X\n"
	if err := SaveBTM(path, BTMCache{TakenAt: time.Unix(1700000000, 0), Raw: body}); err != nil {
		t.Fatalf("存不下去：%v", err)
	}
	got, ok, why := LoadBTM(path)
	if !ok {
		t.Fatalf("存进去读不回来：%q", why)
	}
	if got.Raw != body {
		t.Errorf("原文不是进去那一份：%q", got.Raw)
	}
	if !got.TakenAt.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("取值时间变了：%v", got.TakenAt)
	}
	// 这份东西里是这台机器装了什么的完整清单。0600 这句不许指望"默认就是"：
	// CreateTemp 给的是 0600，但改名前后与目录权限都要钉住。
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat：%v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("缓存权限是 %v，应为 0600", st.Mode().Perm())
	}
	// 目录是自己建出来的那一种（第一次用这台机器）：MkdirAll 那一句必须给 0700，
	// 否则同组的人能翻这份"这台机器装了什么的完整清单"。
	sub := filepath.Join(t.TempDir(), "sub", "security-btm.json")
	if err := SaveBTM(sub, BTMCache{TakenAt: time.Unix(1700000000, 0), Raw: body}); err != nil {
		t.Fatalf("目录不存在时存不下去：%v", err)
	}
	if fi, err := os.Stat(filepath.Dir(sub)); err != nil {
		t.Fatalf("目录没建出来：%v", err)
	} else if fi.Mode().Perm() != 0o700 {
		t.Errorf("新建的缓存目录权限是 %v，应为 0700", fi.Mode().Perm())
	}
}

func TestBTMCacheMissingSaysNotReadYet(t *testing.T) {
	_, ok, why := LoadBTM(filepath.Join(t.TempDir(), "不在这里的.json"))
	if ok {
		t.Fatal("文件不在却说读到了")
	}
	// 这一句要带着下一步动作：光说"没有缓存"，下一个人只会去按刷新按钮，
	// 而按了也不会出现这份账（它要一次系统授权）。
	for _, want := range []string{"还没活读", "--refresh", "授权"} {
		if !strings.Contains(why, want) {
			t.Errorf("「没采过」那句少了 %q：%q", want, why)
		}
	}
	if strings.Contains(why, "0 条") || strings.Contains(why, "没有常驻") {
		t.Errorf("把没采过说成了这台机器没有常驻项：%q", why)
	}
}

func TestBTMCacheBadShapesAreNotUsable(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		body string
		want string
	}{
		{"不像 JSON", "这不是 JSON", "不像一份常驻账"},
		{"旧版形状", `{"version":99,"takenAt":"2026-01-01T00:00:00Z","raw":"#1\n"}`, "第 99 版"},
		{"没有取值时间", `{"version":1,"raw":"#1\n"}`, "取值时间"},
		{"字节数对不上（写到一半断了）",
			`{"version":1,"takenAt":"2026-01-01T00:00:00Z","raw":"#1\n","rawBytes":9999}`, "被改过或写坏"},
		{"空内容", `{"version":1,"takenAt":"2026-01-01T00:00:00Z","raw":"","rawBytes":0}`, ""},
	}
	for _, tc := range cases {
		path := filepath.Join(dir, tc.name)
		if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
			t.Fatalf("%s 写不下去：%v", tc.name, err)
		}
		_, ok, why := LoadBTM(path)
		if tc.want == "" {
			// 空内容这一种形状是对的、只是没东西：可以用，但判据那边会走"一个字没印"，
			// 缓存层不许替它决定这算不算"没采过"。
			if !ok {
				t.Errorf("%s：形状对的空账被说成不可用：%q", tc.name, why)
			}
			continue
		}
		if ok {
			t.Errorf("%s：这份是塌的，不能说能用", tc.name)
		}
		if !strings.Contains(why, tc.want) {
			t.Errorf("%s 那句要带 %q：%q", tc.name, tc.want, why)
		}
	}
}

func TestSaveBTMCleansUpTempOnBadPath(t *testing.T) {
	// 目录都开不出来（这里用一个已存在的普通文件当"目录"）时，
	// 不许在别处留下半截文件，也不许把"存好了"当成返回值骗过调用方。
	dir := t.TempDir()
	blocker := filepath.Join(dir, "占了名字的普通文件")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := SaveBTM(filepath.Join(blocker, "security-btm.json"),
		BTMCache{TakenAt: time.Now(), Raw: "#1\n"})
	if err == nil {
		t.Fatal("这条路径根本存不了，却返了 nil")
	}
	fs, _ := os.ReadDir(dir)
	for _, f := range fs {
		if strings.HasPrefix(f.Name(), ".security-btm-") {
			t.Errorf("临时文件没清掉：%s", f.Name())
		}
	}
}

func TestBTMProvenanceSaysLiveOrCache(t *testing.T) {
	now := time.Unix(1700000000, 0)
	if got := btmProvenance(true, time.Time{}, now); got != "" {
		t.Errorf("没有取值时间就不该有出处句：%q", got)
	}
	if got := btmProvenance(false, now.Add(-90*time.Second), now); !strings.Contains(got, "1 分钟") ||
		!strings.Contains(got, "缓存") {
		t.Errorf("距今九十秒要说清是缓存与多久：%q", got)
	}
	if got := btmProvenance(true, now.Add(-30*time.Second), now); !strings.Contains(got, "这一趟现读") {
		t.Errorf("活读那一路不许跟着说缓存：%q", got)
	}
	// 时钟回拨（改时区、NTP 回拨）会让"距今"变成负数。负数那句是怪话，
	// 要说的是"这份数不知道是什么时候的"。
	if got := btmProvenance(false, now.Add(time.Hour), now); !strings.Contains(got, "时钟对不上") {
		t.Errorf("取值时间比现在新，得说时钟对不上：%q", got)
	}
	if got := btmProvenance(false, now.Add(-50*time.Hour), now); !strings.Contains(got, "2 天") {
		t.Errorf("超过一天要按天说：%q", got)
	}
}
