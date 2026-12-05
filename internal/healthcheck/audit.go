package healthcheck

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/procs"
	"github.com/yuhox/steward/internal/stats"
)

// 体检这一趟只跑**便宜**的判据：每条规则各自去问一条命令，整趟两三秒。
//
// 为什么不顺手把 C 组的磁盘编目、D 组的应用重复也判进来：那两路在本机实测
// 62 秒与 15 秒，体检按钮一按就转一分钟，用户会以为程序挂了；更麻烦的是
// 界面将来若把体检做成周期刷新，等于让守护进程持续替一次全树扫描付钱
// （与 B/C/D 那一批同一口径：贵的读只在人主动要时跑）。
// 这句话必须印在报告里，不能只写在我们心里 —— Scope 就是它。
const Scope = "这一趟只跑便宜的判据（内存、交换、磁盘余量、常驻启动项、残留、热告警、泄漏趋势、高负载归因）；" +
	"磁盘垃圾编目（本机实测 62 秒）与应用重复（15 秒）不在这一趟，去 C 组、D 组各按一次"

// Deps 是一趟体检要的外部依赖。全部允许为空：少一个依赖只让少一条规则出声，
// 不许把整页塌成"体检失败"。
type Deps struct {
	Home string
	UID  int
	// Reg 是 B 组那本进程台账。nil = 台账这一路直接按读不到处理。
	Reg *procs.Registry
	// Samples 是常驻服务写的采样历史。nil = 没有历史（这台机器没装服务）。
	Samples *stats.SampleStore
	// Window 是采样历史往回看多久，不给按 24 小时。
	Window time.Duration
	// Now 只为测试存在；跑一趟要看的是真实时间。
	Now func() time.Time
}

// statsWindow 与 `steward stats` 默认窗口一致：体检里的磁盘与交换就取自这一趟，
// 两处用不同窗口的话，同一个数在两个页面上会对不上，而没人能解释为什么。
const statsWindow = 1500 * time.Millisecond

// Audit 跑一趟体检：先按便宜的顺序把依据读回来，再逐条判。
//
// 返回值不带 error —— 每一路读不到都已经落成那条规则的 unread，
// 再包一层 error 只会让 CLI 把整份报告扔了，而"六条读不到、一条要紧"
// 恰恰是最需要被看见的那种结果。
func Audit(ctx context.Context, r execx.Runner, d Deps) Report {
	start := time.Now()
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Window <= 0 {
		d.Window = 24 * time.Hour
	}
	items := make([]Item, 0, 8)
	errs := make([]string, 0, 2)

	st, stErr := stats.New(r).SampleWithin(ctx, statsWindow)
	stErrText := errText(stErr)
	if stErr != nil {
		errs = append(errs, "实采那一趟（vm_stat / sysctl / statfs）没成："+stErr.Error())
	}

	pct, _, merr := procs.MemoryPressure(ctx, r)
	items = append(items, MemoryRule(pct, errText(merr)))
	items = append(items, SwapRule(st.Swap.Total, st.Swap.Used, firstNonEmpty(stErrText, st.Swap.Error)))
	items = append(items, DiskRule(st.Disk.Total, st.Disk.Free, firstNonEmpty(stErrText, st.Disk.Error)))

	boot, berr := bootitem.Scan(ctx, r, d.Home, d.UID)
	if berr != nil {
		errs = append(errs, "启动项这一趟没成："+berr.Error())
	}
	// Unread 与 Errors 一起当"缺口"交给规则：bootitem 自己把"这一路没读全"
	// 分成两类记，但对体检来说都是同一种东西——数出来的那条数不全。
	gaps := append(append([]string{}, boot.Unread...), boot.Errors...)
	items = append(items, BootRule(boot.Items, gaps, errText(berr)))

	regN, resN, regErr := residualEvidence(ctx, r, d.Reg)
	items = append(items, ResidualRule(regN, resN, regErr))

	therm, thermErr := pmsetTherm(ctx, r)
	items = append(items, ThermalRule(therm, thermErr))

	hist, histErr := leakEvidence(d)
	items = append(items, LeakRule(hist, histErr))

	agg, aggErr := loadEvidence(d)
	items = append(items, HighLoadRule(agg, aggErr))

	return Report{
		GeneratedAt: d.Now().Format(time.RFC3339),
		TookMs:      time.Since(start).Milliseconds(),
		Items:       items,
		Total:       len(items),
		Errors:      errs,
		Line:        LineOf(items),
		Scope:       Scope,
	}
}

// residualEvidence 把"台账里标过几个、现在还在几个"这两个数读回来。
//
// 三个下场必须分开：进程表读不到（整条 unread）、台账读不到（同样 unread，
// 但 B 组那页还能报孤儿）、台账是空的（unread，因为这一条压根看不见东西）。
// 只有"标过 N 条、还在 M 条"才是判过了。
func residualEvidence(ctx context.Context, r execx.Runner, reg *procs.Registry) (int, int, string) {
	snap, err := procs.Scan(ctx, r)
	if err != nil {
		return 0, 0, "进程表这一路读不到：" + err.Error()
	}
	if reg == nil {
		return 0, 0, "进程台账打不开（B 组那一页这时只能报孤儿，报不了我们标过的残留）"
	}
	entries, err := reg.Registered()
	if err != nil {
		return 0, 0, "台账读不出：" + err.Error()
	}
	mine := 0
	for _, x := range procs.DetectResiduals(snap, reg) {
		if x.State == "registered" {
			mine++
		}
	}
	return len(entries), mine, ""
}

// pmsetTherm 只拿原始输出，判定留在 ThermalRule 里（sysinfo.Thermal 那一遍）。
// 空输出与"命令挂了"不是一回事，所以这里把 stderr 一起带出去给规则看形状。
func pmsetTherm(ctx context.Context, r execx.Runner) (string, string) {
	out, stderr, err := r.Run(ctx, "pmset", "-g", "therm")
	if err != nil && strings.TrimSpace(out) == "" {
		msg := err.Error()
		if s := strings.TrimSpace(stderr); s != "" {
			msg += "；stderr：" + s
		}
		return "", msg
	}
	return out, ""
}

func leakEvidence(d Deps) ([]stats.Stats, string) {
	if d.Samples == nil {
		return nil, "这台机器上还没有采样历史目录（没装常驻服务就没有历史）"
	}
	hist, err := d.Samples.Recent(d.Now(), d.Window)
	if err != nil {
		return nil, fmt.Sprintf("%s 里的历史读不出：%v", d.Samples.Dir, err)
	}
	return hist, ""
}

// loadEvidence 把高负载归因要的窗口聚合读回来。窗口与泄漏趋势不共用 Deps.Window：
// 高负载看的是 3 小时（highLoadWindow），写成参数会在将来被当成可调项动歪。
func loadEvidence(d Deps) (*stats.WindowLoad, string) {
	if d.Samples == nil {
		return nil, "这台机器上还没有采样历史目录（没装常驻服务就没有历史）"
	}
	agg, err := stats.LoadWindow(d.Samples, d.Now(), highLoadWindow)
	if err != nil {
		return nil, fmt.Sprintf("%s 里的历史读不出：%v", d.Samples.Dir, err)
	}
	return agg, ""
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
