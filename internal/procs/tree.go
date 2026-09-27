package procs

import "sort"

// Node 是进程树上的一个点：Proc 原样带着，Children 是按 pid 升序的子节点。
type Node struct {
	Proc
	Children []*Node `json:"children"`
	// Orphaned：父不在这份表里（p 在采集瞬间已退出、或父本就由表外的东西带着）。
	// 孤儿照样挂在根上展示，但必须标注 —— 把孤儿悄悄接进 launchd 的枝丫里，
	// 「一键回收残留」就会以为自己动的是 launchd 的孙子。
	Orphaned bool `json:"orphaned"`
}

// Tree 按 ppid 组树，返回森林（根节点按 pid 升序）。
// ppid==0（本机实测 launchd 自己就是这么报的）与自己指向自己的，算根、不算孤儿；
// ppid 指向一个表里没有的正 pid，才算孤儿挂根。
func Tree(ps []Proc) []Node {
	byPid := make(map[int]*Node, len(ps))
	order := make([]int, 0, len(ps))
	for _, p := range ps {
		if _, dup := byPid[p.Pid]; dup {
			continue // pid 在同一份表里出现两次是读串了，留第一条，不猜
		}
		n := &Node{Proc: p}
		byPid[p.Pid] = n
		order = append(order, p.Pid)
	}
	var roots []*Node
	for _, pid := range order {
		n := byPid[pid]
		if n.Ppid == 0 || n.Ppid == n.Pid {
			roots = append(roots, n)
			continue
		}
		if parent, ok := byPid[n.Ppid]; ok && parent != n {
			parent.Children = append(parent.Children, n)
			continue
		}
		n.Orphaned = true
		roots = append(roots, n)
	}
	for _, n := range byPid {
		sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Pid < n.Children[j].Pid })
	}
	// ppid 互相指向（A 的父是 B、B 的父是 A）时两边都不算根，不捞出来这些进程
	// 就会从树里凭空消失 —— 消失比标错更危险。补挂为根时必须把环上的旧链接剪断：
	// 交出去的永远得是无环的树，带环的结构进任何序列化器都是原地爆炸。
	reached := make(map[int]bool, len(byPid))
	var mark func(*Node)
	mark = func(n *Node) {
		if reached[n.Pid] {
			return
		}
		reached[n.Pid] = true
		for _, c := range n.Children {
			mark(c)
		}
	}
	for _, r := range roots {
		mark(r)
	}
	for _, pid := range order {
		if !reached[pid] {
			n := byPid[pid]
			if parent, ok := byPid[n.Ppid]; ok && parent != n {
				kept := parent.Children[:0]
				for _, c := range parent.Children {
					if c != n {
						kept = append(kept, c)
					}
				}
				parent.Children = kept
			}
			n.Orphaned = true
			roots = append(roots, n)
			mark(n)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].Pid < roots[j].Pid })
	out := make([]Node, 0, len(roots))
	for _, r := range roots {
		out = append(out, *r)
	}
	return out
}
