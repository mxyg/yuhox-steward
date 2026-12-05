// Command steward 是设备管家的本体：一个进程，用户级 LaunchAgent 起它，
// 它自己不起 root 服务，root 那半边只在一次授权里短暂存在。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/cli"
	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/daemon"
	"github.com/yuhox/steward/internal/elevate"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/keepawake"
	"github.com/yuhox/steward/internal/launchd"
	"github.com/yuhox/steward/internal/lid"
	"github.com/yuhox/steward/internal/stats"
	"github.com/yuhox/steward/internal/sysinfo"
)

const tickEvery = 5 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal("steward: ", err)
	}
}

// core 把这一批包装配成"一次命令能用的一切"。这里没有判断逻辑，只有接线。
type core struct {
	paths config.Paths
	store *action.Store
	probe sysinfo.Probe
	read  lid.ProbeReader
	cmd   lid.SysCommander
	hold  keepawake.Holder
	svc   *lid.Service
	d     *daemon.Daemon
	mgr   launchd.Mgr
	// 采样历史与台账这两个只读出口给界面吃；写的那一半在 daemon 里。
	samples *stats.SampleStore
	home    string
	uid     int
}

func wire() (*core, error) {
	paths := config.DataDir()
	for _, d := range []string{paths.Dir, paths.Run} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	r := execx.Real{}
	probe := sysinfo.Probe{R: r}
	store, err := action.Open(paths.Actions)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	uid := os.Getuid()
	hold, err := keepawake.New()
	if err != nil {
		return nil, err
	}
	c := &core{
		paths: paths, store: store, probe: probe,
		read: lid.ProbeReader{P: probe}, cmd: lid.SysCommander{R: r}, hold: hold,
		home: home, uid: uid, mgr: launchd.Mgr{R: r, Home: home, UID: uid},
	}
	c.svc = lid.NewService(lid.ServiceDeps{
		Store: store, ConfigPath: paths.Config, Read: c.read, Paths: paths,
		Elevate: func(ctx context.Context, script string) error {
			_, e := elevate.Run(ctx, r, script)
			return e
		},
		BinPath: func() string { p, _ := os.Executable(); return p },
	})
	samples, err := stats.OpenSamples(filepath.Join(paths.Dir, "samples"))
	if err != nil {
		return nil, err
	}
	c.samples = samples
	c.d = daemon.New(daemon.Deps{
		Store: store, ConfigPath: paths.Config, Read: c.read,
		Set: c.cmd.Set, Hold: hold, Paths: paths,
		Samples: samples, Col: stats.New(r),
		Log: log.New(os.Stderr, "steward ", log.LstdFlags),
	})
	return c, nil
}

func run(argv []string) error {
	if len(argv) == 0 {
		usage()
		return errors.New("没给命令")
	}
	c, err := wire()
	if err != nil {
		return err
	}
	defer c.store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch argv[0] {
	case "run":
		return c.runCore(ctx)
	case "status":
		return c.status(ctx, argv[1:])
	case "lid":
		return c.lid(ctx, argv[1:])
	case "keepawake":
		return c.keepawakeCmd(ctx, argv[1:])
	case "stats":
		return c.stats(ctx, argv[1:])
	case "boot":
		return c.bootCmd(ctx, argv[1:])
	case "procs":
		return c.procsCmd(ctx, argv[1:])
	case "disk":
		return c.diskCmd(ctx, argv[1:])
	case "apps":
		return c.appsCmd(ctx, argv[1:])
	case "net":
		return c.netCmd(ctx, argv[1:])
	case "hw":
		return c.hwCmd(ctx, argv[1:])
	case "check":
		return c.checkCmd(ctx, argv[1:])
	case "windows":
		return c.windowsCmd(ctx, argv[1:])
	case "tray":
		return c.trayCmd(ctx, argv[1:])
	case "security":
		return c.securityCmd(ctx, argv[1:])
	case "remote":
		return c.remoteCmd(ctx, argv[1:])
	case "move":
		return c.moveCmd(ctx, argv[1:])
	case "extensions", "ext":
		return c.extensionsCmd(ctx, argv[1:])
	case "capabilities", "caps":
		return c.capsCmd(ctx, argv[1:])
	case "history":
		return c.history(argv[1:])
	case "actions":
		return c.actions(argv[1:])
	case "install-agent":
		return c.installAgent(ctx)
	case "uninstall-agent":
		return c.mgr.Uninstall(ctx)
	case "lid-root":
		return c.lidRoot(ctx, argv[1:])
	case "restore-root":
		return c.restoreRoot(ctx)
	case "elevate-probe":
		_, err := elevate.Run(ctx, execx.Real{}, "true")
		return err
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("不认识的命令：%s", argv[0])
	}
}

