package cli

import (
	"encoding/json"
	"time"

	"github.com/yuhox/steward/internal/stats"
)

// HistoryJSON 是主窗口那三条折线的唯一数据源。
// 一个点都没有不是错误：那是"刚开始采"。note 里直说，界面就不许画一条线出来冒充走势。
func HistoryJSON(points []stats.Stats, window time.Duration, now time.Time) (string, error) {
	if points == nil {
		// 键缺席和空数组在界面上是两回事：前者是"核心没答"，后者是"答了，没有点"。
		points = []stats.Stats{}
	}
	note := ""
	switch {
	case len(points) == 0:
		note = "这个窗口里还没有采样点（守护每 30 秒落一条，界面刚起来时是空的）"
	case len(points) < 3:
		note = "点太少，走势看不出来"
	}
	b, err := json.MarshalIndent(map[string]any{
		"generatedAt":   now.Format(time.RFC3339),
		"windowMinutes": int(window.Minutes()),
		"intervalSec":   30,
		"points":        points,
		"note":          note,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}
