package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/procs"
	"github.com/yuhox/steward/internal/tray"
	"github.com/yuhox/steward/internal/windows"
)

// 菜单栏 / 托盘那一格的出口：盘点仍是只读；hide / show / close / apply-hidden / allow-ax 才动手。
//
// 「能不能动手」由核心带出来（manageable / manageNote / canHide / canClose），出口这里只照抄。
func (c *core) trayCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "", "status", "list", "scan":
		rep, err := c.trayAudit(ctx)
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		fmt.Printf("== 格子（从右往左，跟屏幕上看到的样子同序）==\n")
		for _, it := range rep.Items {
			tail := ""
			if it.Shape != tray.ShapeIcon {
				tail = " ← " + string(it.Shape)
			}
			if it.Hidden {
				tail += " ← 已隐藏"
			}
			fmt.Printf("  x=%-5d %-4d×%-3d %-22s %s%s\n",
				it.Bounds.X, it.Bounds.W, it.Bounds.H, it.Owner, it.Kind, tail)
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("少了一处：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	case "hide":
		return c.trayHide(ctx, argv, true)
	case "show":
		return c.trayHide(ctx, argv, false)
	case "close":
		return c.trayClose(ctx, argv)
	case "apply-hidden":
		return c.trayApplyHidden(ctx, argv)
	case "allow-ax":
		return c.trayAllowAX(argv)
	default:
		return fmt.Errorf("tray 不认这个子命令：%s（可用：status、hide、show、close、apply-hidden、allow-ax）", subArg(argv))
	}
}

func (c *core) trayAudit(ctx context.Context) (tray.Report, error) {
	return tray.AuditAt(ctx, execx.Real{}, time.Now(), c.paths.TrayHidden)
}

