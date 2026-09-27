package procs

import "testing"

func p(pid, ppid int, comm string) Proc {
	return Proc{Pid: pid, Ppid: ppid, Comm: comm, Args: comm, User: "tester", Started: "Mon Sep 21 11:42:12 2026"}
}

func collectIDs(t *testing.T, ns []Node) map[int]Node {
	out := map[int]Node{}
	var walk func([]*Node)
	walk = func(list []*Node) {
		for _, n := range list {
			if _, dup := out[n.Pid]; dup {
				t.Errorf("pid %d 在树里出现了两次 —— 组树出了环/重复挂载", n.Pid)
				continue
			}
			out[n.Pid] = *n
			walk(n.Children)
		}
	}
	for i := range ns {
		out[ns[i].Pid] = ns[i]
		walk(ns[i].Children)
	}
	return out
}

func TestTree(t *testing.T) {
	ps := []Proc{
		p(1, 0, "/sbin/launchd"),
		p(100, 1, "/Applications/Foo.app/Foo"),
		p(101, 100, "/Applications/Foo.app/Helper"),
		p(102, 100, "/Applications/Foo.app/Helper2"),
		p(500, 999, "/usr/bin/stray"), // 父 999 不在表里 → 孤儿
		p(7, 7, "/bin/selfloop"),      // 自己指自己 → 根、不算孤儿
	}
	roots := Tree(ps)
	if len(roots) != 3 {
		t.Fatalf("想要 3 个根（launchd、stray、selfloop），得 %d 个：%+v", len(roots), roots)
	}
	if roots[0].Pid != 1 || roots[1].Pid != 7 || roots[2].Pid != 500 {
		t.Errorf("根未按 pid 升序：%v %v %v", roots[0].Pid, roots[1].Pid, roots[2].Pid)
	}
	all := collectIDs(t, roots)
	if len(all) != len(ps) {
		t.Errorf("树里丢了进程：%d 条进去 %d 条出来", len(ps), len(all))
	}
	if all[500].Orphaned != true {
		t.Error("父不在表里的必须标 Orphaned")
	}
	if all[7].Orphaned != false || all[1].Orphaned != false {
		t.Error("自环与 ppid=0 不该被标成孤儿")
	}
	if all[100].Orphaned != false {
		t.Error("在表内的正常孩子被误标孤儿")
	}
	kids := all[100].Children
	if len(kids) != 2 || kids[0].Pid != 101 || kids[1].Pid != 102 {
		t.Errorf("孩子没按 pid 升序挂在位上：%+v", kids)
	}
}

func TestTreeCycle(t *testing.T) {
	// A 的父是 B、B 的父是 A：互相够不着根。两个都必须还在树里（补挂为根），
	// 一个都不许「消失」。
	ps := []Proc{p(1, 0, "launchd"), p(20, 21, "A"), p(21, 20, "B")}
	roots := Tree(ps)
	all := collectIDs(t, roots)
	if len(all) != 3 {
		t.Fatalf("环里的进程消失了：进 3 条得 %d 条", len(all))
	}
	// 环整坨被补挂成一根（pid 小者当坨头）并标 Orphaned；坨里的另一个正常挂在它下面。
	// 关键断言：树是无环的 —— 上面 collectIDs 若见重复会直接报错。
	if len(roots) != 2 || roots[0].Pid != 1 || roots[1].Pid != 20 {
		t.Fatalf("根不对：%+v", roots)
	}
	if !all[20].Orphaned {
		t.Error("环坨头必须标 Orphaned，让看的人知道这棵树接不拢")
	}
	if all[21].Orphaned {
		t.Error("坨内正常挂着的点不该也标孤儿")
	}
}

func TestTreeNoChildrenOfNothing(t *testing.T) {
	if roots := Tree(nil); len(roots) != 0 {
		t.Errorf("空表想要空树，得 %+v", roots)
	}
}
