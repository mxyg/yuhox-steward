package procs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Outcome 是一次处置的实测结论。字段设计的原则：每个都要能被回读验证，
// 没有一个来自「我发了信号所以应该成了」。
type Outcome struct {
	Pid        int    `json:"pid"`
	Mode       string `json:"mode"` // "grace" | "force"
	Attempted  bool   `json:"attempted"`
	Gone       bool   `json:"gone"`       // 回读结论：这条 pid（带原 lstart）确实不在了
	StillThere bool   `json:"stillThere"` // 回读结论：还在。Gone 与 StillThere 同真/同假都意味着没读到，不许出现
	FreedKB    uint64 `json:"freedKB"`    // 动手前实测到的该进程 RSS；Gone 才有意义
	Error      string `json:"error,omitempty"`
}

// 两档处置的时间口径：优雅档给 2 秒等它自己收尾（App 弹保存框、写临时文件的
// 都死在这一窗口的另一边），强杀档 1 秒足够信号生效并回读确认。
// 轮询 100ms：人眼对「点下去到看见结果」的容忍线，也是 pid 复用窗口里
// 我们两次看表的间隔。
const (
	graceWait = 2 * time.Second
	forceWait = 1 * time.Second
	pollEvery = 100 * time.Millisecond
)

// errNoProcess 表示信号打出去时内核说「这桌没人了」。
var errNoProcess = errors.New("该 pid 已不在进程表")

