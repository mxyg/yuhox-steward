package main

import (
	"encoding/json"
	"testing"

	"github.com/yuhox/steward/internal/windows"
)

// 钉**生产者**的形状：界面上 items / windows / apps / displays / errors 是 null 还是 []，
// 对 Swift 那侧是两回事 —— 拿到 null 它照样画得出空页，看上去像"这台机器没窗"，
// 而真相是那一路压根没读到。空清单那一档尤其要钉：它是这一格里最容易出现的失败形状。
func TestWindows_JSON出口里数组不许是null(t *testing.T) {
	rep := windows.Build(windows.Snapshot{}, 7, "2026-09-28T10:00:00+08:00")
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "errors", "windows", "apps", "displays"} {
		if doc[k] == nil {
			t.Errorf("%s 是 null：一趟没读到窗口的报告也要能给出空数组", k)
		}
	}
	if doc["line"] == nil || doc["scope"] == nil {
		t.Errorf("总结句或口径句没了：%s", b)
	}
	// 空材料这一档，五条结论必须全在且全是读不到：少一条就是界面少一格可印的东西。
	items, _ := doc["items"].([]any)
	if len(items) != rep.Total || len(items) == 0 {
		t.Fatalf("items 有 %d 条，total=%d：这份 JSON 自己打脸", len(items), rep.Total)
	}
	for _, raw := range items {
		it := raw.(map[string]any)
		if it["status"] != windows.StatusUnread {
			t.Errorf("一份空材料里 %v 却报 %v：没材料就不许下好话", it["key"], it["status"])
		}
	}
}

// 出口这里挑"有毛病的窗"只做过滤，不重判：
// 两头都要钉 —— 毛病窗得出来，正常窗不许混进来（混进来一次，客户就会以为桌面坏了）。
func TestBadWindows_只挑被点名的窗(t *testing.T) {
	ws := []windows.Window{
		{Owner: "终端", AppWindow: true, Offscreen: true},
		{Owner: "钉钉", AppWindow: true, Ghost: true},
		{Owner: "访达", AppWindow: true, Bounds: windows.Rect{W: 800, H: 600}, Alpha: 1},
		{Owner: "ControlCenter", Layer: 25, Alpha: 0}, // 系统窗：核心已经把它排除在判定外
	}
	got := badWindows(ws)
	if len(got) != 2 {
		t.Fatalf("挑出 %d 扇：%+v", len(got), got)
	}
	if got[0].Owner != "终端" || got[1].Owner != "钉钉" {
		t.Errorf("挑出来的是 %q、%q，应是那两扇有毛病的", got[0].Owner, got[1].Owner)
	}
}
