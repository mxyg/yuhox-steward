package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// slowFake 记录"同时在飞的命令有几条"，并按每条固定睡一小会儿。
//
// 它存在的理由只有一个：把"有没有真并发"变成能读出来的数。只看墙钟时间的话，
// 机器空的时候串行也能过，机器满的时候并发也能红——那条数测的是当天的负载，
// 不是这段代码。
type slowFake struct {
	mu     sync.Mutex
	maxLiv int
	liv    int
	calls  int
	per    time.Duration
}

func (f *slowFake) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	f.mu.Lock()
	f.calls++
	f.liv++
	if f.liv > f.maxLiv {
		f.maxLiv = f.liv
	}
	f.mu.Unlock()
	time.Sleep(f.per)
	f.mu.Lock()
	f.liv--
	f.mu.Unlock()
	return "", "", fmt.Errorf("slowFake 不答话：%s", name)
}

func (f *slowFake) snapshot() (calls, maxLive int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.maxLiv
}

// 十个假应用摆在同一个根目录下（路径由 scan 自己拼，所以这里只造目录壳）。
func placeNApps(t *testing.T, root string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		dir := filepath.Join(root, fmt.Sprintf("App%02d.app", i))
		if err := os.MkdirAll(filepath.Join(dir, "Contents", "MacOS"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Contents", "Info.plist"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// 读一批应用必须真的并发。
//
// 这一条钉的是 2026-09-28 的实测事故：这台机器 150 个应用串行读到 65.9 秒，
// 而界面等不起的那条线是 25 秒——D 页因此每次都读成"探针文件是空的"。
// 慢的不是解析，是每个应用四到五条外部命令（du 那一条要进包里数块）排着队跑。
func Test应用读取并发进行(t *testing.T) {
	scanRoot := t.TempDir()
	placeNApps(t, scanRoot, appWorkers*2)
	f := &slowFake{per: 20 * time.Millisecond}
	t0 := time.Now()
	rep := scan(context.Background(), f, []root{{dir: scanRoot}}, noSizes())
	took := time.Since(t0)
	calls, maxLive := f.snapshot()
	if len(rep.Apps) != appWorkers*2 {
		t.Fatalf("读到 %d 个应用，应为 %d", len(rep.Apps), appWorkers*2)
	}
	if calls == 0 {
		t.Fatal("一条命令都没跑：这条判据什么都没测")
	}
	if maxLive < 2 {
		t.Errorf("同时在飞的命令最多只有 %d 条——根本没并发（跑了 %d 条命令，墙钟 %v）", maxLive, calls, took)
	}
	// 串行需要多久是算得出来的：calls × per。并发后的上限是 appWorkers 个人分这批活，
	// 再乘上"每个应用内部还有几条命令是排队的"这一层，给到 1/3 才判过——
	// 这个余量是给调度留的，不是给串行留的：串行会跑到 calls×per，是这一判的 3 倍以上。
	if serial := time.Duration(calls) * f.per; took*3 > serial {
		t.Errorf("墙钟 %v 对串行 %v：并发没起作用", took, serial)
	}
}

// 并发之后输出必须是确定的：同一份夹具连跑两遍，除了耗时一个字都不许变。
// 这条钉的是"结果按固定槽位装回切片"——写成 append 竞争就是随机顺序，
// 而随机顺序的清单在界面上每次刷新都在重排，用户会以为程序在抖。
func TestList连跑两遍报告一模一样(t *testing.T) {
	scanRoot := t.TempDir()
	placeNApps(t, scanRoot, appWorkers+3)
	res := map[string]execx.Result{}
	for i := 0; i < appWorkers+3; i++ {
		dir := filepath.Join(scanRoot, fmt.Sprintf("App%02d.app", i))
		res["/usr/bin/du -sk "+dir] = execx.Result{Stdout: fmt.Sprintf("%d\tApp%02d.app\n", 1000+i, i)}
	}
	f := &execx.Fake{Results: res}
	one := scan(context.Background(), f, []root{{dir: scanRoot}}, noSizes())
	two := scan(context.Background(), f, []root{{dir: scanRoot}}, noSizes())
	one.TookMs, two.TookMs = 0, 0
	a, err := json.Marshal(one)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(two)
	if string(a) != string(b) {
		t.Errorf("两遍出了两份不同的清单（合并顺序不确定）：\n第一遍 %d 字节\n第二遍 %d 字节", len(a), len(b))
	}
}
