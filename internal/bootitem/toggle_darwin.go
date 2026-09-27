//go:build darwin

package bootitem

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// Disable 把一条用户级 LaunchAgent/Daemon 从 gui/<uid> 域里请出去。
//
// 系统域（/Library/LaunchAgents、/Library/LaunchDaemons）一律拒绝并且**一条命令都不发**：
// 那需要管理员授权，而 sudo 要输密码，本产品没有那个输入框 —— 假装试过了再报"失败"
// 比直接说"改不动"更坏，因为它会让用户以为机器上还有半个停用状态。
func Disable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return toggle(ctx, r, led, uid, it, true)
}

// Enable 把 plist 重新 bootstrap 回 gui/<uid> 域。拒绝理由与 Disable 完全同一条线。
func Enable(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item) Change {
	return toggle(ctx, r, led, uid, it, false)
}

// toggle 是唯一动手的地方：先登记意图，再发命令，最后**只从回读里定态**。
// 退出码在这条路上没有任何可信度（这台机器上 bootout 失败也退 0 的路径是存在的），
// 所以 State 只可能来自 `launchctl list` 里有没有这一行。
func toggle(ctx context.Context, r execx.Runner, led *action.Store, uid int, it Item, wantOff bool) Change {
	c := Change{Label: it.Label, Path: it.Path}
	verb := "启用"
	if wantOff {
		verb = "停用"
	}
	undoable := oppositeCmd(it, uid, wantOff)
	if r == nil {
		c.State, c.Error = "未执行", "没有可用的命令执行器，什么都没做。"
		return c
	}
	if reason := refuseReason(it, uid); reason != "" {
		c.State, c.Error = "未执行", reason
		return c
	}
	if led == nil {
		c.State = "未执行"
		c.Error = "台账打不开（action.Store 为空）：按「先登记再动手」的规矩，这一步不走。"
		return c
	}
	if err := ctx.Err(); err != nil {
		c.State, c.Error = "未执行", "上下文已结束（"+err.Error()+"），没有发任何命令。"
		return c
	}

	domain := fmt.Sprintf("gui/%d", uid)
	var args []string
	if wantOff {
		args = []string{launchctl, "bootout", domain + "/" + it.Label}
	} else {
		args = []string{launchctl, "bootstrap", domain, it.Path}
	}
	c.Cmd = strings.Join(args, " ")
	c.Verify = fmt.Sprintf("回读 %s list 里 %s 这一行；退出码不作数。"+
		"注意：bootout 只是把这一趟请出去，plist 文件还在原处，重新登录/重启后 launchd 仍会按文件加载回来（我们没有移走它）",
		launchctl, it.Label)

	now := time.Now()
	rec := action.Record{
		ID:         fmt.Sprintf("bootitem-%s-%s", now.UTC().Format("20060102-150405"), sanitize(it.Label)),
		Capability: Capability,
		Intent:     fmt.Sprintf("%s 用户级启动项 %s（%s）", verb, it.Label, it.Path),
		Before:     beforeText(it),
		Cmd:        c.Cmd,
		Verify:     c.Verify,
		Rollback:   undoable,
	}
	// 先落 intent 再动手：死在任何一步，下次启动都读得到"这里欠一次闭合"。
	rec.State = action.Intent
	if err := led.Append(rec); err != nil {
		c.State = "未执行"
		c.Error = "意图没能写进台账（" + err.Error() + "），按规矩不动手。"
		return c
	}

	stdout, stderr, runErr := r.Run(ctx, args[0], args[1:]...)
	// 命令发出去了，机器侧就可能已经变了：Applied 不是闭合态，回读拿不到结论时它就留在那儿。
	rec.State = action.Applied
	_ = led.Append(rec)

	states, readErr := launchctlStates(ctx, r)
	present, seeErr := presence(states, readErr, it.Label)
	switch {
	case seeErr != nil:
		c.State = stateUnconfirmed
		c.Error = "命令发完了，但回读没给出可判定的结果（" + seeErr.Error() +
			"）——机器侧现在到底什么状态，我们不知道；台账留在未闭合（applied），下次启动会扫到它。"
	case wantOff && !present:
		c.State = "off"
		closeRecord(led, rec, action.Verified)
	case wantOff && present:
		c.State = "on"
		c.Error = failureText("停用", stdout, stderr, runErr) + "：bootout 之后 launchctl list 里它还着，实际没停用。"
		closeRecord(led, rec, action.Abandoned)
	case !wantOff && present:
		c.State = "on"
		closeRecord(led, rec, action.Verified)
	default:
		c.State = "off"
		c.Error = failureText("启用", stdout, stderr, runErr) + "：bootstrap 之后 launchctl list 里没有它，实际没生效。"
		closeRecord(led, rec, action.Abandoned)
	}
	return c
}

