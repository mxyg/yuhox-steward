package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/yuhox/steward/internal/config"
	"github.com/yuhox/steward/internal/elevate"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/keepawake"
	"github.com/yuhox/steward/internal/lid"
	"github.com/yuhox/steward/internal/procs"
	"github.com/yuhox/steward/internal/remote"
	"github.com/yuhox/steward/internal/stats"
	"github.com/yuhox/steward/internal/sysinfo"
)

// sigTerm 是 stop 对 serve 发的信号（Windows 走 Kill，见 remoteStop）。
func sigTerm() syscall.Signal { return syscall.SIGTERM }

// hostnameSafe：读不到主机名就空着，不许编。
func hostnameSafe() string {
	h, _ := os.Hostname()
	return h
}

// fmtSpeed：字节/秒给人看的一行（与 desktop 那一版同口径：MB/s、KB/s）。
func fmtSpeed(bps float64) string {
	switch {
	case bps >= 1<<20:
		return strconv.FormatFloat(bps/(1<<20), 'f', 1, 64) + " MB/s"
	case bps >= 1<<10:
		return strconv.FormatFloat(bps/(1<<10), 'f', 0, 64) + " KB/s"
	default:
		return strconv.Itoa(int(bps)) + " B/s"
	}
}

// 远程助手（M3 远程 K）：把原来长在 Electron 主进程里的 node:http 小服务
// 迁到 Go 核心。口径不变，只搬家 + 补闸：
//   - 局域网优先、零账号；绑哪个地址由 remote.CheckBind 守卫说了算；
//   - 6 位配对码、连错 5 次自动停服（remote.MaxFails）；
//   - 手机只许看状态 + 白名单四个动作，越权在服务端直接拒绝；
//   - 每一次远程动作（含被拒的）落 actions 台账（capability=remote）。
//
// serve 与 stop/status 是两个进程，契约是 run/remote.json 定态文件 + SIGTERM，
// 详见 docs/design/remote-IPC-契约.md。

// remoteStatePath 是 serve 进程对外亮身份的那份定态。
func (c *core) remoteStatePath() string {
	return filepath.Join(c.paths.Run, "remote.json")
}

func (c *core) remoteCmd(ctx context.Context, argv []string) error {
	switch arg(argv, 0) {
	case "serve":
		return c.remoteServe(ctx, argv[1:])
	case "stop":
		return c.remoteStop(ctx)
	case "status":
		return c.remoteStatusCmd(ctx, argv[1:])
	default:
		usage()
		return fmt.Errorf("remote 只认 serve/stop/status，给了 %q", arg(argv, 0))
	}
}

// remoteStatusView 是手机页与 CLI --json 同吃的实时状态形状（契约文档同源）。
// 读不到的那一格显式 null —— null 的意思是"读不到"，绝不当成 0 给人看。
type remoteStatusView struct {
	Host     string   `json:"host"`
	Platform string   `json:"platform"`
	CPU      *float64 `json:"cpu"`
	MemPct   *int     `json:"memPct"`
	Net      string   `json:"net"`
	DiskFree *int     `json:"diskFree"`
	Guard    string   `json:"guard"`
}

// buildRemoteStatus 用现有核心出口拼一份状态：stats 采样 + lid 定态 + 常亮断言 + 磁盘实剩。
// 只读、无副作用 —— 与本地 status 同源，不另造一套口径。
func (c *core) buildRemoteStatus(ctx context.Context) (any, error) {
	v := remoteStatusView{
		Host: hostnameSafe(), Platform: runtime.GOOS,
		Guard: "守护状态读不到",
	}
	if s, err := stats.New(execx.Real{}).SampleWithin(ctx, time.Second); err == nil {
		if s.CPU.Error == "" {
			cpu := math.Round(s.CPU.BusyPct)
			v.CPU = &cpu
		}
		if s.Mem.Error == "" && s.Mem.Total > 0 {
			pct := int(math.Round(float64(s.Mem.Used) / float64(s.Mem.Total) * 100))
			v.MemPct = &pct
		}
		if s.Net.Error == "" {
			v.Net = fmtSpeed(s.Net.RxPerSec) + " ↓"
		}
	}
	home, err := os.UserHomeDir()
	if err == nil {
		if _, free, err := stats.DiskUsage(home); err == nil {
			gb := int(math.Round(float64(free) / (1 << 30)))
			v.DiskFree = &gb
		}
	}
	v.Guard = c.remoteGuard(ctx)
	return v, nil
}

