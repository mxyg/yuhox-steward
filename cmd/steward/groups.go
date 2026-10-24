package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/execx"
)

// B/C/D/E/I 这几组的命令出口都写在这一份里：它们形状一样 —— 一趟只读审计出一个 JSON，
// 少数几颗按钮改完之后必须再扫一次由回读定结论。
// 判断本身一律在各自的包里，这里只做接线与打印（与 status/stats 同一口径）。

// outJSON 把任意结构体缩进打印；界面吃的就是这个形状，不给"给人看的 JSON"另起一套键名。
func outJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, b, "", "  "); err != nil {
		return err
	}
	fmt.Println(buf.String())
	return nil
}

// flagVal 取 `--名字 值` 那一种参数。没给就返回空串，由调用方决定是不是要报错。
func flagVal(argv []string, name string) string {
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			return argv[i+1]
		}
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	return ""
}

// bootCmd 是「开机启动项 / 后台常驻 / 计划任务」的出口。
//
// 开关那两条为什么必须先扫一遍再动手：`--label` 是人（或界面）传来的字符串，
// 直接按它给的作用域判定就等于让调用方自己宣布"这条是我自己的"——
// 系统域那条一旦被这样喂进来，我们就越过了"只动用户域"那条线。
// 所以这里一律以刚扫出来的那条 Item 为准，扫不到就停手。
func (c *core) bootCmd(ctx context.Context, argv []string) error {
	sub := subArg(argv)
	switch sub {
	case "disable", "enable":
		return c.bootSet(ctx, argv, sub == "enable")
	case "", "status", "list":
		rep, err := bootitem.Scan(ctx, execx.Real{}, c.home, c.uid)
		if err != nil {
			return err
		}
		return outJSON(rep)
	default:
		return fmt.Errorf("boot 不认这个子命令：%s（可用：status / disable / enable）", sub)
	}
}

func (c *core) bootSet(ctx context.Context, argv []string, on bool) error {
	label := flagVal(argv, "--label")
	if label == "" {
		return errors.New("要 --label 指一条启动项；不给就不动")
	}
	rep, err := bootitem.Scan(ctx, execx.Real{}, c.home, c.uid)
	if err != nil {
		return fmt.Errorf("动手前那一遍扫描没成：%w —— 没确认清楚之前不改任何东西", err)
	}
	var found *bootitem.Item
	for i := range rep.Items {
		if rep.Items[i].Label == label {
			found = &rep.Items[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("这一条在刚扫出来的结果里没有：%s —— 可能已经被改过或卸掉了，先重新扫一遍", label)
	}
	var ch bootitem.Change
	if on {
		ch = bootitem.Enable(ctx, execx.Real{}, c.store, c.uid, *found)
	} else {
		ch = bootitem.Disable(ctx, execx.Real{}, c.store, c.uid, *found)
	}
	wantState := "off"
	if on {
		wantState = "on"
	}
	// 改完再扫一遍：界面上那颗开关的位置必须落回实测，不落在"我刚发过命令"。
	after, _ := bootitem.Scan(ctx, execx.Real{}, c.home, c.uid)
	line := ch.State
	if ch.Error != "" {
		line = ch.State + "（" + ch.Error + "）"
	}
	return outJSON(map[string]any{
		"label": ch.Label, "path": ch.Path, "state": ch.State,
		"cmd": ch.Cmd, "verify": ch.Verify, "error": ch.Error,
		// ok 只认"回读到的那一态正好是他们要的那一态"：
		// Disable 失败时 State 会是 "on"（它还着）并带一句 Error，那种情况绝不能算成办成了。
		"ok":        ch.State == wantState && ch.Error == "",
		"line":      line,
		"loadedNow": loadedOf(after, label),
	})
}

func loadedOf(rep bootitem.Report, label string) any {
	for _, it := range rep.Items {
		if it.Label == label {
			if it.Loaded == nil {
				return "读不到"
			}
			return *it.Loaded
		}
	}
	return "这一条已经不在这份表里"
}

// valuedFlags 是这一颗 CLI 里"后面跟一个值"的选项。
// 列全它是有意义的：漏列只会退回旧毛病（把 15 当子命令，当场大声报错），
// 而反过来把布尔选项当成带值的，就会静默吃掉 `--json status` 里的 status，去做另一件事。
var valuedFlags = map[string]bool{
	"--minutes": true, "--interval": true, "--every": true, "--limit": true,
	"--procs-every": true,
	"--pid": true, "--mode": true, "--budget": true, "--label": true,
	"--bundle-id": true, "--path": true, "--key": true,
}

// subArg 取第一个不以 - 开头的参数当子命令：`--json` 可以在前也可以在后，
// 界面那一侧一律带 --json，按位置取第一个参数就会把 "--json" 当成子命令名（本轮实测踩过）。
// 带值选项后面那个参数是它的值，不算子命令（`--budget 15` 里的 15 也被当成过子命令）。
func subArg(argv []string) string {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		if strings.HasPrefix(a, "-") {
			if valuedFlags[a] && i+1 < len(argv) {
				i++
			}
			continue
		}
		return a
	}
	return ""
}
