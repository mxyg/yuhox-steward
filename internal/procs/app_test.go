package procs

import (
	"testing"
)

func TestGroupByApp(t *testing.T) {
	ps := []Proc{
		{Pid: 1, Ppid: 0, Comm: "/sbin/launchd", Args: "/sbin/launchd", User: "root", RssKB: 22000, CpuPct: 0.1, Started: "x"},
		{Pid: 50, Comm: "/Applications/Big.app/Big", Args: "/Applications/Big.app/Big", RssKB: 100, CpuPct: 1.5, Started: "x"},
		{Pid: 51, Comm: "/Applications/Big.app/Big", Args: "/Applications/Big.app/Big --w", RssKB: 250, CpuPct: 2.25, Started: "x"},
		{Pid: 52, Comm: "/Applications/Small.app/Small", Args: "/Applications/Small.app/Small", RssKB: 900, CpuPct: 0.5, Started: "x"},
	}
	apps := GroupByApp(ps)
	if len(apps) != 3 {
		t.Fatalf("想要 3 组，得 %d：%+v", len(apps), apps)
	}
	// 排序口径：RSS 从大到小。launchd 22000 > Small 900 > Big 350。
	if apps[0].Name != "launchd" || apps[1].Name != "Small" || apps[2].Name != "Big" {
		t.Errorf("没按 RSS 降序：%s %s %s", apps[0].Name, apps[1].Name, apps[2].Name)
	}
	big := apps[2]
	if big.Count != 2 || len(big.Pids) != 2 || big.Pids[0] != 50 || big.Pids[1] != 51 {
		t.Errorf("同名多 pid 没合并成一组：%+v", big)
	}
	if big.RssKB != 350 {
		t.Errorf("RSS 没加总：%d", big.RssKB)
	}
	if big.CpuPct != 3.75 {
		t.Errorf("CPU 没加总：%v", big.CpuPct)
	}
	if big.Path != "/Applications/Big.app/Big" {
		t.Errorf("Path 没带上可执行文件全路径：%q", big.Path)
	}
	if big.Critical {
		t.Error("普通应用被判成关键进程")
	}
	if !apps[0].Critical {
		t.Error("launchd 那组必须带 Critical")
	}
}

func TestGroupByAppEmpty(t *testing.T) {
	if got := GroupByApp(nil); len(got) != 0 {
		t.Errorf("空表给空组，得 %v", got)
	}
}
