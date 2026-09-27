//go:build darwin

package procs

import (
	"context"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// 这一族测试全部真动手：自己 spawn 的子进程、真的 signal、真的 ps 回读。
// 被测的东西（发信号 + 回读定成败）不许 mock —— mock 掉了就等于没测。
// 除这些子进程外，测试不碰机器上任何一个别的 pid。

var liveRun = execx.Real{}

func newLedger(t *testing.T) *action.Store {
	t.Helper()
	st, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatalf("台账开不了：%v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// spawnDetachedSleep 起一个 /bin/sleep N 并让中间 sh 立刻退出，
// 使其挂到 launchd 底下 —— 我们杀掉它之后由 launchd 收尸，
// 不会在测试进程名下留僵尸干扰回读判词。
func spawnDetachedSleep(t *testing.T, secs int) int {
	t.Helper()
	// 后台孩子必须自己闭嘴（重定向掉继承的 stdout），否则 .Output() 会
	// 等管道全关 —— 而管道被 sleep 攥着，等于等它睡醒，测试假死 30 秒。
	out, err := exec.Command("/bin/sh", "-c", "/bin/sleep "+strconv.Itoa(secs)+" >/dev/null 2>&1 & echo $!").Output()
	if err != nil {
		t.Fatalf("spawn sleep 失败：%v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 0 {
		t.Fatalf("拿不到子进程 pid：%q", out)
	}
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	time.Sleep(80 * time.Millisecond) // 等 sh 退场、launchd 认领
	return pid
}

// spawnTermIgnorer 用测试二进制自我复制出一个无视 SIGTERM 的孩子：
// grace 档在它身上必须实测超时，这个「收不住」是真实存在的，不是编的。
// 它是测试进程的亲生孩子，杀掉后会短暂成为 <defunct> —— 正好把回读的
// 僵尸判词也真测一遍；由 t.Cleanup 里的 Wait 收尸。
func spawnTermIgnorer(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperTermIgnorer$", "-test.timeout=120s")
	cmd.Env = append(os.Environ(), "PROCS_TEST_TERM_IGNORED=1")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatalf("spawn 助手进程失败：%v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // 收尸；已经在处置里死掉的话这就是幂等的收尾
	})
	time.Sleep(150 * time.Millisecond)
	return cmd.Process.Pid
}

// TestHelperTermIgnorer 不是测试，是被 exec 出去的子进程本体。
func TestHelperTermIgnorer(t *testing.T) {
	if os.Getenv("PROCS_TEST_TERM_IGNORED") != "1" {
		t.Skip("这是 Dispose 测试的子进程入口，正常跑测试时跳过")
	}
	signal.Ignore(syscall.SIGTERM)
	time.Sleep(60 * time.Second)
}

func mustFound(t *testing.T, pid int) Proc {
	t.Helper()
	p, found, err := lookupProc(context.Background(), liveRun, pid)
	if err != nil {
		t.Fatalf("回读 pid %d 出错：%v", pid, err)
	}
	if !found {
		t.Fatalf("pid %d 预期还在进程表里，实际没了", pid)
	}
	return *p
}

func TestDisposeForceRealChild(t *testing.T) {
	pid := spawnDetachedSleep(t, 30)
	before := mustFound(t, pid)
	if before.RssKB == 0 {
		t.Fatal("sleep 进程的 RSS 实测为 0，ps 明明给过非零数")
	}
	led := newLedger(t)

	oc := Dispose(context.Background(), liveRun, nil, led, pid, "force")
	if !oc.Attempted || !oc.Gone || oc.StillThere {
		t.Fatalf("force 档实测没收掉：%+v", oc)
	}
	if oc.FreedKB != before.RssKB || oc.FreedKB == 0 {
		t.Errorf("FreedKB=%d，应等于动手前实测 RSS=%d", oc.FreedKB, before.RssKB)
	}
	// Gone 时 Error 只许一种合法内容：回读撞上了 launchd 还没收尸的 <defunct>。
	if oc.Error != "" && !strings.Contains(oc.Error, "僵尸") {
		t.Errorf("成功处置却带了别的错误话：%q", oc.Error)
	}
	assertLedger(t, led, "kill -KILL", action.Verified)
	after, found, _ := lookupProc(context.Background(), liveRun, pid)
	if found && after.Started == before.Started {
		t.Error("回读说 Gone 但再读一次还在 —— 判据不一致")
	}
}

func TestDisposeGraceRealChild(t *testing.T) {
	pid := spawnDetachedSleep(t, 30)
	mustFound(t, pid)
	led := newLedger(t)
	start := time.Now()

	oc := Dispose(context.Background(), liveRun, nil, led, pid, "grace")
	if !oc.Attempted || !oc.Gone {
		t.Fatalf("grace 档实测没收掉（sleep 对 SIGTERM 是默认处置，理当自己收）：%+v", oc)
	}
	if oc.FreedKB == 0 {
		t.Error("Gone 却没有释放量，动手前的 RSS 白读了")
	}
	if el := time.Since(start); el > graceWait+3*time.Second {
		t.Errorf("grace 窗口拖到 %v，超时逻辑有问题", el)
	}
	assertLedger(t, led, "kill -TERM", action.Verified)
}

func TestDisposeGraceTimesOutOnTermIgnorer(t *testing.T) {
	pid := spawnTermIgnorer(t)
	mustFound(t, pid)
	led := newLedger(t)

	oc := Dispose(context.Background(), liveRun, nil, led, pid, "grace")
	if !oc.Attempted {
		t.Fatalf("信号根本没发：%+v", oc)
	}
	if oc.Gone || !oc.StillThere {
		t.Fatalf("它无视 SIGTERM，回读必须说还在：%+v", oc)
	}
	if oc.FreedKB != 0 {
		t.Errorf("没掉就不许报释放量，得 %d", oc.FreedKB)
	}
	if !strings.Contains(oc.Error, "强杀") {
		t.Errorf("超时话术要指引另一档，得含「强杀」：%q", oc.Error)
	}
	recs := assertLedger(t, led, "kill -TERM", action.Abandoned)
	if !strings.Contains(recs[0].Verify, "lstart") {
		t.Error("Verify 字段要写清回读判据")
	}
}

func TestDisposeRejectsLaunchdWithoutSignal(t *testing.T) {
	led := newLedger(t)
	oc := Dispose(context.Background(), liveRun, nil, led, 1, "grace")
	if oc.Attempted {
		t.Fatal("pid 1 被拦下却还发 signaled —— Attempted 必须是 false")
	}
	if oc.Gone {
		t.Fatal("launchd 没了还谈什么这台机器")
	}
	if !oc.StillThere || oc.Error == "" {
		t.Fatalf("拒绝要给出可印的话：%+v", oc)
	}
	if !strings.Contains(oc.Error, "launchd") && !strings.Contains(oc.Error, "白名单") && !strings.Contains(oc.Error, "关键") {
		t.Errorf("拒绝理由没说是白名单拦的：%q", oc.Error)
	}
	if oc.FreedKB != 0 {
		t.Error("没动手不许报释放量")
	}
	// 红线 3 的对称面：不动手就不产生「动了手」的记录 —— 台账必须一条都不多。
	if recs, err := led.Recent(0); err != nil || len(recs) != 0 {
		t.Errorf("被拒绝的处置不该落账：%+v", recs)
	}
}

func TestDisposeRejectsBadModeAndNilLedger(t *testing.T) {
	oc := Dispose(context.Background(), liveRun, nil, newLedger(t), 4242, "nuke")
	if oc.Attempted || !strings.Contains(oc.Error, "grace") {
		t.Errorf("非法档位要挡在发信号之前：%+v", oc)
	}
	oc = Dispose(context.Background(), liveRun, nil, nil, 4242, "grace")
	if oc.Attempted || !strings.Contains(oc.Error, "台账") {
		t.Errorf("没有台账就不许动手：%+v", oc)
	}
}

func TestDisposeLedgerWriteFailureBlocksSignal(t *testing.T) {
	// 红线 3 的反面：台账写不进去 → 不动手。用关掉的文件模拟盘上失败。
	st, err := action.Open(filepath.Join(t.TempDir(), "a.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	pid := spawnDetachedSleep(t, 30)
	st.Close() // 之后的每一笔 Append 都会失败
	oc := Dispose(context.Background(), liveRun, nil, st, pid, "grace")
	if oc.Attempted {
		t.Fatal("台账坏了还敢发信号")
	}
	if !strings.Contains(oc.Error, "台账") {
		t.Errorf("%+v", oc)
	}
	mustFound(t, pid) // 子进程必须还活得好好的 —— 没被我们碰过
}

func TestDisposeMissingPid(t *testing.T) {
	led := newLedger(t)
	// 99999 是 macOS pid 上限内的号段，本机实测未被占用。
	before, found, err := lookupProc(context.Background(), liveRun, 99999)
	if err != nil {
		t.Fatalf("回读通路本身出问题：%v", err)
	}
	if found {
		t.Skipf("99999 在这台机器上竟然被占了（%+v），换个号再测", before)
	}
	oc := Dispose(context.Background(), liveRun, nil, led, 99999, "force")
	if oc.Attempted {
		t.Error("对一个不在表里的 pid 发信号是赌博")
	}
	if !oc.Gone || oc.StillThere {
		t.Errorf("回读实测就是不在，Gone 该为真：%+v", oc)
	}
	if recs, _ := led.Recent(0); len(recs) != 0 {
		t.Errorf("无需动手就不该落账：%+v", recs)
	}
}

func TestReclaimRefusesUnregisteredPid(t *testing.T) {
	pid := spawnDetachedSleep(t, 30)
	mustFound(t, pid)
	reg, err := OpenRegistry(filepath.Join(t.TempDir(), "r.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	led := newLedger(t)

	outs := Reclaim(context.Background(), liveRun, reg, led, []int{pid})
	if len(outs) != 1 {
		t.Fatalf("%+v", outs)
	}
	oc := outs[0]
	if oc.Attempted || oc.Gone || !oc.StillThere {
		t.Fatalf("未登记的 pid 竟被动手了：%+v", oc)
	}
	if !strings.Contains(oc.Error, "只报告不自动杀") {
		t.Errorf("拒绝话术要引红线：%q", oc.Error)
	}
	mustFound(t, pid) // 实测它还活着 —— 「没杀」不是嘴上说的，是回读出来的
	if recs, _ := led.Recent(0); len(recs) != 0 {
		t.Errorf("没动手不该有台账：%+v", recs)
	}
}

func TestReclaimRegisteredEscalatesGraceThenForce(t *testing.T) {
	pid := spawnTermIgnorer(t)
	proc := mustFound(t, pid)
	reg, err := OpenRegistry(filepath.Join(t.TempDir(), "r.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Note(proc, SourceSpawned); err != nil {
		t.Fatal(err)
	}
	led := newLedger(t)

	outs := Reclaim(context.Background(), liveRun, reg, led, []int{pid})
	if len(outs) != 2 {
		t.Fatalf("想要 grace+force 两条各说各的话，得 %+v", outs)
	}
	g, f := outs[0], outs[1]
	if g.Mode != "grace" || !g.Attempted || !g.StillThere {
		t.Errorf("grace 档就该实测收不住：%+v", g)
	}
	if f.Mode != "force" || !f.Attempted || !f.Gone {
		t.Errorf("force 档实测必须收掉：%+v", f)
	}
	if f.FreedKB == 0 {
		t.Error("force 成功却没报释放量")
	}
	if recs, _ := led.Recent(0); len(recs) != 2 {
		t.Errorf("两档各一条台账：%+v", recs)
	}
	if len(led.Unsettled()) != 0 {
		t.Errorf("台账没闭合：%+v", led.Unsettled())
	}
}

func TestDisposeRecordsIntentBeforeSignal(t *testing.T) {
	// 红线 3 + 诚实回滚：intent 先落盘，Rollback 不许编假撤销。
	pid := spawnDetachedSleep(t, 30)
	led := newLedger(t)
	Dispose(context.Background(), liveRun, nil, led, pid, "force")
	recs, err := led.Recent(0)
	if err != nil || len(recs) != 1 {
		t.Fatalf("%+v %v", recs, err)
	}
	r := recs[0]
	if r.Capability != "proc-dispose" {
		t.Errorf("capability 应为 proc-dispose：%q", r.Capability)
	}
	if !strings.Contains(r.Rollback, "回滚") || !strings.Contains(r.Rollback, "重新打开") || strings.Contains(r.Rollback, "自动恢复原状") {
		t.Errorf("Rollback 必须说实话：杀掉的进程回滚不了，只能用户重开：%q", r.Rollback)
	}
	if !strings.Contains(r.Intent, "回滚") || !strings.Contains(r.Intent, "重新打开") {
		t.Errorf("Intent 也要写清回滚的真实含义：%q", r.Intent)
	}
	if !strings.Contains(r.Before, "lstart=") {
		t.Errorf("Before 要带动手前实测（含 lstart，防 pid 复用）：%q", r.Before)
	}
	if !strings.Contains(r.Verify, "ps") {
		t.Errorf("Verify 要写回读方法：%q", r.Verify)
	}
}

// assertLedger 查台账：cmd 前缀与闭合态对不对、有没有欠着未闭合的行。
func assertLedger(t *testing.T, led *action.Store, cmdLike string, wantState action.State) []action.Record {
	t.Helper()
	recs, err := led.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("想要一条记录，得 %d 条", len(recs))
	}
	r := recs[0]
	if !strings.Contains(r.Cmd, cmdLike) {
		t.Errorf("Cmd=%q，想要含 %q", r.Cmd, cmdLike)
	}
	if r.State != wantState {
		t.Errorf("闭合态 %q，想要 %q（回读说成的/没成，状态必须跟着实测走）", r.State, wantState)
	}
	if un := led.Unsettled(); len(un) != 0 {
		t.Errorf("还欠台账一次闭合：%+v", un)
	}
	return recs
}
