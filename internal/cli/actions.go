package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/action"
)

// ledgerRow 在原始记录上多带一个 settled：界面据此写"未还原"，
// 自己不再判 applied/verified/rolled-back 各算什么。判据只在这里一处。
type ledgerRow struct {
	action.Record
	Settled bool `json:"settled"`
}

func ActionsJSON(recs []action.Record, path string, now time.Time) (string, error) {
	rows := make([]ledgerRow, 0, len(recs))
	unsettled := 0
	for _, r := range recs {
		s := r.State.Settled()
		if !s {
			unsettled++
		}
		rows = append(rows, ledgerRow{Record: r, Settled: s})
	}
	note := ""
	switch {
	case len(rows) == 0:
		note = "还没有动过手（台账：" + path + "）"
	case unsettled > 0:
		note = fmt.Sprintf("有 %d 条没闭合：这些动作还欠机器一次还原", unsettled)
	default:
		note = "全部已闭合"
	}
	b, err := json.MarshalIndent(map[string]any{
		"generatedAt": now.Format(time.RFC3339),
		"path":        path,
		"records":     rows,
		"note":        note,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// ActionsHuman 给人 Terminal 核对用：没闭合的那几条必须当场看得出来，
// 一份"看着都挺干净"的台账比没有台账更危险。
func ActionsHuman(recs []action.Record, path string) string {
	if len(recs) == 0 {
		return "还没有动过手（台账：" + path + "）"
	}
	var lines []string
	unsettled := 0
	for _, r := range recs {
		mark := ""
		if !r.State.Settled() {
			mark = "  ← 未还原"
			unsettled++
		}
		lines = append(lines, fmt.Sprintf("%s  %s  %s%s",
			r.TS.Local().Format("01-02 15:04:05"), r.Capability, r.State, mark))
	}
	if unsettled > 0 {
		lines = append(lines, fmt.Sprintf("共 %d 条，其中 %d 条没闭合（还欠机器一次还原）", len(recs), unsettled))
	}
	return strings.Join(lines, "\n")
}