func usage() {
	os.Stdout.WriteString(`用法：steward <命令>

  run                      常驻核心（由用户级 LaunchAgent 起，不建议在终端里长跑）
  status [--json]          读系统实测状态：合盖保护三态 + 常亮断言
  lid on --minutes N       开启合盖保护（弹一次系统授权，授权内自带到期还原）
  lid off                  请求还原：只写取消标记，由 root 半边去归零
  keepawake on [--display] 常亮（--display 连屏幕一起保）
  keepawake off            撤常亮
  stats [--json]           机器实采一次：CPU、内存、交换、网速、磁盘、前 5 名进程（只读）
  stats --watch [--every 1] 连续实采：先一行 hello，之后一行一份 JSON（界面用它）
                             [--procs-every 5] 进程榜的重取节奏，榜那一路比球面慢一档
  boot [status|disable|enable]   启动项与后台常驻审计（LaunchAgents/Daemons、登录项、cron、定时）；
                             disable/enable 只动用户域，改完回读 launchctl 定态
  procs [status] [--json]  进程实采一趟：按应用归组（谁在烧）、残留与孤儿、内存压力剩余口径
  procs kill --pid N [--mode grace|force] --json
                             处置一个 pid：系统关键进程白名单先拦（代码里那张表，清不掉），
                             台账先落盘再发信号，成没成只认动手后那一遍 ps 回读
  disk [status] [--json] [--dupes]
                             空间与垃圾：编目实测（读不到的直说读不到）+ 大文件 + 本地快照；
                             --dupes 才去查重复文件（要把整棵树走一遍，不跟着每次刷新跑）
  disk trash --key K [--key K...] --json
                             把编目里标「可移到废纸篓」的几条移进废纸篓：
                             动手前先重扫一遍编目，report-only / 读不到的 key 一律拒绝，
                             成没成只认移完之后的回读
  apps [status] [--json]     装与卸：四个安装位置实扫（含签名/架构/大小，读不到就写读不到）+ 同名多份
  apps residue --bundle-id X --json
                             按包名编目去查残留：列出推定位置并逐一验存在，
                             「推出 %d 处」与「真存在 %d 处」分开报，不拿前者吓后者
  apps uninstall --path P [--path P...] --json
                             把给出来的路径移进废纸篓（系统域/只读域的位置由包内白名单拒绝），
                             一条失败不中断其余，ok 只在每条都回读验成时为真
  net [status] [--json] [--budget 20]
                             网络实读四路：连接表(lsof) / 监听端口与争用 / DNS 与代理 / 谁在走流量(nettop)。
                             --budget 是给 nettop 那一趟的时限秒数，不是采样窗口；
                             任何一路读不到只让它自己带一句话，不把别的路已经读到的抹掉
  hw [status] [--json]       硬件与外设只读审计五块：机器身份 / 电池与温度 / 盘与 SMART /
                             唤醒源与睡眠设置 / 外设。每条自带来源与「读不到（原因）」；
                             这一趟要问 system_profiler 七个类型并翻 pmset 日志，本机实测十几秒
  check [status] [--json]  体检一趟：八条便宜判据（内存、交换、磁盘余量、常驻启动项、
                             残留、热告警、泄漏趋势、高负载归因）各带出处与「去哪儿修」。
                             只判不修——修一律指向别组已经验收过的动作；
                             贵的两路（磁盘编目 62 秒、应用重复 15 秒）故意不在这趟里，报告会自己说明
  security [status] [--json] [--refresh]
                             安全盘点一趟，每一路各带出处与「读不到（原话）」：五道防线（SIP、
                             磁盘加密、Gatekeeper、防火墙、对外监听口）、苹果那本常驻账（BTSS）
                             与其归属、hosts、Chrome/Edge 一家一 profile 的主页与搜索、
                             常驻项所在包的签名与公证。只摊开不动手：不改开关、不删常驻项、
                             不改浏览器设置；病毒查杀不做。苹果那本账要走一次系统授权，
                             所以进这一页读上一次活读的那一份（Value 后面带"采于几点"），
                             --refresh 才现跑：屏幕上会弹一次授权窗，点了允许才拿得到新账
  remote serve [--port N]   远程助手：局域网只读状态 + 白名单四动作（一键加速/合盖/常亮/撤销），
                             6 位配对码、连错 5 次自动停服、每次动作落台账。
                             只绑本机私有网段地址；永不做清单（远程关机/重启/改系统项/跨网
                             免配对）写死在服务端守卫里
  remote stop               停掉在跑的那一趟远程助手（读定态文件，向 serve 进程发 SIGTERM）
  remote status [--json]    远程助手在不在跑、端口、配对码与局域网地址
  move status [--json] [--budget 60]
                             C 盘搬家盘点（Windows 能力）：用户文件夹 / 聊天数据 / AppData 下
                             的应用与缓存，量体积带预算，没量完的如实写；已是链接的不再动。
                             Program Files 下的软件搬家要管理员授权，这一版不做。
  move run --path P --to T [--json]
                             搬一家：先复制到目标盘 → 回读验数（文件数+字节数）→ 原目录留
                             *.steward-bak 备份 → 原位置建 junction 链接 → 确认后才删备份。
                             任何一步失败自动还原（拆链接、改回原名、清半成品），台账先落
                             intent、收尾闭合。一次搬一家；AppData 的根不许整树搬
  extensions [status] [--json]
                             浏览器扩展只读盘点：Chromium 家五家（Chrome / Edge / Chromium /
                             Brave / Vivaldi）各 profile 的已装扩展（名字 / 版本 / 权限 / 开关），
                             「能读写所有网站」「能与本机程序通信」两条判据在核心里判，界面只照抄；
                             Safari 容器读不到就写原话（苹果沙盒设计），Firefox 这一版没做。
                             只报不动手：装卸在浏览器自己的扩展页做，管家不代劳
  windows [status] [--json]  桌面与窗口只读一趟：屏幕上摊着哪些窗、属于哪几家、
                             有没有窗跑到所有显示器范围外、有没有窗画不出东西、几块屏各多大。
                             判定只针对 0 层普通应用窗；窗标题要屏幕录制权限，没给就报读不到。
                             只看不动：不改别人的窗口层级、不移动不缩放（苹果没给公开手段）
  tray [status] [--json]   菜单栏/托盘盘点一趟：挂着哪几格、各是谁家的、哪一格能关或藏
  tray hide --key K [--json]  把这一家的图标藏起来（要辅助功能；应用继续跑）
  tray show --key K [--json]  把藏起来的图标显示回来
  tray close --key K [--json] 让这一家对应的应用退出（优雅退出，不关苹果自带的，也不关管家自己）
  tray apply-hidden [--json]  按隐藏名单再藏一遍（不弹授权窗）
  tray allow-ax [--json]      请系统弹出辅助功能授权
                             盘点从右往左排，跟屏幕上看到的样子同序；覆盖层会把图标往左挤走，单独标出。
                             苹果自带的格子可以隐藏、不从这里关（系统偏好显隐键本机已验过会被改回，隐藏走辅助功能）。
                             盘点本身便宜：CGWindowList + 一次 ps，约 82ms。
  history --json [--minutes 30] 采样历史：主窗口折线的数据源（只读）
  actions [--json] [--limit 20] 动作台账：什么时候改过哪个系统项、还原了没有（只读）
  capabilities [--json]  本机能力契约：这是什么系统、哪几组能力编进了这一版、
                             哪几组未做或平台做不到。各端界面按这一份决定摆什么、不摆什么，
                             不许硬编码「本平台才有」的假设；对外口径真源是 docs/能力矩阵.md
  install-agent            把本体装成用户级 LaunchAgent（登录即起）
  uninstall-agent          卸载 LaunchAgent

数据目录：~/Library/Application Support/com.yuhox.steward（config.json、actions.jsonl、samples/）
`)
}

