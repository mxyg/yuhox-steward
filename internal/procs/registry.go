package procs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Entry 是登记处里的一行：我们亲手拉起（spawned）或替用户看着（guarded）的进程。
// Started 存下登记当时的 lstart —— pid 会被复用，认 pid 不认 lstart 的回收
// 会在若干天后杀掉一个恰好顶上新门牌号的无辜进程。
type Entry struct {
	Pid     int       `json:"pid"`
	Comm    string    `json:"comm"`
	Started string    `json:"started"`
	Source  string    `json:"source"`
	TS      time.Time `json:"ts"`
}

// Registry 是登记过的 pid 的 JSONL（追加式，与 internal/action 同一招：
// 崩最多坏一行，不坏整本）。同一 pid 以最后一条为准。
type Registry struct {
	path string
	mu   sync.Mutex
}

// Sources 的两个合法取值，写死：来源不可查的东西没有资格进批量回收名单。
const (
	SourceSpawned = "spawned"
	SourceGuarded = "guarded"
)

func OpenRegistry(path string) (*Registry, error) {
	if path == "" {
		return nil, errors.New("登记处要有路径")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return &Registry{path: path}, nil
}

func (g *Registry) Path() string { return g.path }

// Note 登记一个进程。source 只认 spawned|guarded ——
// 传进来的东西进不了这两类，登记就失败，不许「先记上再说」。
func (g *Registry) Note(p Proc, source string) error {
	if source != SourceSpawned && source != SourceGuarded {
		return fmt.Errorf("登记来源只认 %q 或 %q，传进来的是 %q", SourceSpawned, SourceGuarded, source)
	}
	if p.Pid <= 0 {
		return errors.New("登记要有真 pid")
	}
	e := Entry{Pid: p.Pid, Comm: p.Comm, Started: p.Started, Source: source, TS: time.Now()}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	f, err := os.OpenFile(g.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// Registered 读全表：同一 pid 留最后一条，坏行跳过（追加式文件的常态是
// 尾部可能有一条没写完的，不能因为它把整本判死）。按 pid 升序。
func (g *Registry) Registered() ([]Entry, error) {
	f, err := os.Open(g.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // 没登记过 = 空册子，不是读不到
		}
		return nil, err
	}
	defer f.Close()
	latest := map[int]Entry{}
	order := []int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Pid <= 0 || e.Source == "" {
			continue
		}
		if _, seen := latest[e.Pid]; !seen {
			order = append(order, e.Pid)
		}
		latest[e.Pid] = e
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.Ints(order)
	out := make([]Entry, 0, len(order))
	for _, pid := range order {
		out = append(out, latest[pid])
	}
	return out, nil
}
