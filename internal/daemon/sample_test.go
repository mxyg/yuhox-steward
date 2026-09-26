package daemon

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/stats"
)

// colStub 是一个数得出调用次数的采集器：真 Collector 的基线在它自己里面，
// 这里只测"巡检到没到点叫它、叫不动时巡检停没停"。
type colStub struct {
	mu     sync.Mutex
	n      int
	hangup bool // true = Sample 自己报错，模拟这一轮就是采不到
}

func (c *colStub) Sample(context.Context) (stats.Stats, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	if c.hangup {
		return stats.Stats{}, errors.New("这一轮读不出")
	}
	if c.n == 1 {
		return stats.Stats{}, stats.ErrNoWindow
	}
	return stats.Stats{WindowSec: 1, CPU: stats.CPUStat{BusyPct: 5, Cores: 8}}, nil
}

func (c *colStub) calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func Test采样写失败不许停巡检(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	// 一个只读目录：OpenSamples 不会报错（目录已存在），Write 才当场失败。
	roDir := filepath.Join(dir, "samples")
	if err := os.MkdirAll(roDir, 0o500); err != nil {
		t.Fatal(err)
	}
	samples, err := stats.OpenSamples(roDir)
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	col := &colStub{}
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read:    fakeRead{flag: 0},
		Set:     func(context.Context, int) error { return nil },
		Hold:    &holderStub{},
		Now:     func() time.Time { return time.Now() },
		Log:     log.New(&logBuf, "", 0),
		Samples: samples, Col: col, SampleEvery: 1})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Loop(ctx, 5*time.Millisecond); close(done) }()
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done

	if col.calls() < 3 {
		t.Fatalf("写失败之后巡检还在不在这条上：只叫到 %d 次", col.calls())
	}
	// 两条断言缺一不可：光看"循环没停"会漏掉写失败被咽掉，那日后 samples 少文件没人知道。
	if !strings.Contains(logBuf.String(), "采样历史写失败") {
		t.Fatalf("写失败必须吭一声，日志里只有：\n%s", logBuf.String())
	}
}

func Test播种点不进历史(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	samples, err := stats.OpenSamples(filepath.Join(dir, "samples"))
	if err != nil {
		t.Fatal(err)
	}
	col := &colStub{} // 第一次 Sample 返回 ErrNoWindow
	var logBuf bytes.Buffer
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0}, Set: func(context.Context, int) error { return nil },
		Hold: &holderStub{}, Now: func() time.Time { return time.Now() },
		Log: log.New(&logBuf, "", 0), Samples: samples, Col: col, SampleEvery: 1})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Loop(ctx, 5*time.Millisecond); close(done) }()
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done

	b, err := os.ReadFile(filepath.Join(samples.Dir, time.Now().Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatalf("历史文件没长出来：%v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, ln := range lines {
		if !strings.Contains(ln, `"windowSec":1`) {
			t.Fatalf("历史里出现了没有窗口的假记录：%s", ln)
		}
	}
	if len(lines) != col.calls()-1 {
		t.Fatalf("记的条数应等于出数的次数（got %d 条 / calls %d）", len(lines), col.calls())
	}
	if logBuf.Len() > 0 {
		t.Fatalf("一切正常时不该有日志：\n%s", logBuf.String())
	}
}

func Test没给采集器就不采(t *testing.T) {
	dir := t.TempDir()
	st := openStore(t, dir)
	cfgP := filepath.Join(dir, "config.json")
	if err := config.Save(cfgP, config.Default()); err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	d := New(Deps{Store: st, ConfigPath: cfgP, Paths: config.Paths{Run: dir},
		Read: fakeRead{flag: 0}, Set: func(context.Context, int) error { return nil },
		Hold: &holderStub{}, Now: func() time.Time { return time.Now() },
		Log: log.New(&logBuf, "", 0)})
	d.sample(context.Background(), 1) // 只给 Samples 不给 Col 也一样不碰
	if logBuf.Len() > 0 {
		t.Fatalf("没接线时不该有任何动静：\n%s", logBuf.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Loop(ctx, 5*time.Millisecond); close(done) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	<-done
	if _, err := os.Stat(filepath.Join(dir, "samples")); !os.IsNotExist(err) {
		t.Fatal("没给 Samples 就不该建出目录")
	}
}
