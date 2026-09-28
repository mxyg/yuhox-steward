package junk

// 测试用的命令桩。
//
// 为什么不直接用 execx.Fake：编目里的命令是按绝对路径起的（/usr/bin/du、
// /opt/homebrew/bin/brew），路径随机器变；桩要按**命令 basename** 认，
// 才不会出现「换台机器测试就找不到 key」那种假失败。
//
// du 的行为是被真机复刻的：能读的目录往 stdout 出一行，被 TCC 挡的**只**往
// stderr 骂一句、stdout 里没有这一行、并且整体仍然「成功」。这三件事凑在一起
// 才是这台机器上真正的坑。

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type stub struct {
	mu sync.Mutex

	// du：路径 → KB。没在这张表里、也没在 denied 里的路径，stdout 不出行。
	sizes  map[string]uint64
	denied map[string]string

	cacheDirs   map[string]string // "brew" / "npm" → 答出来的缓存目录
	nodeModules []string          // find 的输出
	findErr     string            // find 的 stderr
	snapshots   string            // tmutil 的 stdout
	snapErr     string            // tmutil 的 stderr
	answersErr  error

	calls []string
	// 每一次 du 各拿到哪几条路径。记这个是为了钉住「谁和谁合批」：
	// 合批本身是省进程的，但空间地图那几条不许合（见 specs_darwin.go 里那段实测）。
	duBatches [][]string
}

func (s *stub) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	s.mu.Lock()
	s.calls = append(s.calls, strings.TrimSpace(name+" "+strings.Join(args, " ")))
	if filepath.Base(name) == "du" {
		// args 是共享切片，桩返回后调用方可能复用；这里存一份快照才敢在测试里比对。
		batch := make([]string, 0, len(args))
		for _, a := range args {
			if a != "-sk" {
				batch = append(batch, a)
			}
		}
		s.duBatches = append(s.duBatches, batch)
	}
	s.mu.Unlock()

	switch filepath.Base(name) {
	case "du":
		return s.du(ctx, args)
	case "find":
		return strings.Join(s.nodeModules, "\n") + "\n", s.findErr, s.answersErr
	case "tmutil":
		return s.snapshots, s.snapErr, s.answersErr
	case "brew", "npm":
		if p, ok := s.cacheDirs[filepath.Base(name)]; ok {
			return p + "\n", "", s.answersErr
		}
		return "", filepath.Base(name) + ": 没有这个配置", fmt.Errorf("exit status 1")
	default:
		return "", "command not found: " + name, fmt.Errorf("exit status 127")
	}
}

func (s *stub) du(_ context.Context, args []string) (string, string, error) {
	if len(args) == 0 || args[0] != "-sk" {
		return "", "du: 参数不是 -sk：" + strings.Join(args, " "), fmt.Errorf("exit status 1")
	}
	var out, errb strings.Builder
	for _, p := range args[1:] {
		if kb, ok := s.sizes[p]; ok {
			fmt.Fprintf(&out, "%d\t%s\n", kb, p)
		}
		if why, ok := s.denied[p]; ok {
			fmt.Fprintf(&errb, "du: %s: %s\n", p, why)
		}
		// 真机的形状：`du -sk ~/Library/Caches` 不会因为参数本身能读就不往里钻 ——
		// 它照样走下去，被 TCC 挡的子目录各骂一句，stdout 里仍然吐一个**偏小**的总数、
		// 整体仍然退 0。只按参数本身查 denied 就复刻不出这个坑（本包存在的理由就是这个坑）。
		for dp, why := range s.denied {
			if dp != p && strings.HasPrefix(dp, p+string(filepath.Separator)) {
				fmt.Fprintf(&errb, "du: %s: %s\n", dp, why)
			}
		}
	}
	// 真机上 du 被挡时退出码仍然是 0（只有整个根都读不了才退非 0）。
	if len(s.sizes) > 0 && out.Len() == 0 {
		return "", errb.String(), fmt.Errorf("exit status 1")
	}
	return out.String(), errb.String(), nil
}