func (c *core) runCore(ctx context.Context) error {
	if isTerminal(os.Stdin) {
		fmt.Fprintln(os.Stderr, "提示：在终端里跑的核心一退出断言就没了；正式使用请 `steward install-agent`。")
	}
	if err := c.d.Startup(ctx); err != nil {
		return err
	}
	s := c.d.Status
	if s.LidRecoveryPending || s.LidRecoveryRolledBack {
		fmt.Fprintln(os.Stderr, cli.Human(s.Lid, recoveryResult(s)))
	}
	c.d.Loop(ctx, tickEvery)
	return nil
}

// recoveryResult 把核心的对账结果搬到 CLI 的出口。
// 常亮那一路不查系统：核心自己就是持有断言的进程，它说有没有就是有没有。
func recoveryResult(s daemon.Status) cli.Result {
	return cli.Result{
		State: s.Lid, Flag: s.Flag, Resets: s.Resets, Until: s.Until,
		Reason: s.Reason, LidClosed: s.LidClosed,
		LidRecoveryRolledBack: s.LidRecoveryRolledBack, LidRecoveryPending: s.LidRecoveryPending,
		KeepAwake: s.KeepAwake, KeepAwakeActive: s.KeepAwakeActive,
	}
}

func (c *core) status(ctx context.Context, args []string) error {
	asJSON := len(args) > 0 && args[0] == "--json"
	st, v := c.svc.Status(ctx)
	cfg, _ := config.Load(c.paths.Config)
	out, err := c.probe.PMSetGAssertions(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "常亮断言读不出：", err)
	}
	mine := sysinfo.HeldBy(sysinfo.Assertions(out), keepawake.ReasonPrefix)
	res := cli.Result{
		State: st, Flag: v.Flag, Resets: v.Resets, Until: v.Until, Reason: v.Reason,
		KeepAwake:   cfg.KeepAwake.WantOn(time.Now()),
		KeepDisplay: cfg.KeepAwake.KeepDisplay,
		Assertions:  mine,
		AgentLoaded: c.mgr.Loaded(ctx),
		MaxMinutes:  int(cfg.Guards.MaxDuration.Minutes()),
		// 这一档由开关的"没有到期时间"决定，界面上不许自己从 until 键缺席去猜。
		LidUnlimited: v.Unlimited,
	}
	if err != nil {
		// 界面上"一条都没有"必须只表示真的一条都没有，读不出得单说。
		res.AssertionsError = err.Error()
	}
	if v.LidClosed != nil {
		res.LidClosed = *v.LidClosed
	}
	res.KeepAwakeActive = len(mine) > 0
	if asJSON {
		s, err := cli.JSON(res)
		if err != nil {
			return err
		}
		fmt.Println(s)
		return nil
	}
	fmt.Println(cli.Human(st, res))
	fmt.Println(cli.HumanKeepAwake(res))
	fmt.Println(agentLine(res.AgentLoaded, c.uid))
	if res.LidClosed {
		fmt.Println("盖子：现在是合着的")
	}
	return nil
}