func (c *core) trayHide(ctx context.Context, argv []string, hide bool) error {
	key := strings.TrimSpace(flagVal(argv, "--key"))
	if key == "" {
		return fmt.Errorf("要给 --key（盘上的路径，或 owner:归属名）；不给就不动任何格子")
	}
	rep, err := c.trayAudit(ctx)
	if err != nil {
		return err
	}
	items := iconsByKey(rep, key)
	if len(items) == 0 && hide {
		return c.trayOut(argv, false, fmt.Sprintf("清单里没有 key=%s 这一家的图标格", key), map[string]any{"key": key})
	}
	owner := ""
	if len(items) > 0 {
		owner = items[0].Owner
	}
	if hide {
		if !items[0].CanHide {
			note := items[0].HideNote
			if note == "" {
				note = "这一家这一版不能藏"
			}
			return c.trayOut(argv, false, note, map[string]any{"key": key, "owner": owner})
		}
		route := tray.HideRouteOf(items[0])
		if route.Kind == tray.HideUnavailable {
			note := route.Note
			if note == "" {
				note = "这一家这一版不能藏"
			}
			return c.trayOut(argv, false, note, map[string]any{"key": key, "owner": owner})
		}
		moved, fails := 0, []string{}
		for _, it := range items {
			if err := tray.ApplyHideRoute(it, route, true); err != nil {
				fails = append(fails, err.Error())
			} else {
				moved++
			}
		}
		if moved == 0 {
			return c.trayOut(argv, false, "没能把 "+owner+" 的图标藏起来："+strings.Join(fails, "；"),
				map[string]any{"key": key, "owner": owner})
		}
		// 路线要跟条目一起记：壳按它分工（stash=拖进收纳区真藏，cover=旧条目盖板兜底）。
		rt := ""
		switch route.Kind {
		case tray.HideStash:
			rt = tray.RouteStash
		case tray.HideCover:
			rt = tray.RouteCover
		}
		h, _ := tray.LoadHidden(c.paths.TrayHidden)
		if hi, exists := h.Lookup(key); exists {
			// 名单里已有这条：原位不许被这一趟的当前位置覆盖（图标可能已经在收纳区里），
			// 只把路线补正 —— 盖板时代记的旧条目从这条路换成收纳区。
			hi.Route = rt
			h.Put(hi)
		} else {
			h.Put(tray.HiddenItem{
				Key: key, Owner: owner, Exe: items[0].Exe,
				// 藏的是什么要一起记下：钥匙是机器认的（identifier、路径），
				// Label 是人认的（辅助功能里的短名）。少了它，名单里这条
				// 过些天连自己都看不出藏的是哪一格。
				Label: items[0].Label,
				X:     items[0].Bounds.X, Y: items[0].Bounds.Y,
				W: items[0].Bounds.W, H: items[0].Bounds.H,
				Route: rt,
			})
		}
		if err := tray.SaveHidden(c.paths.TrayHidden, h); err != nil {
			return c.trayOut(argv, false,
				fmt.Sprintf("格子已经收起来了 %d 格，但隐藏名单没写下：%s", moved, err),
				map[string]any{"key": key, "owner": owner, "moved": moved})
		}
		line := ""
		if route.Kind == tray.HideStash {
			line = fmt.Sprintf("正在把 %s 的图标收进菜单栏收纳区（图标会真消失；点收纳格可临时显示）", owner)
		} else {
			line = fmt.Sprintf("已把 %s 的图标从菜单栏藏起来", owner)
		}
		if len(fails) > 0 {
			line += "；有格子没办成：" + strings.Join(fails, "；")
		}
		return c.trayOut(argv, len(fails) == 0, line, map[string]any{"key": key, "owner": owner, "moved": moved})
	}

	// show
	h, _ := tray.LoadHidden(c.paths.TrayHidden)
	home, ok := h.Lookup(key)
	if !ok {
		if len(items) == 0 {
			return c.trayOut(argv, false, fmt.Sprintf("清单里没有、隐藏名单里也没有 key=%s 这一格，显示不回来", key),
				map[string]any{"key": key})
		}
		it := items[0]
		home = tray.HiddenItem{Key: key, Owner: owner, Exe: it.Exe, X: it.Bounds.X, Y: it.Bounds.Y, W: it.Bounds.W, H: it.Bounds.H}
	}
	if owner == "" {
		owner = home.Owner
	}
	it := tray.Item{Owner: home.Owner, Exe: home.Exe, Key: key, Kind: tray.Classify(home.Exe), Shape: tray.ShapeIcon}
	if len(items) > 0 {
		it = items[0]
		it.Key = key
	} else {
		it.Bounds = windows.Rect{X: home.X, Y: home.Y, W: home.W, H: home.H}
		if it.Kind == tray.KindUnknown {
			it.Kind = tray.Classify(key)
		}
		if home.Owner != "" {
			it.Owner = home.Owner
		}
	}
	route := tray.HideRouteOf(it)
	if route.Kind == tray.HideUnavailable && it.Kind == tray.KindApple {
		// 旧名单里可能记过时钟这类其实藏不住的格子；从名单拿掉就算显示回来。
		h.Remove(key)
		_ = tray.SaveHidden(c.paths.TrayHidden, h)
		return c.trayOut(argv, true, "已把 "+owner+" 从隐藏名单里拿掉（这一格系统会一直显示）。",
			map[string]any{"key": key, "owner": owner})
	}
	if err := tray.ApplyHideRoute(it, route, false); err != nil {
		return c.trayOut(argv, false, "没能把 "+owner+" 的图标显示回来："+err.Error(),
			map[string]any{"key": key, "owner": owner})
	}
	h.Remove(key)
	if err := tray.SaveHidden(c.paths.TrayHidden, h); err != nil {
		return c.trayOut(argv, false,
			fmt.Sprintf("格子已经显示回来了，但隐藏名单没改掉：%s", err),
			map[string]any{"key": key, "owner": owner})
	}
	if route.Kind == tray.HideStash {
		// 收纳区那一路：名单拿掉后，壳发现名单里不再有它，会把它从收纳区拖回原位。
		return c.trayOut(argv, true, "已把 "+owner+" 从隐藏名单拿掉；管家会把它从收纳区拖回菜单栏原位",
			map[string]any{"key": key, "owner": owner})
	}
	return c.trayOut(argv, true, "已把 "+owner+" 的图标显示回来", map[string]any{"key": key, "owner": owner})
}

