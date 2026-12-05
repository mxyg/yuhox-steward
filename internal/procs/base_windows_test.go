//go:build windows

package procs

import "testing"

// 反斜杠那一半在 darwin 构建下断不了（filepath.Base 按编译平台认分隔符），
// 所以 Windows 口径单独放在这个 windows 标签文件里，由 GOOS=windows 的
// build/vet 把关。
func TestBaseNameWindowsSeparators(t *testing.T) {
	cases := []struct{ in, want string }{
		{`C:\Program Files\App\x.exe`, "x.exe"},
		{`C:\a\b\c d\run helper.exe`, "run helper.exe"},
		{`C:\x.exe`, "x.exe"},
		{`D:\tools\node\node.exe`, "node.exe"},
	}
	for _, c := range cases {
		if got := baseName(c.in); got != c.want {
			t.Errorf("baseName(%q) = %q，要 %q", c.in, got, c.want)
		}
	}
}