// agentLine 把"常驻核心到底归谁管"说清楚：规格不允许本体从终端里长命，
// 所以没装代理时"未安装"必须写成一句人话，而不是省略。
func agentLine(loaded bool, uid int) string {
	if loaded {
		return "常驻核心：已由 LaunchAgent 加载（gui/" + strconv.Itoa(uid) + "/com.yuhox.steward）"
	}
	return "常驻核心：LaunchAgent 未加载 —— 执行 `steward install-agent`"
}

func (c *core) lid(ctx context.Context, argv []string) error {
	switch arg(argv, 0) {
	case "on":
		// 0 = 不限时长那一档：不存到期时间，root 半边改守"还有管家活着"那份心跳。
		// 为什么给它一个 0 而不是一个新的开关：界面上那三档本来就是一排时长，
		// "不限"是它们的下一档，不是一件事的第二种说法。
		mins := intFlag(argv, "--minutes", 240)
		if mins < 0 {
			return fmt.Errorf("--minutes 要么正数（定时）要么 0（不限时长），给了 %d", mins)
		}
		var until time.Time
		if mins > 0 {
			until = time.Now().Add(time.Duration(mins) * time.Minute)
		}
		st, err := c.svc.Enable(ctx, until)
		_, v := c.svc.Status(ctx)
		res := c.result(ctx, st, v)
		if !until.IsZero() && v.Until.Before(until) {
			fmt.Println("已按守卫上限收起：请求到 " + until.Format("15:04") + "，本次窗口只到 " +
				v.Until.Format("15:04") + "（上限是硬约束，不是设置项；读不到热压力时更短）")
		}
		fmt.Println(cli.Human(st, res))
		if err != nil {
			if elevate.IsCanceled(err) {
				return errors.New("授权没给，什么都没改")
			}
			return err
		}
		return nil
	case "off":
		if err := c.svc.Disable(ctx); err != nil {
			return err
		}
		fmt.Println("已写取消标记，等 root 半边自己归零……")
		if c.waitFlag(ctx, 0, 15*time.Second) {
			fmt.Println("合盖保护：已还原（系统实测 SleepDisabled=0）")
			return nil
		}
		// 等不到归零说明 root 半边已经不在了。这是唯一允许出现第二次授权的情形：
		// 正常到期还原必须留在第一次授权里（否则人合盖走开就没人点），而这里是故障补救，人在机器前。
		fmt.Println("（15 秒内标志没回到 0：盯梢的那半边不在了，归零需要一次授权）")
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if _, err := elevate.Run(ctx, execx.Real{}, elevate.Script(filepath.Clean(exe), []string{"restore-root"})); err != nil {
			if elevate.IsCanceled(err) {
				return errors.New("授权没给，SleepDisabled 仍为 1：这台机器现在合盖不会睡")
			}
			return err
		}
		if !c.waitFlag(ctx, 0, 20*time.Second) {
			return errors.New("授权给了但回读仍为 1，请手动执行 sudo /usr/bin/pmset -a disablesleep 0")
		}
		fmt.Println("合盖保护：已还原（系统实测 SleepDisabled=0）")
		return nil
	default:
		usage()
		return fmt.Errorf("lid 只认 on/off，给了 %q", arg(argv, 0))
	}
}

