package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/apps"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/junk"
)

// D 组「装与卸」的出口。
//
// 这一组和 B/C 同一套规矩：读的那一趟只出事实，动的那一趟必须先重扫、
// 再由回读定结论。卸载尤其如此——「我把 mv 发出去了」和「这个应用真的不在了」
// 是两句话，只有后者能报成成功。

// appsReport 在 apps.Report 之外多带一句「哪些是苹果自己的」。
// 系统应用那一栏必须单独说：它出现在清单里是为了让用户看见这台机器有什么，
// 而不是为了给他一颗按得动的删除按钮。
type appsReport struct {
	Apps       []apps.App   `json:"apps"`
	Duplicates [][]apps.App `json:"duplicates"`
	Errors     []string     `json:"errors"`
	Line       string       `json:"line"`
	TookMs     int64        `json:"tookMs"`
	System     int          `json:"systemCount"`
	UserCount  int          `json:"userCount"`
	// 体积的来路。那一列字节数分不清"刚才走的文件树"与"包没动过的上次实测"，
	// 而这一路的耗时几乎全是 du（见 internal/apps/sizes.go 那笔实测），必须能报出处。
	SizesFresh  int    `json:"sizesFresh"`
	SizesReused int    `json:"sizesReused"`
	SizesNote   string `json:"sizesNote"`
}

func (c *core) appsCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "residue":
		return c.appsResidue(ctx, argv)
	case "uninstall":
		return c.appsUninstall(ctx, argv)
	case "", "status", "list", "scan":
		start := time.Now()
		rep, err := apps.List(ctx, execx.Real{}, c.home, c.paths.AppSizes)
		if err != nil {
			return err
		}
		out := appsReport{
			Apps: rep.Apps, Duplicates: rep.Duplicates, Errors: rep.Errors,
			Line: rep.Line, TookMs: time.Since(start).Milliseconds(),
			SizesFresh: rep.SizesFresh, SizesReused: rep.SizesReused, SizesNote: rep.SizesNote,
		}
		if out.Apps == nil {
			out.Apps = []apps.App{}
		}
		if out.Duplicates == nil {
			out.Duplicates = [][]apps.App{}
		}
		for _, a := range out.Apps {
			if a.System {
				out.System++
			} else {
				out.UserCount++
			}
		}
		if hasFlag(argv, "--json") {
			return outJSON(out)
		}
		fmt.Println(out.Line)
		for _, a := range out.Apps {
			fmt.Printf("%12s  %-34s  %-24s  %s\n", appSize(a), a.Name, a.Version, a.BundleID)
		}
		return nil
	default:
		return fmt.Errorf("apps 不认这个子命令：%s（可用：status / residue --bundle-id / uninstall --path）", subArg(argv))
	}
}

// appSize 和 C 页同一口径：没量过的那一格印"读不到"，不印 0 B。
// 0 B 会被读成「这个应用是空的」，而真相是我们没能算出它多大。
func appSize(a apps.App) string {
	if !a.Measured {
		return "读不到"
	}
	return junk.HumanBytes(a.Bytes)
}

func (c *core) appsResidue(ctx context.Context, argv []string) error {
	bundle := flagVal(argv, "--bundle-id")
	if bundle == "" {
		return errors.New("要 --bundle-id 指一个应用；不给就不查（乱猜包名会把别人的支持目录报成残留）")
	}
	list, err := apps.Residues(ctx, execx.Real{}, c.home, bundle)
	if list == nil {
		list = []apps.Residue{}
	}
	res := map[string]any{
		"bundleId": bundle,
		"residue":  list,
		"count":    len(list),
		"line":     "",
	}
	var present []apps.Residue
	for _, x := range list {
		if x.Exists {
			present = append(present, x)
		}
	}
	res["present"] = len(present)
	res["line"] = residueLine(bundle, list, present, err)
	if err != nil && !hasFlag(argv, "--json") {
		fmt.Fprintln(os.Stderr, "查残留：", err)
	}
	return outJSON(res)
}

// residueLine 把「找到了几处、真存在几处」说成一句人话。
//
// 这两个数必须分开：编目是按包名推出来的位置清单，大部分位置本来就不存在
// （一个从没登录过的应用不会有偏好文件）。只报「找到 12 处残留」是吓唬人。
func residueLine(bundle string, all, present []apps.Residue, err error) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s：编目推出来 %d 个位置，这台机器上真存在的 %d 个", bundle, len(all), len(present))
	if err != nil {
		fmt.Fprintf(&b, "（这一趟没走成：%s）", err)
	}
	if len(present) == 0 {
		b.WriteString("——没找到要清的东西")
		return b.String()
	}
	var bytes uint64
	unmeasured := 0
	trashable := 0
	for _, x := range present {
		if x.Measured {
			bytes += x.Bytes
		} else {
			unmeasured++
		}
		if x.Reclaim == "trash" {
			trashable++
		}
	}
	fmt.Fprintf(&b, "，合计 %s", junk.HumanBytes(bytes))
	if unmeasured > 0 {
		fmt.Fprintf(&b, "（另有 %d 处大小读不到，没算进去）", unmeasured)
	}
	fmt.Fprintf(&b, "；其中 %d 处敢移到废纸篓", trashable)
	return b.String()
}

// appsUninstall 把选中的路径移进废纸篓。
//
// 这里**不**做"按包名反推该删哪些"那一套：那等于拿一份猜测出来的清单去动用户的盘。
// 路径必须由调用方一条条给出来（界面是先列出 residue/应用本体，人勾了才传过来），
// 而每一条最终由 apps.Uninstall 里的位置白名单判能不能动。
func (c *core) appsUninstall(ctx context.Context, argv []string) error {
	paths := flagVals(argv, "--path")
	if len(paths) == 0 {
		return errors.New("要至少一个 --path；不给就一条都不动")
	}
	results, line := apps.Uninstall(ctx, execx.Real{}, c.store, c.home, "", paths)
	verified := 0
	for _, r := range results {
		if r.Verified {
			verified++
		}
	}
	return outJSON(map[string]any{
		"results":  results,
		"asked":    len(paths),
		"verified": verified,
		// 和部分成功说"成功"是两回事：剩下那几条还在盘上，
		// 用户要是信了"卸掉了"就会去找不回来的东西。
		"ok":   verified == len(paths) && len(results) == len(paths),
		"line": line,
	})
}

// flagVals 收同一个开关的多次出现（--path a --path b）。
func flagVals(argv []string, name string) []string {
	var out []string
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			out = append(out, argv[i+1])
		}
	}
	return out
}
