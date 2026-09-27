package procs

import (
	"sort"
	"strings"
)

// App 是「同一个应用开了一串进程」的合并视图。
// 归组键取 Comm 的 basename：Chrome 这类一个 App 十几个 helper 的，
// 界面上要能说「Google Chrome Helper 共 9 个、合计吃 X GB」，
// 而不是让人自己数同名行。
type App struct {
	Name     string  `json:"name"`
	Pids     []int   `json:"pids"`
	Count    int     `json:"count"`
	CpuPct   float64 `json:"cpuPct"`
	RssKB    uint64  `json:"rssKB"`
	Path     string  `json:"path"`
	Critical bool    `json:"critical"`
}

// GroupByApp 同名多 pid 合并；Path 取组内第一个非空 Comm。
// 排序按 RSS 从大到小（「谁在吃内存」是这一视图的第一问），并列按名字。
func GroupByApp(ps []Proc) []App {
	byName := map[string]*App{}
	var names []string
	for _, p := range ps {
		name := baseName(p.Comm)
		if name == "" || name == "." {
			name = p.Comm
		}
		a, ok := byName[name]
		if !ok {
			a = &App{Name: name}
			byName[name] = a
			names = append(names, name)
		}
		a.Pids = append(a.Pids, p.Pid)
		a.Count = len(a.Pids)
		a.CpuPct += p.CpuPct
		a.RssKB += p.RssKB
		if a.Path == "" {
			a.Path = p.Comm
		}
		if IsCritical(p) {
			a.Critical = true
		}
	}
	sort.Strings(names)
	out := make([]App, 0, len(names))
	for _, n := range names {
		a := byName[n]
		sort.Ints(a.Pids)
		// Path 的口径钉死在「可执行文件路径」上：basename 归组后，
		// 两个不同安装位置的同名程序会并进一组 —— 这时候 Path 留第一员的
		// 全路径，界面想细分看 Pids 对应的原始行，不许把合并说成同一程序。
		out = append(out, *a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].RssKB != out[j].RssKB {
			return out[i].RssKB > out[j].RssKB
		}
		return strings.Compare(out[i].Name, out[j].Name) < 0
	})
	return out
}
