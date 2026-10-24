package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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

// === 孤儿那一档 ===
//
// Watch 顶上那句「界面一退出这条子进程跟着收 —— 不留一个没人看的常驻采集器」
// 原来只在**正常关**那一路判过（界面里的 release()，判的是子进程随开关起落）。
// 2026-09-29 现场抓到一次没判到的形状：验收脚本被中途打断的那一趟，它起的
// `steward stats --watch` 又活了 1 小时 8 分钟（pid 39149，PPID=1，它自己的临时目录早被删了）。
// 那一档的 stdout 是重定向到文件的：读者走了也没人关管道，靠"写不出去"发现不了，
// 只能认一件事 —— 起我的那个人换了。
//
// 两条各钉一种错法，所以分开钉：
//   起它的人还在 → 不许自己收（自己收了球每秒断流，那是把功能做没了）
//   起它的人没了 → 必须自己收（不收就是那个每秒跑一趟 ps、没人看的常驻采集器）
// 而一起手 ppid 就是 1（nohup / setsid 那一类故意 detached）不算孤儿：那种用法本来就没有读者。
func TestParentGone只认起我的那个人换没换(t *testing.T) {
	cases := []struct {
		name     string
		start    int
		now      int
		wantGone bool
	}{
		{"起它的人还在", 4242, 4242, false},
		{"起它的人没了、被 launchd 接管", 4242, 1, true},
		{"起它的人没了、被别的进程收养", 4242, 99, true},
		{"一起手就是 detached：ppid 本来就是 1，不是换人", 1, 1, false},
	}
	for _, c := range cases {
		if got := parentGone(c.start, c.now); got != c.wantGone {
			t.Errorf("%s：parentGone(%d,%d)=%v，要的是 %v", c.name, c.start, c.now, got, c.wantGone)
		}
	}
}

// 真起三层：测试进程 → 一个出第一个点就退场的「起它的人」→ 流自己。
// 中间那层必须死在流还在写的时候，第三层的 ppid 才会变。
// 流那份 stdout 直接进文件而不是管道：管道那一档 EPIPE 会替我们收，量不到这一条。
func TestWatch_起它的人一没这条流自己收摊(t *testing.T) {
	switch os.Getenv("STEWARD_WATCH_ORPHAN_ROLE") {
	case "stream":
		f, err := os.OpenFile(os.Getenv("STEWARD_WATCH_ORPHAN_OUT"),
			os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "开文件失败：", err)
			os.Exit(2)
		}
		_ = Watch(context.Background(), &stubCol{}, 100*time.Millisecond, f)
		// 走到这儿说明 Watch 自己收了。再活三秒让上面那层来数行数：
		// 收摊和卡住是两件事，只有"不再吐新的"才算收了。
		time.Sleep(3 * time.Second)
		os.Exit(0)
	case "parent":
		out := os.Getenv("STEWARD_WATCH_ORPHAN_OUT")
		pidFile := os.Getenv("STEWARD_WATCH_ORPHAN_PID")
		f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "开文件失败：", err)
			os.Exit(2)
		}
		c := exec.Command(os.Args[0], "-test.run=TestWatch_起它的人一没这条流自己收摊")
		c.Env = append(os.Environ(),
			"STEWARD_WATCH_ORPHAN_ROLE=stream", "STEWARD_WATCH_ORPHAN_OUT="+out)
		c.Stdout = f
		c.Stderr = os.Stderr
		if err := c.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "起流失败：", err)
			os.Exit(2)
		}
		if err := os.WriteFile(pidFile, []byte(fmt.Sprintf("%d", c.Process.Pid)), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "写 pid 失败：", err)
			os.Exit(2)
		}
		// 等到流真出了点再退场：不然"它没涨"可能只是"它还没开始"。
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(out); err == nil && strings.Count(string(b), "\n") >= 2 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(0) // 起它的人当场退场，下面那一层从此是孤儿
	}

	dir := t.TempDir()
	out := filepath.Join(dir, "stream.jsonl")
	pidFile := filepath.Join(dir, "stream.pid")
	cmd := exec.Command(os.Args[0], "-test.run=TestWatch_起它的人一没这条流自己收摊")
	cmd.Env = append(os.Environ(),
		"STEWARD_WATCH_ORPHAN_ROLE=parent",
		"STEWARD_WATCH_ORPHAN_OUT="+out, "STEWARD_WATCH_ORPHAN_PID="+pidFile)
	if err := cmd.Start(); err != nil {
		t.Fatalf("起中间那层失败：%v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("中间那层退场退得不干净：%v", err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("没拿到流那一层的 pid：%v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("pid 文件里那个数不是数：%q", raw)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	// 判据一：这条流自己收摊（10 秒内没了）。100ms 一个点，不收的话它会一直跑下去。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if syscall.Kill(pid, 0) == nil {
		b, _ := os.ReadFile(out)
		t.Fatalf("起它的人已经退了 10 秒，这条流还活着（pid=%d，已经吐了 %d 行）：%s 那句承诺是假话",
			pid, strings.Count(string(b), "\n"), "界面一退出这条子进程跟着收")
	}
	// 判据二：收摊之前它确实在吐点（不然「停了」可能是一开始就没跑）。
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读不到那份流：%v", err)
	}
	if n := strings.Count(string(b), "\n"); n < 2 {
		t.Fatalf("这份流只出了 %d 行（hello 加至少一个点）：中间那层是在它跑起来之后才退的，说明它没在吐点", n)
	}
}