// restoreRoot 只在 root 侧做一件事：把标志写回 0。
// 它不读 config、不写登记（root 写出来的那些文件用户改不动），凭据仍然只有回读。
func (c *core) restoreRoot(ctx context.Context) error {
	if os.Getuid() != 0 {
		return fmt.Errorf("restore-root 必须由提权通道拉起（当前 uid=%d）", os.Getuid())
	}
	if err := c.cmd.Set(ctx, 0); err != nil {
		fmt.Fprintln(os.Stderr, "还原命令没跑起来：", err)
	}
	if v := c.read.SleepDisabled(ctx); v != 0 {
		return fmt.Errorf("%w（实测 %d）", lid.ErrRestoreNotConfirmed, v)
	}
	return nil
}

// waitFlag 只认回读，不认任何返回码。
func (c *core) waitFlag(ctx context.Context, want int, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if c.read.SleepDisabled(ctx) == want {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
	}
	return c.read.SleepDisabled(ctx) == want
}

func (c *core) result(ctx context.Context, st lid.State, v lid.View) cli.Result {
	out, _ := c.probe.PMSetGAssertions(ctx)
	mine := sysinfo.HeldBy(sysinfo.Assertions(out), keepawake.ReasonPrefix)
	r := cli.Result{
		State: st, Flag: v.Flag, Resets: v.Resets, Until: v.Until, Reason: v.Reason,
		Assertions: mine, KeepAwakeActive: len(mine) > 0, LidUnlimited: v.Unlimited,
	}
	if v.LidClosed != nil {
		r.LidClosed = *v.LidClosed
	}
	return r
}