// tempHome 摆一个假的 home：目录是真的（存在性预筛要看真文件系统），
// 大小是桩给的（不让测试依赖真机磁盘）。
//
// 关键设计：**每个存在的目录都在 sizes 或 denied 里**。漏了一个，
// measureGroup 就会走「du 没给这一条的数」那一支——那也测到东西，但测的不是我们想测的。
func tempHome(t *testing.T) (string, *stub) {
	t.Helper()
	home := t.TempDir()
	dirs := []string{
		"Library/Caches/Google/Chrome",
		"Library/Caches/Homebrew",
		"Library/Caches/pip",
		"Library/Caches/Yarn",
		"Library/Caches/com.apple.HomeKit",
		"Library/Caches/CloudKit",
		"Library/Caches/com.apple.Safari",
		"Library/Developer/CoreSimulator/Caches",
		"Library/Developer/CoreSimulator/Devices",
		"Library/Developer/Xcode/Archives",
		"Library/Developer/Xcode/UserData",
		"Library/Developer/Xcode/iOS DeviceSupport",
		"Library/Developer/DeveloperDiskImages",
		"Library/Containers",
		"Library/Group Containers",
		"Library/Application Support",
		"Library/Logs",
		"Downloads",
		"Documents",
		".Trash",
		".npm",
		"proj/alpha/node_modules",
		"proj/beta/node_modules",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	P := func(rel ...string) string { return filepath.Join(append([]string{home}, rel...)...) }

	s := &stub{
		sizes: map[string]uint64{},
		denied: map[string]string{
			// 本机真的被挡的那几个，桩里照样被挡。
			P("Library/Caches/com.apple.HomeKit"): "Operation not permitted",
			P("Library/Caches/CloudKit"):          "Operation not permitted",
			P("Library/Caches/com.apple.Safari"):  "Operation not permitted",
			P(".Trash"):                           "Operation not permitted",
			P("Library/Application Support"):      "Operation not permitted",
		},
		cacheDirs: map[string]string{
			"brew": P("Library/Caches/Homebrew"),
			"npm":  P(".npm"),
		},
		nodeModules: []string{P("proj/alpha/node_modules"), P("proj/beta/node_modules")},
		snapshots:   fixture(t, "tmutil_listlocalsnapshots.txt"),
	}
	// 能读的位置给个数；被挡的不给（桩的 du 就不会为它出 stdout 行）。
	readable := []string{
		"Library/Caches", "Library/Caches/Google", "Library/Caches/Google/Chrome",
		"Library/Caches/Homebrew", "Library/Caches/pip", "Library/Caches/Yarn",
		"Library/Developer", "Library/Developer/CoreSimulator",
		"Library/Developer/CoreSimulator/Caches", "Library/Developer/CoreSimulator/Devices",
		"Library/Developer/Xcode", "Library/Developer/Xcode/Archives",
		"Library/Developer/Xcode/UserData", "Library/Developer/Xcode/iOS DeviceSupport",
		"Library/Developer/DeveloperDiskImages",
		"Library/Containers", "Library/Group Containers", "Library/Logs",
		"Downloads", "Documents", ".npm",
		"proj/alpha/node_modules", "proj/beta/node_modules",
	}
	for _, rel := range readable {
		if _, ok := s.denied[P(rel)]; ok {
			continue
		}
		s.sizes[P(rel)] = 1024 * (1 + uint64(len(rel)%17))
	}
	// /var/log 是编目里唯一一个不在 home 底下的候选（真绝对路径，桩按真路径认）。
	s.sizes["/var/log"] = 2048
	return home, s
}

// lookupsFor 把 lookupTool 换成固定答案：测试不该因为这台机器装没装 brew 而改结论。
func lookupsFor(t *testing.T) {
	t.Helper()
	old := lookupTool
	lookupTool = func(name string) (string, error) { return "/fake/bin/" + name, nil }
	t.Cleanup(func() { lookupTool = old })
}

func entryBy(t *testing.T, m Map, key string) Entry {
	t.Helper()
	for _, e := range m.Entries {
		if e.Key == key {
			return e
		}
	}
	t.Fatalf("编目里没有 %s（有的键：%s）", key, keysOf(m))
	return Entry{}
}

func hasEntry(m Map, key string) bool {
	for _, e := range m.Entries {
		if e.Key == key {
			return true
		}
	}
	return false
}

func keysOf(m Map) string {
	var out []string
	for _, e := range m.Entries {
		out = append(out, e.Key)
	}
	return strings.Join(out, ",")
}

// whyNotEmpty 是本包的一条硬要求：每一行都必须说清「这是什么、删了会少什么」。
// 空 Why 的条目在产品上等于一个没有说明的删除按钮。
func whyNotEmpty(t *testing.T, m Map) {
	t.Helper()
	for _, e := range m.Entries {
		if strings.TrimSpace(e.Why) == "" {
			t.Errorf("%s 的 Why 是空的——不给说明就报数字，等于让用户猜", e.Key)
		}
		if e.Reclaim == "" {
			t.Errorf("%s 没标回收策略", e.Key)
		}
		switch e.Reclaim {
		case ReclaimTrash, ReclaimReportOnly, ReclaimNeedsAdmin:
		default:
			t.Errorf("%s 的回收策略 %q 不是三种之一", e.Key, e.Reclaim)
		}
	}
}