// remoteGuard 现在守着什么：合盖保护 > 常亮 > 没在守护，判词全部来自实测回读。
func (c *core) remoteGuard(ctx context.Context) string {
	st, v := c.svc.Status(ctx)
	if st == lid.StateProtecting || v.Flag > 0 {
		line := "合盖不断网"
		if !v.Until.IsZero() {
			line += "（到 " + v.Until.Format("01-02 15:04") + "）"
		}
		return line
	}
	out, err := c.probe.PMSetGAssertions(ctx)
	if err == nil && len(sysinfo.HeldBy(sysinfo.Assertions(out), keepawake.ReasonPrefix)) > 0 {
		return "屏幕常亮"
	}
	return "没在守护"
}

func (c *core) remoteServe(ctx context.Context, argv []string) error {
	port := intFlag(argv, "--port", 0)
	if port < 0 || port > 65535 {
		return fmt.Errorf("--port 要是 0（自动挑）或 1-65535，给了 %d", port)
	}
	addr, err := remote.PickLANAddr()
	if err != nil {
		fmt.Fprintln(os.Stderr, "网卡读不出，退到本机回环：", err)
	}
	s, err := remote.New(remote.Deps{
		Store:  c.store,
		Status: c.buildRemoteStatus,
		Action: c.remoteAction,
		// 服务真停（连错停服/收尾）就摘定态：定态还亮着「在跑」，status 就会说谎。
		OnStop: func() { remote.RemoveState(c.remoteStatePath()) },
	})
	if err != nil {
		return err
	}
	if err := s.Start(addr, port); err != nil {
		return err
	}
	st := s.State()
	if err := remote.SaveState(c.remoteStatePath(), remote.StateFile{
		PID: os.Getpid(), Port: st.Port, Addr: st.Addr, Code: st.Code, StartedAt: st.StartedAt,
	}); err != nil {
		s.Stop()
		return fmt.Errorf("定态写不出去（stop/status 就找不到这一趟服务了）：%w", err)
	}
	// 定态写成功后任何退出路径都要摘干净：进程收摊了，磁盘上不许留「在跑」的旧账。
	defer remote.RemoveState(c.remoteStatePath())
	fmt.Printf("远程助手已在 %s:%d 起来，配对码 %s\n", st.Addr, st.Port, st.Code)
	addrs := remote.LANAddrs()
	for _, a := range addrs {
		fmt.Printf("  手机连 http://%s:%d （同一 Wi-Fi/局域网）\n", a, st.Port)
	}
	if len(addrs) == 0 {
		fmt.Println("  （没找到局域网地址：现在只有本机回环可达，手机连不上这一趟）")
	}
	fmt.Println("停止：Ctrl-C，或另开终端执行 steward remote stop")

	<-ctx.Done() // SIGTERM（remote stop 发的那个）或 Ctrl-C
	s.Stop()
	remote.RemoveState(c.remoteStatePath())
	fmt.Println("远程助手已停")
	return nil
}

func (c *core) remoteStop(ctx context.Context) error {
	st, err := remote.LoadState(c.remoteStatePath())
	if err != nil {
		return errors.New("远程助手没在跑（没有在读的定态文件）")
	}
	if !remote.ProcessAlive(st.PID) {
		remote.RemoveState(c.remoteStatePath())
		return fmt.Errorf("定态里的进程（pid %d）已经不在了，残留定态已清掉", st.PID)
	}
	p, err := os.FindProcess(st.PID)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// Windows 的 Signal 只认 Kill：stop 就是直接收掉这一趟 serve。
		err = p.Kill()
	} else {
		err = p.Signal(sigTerm())
	}
	if err != nil {
		return fmt.Errorf("停止信号没送出去（pid %d）：%w", st.PID, err)
	}
	// serve 收到信号会自己摘定态；等一小会儿，等不到就说明来收尾（下次 status 会自清）。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := remote.LoadState(c.remoteStatePath()); err != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
	fmt.Printf("已通知 pid %d 收摊（端口 %d）\n", st.PID, st.Port)
	return nil
}

