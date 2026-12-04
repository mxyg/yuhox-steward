//go:build darwin

package tray

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/windows"
)

// 真机器上跑一趟。这一条不为判"能读出几个图标"（那台机器上挂着几家是随人的），
// 而是判三件在任何真机器上都必须成立的事：
//  1. 取数那两路真的接通了（CGWindowList + /bin/ps）——夹具考不到列名拼错、
//     命令路径不存在这类当场就塌的错；
//  2. 三态加总等于图标数（真数据里也有 0×0 与非路径 comm 这两族，
//     夹具只是把它们各摆了一个；真机器上是混在一起出现的）；
//  3. 有第三方图标时必须标成可以动手（至少能关对应应用），原话由采集层带出来。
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
	if rep.ThirdPartyCount > 0 {
		if !rep.Manageable || rep.ManageNote == "" {
			t.Errorf("有第三方图标时应当标成可以动手且带原话：manageable=%v note=%q third=%d",
				rep.Manageable, rep.ManageNote, rep.ThirdPartyCount)
		}
		if !strings.Contains(rep.ManageNote, "对应应用") {
			t.Errorf("能动的那句原话里要说清关掉的是对应应用：%q", rep.ManageNote)
		}
	}
	for _, it := range rep.Items {
		if it.Shape != ShapeIcon {
			continue
		}
		if it.Kind == KindThirdParty && !IsSelf(it) && !it.CanClose {
			t.Errorf("第三方图标 %s 应当能关，却 canClose=false note=%q", it.Owner, it.CloseNote)
		}
		if it.Kind == KindApple && it.CanClose {
			t.Errorf("苹果自带 %s 不该能从这里关：note=%q", it.Owner, it.CloseNote)
		}
	}
	for _, it := range rep.Items {
		if it.Shape != ShapeIcon {
			continue
		}
		if (it.Key == "com.apple.menuextra.wifi" || it.Key == "com.apple.menuextra.battery") && !it.CanHide {
			t.Errorf("%s 应当能藏，却 canHide=false note=%q", it.Key, it.HideNote)
		}
	}
	// 归属那一路塌了要在 errors 里说话，不许让 19 格默默变成"读不到归属"。
	if rep.UnknownOwnerCount == rep.Icons && rep.Icons > 0 {
		t.Errorf("所有图标格都读不到归属，ps 那一路八成塌了：errors=%v", rep.Errors)
	}
	// 每一格都得落在某一块真屏上。这一条替掉了原来那句「横坐标不许为负」——
	// 后者是对别人家的窗口过度断言：2026-09-29 本机实测昱弘播控那条 1040×37 的整条覆盖层
	// 自己把窗口摆出屏外 18 点（x=-18，判成覆盖层、不是图标格），而副屏摆在主屏左边时
	// 连真图标都会是负数。矩形来路对不对，判的是「在不在屏上」，不是「正不正」。
	// 屏的位置不随窗口动，所以这里另取一份快照只用来读显示器几何，不与上面那份比窗口清单。
	snap, err := windows.List(ctx)
	if err != nil {
		t.Fatalf("显示器那一路没读到（%v）：这一条判不了「格子在不在屏上」，别让它默默通过", err)
	}
	if len(snap.Displays) == 0 {
		t.Fatal("显示器清单为空：判不了「格子在不在屏上」")
	}
	for _, it := range rep.Items {
		// 0×0 那一族谁也盖不住，拿「在不在屏上」问它是问不到东西；
		// 它归另一条判据管（数进 Placeholders、不许数进 Icons，见上面那行加总）。
		if it.Shape == ShapePlaceholder {
			continue
		}
		onScreen := false
		for _, d := range snap.Displays {
			if it.Bounds.Overlaps(d.Bounds) {
				onScreen = true
				break
			}
		}
		if !onScreen {
			t.Errorf("%s 那格 %+v 不在任何一块屏上：这个矩形不是从 CGWindowList 那一趟搬来的",
				it.Owner, it.Bounds)
		}
	}
	t.Logf("真读数：图标 %d 格（苹果 %d、第三方 %d、归属读不到 %d）、覆盖层 %d、占位 %d，整张清单 %d 扇，用时 %dms",
		rep.Icons, rep.AppleCount, rep.ThirdPartyCount, rep.UnknownOwnerCount,
		rep.Overlays, rep.Placeholders, rep.RawTotal, rep.TookMs)
}