func (c *core) keepawakeCmd(ctx context.Context, argv []string) error {
	cfg, _ := config.Load(c.paths.Config)
	switch arg(argv, 0) {
	case "on":
		cfg.KeepAwake.Enabled = true
		cfg.KeepAwake.KeepDisplay = hasFlag(argv, "--display")
	case "off":
		cfg.KeepAwake = config.Switch{}
	case "status", "":
	default:
		usage()
		return fmt.Errorf("keepawake 只认 on/off/status，给了 %q", arg(argv, 0))
	}
	if arg(argv, 0) == "on" || arg(argv, 0) == "off" {
		if err := config.Save(c.paths.Config, cfg); err != nil {
			return err
		}
	}
	res, err := c.keepAwakeResult(ctx, cfg)
	if err != nil {
		return err
	}
	fmt.Println(cli.HumanKeepAwake(res))
	if !res.KeepAwakeActive && res.KeepAwake {
		fmt.Println("（开关已写入，生效要等常驻核心下一次巡检；没装代理就先 `steward install-agent`）")
	}
	return nil
}

func (c *core) keepAwakeResult(ctx context.Context, cfg config.Config) (cli.Result, error) {
	out, err := c.probe.PMSetGAssertions(ctx)
	if err != nil {
		return cli.Result{}, err
	}
	mine := sysinfo.HeldBy(sysinfo.Assertions(out), keepawake.ReasonPrefix)
	return cli.Result{
		KeepAwake: cfg.KeepAwake.WantOn(time.Now()), KeepDisplay: cfg.KeepAwake.KeepDisplay,
		Assertions: mine, KeepAwakeActive: len(mine) > 0,
	}, nil
}

// stats 只读、无副作用、不提权。一次命令 = 采两个点（间隔 --interval，默认 1.5 秒），
// 因为 CPU 与网速都是差值量。界面要连续流走 `stats --watch`，不在界面里自己攒基线。
func (c *core) stats(ctx context.Context, args []string) error {
	sec := floatFlag(args, "--interval", 1.5)
	if sec <= 0 {
		return fmt.Errorf("--interval 得是正数秒，给了 %v", sec)
	}
	col := stats.New(execx.Real{})
	if hasFlag(args, "--watch") {
		every := floatFlag(args, "--every", 1.0)
		if every <= 0 {
			return fmt.Errorf("--every 得是正数秒，给了 %v", every)
		}
		// 进程榜单独一档节奏：球面 1 秒一个点是便宜的 tick/网卡读数，而榜要跑一次
		// `ps -r`（本机实测摊 961 行、0.03 秒）。给 0 就是每个点都重取。
		procsEvery := floatFlag(args, "--procs-every", stats.DefaultProcsEverySec)
		if procsEvery < 0 {
			return fmt.Errorf("--procs-every 得是 0 或正数秒，给了 %v", procsEvery)
		}
		col.ProcsEvery = time.Duration(procsEvery * float64(time.Second))
		return cli.Watch(ctx, col, time.Duration(every*float64(time.Second)), os.Stdout)
	}
	s, err := col.SampleWithin(ctx, time.Duration(sec*float64(time.Second)))
	if err != nil {
		return err
	}
	if hasFlag(args, "--json") {
		j, err := cli.StatsJSON(s)
		if err != nil {
			return err
		}
		fmt.Println(j)
		return nil
	}
	fmt.Println(cli.StatsHuman(s))
	return nil
}

// actions 只读动作台账：什么时候改过哪个系统项、还原了没有。
// "未还原"与否来自记录里的 settled，不来自界面的记忆。
func (c *core) actions(args []string) error {
	limit := intFlag(args, "--limit", 20)
	rs, err := c.store.Recent(limit)
	if err != nil {
		return err
	}
	if !hasFlag(args, "--json") {
		fmt.Println(cli.ActionsHuman(rs, c.store.Path()))
		return nil
	}
	j, err := cli.ActionsJSON(rs, c.store.Path(), time.Now())
	if err != nil {
		return err
	}
	fmt.Print(j)
	return nil
}