func (c *core) remoteStatusCmd(ctx context.Context, argv []string) error {
	type view struct {
		Running bool              `json:"running"`
		State   *remote.StateFile `json:"state,omitempty"`
		Reason  string            `json:"reason,omitempty"`
		Addrs   []string          `json:"addrs"`
		URL     string            `json:"url,omitempty"`
	}
	v := view{Addrs: remote.LANAddrs()}
	st, err := remote.LoadState(c.remoteStatePath())
	switch {
	case err == nil && !remote.ProcessAlive(st.PID):
		v.Reason = "定态还在但进程已不在（上次没来得及收尾；stop 会自动清）"
	case err != nil:
		v.Reason = "没在跑：" + err.Error()
	case remote.PortRefused(st.Addr, st.Port):
		// 进程活着但监听端口已不接客：以实况为准，定态作废（连错 5 次自动停服
		// 就是这个形状——服务真停了，status 不许照旧定态报「在跑」）。
		remote.RemoveState(c.remoteStatePath())
		v.Reason = "定态还在但监听端口已不接客（服务已被停掉，如配对码连错自动停服）；残留定态已清掉"
	default:
		v.Running = true
		v.State = &st
		v.URL = fmt.Sprintf("http://%s:%d", st.Addr, st.Port)
	}
	if hasFlag(argv, "--json") {
		return outJSON(v)
	}
	if !v.Running {
		fmt.Println("远程助手：没在跑")
		if v.Reason != "" {
			fmt.Println("  " + v.Reason)
		}
		return nil
	}
	fmt.Printf("远程助手：在跑  pid=%d  配对码=%s\n", st.PID, st.Code)
	fmt.Printf("  监听 http://%s:%d\n", st.Addr, st.Port)
	for _, a := range v.Addrs {
		fmt.Printf("  局域网地址 http://%s:%d\n", a, st.Port)
	}
	return nil
}

// remoteAction 是白名单动作的执行层（接线方）：四个动作全部复用本地已有核心能力，
// 远程模块不新造动作 —— 一键加速就是本地那把、合盖/常亮/撤销就是 lid/keepawake 那两把。
// 越权请求到不了这里：remote.Guard 在服务端已经拦下。
func (c *core) remoteAction(ctx context.Context, name string) (string, error) {
	switch name {
	case "boost":
		return c.remoteBoost(ctx)
	case "lid-on":
		return c.remoteLidOn(ctx)
	case "keep-on":
		return c.remoteKeepOn(ctx)
	case "all-off":
		return c.remoteAllOff(ctx)
	default:
		return "", fmt.Errorf("白名单执行层收到了不该收到的名字 %q（这是守卫的锅，不是手机的）", name)
	}
}

// remoteLidOn：合盖不断网 4 小时。走到期还原这一段与本地 `lid on` 同一条路。
func (c *core) remoteLidOn(ctx context.Context) (string, error) {
	until := time.Now().Add(240 * time.Minute)
	_, err := c.svc.Enable(ctx, until)
	if err != nil {
		if elevate.IsCanceled(err) {
			return "授权没给，什么都没改", err
		}
		return "", err
	}
	return "已挂机 4 小时，到点自动还原", nil
}

// remoteKeepOn：屏幕常亮。配置意图与系统断言两头都落：断言让它立刻生效，
// 配置让常驻核心（在跑的话）接手续持 —— 与本地 `keepawake on` 同一口径。
func (c *core) remoteKeepOn(ctx context.Context) (string, error) {
	cfg, _ := config.Load(c.paths.Config)
	cfg.KeepAwake = config.Switch{Enabled: true}
	if err := config.Save(c.paths.Config, cfg); err != nil {
		return "", err
	}
	if err := c.hold.Hold(keepawake.ModeSystemIdle); err != nil {
		return "开关已写入，常亮断言没挂上（没有常驻核心时它不会自己亮）：" + err.Error(), err
	}
	return "屏幕已保持常亮", nil
}

