package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/stats"
)

func TestHistoryJSON空窗口要说清原因(t *testing.T) {
	out, err := HistoryJSON(nil, 30*time.Minute, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"points": []`) {
		t.Fatalf("空窗口要点是空数组而不是键缺席（界面按数组长度决定画不画）：%s", out)
	}
	if !strings.Contains(out, "还没有采样点") {
		t.Fatalf("空得给出原因，界面那句提示从这里抄：%s", out)
	}
}

func TestHistoryJSON窗口与点(t *testing.T) {
	ps := []stats.Stats{{GeneratedAt: "a"}, {GeneratedAt: "b"}}
	out, err := HistoryJSON(ps, 5*time.Minute, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"windowMinutes": 5`) || !strings.Contains(out, `"generatedAt": "a"`) {
		t.Fatalf("窗口或点没带出去：%s", out)
	}
	if !strings.Contains(out, "点太少") {
		t.Fatalf("两个点画不出走势，这句必须给：%s", out)
	}
}

func TestHistoryJSON点够了就不解释(t *testing.T) {
	ps := []stats.Stats{{GeneratedAt: "a"}, {GeneratedAt: "b"}, {GeneratedAt: "c"}}
	out, err := HistoryJSON(ps, 5*time.Minute, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "点太少") || strings.Contains(out, "还没有采样点") {
		t.Fatalf("有足够点时不该出现解释：%s", out)
	}
}
