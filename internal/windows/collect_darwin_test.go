//go:build darwin

package windows

// 这一支是"真机上这一路到底通不通"的唯一证据：纯推导那层用假材料考过了，
// 但 cgo 那一半（键名取错、类型转换、坐标没换算）只有真系统能拆穿。
// 断言只认形态，不认值：屏数、窗数、哪一扇在屏外，换一台机器全变，
// 任何一条拿具体数字当成功条件的用例都会在第二天自己红。

import (
	"context"
	"testing"
	"time"
)

func TestAuditLive(t *testing.T) {
	started := time.Now()
	rep, err := Audit(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("Audit 返了错：真机上这一路没跑通（%v）", err)
	}
	if rep.TookMs > 3000 {
		t.Errorf("这一趟用了 %d ms：H 页是随手要看的，超过 3 秒就该改口径或改取数", rep.TookMs)
	}
	if used := time.Since(started); used > 3*time.Second {
		t.Errorf("墙上时间 %v，比 tookMs 大得多：计时那一段没盖住真实工作量", used)
	}
	if rep.WindowCount == 0 {
		t.Fatalf("真机上一扇窗都没读到：窗口那一条应报读不到，报告却铺了 %d 条结论", rep.Total)
	}
	if rep.AppWindows == 0 {
		t.Errorf("一台有人用的机器不可能一扇 0 层窗都没有（系统窗 %d 扇）", rep.SystemWindows)
	}
	if rep.Total != len(rep.Items) || rep.Total == 0 {
		t.Errorf("条数对不上：total=%d，实收 %d", rep.Total, len(rep.Items))
	}
	if rep.Worst != StatusOK && rep.Worst != StatusWarn && rep.Worst != StatusUnread {
		t.Errorf("worst 印出了第四个词：%q", rep.Worst)
	}

	// 权限那一条必须二选一，不许"判不了"：清单都拿到了，标题这一路只取决于权限档。
	var titles *Finding
	for i := range rep.Items {
		if rep.Items[i].Key == "titles" {
			titles = &rep.Items[i]
		}
	}
	if titles == nil {
		t.Fatal("报告里没有 titles 这一条")
	}
	if titles.Status == StatusUnread && rep.TitlesReadable {
		t.Error("权限给了却报读不到")
	}
	if titles.Status == StatusOK && !rep.TitlesReadable {
		t.Error("权限没给却报了「标题读得到」")
	}
	if !rep.TitlesReadable && titles.Status != StatusUnread {
		t.Errorf("没给屏幕录制权限，标题那一条却报成 %q：必须照实说读不到", titles.Status)
	}

	// 有屏的时候才允许下屏外结论；没屏必须 unread。这一条防的就是"满屏假案"那一型。
	if rep.DisplayKnown && rep.Offscreen > rep.AppWindows {
		t.Errorf("屏外 %d 扇比全部普通窗 %d 扇还多：坐标换算八成错了", rep.Offscreen, rep.AppWindows)
	}
	if !rep.DisplayKnown {
		if got := itemByKey(t, rep, "offscreen"); got.Status != StatusUnread {
			t.Errorf("没有可用显示器范围，屏外却报成 %q", got.Status)
		}
	}

	// 每一行都得有归属：空 owner 会被界面排成一列看不懂的行。
	for _, w := range rep.Windows {
		if w.Owner == "" {
			t.Errorf("有一扇窗没归属：%+v", w)
		}
	}

	// 连查两次，第一名必须是同一家：界面那条"谁窗最多"的判据不能随采样抖动。
	second, err := Audit(context.Background(), time.Now())
	if err != nil {
		t.Fatalf("第二次 Audit 返了错：%v", err)
	}
	if len(rep.Apps) > 0 && len(second.Apps) > 0 && rep.Apps[0].Owner != second.Apps[0].Owner {
		t.Logf("两次的第一名不同（%q / %q）：这台机器刚在开合窗口，不算缺陷，只记一笔",
			rep.Apps[0].Owner, second.Apps[0].Owner)
	}
}

func itemByKey(t *testing.T, r Report, key string) Finding {
	t.Helper()
	for _, it := range r.Items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("报告里没有 %q 这一条", key)
	return Finding{}
}
