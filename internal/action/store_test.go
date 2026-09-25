package action

import (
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
