package apps

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读测试样本 %s：%v", name, err)
	}
	return string(b)
}

func TestParseInfoPlist(t *testing.T) {
	audacity := readTestdata(t, "info_plist_audacity.json")
	cases := []struct {
		name        string
		raw         string
		wantName    string
		wantID      string
		wantVersion string
		wantErrSub  string // 空串 = 必须无错
	}{
		{"真机 Audacity 全量输出", audacity, "Audacity", "org.audacityteam.audacity", "203.0.113.42", ""},
		{"缺 bundle id", `{"CFBundleName":"X","CFBundleVersion":"1.0"}`, "X", "", "1.0", "CFBundleIdentifier"},
		{"缺版本", `{"CFBundleName":"X","CFBundleIdentifier":"a.b"}`, "X", "a.b", "", "CFBundleShortVersionString"},
		{"两样都缺", `{"CFBundleName":"X"}`, "X", "", "", "没有版本号"},
		{"DisplayName 优先", `{"CFBundleDisplayName":"显示名","CFBundleName":"X","CFBundleIdentifier":"a.b","CFBundleShortVersionString":"2","CFBundleVersion":"2.9"}`, "显示名", "a.b", "2", ""},
		{"空输出", "", "", "", "", "空的"},
		{"坏 JSON（plutil 报错文本混进来）", "not json at all", "", "", "", "不是合法"},
		{"数字版本号也不洗成空", `{"CFBundleIdentifier":"a.b","CFBundleVersion":7}`, "", "a.b", "7", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, id, v, err := ParseInfoPlist([]byte(c.raw), "/tmp/Foo.app/Contents/Info.plist")
			if c.wantErrSub == "" && err != nil {
				t.Fatalf("不该报错，报了：%v", err)
			}
			if c.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErrSub) {
					t.Fatalf("错因该含 %q，实际：%v", c.wantErrSub, err)
				}
			}
			if n != c.wantName || id != c.wantID || v != c.wantVersion {
				t.Errorf("字段不符：got %q/%q/%q want %q/%q/%q（出错时也要带回认出的部分）", n, id, v, c.wantName, c.wantID, c.wantVersion)
			}
		})
	}
}

func TestParseDU(t *testing.T) {
	cases := []struct {
		out     string
		want    uint64
		wantErr bool
	}{
		{readTestdata(t, "du_audacity.txt"), 153380 * 1024, false},
		{"1234\t/Applications/Foo.app\n", 1234 * 1024, false},
		{"", 0, true},         // 退出 0 但没输出：不是 0 字节
		{"0\tfoo\n", 0, true}, // 0 可疑，bundle 不会是 0 KB
		{"du: xxx: Permission denied\n", 0, true},
		{"abc foo", 0, true},
	}
	for _, c := range cases {
		got, err := ParseDU(c.out)
		if c.wantErr && err == nil {
			t.Errorf("ParseDU(%q) 该报错却给了 %d", c.out, got)
		}
		if !c.wantErr && (err != nil || got != c.want) {
			t.Errorf("ParseDU(%q) = %d, %v; want %d", c.out, got, err, c.want)
		}
	}
}

func TestClassifyCodesign(t *testing.T) {
	cases := []struct {
		name        string
		stdout      string
		stderr      string
		err         error
		wantVerdict string
		wantDecided bool
	}{
		{"真机 Developer ID", "", readTestdata(t, "codesign_audacity.txt"), errors.New("exit status 1"), "签名可读", true},
		{"真机苹果签名", "", readTestdata(t, "codesign_apple.txt"), nil, "签名可读", true},
		{"真机未签名输出", "", readTestdata(t, "codesign_unsigned.txt"), errors.New("exit status 1"), "未签名", true},
		{"命令整个没回答（找不到 codesign）", "", "", errors.New("exec: no such file"), "", false},
		{"输出了但不认识", "", "some future format", nil, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, src, decided := classifyCodesign(c.stdout, c.stderr, c.err)
			if decided != c.wantDecided {
				t.Fatalf("decided=%v want %v", decided, c.wantDecided)
			}
			if decided {
				if v != c.wantVerdict {
					t.Errorf("verdict=%q want %q", v, c.wantVerdict)
				}
				if src != "codesign" {
					t.Errorf("来源要记明是谁答的，got %q", src)
				}
			} else if v == "未签名" {
				t.Fatal("没读出来时最不许下的结论就是「未签名」")
			}
		})
	}
}

func TestClassifySpctl(t *testing.T) {
	if v, src, ok := classifySpctl(readTestdata(t, "spctl_audacity.txt"), "", nil); !ok || v != "签名可读" || src != "spctl" {
		t.Errorf("真机 accepted 输出没被认出来：%q %q %v", v, src, ok)
	}
	if _, _, ok := classifySpctl("", "/Applications/Foo.app: rejected\nsource=no usable signature", errors.New("exit status 3")); ok {
		t.Error("rejected ≠ 未签名：Gatekeeper 拦截不下「签名可读」也不该被上层写成「未签名」")
	}
}

func TestParseLipo(t *testing.T) {
	cases := []struct {
		out     string
		want    string
		wantErr bool
	}{
		{readTestdata(t, "lipo_universal.txt"), "x86_64 + arm64", false},
		{readTestdata(t, "lipo_arm64e.txt"), "x86_64 + arm64e", false}, // 真机系统 Calculator 是 x86_64+arm64e 通用
		{"", "", true},
		{"fatal: can't open file", "", true},
	}
	for _, c := range cases {
		got, err := ParseLipo(c.out)
		if c.wantErr && err == nil {
			t.Errorf("ParseLipo(%q) 该报错却给了 %q", c.out, got)
		}
		if !c.wantErr && (err != nil || got != c.want) {
			t.Errorf("ParseLipo(%q) = %q, %v; want %q", c.out, got, err, c.want)
		}
	}
	if _, err := ParseLipo("unknown\n"); err == nil {
		t.Error("lipo 说 unknown 时必须报错，不许猜 arm64")
	}
}
