package extensions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 造一个假 profile：一个真 manifest 的扩展 + 一个 manifest 坏了的。
// 钉三件事：本地化名字要解析、坏 manifest 不能让整家塌掉、开关从偏好里来。
func fakeProfile(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	ext := filepath.Join(root, "Extensions", "abcdefghijklmnopabcdefghijklmnop")
	ver := filepath.Join(ext, "1.2.3_0")
	if err := os.MkdirAll(filepath.Join(ver, "_locales", "zh_CN"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := `{"name":"__MSG_i18n_name__","manifest_version":3,"version":"1.2.3","default_locale":"zh_CN",
		"permissions":["nativeMessaging","storage"],"host_permissions":["<all_urls>"]}`
	if err := os.WriteFile(filepath.Join(ver, "manifest.json"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
	msgs := `{"i18n_name":{"message":"划词翻译"}}`
	if err := os.WriteFile(filepath.Join(ver, "_locales", "zh_CN", "messages.json"), []byte(msgs), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "Extensions", "badbadbadbadbadbadbadbadbadbadbadbad")
	if err := os.MkdirAll(filepath.Join(bad, "0.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "0.0.0", "manifest.json"), []byte("{不是json"), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs := `{"extensions":{"settings":{
		"abcdefghijklmnopabcdefghijklmnop":{"state":1},
		"badbadbadbadbadbadbadbadbadbadbadbad":{"state":0,"disable_reasons":["1"]}}}}`
	if err := os.WriteFile(filepath.Join(root, "Preferences"), []byte(prefs), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestScanProfileResolvesLocalizedAndKeepsBadManifest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	base := filepath.Join(home, "Library", "Application Support", "Google", "Chrome")
	profile := filepath.Join(base, "Default")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(fakeProfile(t), profile); err != nil {
		t.Fatal(err)
	}
	rep, err := Scan(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// 2 条 Chromium + 1 条 Safari 的「如实占格」（容器不存在）。
	if len(rep.Items) != 3 {
		t.Fatalf("要 3 条，来了 %d：%+v", len(rep.Items), rep.Items)
	}
	good := rep.Items[0]
	if good.ID != "abcdefghijklmnopabcdefghijklmnop" {
		t.Fatalf("排序后第一条应是好的那条 id，来了 %s", good.ID)
	}
	if good.Name != "划词翻译" {
		t.Errorf("本地化名字没解析出「划词翻译」：%q", good.Name)
	}
	if !good.NativeMsg || !good.BroadHosts {
		t.Errorf("两条判据没到位：nativeMsg=%v broadHosts=%v", good.NativeMsg, good.BroadHosts)
	}
	if good.Enabled != "开" {
		t.Errorf("开关要读出「开」：%q", good.Enabled)
	}
	if good.ManifestV != 3 {
		t.Errorf("manifest 版本要 3：%d", good.ManifestV)
	}
	if good.Browser != "Chrome" {
		t.Errorf("单 profile 时归属就是浏览器名：%q", good.Browser)
	}
	bad := rep.Items[1]
	if bad.ID != "badbadbadbadbadbadbadbadbadbadbadbad" {
		t.Errorf("坏 manifest 的那条没归到 bad 的 id 下：%s", bad.ID)
	}
	if bad.Name != bad.ID {
		t.Errorf("manifest 坏了名字要落回扩展 id：%q vs %q", bad.Name, bad.ID)
	}
	if !strings.Contains(bad.Enabled, "关") {
		t.Errorf("disable_reasons 在手要判「关」：%q", bad.Enabled)
	}
	if !strings.Contains(bad.Enabled, "manifest.json 没读出来") {
		t.Errorf("manifest 读失败的原因也要带着：%q", bad.Enabled)
	}
}

func TestSafariUnreadableIsHonest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	rep, err := Scan(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var safari *Ext
	for i := range rep.Items {
		if rep.Items[i].Browser == "Safari" {
			safari = &rep.Items[i]
		}
	}
	if safari == nil {
		t.Fatal("Safari 那一格没出现（容器不存在也要如实占一格）")
	}
	if !strings.Contains(safari.Enabled, "读不到") {
		t.Errorf("容器不存在要写读不到：%q", safari.Enabled)
	}
}

func TestVersionLessByNumberNotLexical(t *testing.T) {
	if !versionLess("1.9.0", "1.10.0") {
		t.Error("1.9 要小于 1.10（字典序会判错）")
	}
	if versionLess("2.0.0", "1.99.9") {
		t.Error("2.0 不该小于 1.99")
	}
	if versionLess("1.2.3", "1.2.3") {
		t.Error("相等不该判小于")
	}
}
