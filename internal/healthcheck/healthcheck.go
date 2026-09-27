// Package healthcheck 是 F 组「体检与修复」的判定层：一趟只读，把散在别处的实采读数
// 按写死的口径判一遍，出「哪一条要紧、数是从哪来的、去哪儿修」。
//
// 三条规矩都是从前面几组抄回来的教训：
//
//  1. unread 是第三种状态，不是 ok 也不是 warn。「这台机器没装常驻服务所以没有
//     采样历史」和「查过了，没问题」是两句话；写成一句就是在骗人。
//  2. 每条判据都把自己的线印在文案里。没有线的"磁盘紧张"只是一个形容词。
//  3. 这一组不开新的写路径。修一律指向别组已经做过、已经验收过的动作
//     （Group 那一格），体检只负责判断与带路。
package healthcheck

import "fmt"

// 一个条目的三种下场。界面按这个数数，不许自己再判一遍。
const (
	StatusOK     = "ok"     // 判过了，没越线
	StatusWarn   = "warn"   // 判过了，越线了
	StatusUnread = "unread" // 没判：依据读不到，或这一趟压根没跑起来
)

// Item 是一条规则这一趟的下场。
//
// Value 在 ok/warn 里是带数的原话，在 unread 里是**读不到的原因** ——
// 这一格永远不许出现 0 顶替"查不到"。
// Fix/Group 只在 warn 时给：没病不许开药方。
type Item struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Value  string `json:"value"`
	Source string `json:"source"`
	Fix    string `json:"fix,omitempty"`
	Group  string `json:"group,omitempty"`
}

// Report 是一趟体检。Errors 装的是"这一趟整体少了哪一路采集"（命令跑挂了），
// 单个条目判不了不进 Errors —— 它已经在那个条目的 Value 里说清楚了，
// 再合并一句会让界面数出两个"读不到"。
type Report struct {
	GeneratedAt string `json:"generatedAt"`
	TookMs      int64  `json:"tookMs"`
	Items       []Item `json:"items"`
	// Total 与 items 一起给：界面数出的条数和这个数对不上，就说明这份 JSON
	// 半路塌了（别处真塌过：解码失败时列表是空的，而页面照样画得出来）。
	Total  int      `json:"total"`
	Errors []string `json:"errors"`
	Line   string   `json:"line"`
	// Scope 说清"这一趟故意没查什么"。不写出来，用户会把七条读不到
	// 理解成"这台机器能查的就只有这些"，而真相是我们挑了便宜的先查。
	Scope string `json:"scope"`
}

// LineOf 把条目数成人话的一句总述。
//
// 「判了几条 / 几条要紧 / 几条读不到」必须分开说：一台没装常驻服务的机器上
// 七条只能判五条，界面若只印"体检完成，2 项异常"，用户就不知道剩下两条是没查还是查过了。
func LineOf(items []Item) string {
	var warn, unread int
	for _, it := range items {
		switch it.Status {
		case StatusWarn:
			warn++
		case StatusUnread:
			unread++
		}
	}
	// 一条都没判成时不能写成"7 条查完，判了 0 条"——那句话听着像"机器很健康"，
	// 而真相是这台机器上根本没有可读的依据。
	if len(items)-unread == 0 {
		return fmt.Sprintf("%d 条一条都没判成（全读不到）", len(items))
	}
	line := fmt.Sprintf("%d 条查完，判了 %d 条", len(items), len(items)-unread)
	if warn > 0 {
		line += fmt.Sprintf("，%d 条要紧", warn)
	}
	if unread > 0 {
		line += fmt.Sprintf("，%d 条读不到", unread)
	}
	return line
}