// remoteAllOff：把远程能开的那些全撤。合盖走取消标记（root 半边归零），
// 常亮撤断言并清配置意图 —— 都与本地 `lid off`/`keepawake off` 同一条路。
func (c *core) remoteAllOff(ctx context.Context) (string, error) {
	var lines []string
	if err := c.svc.Disable(ctx); err != nil {
		lines = append(lines, "合盖保护没撤成："+err.Error())
	} else {
		lines = append(lines, "合盖保护已请求还原")
	}
	cfg, _ := config.Load(c.paths.Config)
	cfg.KeepAwake = config.Switch{}
	if err := config.Save(c.paths.Config, cfg); err != nil {
		lines = append(lines, "常亮配置没撤成："+err.Error())
	}
	if err := c.hold.Release(); err != nil {
		lines = append(lines, "常亮没撤成："+err.Error())
	} else {
		lines = append(lines, "常亮已撤")
	}
	return joinLines(lines), nil
}

// remoteBoost：一键加速。这是 desktop main.js 里 runBoost 的核心侧复刻：
// 只动核心判过「已登记、可回收」的残留进程，优雅退出，一次最多 12 个；
// 释放量只报动手前后两次实扫的差值，复查读不到就不报释放量（能力矩阵红线 1）。
// 每个 pid 的处置由 procs.Dispose 走自己的台账红线（先落盘再发信号）。
func (c *core) remoteBoost(ctx context.Context) (string, error) {
	r := execx.Real{}
	snap, err := procs.Scan(ctx, r)
	if err != nil {
		return "", fmt.Errorf("读不到进程表，没动手：%w", err)
	}
	reg, rerr := procs.OpenRegistry(c.paths.Procs)
	if rerr != nil {
		reg = nil
	}
	var targets []procs.Residual
	for _, x := range procs.DetectResiduals(snap, reg) {
		if x.Reclaimable && x.Pid > 1 {
			targets = append(targets, x)
		}
	}
	if len(targets) == 0 {
		return "没有可回收的残留进程，没什么需要加速的", nil
	}
	before := map[int]uint64{}
	for _, x := range targets {
		before[x.Pid] = procRss(snap, x.Pid)
	}
	const batchMax = 12
	batch := targets
	skipped := 0
	if len(batch) > batchMax {
		skipped = len(batch) - batchMax
		batch = batch[:batchMax]
	}
	killed := 0
	var failed []string
	for _, x := range batch {
		oc := procs.Dispose(ctx, r, reg, c.store, x.Pid, "grace")
		if oc.Error != "" {
			failed = append(failed, fmt.Sprintf("%s：%s", procName(snap, x.Pid), oc.Error))
			continue
		}
		killed++ // Gone（退了）或发出信号且回读通过，都算这一轮收掉的
	}
	// 实测差值：动手后再实扫一遍进程表，按前后两次实测对账。
	freedKB := -1
	if after, aerr := procs.Scan(ctx, r); aerr == nil {
		total := uint64(0)
		for _, x := range batch {
			b := before[x.Pid]
			if a := procRss(after, x.Pid); a > 0 {
				if b > a {
					total += b - a
				}
			} else {
				total += b // 复查里这个 pid 已经不在了：退出属实，按动手前的实测值计
			}
		}
		freedKB = int(total / 1024)
	}
	line := ""
	switch {
	case killed > 0 && freedKB >= 0:
		line = fmt.Sprintf("让 %d 个残留进程优雅退出，前后两次实扫差值 %d MB 常驻内存", killed, freedKB)
	case killed > 0:
		line = fmt.Sprintf("让 %d 个残留进程优雅退出（退完后的复查没读到，这趟不报释放量）", killed)
	default:
		line = "一个都没退成，可能都在忙或受系统保护"
	}
	if skipped > 0 {
		line += fmt.Sprintf("；另有 %d 个这轮没收（一次最多 %d 个，重按一次继续收）", skipped, batchMax)
	}
	if len(failed) > 0 {
		line += "；没退成的：" + joinLines(failed)
	}
	return line, nil
}

func procRss(snap procs.Snapshot, pid int) uint64 {
	for _, p := range snap.Procs {
		if p.Pid == pid {
			return p.RssKB
		}
	}
	return 0
}

func procName(snap procs.Snapshot, pid int) string {
	for _, p := range snap.Procs {
		if p.Pid == pid && p.Comm != "" {
			return p.Comm
		}
	}
	return strconv.Itoa(pid)
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "；"
		}
		out += l
	}
	return out
}
