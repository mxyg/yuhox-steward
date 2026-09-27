package netaudit

// 测试专用：真机字节存在 testdata/，全部是本机（macOS 15.6 / arm64，2026-09-27）实抓的输出。
// 放在 _test.go 里而不是解析器文件里——装进客户机的那份程序不需要、也不该会去读 testdata。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func fixture(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		return "", err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return "", fmt.Errorf("fixture %s 是空的——空文件上的「通过」不算通过", name)
	}
	return string(b), nil
}
