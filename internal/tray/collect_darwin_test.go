//go:build darwin

package tray

import (
	"context"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 真机器上跑一趟。这一条不为判"能读出几个图标"（那台机器上挂着几家是随人的），
// 而是判三件在任何真机器上都必须成立的事：
//  1. 取数那两路真的接通了（CGWindowList + /bin/ps）——夹具考不到列名拼错、
//     命令路径不存在这类当场就塌的错；
//  2. 三态加总等于图标数（真数据里也有 0×0 与非路径 comm 这两族，
//     夹具只是把它们各摆了一个；真机器上是混在一起出现的）；
//  3. 平台那句"动不了手"是从采集层带出来的，不是界面编的。
func TestAuditLive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rep, err := Audit(ctx, execx.Real{}, time.Now())
	if err != nil {
		t.Fatalf("这一趟没读到：%v", err)
	}
	if rep.RawTotal == 0 {
		t.Fatal("整张窗口清单为空：CGWindowList 那一路没接通")
	}
	if len(rep.Items) == 0 {
		t.Fatalf("清单有 %d 扇却一格都不在 layer %d：那道线要重新对表（scope=%q）",
			rep.RawTotal, menuLayer, rep.Scope)
	}
	if got := rep.AppleCount + rep.ThirdPartyCount + rep.UnknownOwnerCount; got != rep.Icons {
		t.Errorf("真数据里加总就对不上：归属三态 %d，图标格 %d", got, rep.Icons)
	}
	if rep.Icons+rep.Overlays+rep.Placeholders != len(rep.Items) {
		t.Errorf("三种形状加起来 %d，格子总数 %d",
			rep.Icons+rep.Overlays+rep.Placeholders, len(rep.Items))
	}
	if rep.AppleCount == 0 {
		t.Errorf("一趟里连一格苹果自带都没认出来（控制中心、聚焦至少各一格）：%q", rep.Line)
	}
	if rep.Manageable || rep.ManageNote == "" {
		t.Errorf("macOS 上应当是动不了手且带原话：manageable=%v note=%q", rep.Manageable, rep.ManageNote)
	}
	// 归属那一路塌了要在 errors 里说话，不许让 19 格默默变成"读不到归属"。
	if rep.UnknownOwnerCount == rep.Icons && rep.Icons > 0 {
		t.Errorf("所有图标格都读不到归属，ps 那一路八成塌了：errors=%v", rep.Errors)
	}
	for _, it := range rep.Items {
		if it.Bounds.X < 0 {
			t.Errorf("%s 那格横坐标是负的（%d）：菜单栏那一路的矩形不是这么来的", it.Owner, it.Bounds.X)
		}
	}
	t.Logf("真读数：图标 %d 格（苹果 %d、第三方 %d、归属读不到 %d）、覆盖层 %d、占位 %d，整张清单 %d 扇，用时 %dms",
		rep.Icons, rep.AppleCount, rep.ThirdPartyCount, rep.UnknownOwnerCount,
		rep.Overlays, rep.Placeholders, rep.RawTotal, rep.TookMs)
}
