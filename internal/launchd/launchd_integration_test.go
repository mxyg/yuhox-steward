//go:build integration && darwin

package launchd

import (
	"context"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

// 真机口径：未加载时 launchctl 把提示打在 **stderr**，stdout 是空的。
// parsed() 只读 stdout，所以这条测试钉住的是"读错流就会把没装当成装好"这个坑。
// 不装任何东西，纯读。
func TestRealLaunchctlNotLoadedShape(t *testing.T) {
	m, err := Current()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	stdout, stderr, err := execx.Real{}.Run(ctx, sysinfo.Launchctl, "print", m.target())
	t.Logf("stdout=%q stderr=%q err=%v", stdout, stderr, err)
	if strings.Contains(stdout, "state = running") {
		t.Skip("本机已经装了本体，这条形状测试不适用")
	}
	if !strings.Contains(stderr, "Could not find") {
		t.Fatalf("真机上未加载的文案变了，parsed 的黑名单需要跟进：%q", stderr)
	}
	if parsed(stdout) {
		t.Fatal("未加载却读成已加载")
	}
	if m.Loaded(ctx) {
		t.Fatal("Loaded 在真机上误报")
	}
}