// Dispose 按 mode 处置一个 pid，成功与否只看回读。
//
// 流程钉死为红线服务：
//  1. 先 Protected 闸门 —— 被拦下时一个信号都不发，Error 里给的那句话就是
//     要印在界面上的原话；
//  2. 信号之前先把 intent 记进台账（led 写不进去就不动手 —— 红线 3，
//     动手前必须有可回读的存证）；
//  3. SIGTERM（grace）等 2 秒、SIGKILL（force）等 1 秒，判 Gone 只认新的
//     ps 回读，而且要比 lstart：pid 会被复用，「还在」可能是换了个灵魂的新进程；
//  4. 回读之后闭合台账（成 → verified，没成 → abandoned 并在 Error 里说明实测）。
//
// reg 可以为 nil（单项处置由用户点选，不要求来源登记）；给了就把来源写进台账。
func Dispose(ctx context.Context, r execx.Runner, reg *Registry, led *action.Store, pid int, mode string) Outcome {
	oc := Outcome{Pid: pid, Mode: mode}
	if mode != "grace" && mode != "force" {
		oc.Error = fmt.Sprintf("处置档位只有 grace（优雅退出）或 force（当场强杀），传进来的是 %q", mode)
		return oc
	}
	if led == nil {
		oc.Error = "没有台账。红线要求动手前先落盘可回读的记录，台账开不了就不动手"
		return oc
	}

	before, found, err := lookupProc(ctx, r, pid)
	if err != nil {
		// 动手前连表都读不到 —— 发信号就成了一种赌博，拒。
		oc.Error = "动手前回读失败：" + err.Error()
		return oc
	}
	if !found {
		oc.Gone = true // 实测结论：本来就没有，无需动手，也不发任何信号
		return oc
	}
	if rej, why := Protected(*before); rej {
		oc.StillThere = true
		oc.Error = why
		return oc
	}
	oc.FreedKB = before.RssKB

	source := "未登记来源（用户单项点选；它不进批量回收名单）"
	if reg != nil {
		if entries, rerr := reg.Registered(); rerr != nil {
			source = "登记册读不出（不拦单项处置，但来源无法核实：" + rerr.Error() + "）"
		} else {
			for _, e := range entries {
				if e.Pid == pid {
					source = fmt.Sprintf("已登记（来源 %s，登记时 lstart=%q）", e.Source, e.Started)
					if e.Started != "" && e.Started != before.Started {
						source += " —— 注意：现在这条的 lstart 与登记时不同，pid 已被复用，动的不是当初登记的那个"
					}
					break
				}
			}
		}
	}

	id := fmt.Sprintf("proc-dispose-%d-%d", pid, time.Now().UnixNano())
	cmd := fmt.Sprintf("kill -TERM %d", pid)
	wait := graceWait
	if mode == "force" {
		cmd = fmt.Sprintf("kill -KILL %d", pid)
		wait = forceWait
	}
	rec := action.Record{
		ID:         id,
		Capability: "proc-dispose",
		Intent: fmt.Sprintf("按 %s 档处置 pid %d（%s）：%s。杀掉的进程无法复活，回滚在这里的含义是用户自己把该应用重新打开",
			mode, pid, before.Comm, source),
		Before: fmt.Sprintf("pid=%d lstart=%q user=%s rss=%dKB args=%q",
			before.Pid, before.Started, before.User, before.RssKB, before.Args),
		Cmd: cmd,
		Verify: fmt.Sprintf("重跑 ps 读 pid %d：这条不在表里、或 lstart 已换（旧进程没了、新进程占了同一个号），都算处置掉；"+
			"lstart 相同且还在，就是没掉", pid),
		Rollback: "杀进程没有系统级回滚 —— 人死不能复生，只能由用户重新打开该应用。这条记录证明我们真的发过这个信号、" +
			"以及回读到的实测结果，不发明任何假的撤销动作",
		State: action.Intent,
		TS:    time.Now(),
	}
	if err := led.Append(rec); err != nil {
		oc.StillThere = true
		oc.Error = "台账写不进去，不动手：" + err.Error()
		return oc
	}
	oc.Attempted = true

	if sigErr := sendSignal(pid, mode == "force"); sigErr != nil && !errors.Is(sigErr, errNoProcess) {
		// 信号没发出去是事实，但不许就此收工 —— 回读仍然要跑一遍，
		// 「报错」和「没死」是两码事（EPERM 报错了进程也可能正自己退出）。
		oc.Error = fmt.Sprintf("发信号失败：%v", sigErr)
	}

	gone := false
	zombied := false
	deadline := time.Now().Add(wait)
	aborted := false
poll:
	for {
		l, f, lerr := lookupProc(ctx, r, pid)
		if lerr != nil {
			// 轮询路上读不到表：这轮结论只能停在「读不到」，不许猜 gone。
			oc.Error += " 轮询回读失败：" + lerr.Error()
			break
		}
		if !f {
			gone = true
			break
		}
		if l.Started != before.Started {
			gone = true // pid 被复用：原来那个已经没了
			break
		}
		if strings.HasPrefix(l.Args, "<defunct>") {
			// 回读实测到尸首：进程本体已死、RSS 归零，只差父进程收 pid 表项。
			// 判 Gone 并把这一事实写进 Error —— 说「还在」是假话，瞒着收尸状态
			// 也是半句假话。
			gone = true
			zombied = true
			break
		}
		if !time.Now().Add(pollEvery).Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			aborted = true
			oc.Error += " 等待中被取消（" + ctx.Err().Error() + "），回读未走完"
			break poll
		case <-time.After(pollEvery):
		}
	}

	oc.Gone = gone
	oc.StillThere = !gone && !aborted
	if gone {
		// FreedKB 保持动手前实测值：Gone 才有意义，这里就是「释放了多少」的
		// 唯一可信口径 —— 该进程在我们表里占着的 RSS，不是估的。
		if zombied && oc.Error == "" {
			oc.Error = fmt.Sprintf("回读实测：<defunct> 僵尸态 —— 进程本体已死、内存已放手，pid %d 还占着表里的门牌，等它的父进程收尸", pid)
		}
	} else if aborted {
		// 读不出结论就两个都不真：界面上必须显形为失败，不许显示成「还在」或「没了」。
		oc.FreedKB = 0
	} else {
		oc.FreedKB = 0
		if oc.Error == "" {
			switch {
			case mode == "grace":
				oc.Error = fmt.Sprintf("SIGTERM 后 %d 秒内它自己没收（回读时 lstart 未变）。想立刻断，用强杀档", int(graceWait.Seconds()))
			default:
				oc.Error = fmt.Sprintf("SIGKILL 后 %d 秒回读里这条还在（lstart 未变）—— 内核没让它在窗口内消失，如实报告", int(forceWait.Seconds()))
			}
		}
	}

	settled := action.Verified
	if !gone {
		settled = action.Abandoned // 这条动作不再欠机器一次还原：进程不需要「还原」，欠的东西不存在
	}
	if err := led.Settle(id, settled); err != nil {
		oc.Error += fmt.Sprintf(" 台账闭合失败（信号发过是真、回读结论不变）：%v", err)
	}
	return oc
}

// lookupProc 是处置专用的单点回读：ps -p 只查一个 pid。
// 返回 found=false 表示这条 pid 不在表里（空输出），found=true 带完整行；
// 输出既不是空也不是可解析行时按读不到处理（err）—— 不许把「读不懂」当成「没了」。
func lookupProc(ctx context.Context, r execx.Runner, pid int) (*Proc, bool, error) {
	out, stderr, err := r.Run(ctx, "ps", "-o", psFormat, "-p", fmt.Sprint(pid))
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		if err != nil && stderr != "" {
			return nil, false, fmt.Errorf("ps -p %d 没输出且报错（%v），不能替你断定这条没了", pid, err)
		}
		return nil, false, nil // ps 查无此 pid 就是安静地空着，本机实测
	}
	procs, _, perr := parsePsLines(out)
	if perr != nil {
		return nil, false, perr
	}
	for i := range procs {
		if procs[i].Pid == pid {
			return &procs[i], true, nil
		}
	}
	return nil, false, nil
}
