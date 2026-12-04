//go:build windows

package caps

import "testing"

// parseVer / archOf 是纯函数，任何机器都能考（交叉编译进 Windows 测试跑）。
// 版本读不到就空着 —— 不许拿 0 或猜的数顶上，这是与 darwin 同一条规矩。
func TestParseVer(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Microsoft Windows [Version 10.0.22631.4317]\n", "10.0.22631.4317"},
		{"Microsoft Windows [Version 10.0.19045.5011]", "10.0.19045.5011"},
		{"", ""},
		{"随便一句话", ""},
		{"[Version 9.9", ""},
	}
	for _, c := range cases {
		if got := parseVer(c.in); got != c.want {
			t.Fatalf("parseVer(%q)=%q，要 %q", c.in, got, c.want)
		}
	}
}

func TestArchOf(t *testing.T) {
	t.Setenv("PROCESSOR_ARCHITEW6432", "")
	t.Setenv("PROCESSOR_ARCHITECTURE", "AMD64")
	if got := archOf(); got != "amd64" {
		t.Fatalf("archOf()=%q，要 amd64", got)
	}
	// WOW64：32 位进程里看到的 AMD64 是假的，W6432 才是机器本来的架构。
	t.Setenv("PROCESSOR_ARCHITEW6432", "ARM64")
	if got := archOf(); got != "arm64" {
		t.Fatalf("WOW64 下 archOf()=%q，要 arm64", got)
	}
}
