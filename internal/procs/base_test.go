package procs

import (
	"runtime"
	"testing"
)

// baseName 的分隔符口径：/ 与 \ 都切开（这一刀由 filepath.Base 按编译平台给）。
// Windows 侧 Comm 是 C:\… 全路径，按应用归组（GroupByApp 按 baseName 键）与
// 关键进程白名单判定（protect.go）都靠它；macOS 编译产物上不会出现反斜杠路径，
// 行为与旧版 path.Base 完全一致 —— 所以反斜杠那一半只在 windows 构建下有断言。
func TestBaseNameSeparators(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/usr/bin/foo", "foo"},
		{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome Helper", "Google Chrome Helper"},
		{"", "."},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases,
			struct{ in, want string }{`C:\Program Files\App\x.exe`, "x.exe"},
			struct{ in, want string }{`C:\a\b\c d\run helper.exe`, "run helper.exe"},
			struct{ in, want string }{`C:\x.exe`, "x.exe"},
		)
	}
	for _, c := range cases {
		if got := baseName(c.in); got != c.want {
			t.Errorf("baseName(%q) = %q，要 %q", c.in, got, c.want)
		}
	}
}