// refuseReason 非空就代表"这一条不该发任何命令"，而且必须在 ledger 与 Runner 之前返回。
func refuseReason(it Item, uid int) string {
	if uid < 0 {
		return "改不动：没有可用的 uid（gui 域的名字拼不出来），本次一条命令都没发。"
	}
	if it.Kind != "launchAgent" && it.Kind != "launchDaemon" {
		return fmt.Sprintf("改不动：%s 不归 launchd 的 gui 域管，bootout/bootstrap 对它没有作用；本次一条命令都没发。"+
			"登录项要用户在「系统设置 → 通用 → 登录项」里关，计划任务要改 crontab 本身。", kindName(it.Kind))
	}
	if it.Scope != "user" {
		return "改不动：这是系统域（" + it.Path + "）的启动项，动它需要管理员授权 —— sudo 要输密码，" +
			"而本产品没有那个输入框，用户在这里给不了授权。所以我们连试都不试，本次一条命令都没发。"
	}
	if strings.TrimSpace(it.Label) == "" {
		return "改不动：这条没有 Label（plist 里读不出 launchd 用的名字），拼不出 gui/<uid>/<label>，" +
			"乱发命令只会踢错服务。本次一条命令都没发。"
	}
	if strings.TrimSpace(it.Path) == "" || !strings.HasSuffix(it.Path, ".plist") {
		return "改不动：这条没有可 bootstrap 的 plist 路径，Enable 无从下手。本次一条命令都没发。"
	}
	return ""
}

func kindName(k string) string {
	switch k {
	case "loginItem":
		return "登录项（System Events 口径）"
	case "cron":
		return "计划任务（crontab 条目）"
	case "calendar":
		return "定时项"
	case "":
		return "这一条（来源未标类）"
	default:
		return k
	}
}

// oppositeCmd 是台账里的"反着来一次"：必须是真能敲的那条命令，不能写成"撤销上一步"。
func oppositeCmd(it Item, uid int, wantOff bool) string {
	domain := fmt.Sprintf("gui/%d", uid)
	if wantOff {
		return fmt.Sprintf("%s bootstrap %s %s", launchctl, domain, it.Path)
	}
	return fmt.Sprintf("%s bootout %s/%s", launchctl, domain, it.Label)
}

func beforeText(it Item) string {
	var b strings.Builder
	fmt.Fprintf(&b, "scope=%s kind=%s", it.Scope, it.Kind)
	switch {
	case it.Loaded == nil:
		b.WriteString(" loaded=未知（这一趟没判定）")
	case *it.Loaded:
		fmt.Fprintf(&b, " loaded=是 pid=%d lastStatus=%q", it.Pid, it.LastStatus)
	default:
		b.WriteString(" loaded=否")
	}
	return b.String()
}

func failureText(verb, stdout, stderr string, runErr error) string {
	parts := []string{verb + "命令的原始返回"}
	if runErr != nil {
		parts = append(parts, "err="+runErr.Error())
	} else {
		parts = append(parts, "err=<nil>（退出码 0 不代表生效）")
	}
	if s := strings.TrimSpace(stderr); s != "" {
		parts = append(parts, "stderr="+firstLine(s))
	}
	if s := strings.TrimSpace(stdout); s != "" {
		parts = append(parts, "stdout="+firstLine(s))
	}
	return strings.Join(parts, " ")
}

// presence 只认回读结果：回读不可用时把错误带出来，调用方走"未确认"，
// 绝不把"读不到"塌成"没找到 = 已经关掉了"。
func presence(states map[string]RunState, readErr error, label string) (bool, error) {
	if readErr != nil {
		return false, readErr
	}
	if states == nil {
		return false, fmt.Errorf("launchctl list 回读回来是个空集合，无法判定")
	}
	_, ok := states[label]
	return ok, nil
}

func closeRecord(led *action.Store, rec action.Record, st action.State) {
	rec.State = st
	_ = led.Append(rec)
}

func sanitize(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}