// history 只读采样历史。界面自己不许攒基线、也不许直接去 open 那个 jsonl ——
// 文件格式是核心的私产，走出去的唯一通道是这条命令。
func (c *core) history(args []string) error {
	minutes := intFlag(args, "--minutes", 30)
	if minutes <= 0 {
		return fmt.Errorf("--minutes 得是正数，给了 %d", minutes)
	}
	ps, err := c.samples.Recent(time.Now(), time.Duration(minutes)*time.Minute)
	if err != nil {
		return err
	}
	j, err := cli.HistoryJSON(ps, time.Duration(minutes)*time.Minute, time.Now())
	if err != nil {
		return err
	}
	fmt.Print(j)
	return nil
}

func (c *core) installAgent(ctx context.Context) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = filepath.Clean(exe)
	if tmp := filepath.Clean(os.TempDir()); strings.HasPrefix(exe, tmp) {
		return fmt.Errorf("本体在临时目录里（%s），那样装出来的代理一重启就指空气：先把二进制放到稳定路径再安装", exe)
	}
	if err := c.mgr.Install(ctx, exe); err != nil {
		return err
	}
	fmt.Println("已安装并回读确认：" + c.mgr.PlistPath())
	fmt.Println("日志：" + filepath.Join(c.mgr.LogDir(), "agent.log"))
	return nil
}

// lidRoot 是提权那半边的入口，由 elevate 用绝对路径拉起来。
// 它不写 config.json、不写 actions.jsonl —— root 写出来的那些文件用户改不动。
func (c *core) lidRoot(ctx context.Context, argv []string) error {
	fs := flag.NewFlagSet("lid-root", flag.ContinueOnError)
	duration := fs.Duration("duration", 0, "这一次授权愿意持有的时长")
	cancelFile := fs.String("cancel", "", "取消标记文件")
	statusFile := fs.String("status", "", "状态文件")
	lowBattery := fs.Int("low-battery", 20, "低于该电量就还原")
	maxDur := fs.Duration("max", 8*time.Hour, "单次最长持有")
	maxBlind := fs.Duration("max-blind", 2*time.Hour, "读不到热压力时的最长持有")
	unlimited := fs.Bool("unlimited", false, "不限时长：时长闸换成心跳凭据")
	claimFile := fs.String("claim", "", "心跳凭据文件（不限时长必填）")
	claimWindow := fs.Duration("claim-window", lid.DefaultClaimWindow, "多久没心跳就自己归零")
	if err := fs.Parse(argv); err != nil {
		return err
	}
	if *cancelFile == "" || *statusFile == "" {
		return fmt.Errorf("lid-root 参数不全：--cancel/--status 都得给")
	}
	if *unlimited {
		// 不限时长少了凭据文件就是"没有任何东西顶上时长那把闸"：
		// 这一趟会把标志留在 1，而除了这个进程没人能归零 —— 拒绝，别硬跑。
		if *claimFile == "" {
			return fmt.Errorf("lid-root：--unlimited 必须带 --claim，不然没人认领时没法归零")
		}
	} else if *duration <= 0 {
		return fmt.Errorf("lid-root 参数不全：定时档得给正的 --duration（不限时长请带 --unlimited）")
	}
	rc := lid.NewRootChild(lid.RootDeps{
		Cmd: c.cmd, Read: c.read,
		CancelFile: *cancelFile, StatusFile: *statusFile,
		Duration:    *duration,
		Unlimited:   *unlimited,
		ClaimFile:   *claimFile,
		ClaimWindow: *claimWindow,
		Thresholds:  config.Thresholds{LowBatteryPct: *lowBattery, MaxDuration: *maxDur, MaxDurationBlind: *maxBlind},
		Sleep:       2 * time.Second,
	})
	return rc.Run(ctx)
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

func arg(argv []string, i int) string {
	if len(argv) > i {
		return argv[i]
	}
	return ""
}

func hasFlag(argv []string, name string) bool {
	for _, a := range argv {
		if a == name {
			return true
		}
	}
	return false
}

func intFlag(argv []string, name string, def int) int {
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			n, err := strconv.Atoi(argv[i+1])
			if err == nil {
				return n
			}
		}
	}
	return def
}

func floatFlag(argv []string, name string, def float64) float64 {
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			f, err := strconv.ParseFloat(argv[i+1], 64)
			if err == nil {
				return f
			}
		}
	}
	return def
}
