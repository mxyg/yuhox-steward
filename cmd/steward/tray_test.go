package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/tray"
	"github.com/yuhox/steward/internal/windows"
)

// 钉**生产者**的形状：Swift 那侧拿到 null 数组照样画得出空页，看上去就是
// 「这台机器菜单栏上没东西」，而真相是那一路压根没读到。空材料这一档最容易塌。
func TestTray_JSON出口里数组不许是null(t *testing.T) {
	b, err := json.Marshal(tray.Build(tray.Input{}, 7, "2026-09-28T10:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "errors"} {
		if doc[k] == nil {
			t.Errorf("%s 是 null：一趟没读到图标的报告也要能给出空数组（JSON：%s）", k, b)
		}
	}
	for _, k := range []string{"line", "scope", "manageNote"} {
		if doc[k] == nil {
			t.Errorf("%s 整个键没了：界面那侧就没有这一句可印", k)
		}
	}
	// 一格都没读到时，那句必须自己说"读不到"，不许留一个空句子让界面去圆场。
	line, _ := doc["line"].(string)
	if line == "" {
		t.Errorf("空材料的 line 是空串：%s", b)
	}
}

// 平台那句"动不了手"必须在 JSON 里成对出现（manageable=false + 原话），
// 界面上那颗按钮在不在就看这一对；出口不许替它圆场。
func TestTray_能动标记成对出去(t *testing.T) {
	raw := []windows.WindowRaw{{Owner: "控制中心", Pid: 1, Number: 2, Layer: 25,
		Bounds: windows.Rect{X: 1907, W: 34, H: 43}}}
	b, err := json.Marshal(tray.Build(tray.Input{Raw: raw, RawTotal: 1,
		Exe:        map[int]string{1: "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter"},
		ManageNote: "写进系统偏好的显隐键当场被改回原样"}, 7, "2026-09-28T10:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["manageable"] != false {
		t.Errorf("平台给了原话，JSON 里 manageable 却不是 false：%s", b)
	}
	if doc["manageNote"] != "写进系统偏好的显隐键当场被改回原样" {
		t.Errorf("那句原话没原样出去：%v", doc["manageNote"])
	}
	if !strings.Contains(doc["line"].(string), "改回原样") {
		t.Errorf("line 末尾没带上那句（界面上只有 line 一句话可印）：%v", doc["line"])
	}
}
