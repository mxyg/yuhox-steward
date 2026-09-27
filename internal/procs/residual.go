package procs

import (
	"context"
	"fmt"
	"sort"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Residual 是一条「可疑的活口」。State 只有两个取值，各有实测判据：
//
//	registered：登记处里记过、且此刻进程表里 lstart 还是登记那一个 ——
//	             我们拉起来的东西没退干净，这才是「残留」。
//	orphan：    ppid 指向一个不在表里的正 pid —— 父已经没了，它还活着。
//
// Reclaimable 只对 registered 为真。orphan 一律 false：孤儿不是我们放下的东西，
// 我们无权替用户决定它的生死（B 组红线：未登记来源只报告不自动杀）。
type Residual struct {
	Pid         int    `json:"pid"`
	State       string `json:"state"` // "registered" | "orphan"
	Detail      string `json:"detail"`
	Reclaimable bool   `json:"reclaimable"`
}

func DetectResiduals(s Snapshot, g *Registry) []Residual {
	byPid := make(map[int]Proc, len(s.Procs))
	for _, p := range s.Procs {
		byPid[p.Pid] = p
	}
	var out []Residual

	// 第一路：登记在册却还在的。签名里没有 error 位，登记处读不出时这一路
	// 只能整体缺席（返回零条 registered）—— 调用方要把它读成「没查成」而不是
	// 「没有残留」，所以这里绝不拿猜来的条目填数。
	if g != nil {
		entries, err := g.Registered()
		if err == nil {
			for _, e := range entries {
				p, ok := byPid[e.Pid]
				if !ok {
					continue // 不在了：已自行退场，不是残留
				}
				if e.Started != "" && p.Started != "" && p.Started != e.Started {
					continue // pid 被复用，登记的那个早没了 —— 拿这个说事就是冤枉
				}
				out = append(out, Residual{
					Pid: e.Pid, State: "registered",
					Detail: fmt.Sprintf("来源 %s，登记于 %s，此刻仍在进程表（lstart=%q，占 %dKB）",
						e.Source, e.TS.Format("2006-01-02 15:04:05"), p.Started, p.RssKB),
					Reclaimable: true,
				})
			}
		}
	}

	// 第二路：孤儿。ppid==0（本机 launchd 就这么报）与自己指自己的不算；
	// 已在第一路出现过的 pid 不重复报。
	seen := make(map[int]bool, len(out))
	for _, o := range out {
		seen[o.Pid] = true
	}
	for _, p := range s.Procs {
		if p.Pid <= 1 || seen[p.Pid] || p.Ppid == 0 || p.Ppid == p.Pid {
			continue
		}
		if _, ok := byPid[p.Ppid]; ok {
			continue
		}
		out = append(out, Residual{
			Pid: p.Pid, State: "orphan",
			Detail: fmt.Sprintf("父 pid %d 不在这份进程表里（%s）—— 只报告，不自动杀", p.Ppid, p.Comm),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].State != out[j].State {
			return out[i].State == "registered" // 能动手的排前面，界面上好分栏
		}
		return out[i].Pid < out[j].Pid
	})
	return out
}

// Reclaim 是一键回收：onlyRegistered 里每个 pid 必须先在登记处查到来源，
// 查不到的原样拒绝并写明红线条文 —— 这一步没有任何「例外」参数。
//
// 档位策略：对登记在册的残留先走 grace（我们拉起来的东西理应收好尾），
// 两秒内没退干净才升级 force，并在返回里留两条 Outcome 各说各的回读结果。
// 返回值按请求顺序展开，不折叠：折叠会把「优雅档没成」这件事藏掉。
func Reclaim(ctx context.Context, r execx.Runner, reg *Registry, led *action.Store, onlyRegistered []int) []Outcome {
	var out []Outcome
	var entries []Entry
	if reg != nil {
		entries, _ = reg.Registered()
	}
	known := make(map[int]Entry, len(entries))
	for _, e := range entries {
		known[e.Pid] = e
	}
	for _, pid := range onlyRegistered {
		if pid <= 0 {
			out = append(out, Outcome{Pid: pid, Attempted: false, StillThere: true,
				Error: fmt.Sprintf("pid %d 不是合法 pid，不动任何手", pid)})
			continue
		}
		if _, ok := known[pid]; !ok {
			out = append(out, Outcome{Pid: pid, Mode: "grace", Attempted: false, StillThere: true,
				Error: fmt.Sprintf("pid %d 未登记来源，红线：只报告不自动杀。要处置它，请去「活跃应用」里单项点选", pid)})
			continue
		}
		g := Dispose(ctx, r, reg, led, pid, "grace")
		out = append(out, g)
		if g.Attempted && g.StillThere {
			out = append(out, Dispose(ctx, r, reg, led, pid, "force"))
		}
	}
	return out
}
