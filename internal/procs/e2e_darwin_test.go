//go:build darwin

package procs

import (
	"context"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

// TestScanLiveMachine 是解析器对 reality 的直接对账：夹具会过时，这台机器不会。
// go test -short 时跳过；完整跑（以及 tools/verify 那类验收）时它就是
// 「这条能力在这台机器上今天仍然成立」的证据。
func TestScanLiveMachine(t *testing.T) {
	if testing.Short() {
		t.Skip("活机对账：-short 模式跳过")
	}
	s, err := Scan(context.Background(), execx.Real{})
	if err != nil {
		t.Fatalf("对活进程表 Scan 失败：%v", err)
	}
	if len(s.Procs) <= 50 {
		t.Fatalf("本机进程远不止 50 个，只解析出 %d —— 解析器与 ps 现实脱节了", len(s.Procs))
	}
	if len(s.Errors) != 0 {
		t.Errorf("活机采集应全读到，Errors 却是 %v", s.Errors)
	}
	sawNonRoot := false
	for _, p := range s.Procs {
		if p.User != "root" {
			sawNonRoot = true
			break
		}
	}
	if !sawNonRoot {
		t.Error("整张表里没有一个非 root 用户 —— 采集明显缺了路")
	}
	// 树不许吃进程：进去多少条，树里就得数得多少个点。
	var count func(ns []Node) int
	count = func(ns []Node) int {
		n := 0
		for _, x := range ns {
			kids := make([]Node, 0, len(x.Children))
			for _, c := range x.Children {
				kids = append(kids, *c)
			}
			n += 1 + count(kids)
		}
		return n
	}
	if got := count(Tree(s.Procs)); got != len(s.Procs) {
		t.Errorf("树里 %d 个点，表里 %d 条 —— 有进程从组树中消失了", got, len(s.Procs))
	}
	if _, _, err := MemoryPressure(context.Background(), execx.Real{}); err != nil {
		t.Errorf("活机 memory_pressure 读不出：%v", err)
	}
}
