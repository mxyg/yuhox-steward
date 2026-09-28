package apps

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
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
	// 存档指向临时目录：这一趟既走完整的"量到→落盘"通路，又绝不往用户的
	// 真配置目录里写东西（真机上跑测试不该改动产品自己的数据）。
	rep, err := List(ctx, execx.Real{}, home, filepath.Join(t.TempDir(), "app-sizes.json"))
	if err != nil {
		t.Fatalf("List 在真机上失败：%v", err)
	}
	if len(rep.Apps) < 5 {
		t.Fatalf("真机不可能少于 5 个应用，got %d（roots 读不到：%v）", len(rep.Apps), rep.Errors)
	}
	// 这是一台机器上的第一份存档（临时目录里本来没东西），所以每一个量到的体积
	// 都该记在"当场量"那一栏；出现 reused>0 或 fresh 少于量到的个数，就是命中条件撒了谎。
	var nMeasured int
	for _, a := range rep.Apps {
		if a.Measured {
			nMeasured++
		}
	}
	if rep.SizesReused != 0 || rep.SizesFresh != nMeasured {
		t.Errorf("第一趟存档：fresh=%d reused=%d，量到 %d 个（应 fresh=%d、reused=0）；note=%q",
			rep.SizesFresh, rep.SizesReused, nMeasured, nMeasured, rep.SizesNote)
	}
	if !strings.Contains(rep.Line, "体积 "+strconv.Itoa(nMeasured)+" 个当场量") {
		t.Errorf("总结句没报体积来路：%q", rep.Line)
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