func (c *core) trayClose(ctx context.Context, argv []string) error {
	key := strings.TrimSpace(flagVal(argv, "--key"))
	if key == "" {
		return fmt.Errorf("要给 --key（盘上的路径，或 owner:归属名）；不给就不动任何应用")
	}
	rep, err := c.trayAudit(ctx)
	if err != nil {
		return err
	}
	items := iconsByKey(rep, key)
	if len(items) == 0 {
		return c.trayOut(argv, false, fmt.Sprintf("清单里没有 key=%s 这一家的图标格", key), map[string]any{"key": key})
	}
	owner := items[0].Owner
	if !items[0].CanClose {
		note := items[0].CloseNote
		if note == "" {
			note = "这一家这一版不能关"
		}
		return c.trayOut(argv, false, note, map[string]any{"key": key, "owner": owner})
	}
	seen := map[int]bool{}
	var pids []int
	for _, it := range items {
		if it.Pid > 0 && !seen[it.Pid] {
			seen[it.Pid] = true
			pids = append(pids, it.Pid)
		}
	}
	if len(pids) == 0 {
		return c.trayOut(argv, false, owner+" 这一家没有可用的进程号，关不了", map[string]any{"key": key, "owner": owner})
	}
	r := execx.Real{}
	reg, regErr := procs.OpenRegistry(c.paths.Procs)
	if regErr != nil {
		reg = nil
	}
	var gone, stayed []string
	for _, pid := range pids {
		oc := procs.Dispose(ctx, r, reg, c.store, pid, "grace")
		if oc.Gone {
			gone = append(gone, fmt.Sprintf("pid %d", pid))
		} else if oc.Error != "" {
			stayed = append(stayed, oc.Error)
		} else {
			stayed = append(stayed, fmt.Sprintf("pid %d 还在", pid))
		}
	}
	after, aerr := c.trayAudit(ctx)
	left := 0
	if aerr == nil {
		left = len(iconsByKey(after, key))
	}
	ok := left == 0 && len(stayed) == 0
	line := ""
	switch {
	case ok:
		line = fmt.Sprintf("已让 %s 退出（%s）", owner, strings.Join(gone, "、"))
	case len(gone) > 0 && left > 0:
		line = fmt.Sprintf("%s 还留下 %d 格图标（已退出 %s；%s）", owner, left, strings.Join(gone, "、"), strings.Join(stayed, "；"))
	case len(gone) > 0:
		line = fmt.Sprintf("%s 进程已退出，但这一趟没读清菜单栏还剩没有（%s）", owner, errText(aerr))
		ok = len(stayed) == 0
	default:
		line = fmt.Sprintf("没能让 %s 退出：%s", owner, strings.Join(stayed, "；"))
	}
	// 应用退出后，隐藏名单里再留它没有意义。
	if ok {
		h, _ := tray.LoadHidden(c.paths.TrayHidden)
		h.Remove(key)
		_ = tray.SaveHidden(c.paths.TrayHidden, h)
	}
	return c.trayOut(argv, ok, line, map[string]any{"key": key, "owner": owner, "left": left})
}

