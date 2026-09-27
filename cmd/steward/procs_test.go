package main

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/procs"
)

// primaryOf 判的是"退哪一个等于退这个应用"。判不出来时必须返回 0 加一句人话，
// 因为界面那颗按钮一旦拿着行序第一个当主进程，就是把一个 helper 的死说成整个应用退了。

func pc(pid, ppid int) procs.Proc {
	return procs.Proc{Pid: pid, Ppid: ppid, User: "me", Comm: "/Applications/Foo.app/Foo", Args: "/Applications/Foo.app/Foo"}
}

func TestPrimaryOfSingleRoot(t *testing.T) {
	all := []procs.Proc{pc(1, 0), pc(100, 1), pc(101, 100), pc(102, 100)}
	pid, note := primaryOf(all, []int{100, 101, 102})
	if pid != 100 {
		t.Errorf("想要挂在外面的那个根 100，得 %d（%q）", pid, note)
	}
	if note != "" {
		t.Errorf("判出来了就不该有说明：%q", note)
	}
}

func TestPrimaryOfTwoIndependentRootsRefusesToGuess(t *testing.T) {
	// 同一个名字下两个各自独立的实例（父都不在这组里）：选哪个都是替用户猜。
	all := []procs.Proc{pc(1, 0), pc(200, 1), pc(300, 1), pc(301, 300)}
	pid, note := primaryOf(all, []int{200, 300, 301})
	if pid != 0 {
		t.Fatalf("两个根不许挑一个：%d", pid)
	}
	if !strings.Contains(note, "2 个各自独立的根") || !strings.Contains(note, "200") || !strings.Contains(note, "300") {
		t.Errorf("说明要数得出几个根、并报是哪两个：%q", note)
	}
}

func TestPrimaryOfAdoptionCycleIsNotSilence(t *testing.T) {
	// 整组互相收养：读不到组外的根，只能明说判不出，不许返回组里随便一个。
	all := []procs.Proc{pc(400, 401), pc(401, 400)}
	pid, note := primaryOf(all, []int{400, 401})
	if pid != 0 {
		t.Fatalf("环里没有一个根，得 %d", pid)
	}
	if !strings.Contains(note, "判不出") {
		t.Errorf("要说清为什么判不出：%q", note)
	}
}

func TestPrimaryOfMissingFromTableRefusesToPick(t *testing.T) {
	// 组里某个 pid 在这趟全表里读不到父（归组与判定之间它退了）。
	// 它的父是谁没有证据，只能按"又一个可能的根"处理：这时候挑一个是猜，
	// 所以宁可不亮按钮，让人重新扫一次。
	all := []procs.Proc{pc(1, 0), pc(500, 1)}
	pid, note := primaryOf(all, []int{500, 501})
	if pid != 0 {
		t.Fatalf("501 的父没有证据，不许把 500 当成唯一根：%d", pid)
	}
	if !strings.Contains(note, "2 个各自独立的根") {
		t.Errorf("说明要数得出几个根：%q", note)
	}
}

func TestProcsTreeTextMarksOrphans(t *testing.T) {
	out := procsTreeText([]procs.Proc{pc(1, 0), pc(700, 699)})
	if !strings.Contains(out, "/Applications/Foo.app/Foo") {
		t.Errorf("扁表要带命令本体：%q", out)
	}
	if !strings.Contains(out, "（父进程不在这份表里）") {
		t.Error("父不在表里的那条必须标出来 —— 不标就等于把它当成正常子进程")
	}
}
