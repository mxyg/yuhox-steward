package action

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store 是追加式（append-only）的 JSONL：每行一条记录，永不改写已有行。
// 同一 id 的最后一条是权威状态。这样崩溃最多留下一行坏字节，不会留下一份坏文件。
type Store struct {
	path string
	mu   sync.Mutex
	f    *os.File
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return &Store{path: path, f: f}, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) Close() error { return s.f.Close() }

var ErrNoID = errors.New("动作记录必须有 id")

var (
	ErrNotSettled = errors.New("Settle 只能写入闭合态")
	ErrUnknownID  = errors.New("没有这条动作记录，无从闭合")
)

func (s *Store) Append(r Record) error {
	if r.ID == "" {
		return ErrNoID
	}
	if r.TS.IsZero() {
		r.TS = time.Now()
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.f.Write(append(b, '\n'))
	return err
}

// Latest 同一 id 取最后一条。读盘另开只读句柄，不受追加式写句柄影响；坏行跳过。
func (s *Store) Latest() map[string]Record {
	out := map[string]Record{}
	f, err := os.Open(s.path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) != nil || r.ID == "" || r.State == "" {
			continue
		}
		out[r.ID] = r
	}
	return out
}

// Recent 给台账界面：每个 id 只剩权威那一条，按时间升序，最多 limit 条（留最近的）。
// limit<=0 表示全给 —— 台账是要数得清的，界面不许自己截断成"看起来没那么多"。
func (s *Store) Recent(limit int) ([]Record, error) {
	all := s.Latest()
	out := make([]Record, 0, len(all))
	for _, r := range all {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TS.Before(out[j].TS) })
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// Unsettled 是下次启动的必读清单：还欠机器一次还原的动作。
func (s *Store) Unsettled() []Record {
	var out []Record
	for _, r := range s.Latest() {
		if !r.State.Settled() {
			out = append(out, r)
		}
	}
	return out
}

// Settle 闭合一条动作，但把原始证据字段原样带着走：收尾之后这条记录仍然要说得清
// "当时改了什么、怎么回读、怎么还原"。只补一个状态会把它洗成一条没信息的流水。
func (s *Store) Settle(id string, st State) error {
	if !st.Settled() {
		return ErrNotSettled
	}
	prev, ok := s.Latest()[id]
	if !ok {
		return ErrUnknownID
	}
	prev.State = st
	prev.TS = time.Now()
	return s.Append(prev)
}
