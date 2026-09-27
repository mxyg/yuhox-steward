package junk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 大文件扫描的两个界：深度和墙钟预算。
//
// 深度写死而不做成参数，是因为调用方（CLI/界面）给不出一个有依据的数：
// 6 层够到 ~/Library/Containers/<app>/Data/... 和大多数工程目录，再深就开始
// 咬掉整秒。预算是必须有的：这一趟跑在客户机器上，跑 20 分钟不停 = 程序卡死。
const (
	largeFindMaxDepth = 6
	defaultFindBudget = 20 * time.Second
	minFindBudget     = time.Second
)

// ErrPartial 表示「这批结果是半截的」。
//
// FindLarge 在半截时**同时**返回非空的列表和这个错误：只返回错误会丢掉已经扫到的东西，
// 只返回列表就会让用户以为那是全量。两条都给，调用方爱怎么摆都行，但「未扫完」这句话
// 一定在错误里，不会被吞掉。
var ErrPartial = errors.New("只扫到一半")

// Partial 是一次未完成但有产出的扫描。Got 是这一趟真正拿回来的条数，
// Denied 是被 TCC/权限挡住的路径数（这两件事在界面上不能混成一句「出错了」）。
type Partial struct {
	Got    int
	Spent  time.Duration
	Denied int
	Why    string
}

func (p *Partial) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "这一趟在 %s 处只扫到了这些（%d 条），未扫完——这个数偏小，不是全量",
		p.Spent.Round(time.Second), p.Got)
	if p.Why != "" {
		b.WriteString("：" + p.Why)
	}
	if p.Denied > 0 {
		fmt.Fprintf(&b, "；另有 %d 处读不到（权限），没算进来", p.Denied)
	}
	return b.String()
}

func (p *Partial) Unwrap() error { return ErrPartial }

// FindLarge 在 root 下找大于 minBytes 的文件，按大小降序返回前 top 个。
//
// 找的方式是 `find -maxdepth N -type f -size +Xk`（一次进程把所有候选捞回来），
// 但**每个候选都再 os.Lstat 一次**拿准数：find 的 -size 是按块向上取整的，
// 用它当最终数字会把「刚好 100M」报成「大于 100M」，也会拿不到修改时间。
//
// 预算到点就杀进程（execx.Real 走 CommandContext），并且把已经吐出来的那些路径
// 照样收下、照样 stat——放弃的是「继续找」，不是「把找到的报出去」。
func FindLarge(ctx context.Context, r execx.Runner, root string, minBytes uint64, top int, budget time.Duration) ([]LargeFile, error) {
	if root == "" {
		return nil, errors.New("没给要扫的目录")
	}
	if top <= 0 {
		top = 20
	}
	if budget < minFindBudget {
		budget = defaultFindBudget
	}
	if _, err := os.Stat(root); err != nil {
		return nil, fmt.Errorf("要扫的位置打不开：%w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	// -size 的单位用 k（1024），比 M 少一档取整误差；下取整后再 +1，
	// 保证「find 吐出来的」是「不小于 minBytes 的那批」的超集，剩下的由 stat 筛。
	kThreshold := minBytes/1024 + 1
	args := []string{root, "-maxdepth", fmt.Sprint(largeFindMaxDepth), "-type", "f", "-size", fmt.Sprintf("+%dk", kThreshold)}
	started := time.Now()
	out, errOut, runErr := r.Run(runCtx, findBin, args...)

	cut := runCtx.Err() != nil // 预算到点：进程被 CommandContext 杀掉，stdout 里已有的那些仍然算数

	var paths []string
	for _, ln := range strings.Split(out, "\n") {
		if p := strings.TrimRight(ln, "\r"); p != "" && !strings.HasPrefix(p, "find: ") {
			paths = append(paths, p)
		}
	}
	denied := countDenied(errOut)

	var list []LargeFile
	var unreadable int
	for _, p := range paths {
		st, err := os.Lstat(p)
		if err != nil {
			unreadable++
			continue
		}
		if !st.Mode().IsRegular() || uint64(st.Size()) < minBytes {
			continue // find 的取整误差在这一步被准数筛掉
		}
		list = append(list, LargeFile{Path: p, Bytes: uint64(st.Size()), ModTime: st.ModTime().Format(time.RFC3339)})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Bytes != list[j].Bytes {
			return list[i].Bytes > list[j].Bytes
		}
		return list[i].Path < list[j].Path
	})
	if len(list) > top {
		list = list[:top]
	}

	if cut || runErr != nil || denied > 0 || unreadable > 0 {
		why := ""
		switch {
		case cut:
			why = "到预算时间主动停的"
		case runErr != nil:
			why = "find 报错：" + firstLine(errOut, runErr.Error())
		}
		if unreadable > 0 {
			why += fmt.Sprintf("（有 %d 个路径 stat 不到，没报进来）", unreadable)
		}
		return list, &Partial{Got: len(list), Spent: time.Since(started), Denied: denied, Why: why}
	}
	return list, nil
}

func countDenied(errOut string) int {
	n := 0
	for _, ln := range strings.Split(errOut, "\n") {
		low := strings.ToLower(strings.TrimSpace(ln))
		if low != "" && (strings.Contains(low, "permission") || strings.Contains(low, "not permitted")) {
			n++
		}
	}
	return n
}