func (c *core) trayApplyHidden(ctx context.Context, argv []string) error {
	h, err := tray.LoadHidden(c.paths.TrayHidden)
	if err != nil {
		return c.trayOut(argv, false, "隐藏名单读不出："+err.Error(), nil)
	}
	if h.Version < tray.HiddenListVersion && len(h.Items) > 0 {
		rep, err := c.trayAudit(ctx)
		if err != nil {
			return err
		}
		tray.RestoreOffscreenExtras(rep.Items, h.Items)
		h.Items = []tray.HiddenItem{}
		h.Version = tray.HiddenListVersion
		if err := tray.SaveHidden(c.paths.TrayHidden, h); err != nil {
			return c.trayOut(argv, false, "旧的隐藏名单清不掉："+err.Error(), nil)
		}
		return c.trayOut(argv, true,
			"这一版换了真正能从菜单栏拿走图标的办法。上一版记在名单里的格子并没有从菜单栏消失，已经把名单清掉，请再试一次隐藏。",
			map[string]any{"listed": 0, "migrated": true})
	}
	if len(h.Items) == 0 {
		if h.Version < tray.HiddenListVersion {
			h.Version = tray.HiddenListVersion
			_ = tray.SaveHidden(c.paths.TrayHidden, h)
		}
		return c.trayOut(argv, true, "隐藏名单是空的，不用动手", nil)
	}
	rep, err := c.trayAudit(ctx)
	if err != nil {
		return err
	}
	type job struct {
		it    tray.Item
		route tray.HideRoute
	}
	var cc []job
	var vpn []job
	var helpers []job
	skipped := []string{}
	for _, hi := range h.Items {
		items := iconsByKey(rep, hi.Key)
		it := tray.Item{
			Owner: hi.Owner, Exe: hi.Exe, Key: hi.Key, Label: hi.Label,
			Kind:    tray.Classify(hi.Exe),
			Shape:   tray.ShapeIcon,
			Phantom: true,
		}
		if len(items) > 0 {
			it = items[0]
			it.Key = hi.Key
		}
		route := tray.HideRouteOf(it)
		switch route.Kind {
		case tray.HideControlCenter:
			cc = append(cc, job{it: it, route: route})
		case tray.HideVPN:
			vpn = append(vpn, job{it: it, route: route})
		case tray.HideHelper, tray.HideSpotlight, tray.HidePasswords, tray.HideTextInput:
			helpers = append(helpers, job{it: it, route: route})
		case tray.HideCover:
			// 名单里的旧盖板条目：界面按名单盖板即可，这里不重启人家的主程序。
		case tray.HideStash:
			// 收纳区那条路是壳的活：拖进收纳格、扩格都是壳看着名单自己干，
			// 核心在这里重算路线只会跟壳打架。图标这一趟要还看得见，壳的 sync 会接手。
		default:
			skipped = append(skipped, hi.Owner)
		}
	}
	moved, missed := 0, []string{}
	if len(cc) > 0 {
		var routes []tray.HideRoute
		for _, j := range cc {
			routes = append(routes, j.route)
		}
		if err := tray.ApplyControlCenterHides(routes, true); err != nil {
			for _, j := range cc {
				missed = append(missed, j.it.Owner+"："+err.Error())
			}
		} else {
			moved += len(cc)
		}
	}
	if len(vpn) > 0 {
		if err := tray.ApplyVPNHides(true); err != nil {
			for _, j := range vpn {
				missed = append(missed, j.it.Owner+"："+err.Error())
			}
		} else {
			moved += len(vpn)
		}
	}
	for _, j := range helpers {
		if err := tray.ApplyHideRoute(j.it, j.route, true); err != nil {
			missed = append(missed, j.it.Owner+"："+err.Error())
		} else {
			moved++
		}
	}
	line := fmt.Sprintf("已按隐藏名单再藏了 %d 格", moved)
	if len(skipped) > 0 {
		line += "；名单里有这边藏不了的格子，没有硬办：" + strings.Join(skipped, "、")
	}
	if len(missed) > 0 {
		line += "；没办成的：" + strings.Join(missed, "；")
	}
	return c.trayOut(argv, len(missed) == 0, line, map[string]any{"moved": moved, "listed": len(h.Items), "skipped": len(skipped)})
}

func (c *core) trayAllowAX(argv []string) error {
	before := tray.AxTrusted()
	if before {
		return c.trayOut(argv, true, "辅助功能已经放行，不用再弹一次。", map[string]any{"axTrusted": true})
	}
	tray.AxPrompt()
	after := tray.AxTrusted()
	if after {
		return c.trayOut(argv, true, "已经放行辅助功能，可以把第三方图标藏起来。", map[string]any{"axTrusted": true})
	}
	return c.trayOut(argv, false,
		"已经请系统弹出授权。放行后可能要再开一次本软件；这一趟回读仍是未放行。也可以到「系统设置 › 隐私与安全性 › 辅助功能」里放行昱弘设备管家。",
		map[string]any{"axTrusted": false})
}

func (c *core) trayOut(argv []string, ok bool, line string, extra map[string]any) error {
	if !hasFlag(argv, "--json") {
		fmt.Println(line)
		return nil
	}
	m := map[string]any{"ok": ok, "line": line}
	for k, v := range extra {
		m[k] = v
	}
	return outJSON(m)
}

func iconsByKey(rep tray.Report, key string) []tray.Item {
	var out []tray.Item
	for _, it := range rep.Items {
		if it.Shape == tray.ShapeIcon && it.Key == key {
			out = append(out, it)
		}
	}
	return out
}
