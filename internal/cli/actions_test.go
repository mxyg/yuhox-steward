package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/action"
)

// 台账上"未还原"三个字只能从这个布尔推出来，不许界面拿"我记得关过"来判。
func TestActionsJSONMarksUnsettledExplicitly(t *testing.T) {
	out, err := ActionsJSON([]action.Record{
		{ID: "x", Capability: "lid.sleep-disabled", State: action.Applied, TS: time.Unix(1700000000, 0)},
	}, "/tmp/a.jsonl", time.Unix(1700000100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"settled": false`) {
		t.Fatalf("applied 没闭合必须落成 settled:false：%s", out)
	}
}

func TestActionsJSONSettledTrueOnlyForClosed(t *testing.T) {
	out, err := ActionsJSON([]action.Record{
		{ID: "y", Capability: "lid.sleep-disabled", State: action.RolledBack, TS: time.Unix(1700000000, 0)},
		{ID: "z", Capability: "keepawake", State: action.Intent, TS: time.Unix(1700000050, 0)},
	}, "/tmp/a.jsonl", time.Unix(1700000100, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"settled": true`) {
		t.Fatalf("rolled-back 是闭合态：%s", out)
	}
	if !strings.Contains(out, `"settled": false`) {
		t.Fatalf("intent 还没落到机器上，不算闭合：%s", out)
	}
}

// 空台账要给出文件路径：界面才有"还没动过手 / 台账在别处"两种说法。
func TestActionsJSONEmptyLedgerSaysWhere(t *testing.T) {
	out, err := ActionsJSON(nil, "/tmp/a.jsonl", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"records": []`) {
		t.Fatalf("nil 要序列化成空数组，键不许缺席：%s", out)
	}
	if !strings.Contains(out, "/tmp/a.jsonl") {
		t.Fatalf("空的台账要带路径：%s", out)
	}
	if !strings.Contains(out, `"note"`) {
		t.Fatalf("没有记录时必须有一句给人看的话：%s", out)
	}
}

// 时间一律带时区偏移：台账上一个没偏移的钟点，换台机器看就读错了。
func TestActionsJSONTimestampsAreRFC3339(t *testing.T) {
	out, err := ActionsJSON([]action.Record{
		{ID: "x", Capability: "lid.sleep-disabled", State: action.Verified, TS: time.Unix(1700000000, 0)},
	}, "/tmp/a.jsonl", time.Unix(1700000100, 0))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		GeneratedAt string                   `json:"generatedAt"`
		Records     []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("解不出 JSON：%v\n%s", err, out)
	}
	if _, err := time.Parse(time.RFC3339, doc.GeneratedAt); err != nil {
		t.Fatalf("generatedAt 不是 RFC3339：%s", doc.GeneratedAt)
	}
	if len(doc.Records) != 1 {
		t.Fatalf("记录条数不对：%s", out)
	}
	if _, err := time.Parse(time.RFC3339, doc.Records[0]["ts"].(string)); err != nil {
		t.Fatalf("记录时间不是 RFC3339：%v", doc.Records[0]["ts"])
	}
}

// 人在终端里核账时，"未还原"不许被一句"全部 done"盖过去。
func TestActionsHumanUnsettledStandsOut(t *testing.T) {
	got := ActionsHuman([]action.Record{
		{ID: "u", Capability: "lid.sleep-disabled", State: action.Applied, TS: time.Unix(1700000000, 0)},
		{ID: "c", Capability: "lid.sleep-disabled", State: action.RolledBack, TS: time.Unix(1700000060, 0)},
	}, "/tmp/a.jsonl")
	if !strings.Contains(got, "未还原") {
		t.Fatalf("applied 那条必须标出来：%s", got)
	}
	if !strings.Contains(got, "1 条没闭合") {
		t.Fatalf("要给出没闭合的条数：%s", got)
	}
	if strings.Contains(got, "lid.sleep-disabled  rolled-back  ← 未还原") {
		t.Fatalf("闭合的那条不该标：%s", got)
	}
}
