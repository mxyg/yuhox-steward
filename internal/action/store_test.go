package action

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func rec(id string, st State) Record {
	return Record{ID: id, Capability: "lid-no-sleep", Intent: "SleepDisabled=1",
		Before:   "SleepDisabled=0",
		Cmd:      "/usr/bin/pmset -a disablesleep 1",
		Verify:   "回读 pmset -g 取值为 1（缺键视为 0）",
		Rollback: "/usr/bin/pmset -a disablesleep 0；盖子合着则再 /usr/bin/pmset sleepnow",
		State:    st, TS: time.Now()}
}

func TestLastRecordWins(t *testing.T) {
	s := newStore(t)
	for _, st := range []State{Intent, Applied, Verified} {
		if err := s.Append(rec("a", st)); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Latest()["a"].State; got != Verified {
		t.Fatalf("同 id 最后一条才是权威：%s", got)
	}
	if len(s.Unsettled()) != 0 {
		t.Fatalf("verified 不该算未闭合：%v", s.Unsettled())
	}
}

// 崩在 applied 那一刻 → 下次启动必须认出来。这是"合盖不睡的黑洞"唯一的兜底。
func TestUnsettledCoversIntentAndApplied(t *testing.T) {
	s := newStore(t)
	s.Append(rec("crash", Applied))
	s.Append(rec("ok", Verified))
	s.Append(rec("half", Intent))
	u := s.Unsettled()
	if len(u) != 2 {
		t.Fatalf("got %v", u)
	}
	for _, r := range u {
		if r.ID != "crash" && r.ID != "half" {
			t.Fatalf("不该闭合：%s", r.ID)
		}
	}
}

// 台账要的是「每个 id 现在算不算收干净了」，不是过程流水。
// 权威态必须是同 id 的最后一条，且 b 停在 applied —— 它没闭合，界面上这行必须显示"未还原"。
func TestRecentKeepsAuthoritativeRecordPerIDInTimeOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actions.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_700_000_000, 0)
	rows := []Record{
		{ID: "a", Capability: "lid.sleep-disabled", Intent: "set 1", State: Intent, TS: base},
		{ID: "a", Capability: "lid.sleep-disabled", Intent: "收尾", State: RolledBack, TS: base.Add(time.Minute)},
		{ID: "b", Capability: "lid.sleep-disabled", Intent: "set 1", State: Applied, TS: base.Add(2 * time.Minute)},
	}
	for _, r := range rows {
		r.Cmd = "/usr/bin/pmset -a disablesleep 1"
		r.Verify = "回读 pmset -g 取值为 1"
		r.Rollback = "/usr/bin/pmset -a disablesleep 0"
		if err := s.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	got, err := s2.Recent(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("a 的两条要收成一条权威态：got %d %+v", len(got), got)
	}
	if got[0].ID != "a" || got[0].State != RolledBack {
		t.Fatalf("a 的权威态必须是最后那条：%+v", got[0])
	}
	if got[1].State.Settled() {
		t.Fatalf("b 停在 applied 就是没闭合：%+v", got[1])
	}
	// 收成一条不许把证据收成空壳：命令与回读口径得留着，台账才说得出"当时改了什么"。
	if got[0].Cmd == "" || got[0].Verify == "" {
		t.Fatalf("权威态洗掉了证据字段：%+v", got[0])
	}
}

// limit 留的是最近的几条，不是最老的几条 —— 截反了台账就永远看不到当前问题。
func TestRecentTruncatesFromTheNewEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actions.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < 30; i++ {
		if err := s.Append(Record{ID: fmt.Sprintf("id%02d", i), Capability: "x", State: Verified, TS: base.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	got, err := s2.Recent(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got[4].ID != "id29" || got[0].ID != "id25" {
		t.Fatalf("限制条数要留最近的那几条：got %+v", ids(got))
	}

	all, err := s2.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 30 {
		t.Fatalf("limit<=0 表示全给，界面不许拿截断后的条数当总数：%d", len(all))
	}
}

func ids(rs []Record) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestSettleAppendsInsteadOfRewriting(t *testing.T) {
	s := newStore(t)
	s.Append(rec("b", Intent))
	if err := s.Settle("b", RolledBack); err != nil {
		t.Fatal(err)
	}
	got := s.Latest()["b"]
	if got.State != RolledBack {
		t.Fatalf("got %s", got.State)
	}
	if !got.State.Settled() {
		t.Fatal("rolled-back 属于闭合态")
	}
	// 闭合之后这条记录仍然是"当时到底对机器做了什么"的唯一凭据：
	// 命令、回读口径、还原方式一个字都不许被收尾那条覆盖掉。
	if got.Cmd == "" || got.Verify == "" || got.Rollback == "" || got.Capability == "" {
		t.Fatalf("Settle 把证据字段洗掉了：%+v", got)
	}
}

// 追加式登记的代价是可能留下坏行（崩在写中途）；坏行必须跳过而不是让整份读不出来。
func TestLatestSkipsGarbageLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actions.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Append(rec("good", Verified))
	s.Close()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("这不是 JSON\n")
	f.WriteString(`{"id":"no-state"}` + "\n")
	f.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	l := s2.Latest()
	if len(l) != 1 || l["good"].State != Verified {
		t.Fatalf("got %+v", l)
	}
}
