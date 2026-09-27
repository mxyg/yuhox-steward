package junk

// 测试专用：真机输出存在 testdata/，是本次开发时在 M4 Max / macOS 15.6 上
// 原样抓下来的命令输出（du、tmutil、find、brew --cache、npm config get cache）。
//
// 和 internal/stats 同一做法：fixture 只在 _test.go 里读，装进客户机的那份程序
// 不需要、也不该会去读 testdata。空文件一律当失败——空 fixture 上的「通过」不算通过。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读不到 fixture %s：%v", name, err)
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		t.Fatalf("fixture %s 是空的——空文件上的「通过」不算通过", name)
	}
	return string(b)
}

// fixtureLines 数一下 fixture 的有效行数。
//
// 用途是让「在这份真机样本上通过」这件事本身可检查：
// 样本被清空或截断时测试要炸，而不是在空输入上安静地绿。
func fixtureLines(t *testing.T, name string, wantMin int) []string {
	t.Helper()
	var out []string
	for _, ln := range strings.Split(fixture(t, name), "\n") {
		if s := strings.TrimRight(ln, "\r"); s != "" {
			out = append(out, s)
		}
	}
	if len(out) < wantMin {
		t.Fatalf("fixture %s 只有 %d 行，少于要求的 %d 行——样本不对，测试结果不作数", name, len(out), wantMin)
	}
	return out
}
