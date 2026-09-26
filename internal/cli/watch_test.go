package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/stats"
)

// stubCol 直接满足 sampleer：第一点只播种（ErrNoWindow），之后每点都带窗口。
type stubCol struct{ n int }

func (s *stubCol) Sample(_ context.Context) (stats.Stats, error) {
	s.n++
	if s.n == 1 {
		return stats.Stats{}, stats.ErrNoWindow
	}
	return stats.Stats{GeneratedAt: "t", WindowSec: 1, Procs: []stats.Proc{{PID: 1, Comm: "A"}}}, nil
}

func TestWatch先播种再出行(t *testing.T) {
	var buf strings.Builder
	col := &stubCol{}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	if err := Watch(ctx, col, 50*time.Millisecond, &buf); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("行数太少：%v", lines)
	}
	var hello map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &hello); err != nil {
		t.Fatalf("第一行不是合法 JSON：%q", lines[0])
	}
	if hello["kind"] != "hello" {
		t.Fatalf("第一行必须是 hello（界面靠它判断流活着，而不是等第一个数）：%v", hello)
	}
	if hello["everyMs"] == nil {
		t.Fatal("hello 要带上间隔，界面才知道该多久读一行")
	}
	// 播种那一步不能往流里吐半份 JSON——界面会解出一个空读数当成「占用 0」。
	for _, ln := range lines[1:] {
		var s stats.Stats
		if err := json.Unmarshal([]byte(ln), &s); err != nil {
			t.Fatalf("非 hello 的行解不出 Stats：%q", ln)
		}
		if s.WindowSec <= 0 {
			t.Fatalf("窗口秒数必须为正，got %v：%q", s.WindowSec, ln)
		}
	}
	if col.n < 3 {
		t.Fatalf("250ms / 50ms 至少该采到第 3 点，got %d", col.n)
	}
}

// 真机上量到的形状：界面被关掉那一秒，最后那一次 Sample 里的 vm_stat / netstat -ibn /
// sysctl 全被 ctx 掐掉，三块各自诚实地报了"读不到"（一条 0.5 秒的流里 24 条只中这一条）。
// 没错，但不该吐：那是一份没人会看见的半份数据，界面拿到就得给一个正在关掉的窗口印一排红字。
type cancelCol struct {
	cancel func()
	n      int
}

func (s *cancelCol) Sample(_ context.Context) (stats.Stats, error) {
	s.n++
	if s.n == 1 {
		return stats.Stats{}, stats.ErrNoWindow
	}
	s.cancel() // 从采集中间取消：这就是外面 kill 进来时的先后顺序
	return stats.Stats{WindowSec: 0.5, Mem: stats.MemStat{Error: "vm_stat 里没认出页大小那一行"}}, nil
}

func TestWatch退出那一下不吐半份数据(t *testing.T) {
	var buf strings.Builder
	ctx, cancel := context.WithCancel(context.Background())
	col := &cancelCol{cancel: cancel}
	if err := Watch(ctx, col, 20*time.Millisecond, &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "vm_stat") {
		t.Fatalf("退出那一下的半份读数吐进流里了：%q", buf.String())
	}
	for _, ln := range strings.Split(strings.TrimSpace(buf.String()), "\n")[1:] {
		var s stats.Stats
		if err := json.Unmarshal([]byte(ln), &s); err != nil {
			t.Fatalf("解不出：%q", ln)
		}
		if s.Mem.Error != "" {
			t.Fatalf("流里出现了整块读不到的行：%q", ln)
		}
	}
}

func TestWatch一行一份(t *testing.T) {
	var buf strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_ = Watch(ctx, &stubCol{}, 40*time.Millisecond, &buf)
	sc := bufio.NewScanner(strings.NewReader(buf.String()))
	n := 0
	for sc.Scan() {
		if !json.Valid(sc.Bytes()) {
			t.Fatalf("这一行不是一份完整 JSON（说明写的时候塞了缩进多行）：%q", sc.Text())
		}
		n++
	}
	if n < 3 {
		t.Fatalf("40ms 一次、200ms 窗口，至少该有 3 行：got %d", n)
	}
}

func TestWatch间隔非正数直接拒(t *testing.T) {
	var buf strings.Builder
	if err := Watch(context.Background(), &stubCol{}, 0, &buf); err == nil {
		t.Fatal("--every 给 0 要当场拒绝，不许偷偷变成一直发")
	}
	if buf.Len() != 0 {
		t.Fatalf("拒绝之前一个字都不许吐：got %q", buf.String())
	}
}
