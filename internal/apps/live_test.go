package apps

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// TestList_Live 是真机只读回：这台机器就是产品要面对的机器，假样本替代不了它。
// 只断言形状与诚实性，不断言数量——应用数随用户装删浮动。
func TestList_Live(t *testing.T) {
	if testing.Short() {
		t.Skip("-short 下不跑真机全扫")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("拿不到 home：", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	rep, err := List(ctx, execx.Real{}, home)
	if err != nil {
		t.Fatalf("List 在真机上失败：%v", err)
	}
	if len(rep.Apps) < 5 {
		t.Fatalf("真机不可能少于 5 个应用，got %d（roots 读不到：%v）", len(rep.Apps), rep.Errors)
	}
	var bigOne bool
	for _, a := range rep.Apps {
		if a.Name == "" {
			t.Errorf("有应用没名字连路径都标不出来：%+v", a.Path)
		}
		if a.Measured && a.Bytes > 100*1024*1024 {
			bigOne = true
		}
		if a.Version == "" && !strings.Contains(a.Note, "读不到") && !strings.Contains(a.Note, "不全") {
			t.Errorf("版本为空又没说为什么，违反诚实律：%+v", a)
		}
	}
	if !bigOne {
		t.Error("这台机器上至少该有一个 >100MB 的实测应用，一个都没量到说明 du 通路有问题")
	}
	t.Logf("Line: %s（耗时 %dms）", rep.Line, rep.TookMs)
	shown := 0
	for _, a := range rep.Apps {
		if a.System || shown >= 5 {
			continue
		}
		t.Logf("%s | %s | v%s | %dMB measured=%v | %s | %s", a.Name, a.BundleID, a.Version, a.Bytes/1024/1024, a.Measured, a.Signed, a.Arch)
		shown++
	}
	for _, g := range rep.Duplicates {
		t.Logf("重复安装： %s", strings.Join(func() []string {
			var s []string
			for _, a := range g {
				s = append(s, a.Path)
			}
			return s
		}(), " ↔ "))
	}
}
