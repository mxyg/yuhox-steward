//go:build darwin

package procs

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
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

// reEnglishWeekdayStart 是 ps 在 C/英文 locale 下 lstart 的起手（Mon/Tue/…）。
var reEnglishWeekdayStart = regexp.MustCompile(`^\s*[A-Z][a-z]{2} `)

// TestScanLiveMachineUnderChineseLocale 把整条活路（Real 起 ps → ParsePs）放在
// 客户默认语言下跑一遍。
//
// 为什么要有这一条而不是只测 execx：解析器的正则已经要求英文月份，所以
// 「Scan 出来的 Started 是英文」是正则的同义反复，删掉 childEnv() 也不会让它红。
// 能红的判法只有：先证明这台机器上的裸 ps 在中文 locale 下确实不给英文星期
// （前提），再证明走 execx 的同一条命令仍然解析满表。前提不成立就明说没对象，
// 不许报成过了。
func TestScanLiveMachineUnderChineseLocale(t *testing.T) {
	if testing.Short() {
		t.Skip("活机对账：-short 模式跳过")
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_TIME", "zh_CN.UTF-8")

	// 前提：不经 execx、直接继承当前环境起 ps。
	raw, err := exec.Command("/bin/ps", "-axww", "-o", "pid=,lstart=").Output()
	if err != nil {
		t.Skipf("裸 ps 起不来（%v），这一判没有对象 —— 不是过了", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) <= 50 {
		t.Skipf("裸 ps 只回 %d 行，这台机器不像一台正常 mac —— 不拿它当前提", len(lines))
	}
	english := 0
	for _, ln := range lines {
		if reEnglishWeekdayStart.MatchString(ln) {
			english++
		}
	}
	if english*2 > len(lines) {
		t.Skipf("zh_CN.UTF-8 下裸 ps 仍有 %d/%d 行是英文星期 —— 这台机器没装中文 locale，"+
			"这一判没有对象（不是过了）", english, len(lines))
	}

	s, err := Scan(context.Background(), execx.Real{})
	if err != nil {
		t.Fatalf("中文 locale 下对活进程表 Scan 失败：%v", err)
	}
	if len(s.Procs) <= 50 {
		t.Fatalf("中文 locale 下只解析出 %d 条（裸 ps 给了 %d 行，其中 %d 行是英文星期）"+
			"—— 子环境的 locale 没被钉住，解析器又和客户默认语言脱节了",
			len(s.Procs), len(lines), english)
	}
	if len(s.Errors) != 0 {
		t.Errorf("中文 locale 下活机采集应全读到，Errors 却是 %v", s.Errors)
	}
	t.Logf("中文父环境下解析出 %d/%d 条（认出英文星期 %d 行，全丢）", len(s.Procs), len(lines), english)
}
