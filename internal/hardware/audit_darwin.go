//go:build darwin

package hardware

// 这一半只负责"跑命令 + 把解析结果落成 Fact/Errors"，判定逻辑全在 parse*.go 里。
// 三条铁律从这里往下贯穿：
//  1. 命令一律绝对路径（root 半边 PATH 里只有 /bin:/sbin:/usr/bin:/usr/sbin，沿 sysinfo 的口径）；
//  2. 退出码不作证据——本机 pmset/powermetrics 办砸了照样有输出或有码，
//     一切以"输出里有没有我们认的那一行"为准；
//  3. 任何一块塌了都只塌自己：五块各自取数、各自落读不到，绝不 return error 把整份报告带走。

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

const (
	cmdSysctl       = "/usr/sbin/sysctl"
	cmdSwVers       = "/usr/bin/sw_vers"
	cmdUptime       = "/usr/bin/uptime"
	cmdSh           = "/bin/sh"
	cmdAwk          = "/usr/bin/awk"
	cmdProfiler     = "/usr/sbin/system_profiler"
	cmdDiskutil     = "/usr/sbin/diskutil"
	cmdPowerMetrics = "/usr/bin/powermetrics"
	cmdLogShow      = "/usr/bin/log"

	// pmset / ioreg 的绝对路径沿用 sysinfo 的常量：一个事实只在一个地方定义一份。
	cmdPmset = sysinfo.Pmset
	cmdIOReg = sysinfo.Ioreg
)

// sysctlKeys 全部点名。`sysctl -a` 在本机是几十万行量级，一次就能把 JSON 撑爆，绝对不调。
var sysctlKeys = []string{
	"hw.model", "machdep.cpu.brand_string", "hw.memsize",
	"hw.ncpu", "hw.logicalcpu", "hw.physicalcpu", "hw.optional.arm64",
	"vm.swapusage",
}

// profilerTypes 一次调用问全七个类型：system_profiler 每起一次都要重建硬件仓库，
// 拆成七次就是七倍开销（本机实测合并一次 0.2~0.4 秒）。
var profilerTypes = []string{
	"SPHardwareDataType", "SPPowerDataType", "SPStorageDataType",
	"SPUSBDataType", "SPThunderboltDataType", "SPBluetoothDataType", "SPDisplaysDataType",
}

const (
	// WakeTailLines 是唤醒历史留在报告里的事件条数：客户问"昨晚为什么醒了"，
	// 40 条足够覆盖一整个晚上的暗醒；再多只是把 JSON 变大。
	WakeTailLines = 40
	// DiskMax 是逐块细看的盘数上限（含两个挂载点）。真实机器上不会超；
	// 超了就是接了一串硬盘盒——那种情况必须说"只看了前 N 块"，不能默默少。
	DiskMax = 6

	logShowBudget     = 5 * time.Second // 本机实测这条 8 秒还没跑完：给预算而不是干等
	powerMetricBudget = 4 * time.Second // 非 root 时它瞬间就拒，给预算是防它在别的机器上卡住
	// pmsetLogBudget 原来写 40 秒，那是照着"本机 10~11 秒"留的余量。2026-09-28 这台机器满载
	// 实测 39.9 秒（396,610 行 / 96MB），整份 hw 报告因此跑到 57 秒——界面等不起。
	// 12 秒是这么定的：空闲的机器（10~11 秒）仍然跑得完；满载的机器在 12 秒处断，
	// 唤醒历史那一格落"读不到（这一路没跑完）"，其余十六格照常出。
	pmsetLogBudget = 12 * time.Second

	// uiBudget 是产品侧那条线：I 页一次取数不许超过它。真机活测钉的是同一个常量，
	// 各来源预算之和也必须装进它——一个事实只写一处。
	uiBudget = 25 * time.Second
)

// Audit 跑一次能力矩阵 I 组「硬件与外设」的只读审计。
//
// home 只用于说明审计范围：本能力全部走系统级来源（sysctl / pmset / diskutil / system_profiler），
// 家目录有没有传都不影响读数，但"用户级设置这一趟没查"这句话必须留在 Errors 里——
// 不能让界面把一份系统级报告说成"这台机器所有角落都看过了"。
//
// 返回的 error 只在"根本没能力去读"（runner 为 nil / 上下文已取消）时非空；
// 单个来源失败是数据，它已经在 Fact.Note 与 Report.Errors 里。
func Audit(ctx context.Context, r execx.Runner, home string) (Report, error) {
	start := time.Now()
	rep := Report{}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器：这一趟硬件审计一路都没跑，五块内容全是空的")
	}
	if err := ctx.Err(); err != nil {
		return rep, fmt.Errorf("上下文已经取消（%v）：这一趟一路都没跑，这份空报告不该拿去显示", err)
	}
	a := &audit{r: r, rep: &rep}
	if strings.TrimSpace(home) == "" {
		rep.Errors = append(rep.Errors, "家目录没传进来：系统级来源照常读，用户级电源/外设偏好这一趟没查")
	}

	// 唤醒历史那一仗单独开一路：它是这份报告里最慢的来源（`pmset -g log` 满载实测 39.9 秒，
	// 这里只给它 12 秒），串行排在后面时整份报告要 57 秒，界面等不起。
	// 两块各自攒事实与错误，最后按固定顺序合并——输出必须和串行时一字不差，
	// 那条"连跑两遍报告一模一样"的判据钉的就是这个合并顺序。
	wk := &audit{r: r, rep: &Report{}}
	wakesDone := make(chan struct{})
	go func() {
		defer close(wakesDone)
		wk.wakes(ctx)
	}()

	a.fetchProfiler(ctx) // 一次调用，后面三块都从这份里取段
	a.system(ctx)
	a.power(ctx)
	a.disks(ctx)
	<-wakesDone
	rep.Wakes = wk.rep.Wakes
	rep.Errors = append(rep.Errors, wk.rep.Errors...)
	a.peripherals()

	rep.Line = lineOf(rep)
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

type audit struct {
	r       execx.Runner
	rep     *Report
	prof    map[string]string // system_profiler 合并输出按根段切开的那份
	profCmd string
	profErr string
}

// out 跑一条命令把 stdout 交回去。stdout 空且命令报错时才记一条 Errors——
// 这里刻意不拿退出码当成功与否的判据，有货照旧交给解析器判。
func (a *audit) out(ctx context.Context, tag, name string, args ...string) string {
	stdout, stderr, err := a.r.Run(ctx, name, args...)
	if err != nil && strings.TrimSpace(stdout) == "" {
		why := firstLine(stderr)
		if why == "" {
			why = err.Error()
		}
		a.rep.Errors = append(a.rep.Errors, fmt.Sprintf("%s（%s %s）没跑成：%s",
			tag, name, strings.Join(args, " "), why))
	}
	return stdout
}

// fetchProfiler 一次问全七个类型并切段。失败时 prof 为 nil，后面各块自己落读不到。
func (a *audit) fetchProfiler(ctx context.Context) {
	a.profCmd = cmdProfiler + " " + strings.Join(profilerTypes, " ")
	stdout, stderr, err := a.r.Run(ctx, cmdProfiler, profilerTypes...)
	if strings.TrimSpace(stdout) == "" {
		a.profErr = "system_profiler 没有输出"
		switch {
		case err != nil && firstLine(stderr) != "":
			a.profErr += fmt.Sprintf("（%v / %s）", err, firstLine(stderr))
		case err != nil:
			a.profErr += fmt.Sprintf("（%v）", err)
		}
		a.rep.Errors = append(a.rep.Errors, a.profErr+
			"——机型概况、电池健康、卷与 SMART、外设四段全按读不到处理")
		return
	}
	secs, serr := SplitProfilerSections(stdout)
	if serr != nil {
		a.profErr = serr.Error()
		a.rep.Errors = append(a.rep.Errors, "system_profiler 有输出但切不出根段："+serr.Error())
		return
	}
	a.prof = secs
}

// section 取一个 profiler 段。第二个返回值是"这段为什么没有"的说明（空串=这段有）。
func (a *audit) section(name string) (string, string) {
	if a.profErr != "" {
		return "", a.profErr
	}
	s := a.prof[name]
	if strings.TrimSpace(s) == "" {
		return "", "system_profiler 的 " + name + " 段是空的（这一趟它没给出这一段）"
	}
	return s, ""
}

func (a *audit) profSrc() string {
	if a.profCmd != "" {
		return a.profCmd
	}
	return sourceProfiler
}

// ---------------------------------------------------------------- 1 机器身份与硬件概况

func (a *audit) system(ctx context.Context) {
	add := func(f Fact) { a.rep.System = append(a.rep.System, f) }

	srcSysctl := cmdSysctl + " " + strings.Join(sysctlKeys, " ")
	vals := ParseSysctl(a.out(ctx, "硬件键位读取", cmdSysctl, sysctlKeys...))

	// 每个键各自判定：少哪个键就只把那一格标成读不到，其余照常报。
	for _, k := range []struct{ oid, key, label string }{
		{"hw.model", "system.model_id", "机型标识"},
		{"machdep.cpu.brand_string", "system.chip", "芯片"},
	} {
		v, ok := vals[k.oid]
		if !ok {
			add(unread(k.key, k.label, srcSysctl,
				fmt.Sprintf("sysctl 没给出 %s 这个键（这台机器/这版系统不认它）", k.oid)))
			continue
		}
		add(measuredFact(k.key, k.label, v, srcSysctl))
	}

	if v, ok := vals["hw.memsize"]; ok {
		if h, err := MemSizeHuman(v); err != nil {
			add(unread("system.mem", "内存容量", srcSysctl, err.Error()))
		} else {
			add(measuredFact("system.mem", "内存容量", h, srcSysctl))
		}
	} else {
		add(unread("system.mem", "内存容量", srcSysctl, "sysctl 没给出 hw.memsize"))
	}

	switch {
	case vals["hw.physicalcpu"] != "" && vals["hw.logicalcpu"] != "":
		add(measuredFact("system.cores", "核心数",
			fmt.Sprintf("%s 物理核 / %s 逻辑核", vals["hw.physicalcpu"], vals["hw.logicalcpu"]), srcSysctl))
	case vals["hw.ncpu"] != "":
		add(measuredFact("system.cores", "核心数", vals["hw.ncpu"]+" 核（sysctl 的 hw.ncpu）", srcSysctl))
	default:
		add(unread("system.cores", "核心数", srcSysctl,
			"sysctl 的 hw.physicalcpu / hw.logicalcpu / hw.ncpu 三个键都没给"))
	}

	if v, ok := vals["hw.optional.arm64"]; ok {
		arch := "Apple Silicon（arm64）"
		if v != "1" {
			arch = "不是 Apple Silicon 的原生形状（hw.optional.arm64=" + v + "）"
		}
		add(measuredFact("system.arch", "架构", arch, srcSysctl))
	} else {
		add(unread("system.arch", "架构", srcSysctl, "sysctl 没给出 hw.optional.arm64"))
	}

	if v, ok := vals["vm.swapusage"]; ok {
		if t, err := ParseSwapUsage(v); err != nil {
			add(unread("system.swap", "虚拟内存（swap）", srcSysctl, err.Error()))
		} else {
			add(measuredFact("system.swap", "虚拟内存（swap）", t, srcSysctl))
		}
	} else {
		add(unread("system.swap", "虚拟内存（swap）", srcSysctl, "sysctl 没给出 vm.swapusage"))
	}

	prod, ver, build, serr := ParseSwVers(a.out(ctx, "系统版本读取", cmdSwVers))
	if prod != "" {
		add(measuredFact("system.os", "系统", prod+" "+ver, cmdSwVers))
	} else {
		add(unread("system.os", "系统", cmdSwVers, missOf(serr, "sw_vers 没给出 ProductName")))
	}
	if build != "" {
		add(measuredFact("system.build", "系统构建号", build, cmdSwVers))
	} else {
		add(unread("system.build", "系统构建号", cmdSwVers, missOf(serr, "sw_vers 没给出 BuildVersion")))
	}

	up, load, uerr := ParseUptime(a.out(ctx, "运行时长读取", cmdUptime))
	if up != "" {
		add(measuredFact("system.uptime", "已连续运行", up, cmdUptime))
	} else {
		add(unread("system.uptime", "已连续运行", cmdUptime, missOf(uerr, "uptime 那一行里没认出运行时长")))
	}
	if load != "" {
		add(measuredFact("system.load", "负载（1/5/15 分钟）", load, cmdUptime))
	} else {
		add(unread("system.load", "负载（1/5/15 分钟）", cmdUptime, missOf(uerr, "uptime 那一行里没认出负载")))
	}

	hwSec, _ := a.section("Hardware")
	hw, hwErr := ParseHardwareData(hwSec)
	if hwErr != nil {
		a.rep.Errors = append(a.rep.Errors, "SPHardwareDataType 这一路读不到："+hwErr.Error())
	}
	for _, k := range []struct{ field, key, label string }{
		{"Model Name", "system.model_name", "机型名称"},
		{"Model Number", "system.model_number", "型号编号"},
		{"Total Number of Cores", "system.cores_detail", "核心构成（苹果口径）"},
		{"Memory", "system.mem_profiler", "内存容量（苹果口径）"},
		{"System Firmware Version", "system.firmware", "系统固件版本"},
	} {
		v, ok := hw[k.field]
		if !ok || strings.TrimSpace(v) == "" {
			add(unread(k.key, k.label, a.profSrc(), missOf(hwErr, "SPHardwareDataType 里没有 "+k.field+" 这一行")))
			continue
		}
		add(measuredFact(k.key, k.label, v, a.profSrc()))
	}

	// 序列号：system_profiler 是首选来源，但它随时可能被隐私限制（TCC）挡下来，
	// 所以再留 ioreg 这条第二来源。两条都没有才说读不到，并点名 TCC 这个最可能的原因。
	var serial, ssrc string
	whys := make([]string, 0, 2)
	if v, ok := hw["Serial Number (system)"]; ok && strings.TrimSpace(v) != "" {
		serial, ssrc = strings.TrimSpace(v), a.profSrc()
	} else {
		whys = append(whys, missOf(hwErr, "SPHardwareDataType 没给出 Serial Number (system)"))
		ir := a.out(ctx, "序列号第二来源", cmdIOReg, "-rd1", "-c", "IOPlatformExpertDevice")
		if got, err := ParseIOPlatformSerial(ir); err == nil {
			serial = got
			ssrc = cmdIOReg + " -rd1 -c IOPlatformExpertDevice"
		} else {
			whys = append(whys, "第二来源 ioreg 也没有："+err.Error())
		}
	}
	if serial != "" {
		add(measuredFact("system.serial", "序列号", serial, ssrc))
	} else {
		add(unread("system.serial", "序列号", a.profSrc()+" / "+cmdIOReg,
			strings.Join(whys, "；")+"——这台机器开了隐私限制（TCC）时序列号本来就不给普通进程读"))
	}
}

func missOf(err error, fallback string) string {
	if err != nil {
		return err.Error()
	}
	return fallback
}

// ---------------------------------------------------------------- 2 电池健康与充电

func (a *audit) power(ctx context.Context) {
	add := func(f Fact) { a.rep.Power = append(a.rep.Power, f) }
	srcBatt := cmdPmset + " -g batt"

	pct, state, left, onAC, err := ParsePmsetBatt(a.out(ctx, "电量读取", cmdPmset, "-g", "batt"))
	source := "电池"
	if onAC {
		source = "适配器（AC）"
	}
	switch {
	case err != nil:
		add(unread("power.source", "供电来源", srcBatt, err.Error()))
		add(unread("power.percent", "电量", srcBatt, err.Error()))
		add(unread("power.state", "充电状态", srcBatt, err.Error()))
	case state == BatteryStateNone:
		// 桌面机（Mac mini / Studio）常态：这是判定出来的"没有电池"，和"读不到"是两句话。
		add(measuredFact("power.source", "供电来源", source, srcBatt))
		add(measuredFact("power.battery", "电池", "这台没有电池（pmset -g batt 里根本没有电池那一行）", srcBatt))
		add(measuredFact("power.percent", "电量", "不适用（无电池）", srcBatt))
	default:
		add(measuredFact("power.source", "供电来源", source, srcBatt))
		add(measuredFact("power.percent", "电量", fmt.Sprintf("%d%%", pct), srcBatt))
		add(measuredFact("power.state", "充电状态", state, srcBatt))
		add(measuredFact("power.timeleft", "剩余时间", left, srcBatt))
	}

	powerSec, powerWhy := a.section("Power")
	srcPower := a.profSrc() + " 的 SPPowerDataType 段"
	cycles, cond, maxPct, measured, perr := ParsePowerData(powerSec)
	why := func() string {
		if powerWhy != "" {
			return powerWhy
		}
		if perr != nil {
			return perr.Error()
		}
		return "来源没给出这一项"
	}
	switch {
	case measured:
		add(measuredFact("power.cycles", "循环次数", strconv.Itoa(cycles), srcPower))
		add(measuredFact("power.condition", "电池状况（苹果判定）", cond, srcPower))
		add(measuredFact("power.maxcap", "最大容量（健康度）", fmt.Sprintf("%d%%", maxPct), srcPower).
			withNote("这是相对出厂容量的百分比，也就是客户问的「电池健康还剩多少」"))
	case errors.Is(perr, ErrNoBattery):
		add(measuredFact("power.health", "电池健康", "不适用（这台没有电池）", srcPower))
	case perr != nil:
		// 三件套只读到一部分：读到的照说、缺的点名，绝不为了凑齐把缺的补 0。
		if cycles >= 0 {
			add(measuredFact("power.cycles", "循环次数", strconv.Itoa(cycles), srcPower))
		} else {
			add(unread("power.cycles", "循环次数", srcPower, why()))
		}
		if cond != "" {
			add(measuredFact("power.condition", "电池状况（苹果判定）", cond, srcPower))
		} else {
			add(unread("power.condition", "电池状况（苹果判定）", srcPower, why()))
		}
		if maxPct >= 0 {
			add(measuredFact("power.maxcap", "最大容量（健康度）", fmt.Sprintf("%d%%", maxPct), srcPower))
		} else {
			add(unread("power.maxcap", "最大容量（健康度）", srcPower, why()))
		}
	default:
		add(unread("power.health", "电池健康", srcPower, why()))
	}

	ch, full, soc, cerr := ParseChargeInfo(powerSec)
	switch {
	case errors.Is(cerr, ErrNoBattery):
		add(measuredFact("power.charging", "现在是否在充电", "不适用（这台没有电池）", srcPower))
	case cerr != nil:
		reason := cerr.Error()
		if powerWhy != "" {
			reason = powerWhy
		}
		add(unread("power.charging", "现在是否在充电", srcPower, reason))
	default:
		v := "没在充电"
		note := ""
		switch {
		case ch:
			v = "正在充电"
		case full:
			v = "没在充电（已充满：插着电但系统不再进电）"
			note = "这就是 macOS 的充电管理在起作用——客户问「24 小时插着电会不会伤电池」，答案是这一格"
		case soc >= 0:
			v = fmt.Sprintf("没在充电（当前 %d%%）", soc)
			note = "插着电却停在当前电量通常是系统的充电管理（为寿命留着），不是没插好"
		}
		f := measuredFact("power.charging", "现在是否在充电", v, srcPower)
		if note != "" {
			f.Note = note
		}
		add(f)
	}

	// 温度告警那一格：pmset -g therm 不要 root，但它只回答"有没有越过告警线"。
	// 判定仍然交给 sysinfo.Thermal（不在这里第二遍实现那三行怎么看），
	// 但原始输出要先自己拿一次：它空着和它说"No ... recorded"是两件事，
	// 前者是读不到，后者才是判定出来的"没有"。
	const srcTherm = cmdPmset + " -g therm"
	thermRaw := a.out(ctx, "系统热告警读取", cmdPmset, "-g", "therm")
	warned, readable := sysinfo.Thermal(thermRaw)
	switch {
	case strings.TrimSpace(thermRaw) == "":
		add(unread("power.thermal_flag", "系统热告警记录", srcTherm,
			"pmset -g therm 一个字都没输出——这一格读不到，不是「没有过热告警」"))
	case warned:
		add(measuredFact("power.thermal_flag", "系统热告警记录",
			"有记录（苹果记下了过热告警：这一条要立刻去看散热）", srcTherm))
	case !readable && strings.Contains(strings.ToLower(thermRaw), "no thermal warning level has been recorded"):
		add(measuredFact("power.thermal_flag", "系统热告警记录",
			"没有过热告警记录（pmset -g therm 原话：No thermal warning level has been recorded）", srcTherm).
			withNote("这不等于「温度正常」：这一格只记录有没有越过苹果那条告警线，温度值它不给"))
	default:
		add(unread("power.thermal_flag", "系统热告警记录", srcTherm,
			"pmset -g therm 的回话对不上苹果那三行 Note（原话「"+firstLine(thermRaw)+"」）——按读不到处理"))
	}

	// 温度/传感器/风扇：矩阵这一行写的就是"macOS 无公开接口"，shipped 的答案是读不到。
	// 我们照样去问了 powermetrics 一次（只读、一个采样器、一条样本、四秒预算），
	// 把苹果的拒答原话留在 Note 里；绝对不拿别的东西凑一个温度数出来。
	pmOut, pmErrText := powermetricsAttempt(ctx, a.r)
	refuse := powermetricsRefusal(pmOut, pmErrText)
	const pmSrc = cmdPowerMetrics + " --samplers thermal -n 1 -i 1"
	add(unread("power.temp", "温度/传感器", pmSrc,
		"苹果不给非 root 的温度接口：这一趟实测「"+refuse+"」"))
	add(unread("power.fans", "风扇转速", pmSrc,
		"风扇转速只在 SMC 里，苹果没给普通进程读的接口：这一趟和上一条同命运（"+refuse+"）"))
}

// powermetricsAttempt 只读地试一次 powermetrics，把它的拒答原话交回去。
// 它不给温度的事实本身就是这一格的证据。
func powermetricsAttempt(ctx context.Context, r execx.Runner) (string, string) {
	cctx, cancel := context.WithTimeout(ctx, powerMetricBudget)
	defer cancel()
	stdout, stderr, err := r.Run(cctx, cmdPowerMetrics, "--samplers", "thermal", "-n", "1", "-i", "1")
	out := strings.TrimSpace(stdout)
	if out == "" {
		out = strings.TrimSpace(stderr)
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	return out, msg
}

// powermetricsRefusal 把 powermetrics 这一次尝试的结果压成一句给界面看的话。
//
// 三种情形分开写，因为客户看到的句子必须说清是哪一种：
//   - 拒答（本机常态：非 root 就被挡，原话 "must be invoked as the superuser"）；
//   - 真的给了数据（万一这一趟是以特权身份跑的）：本能力没有经真机验证过的温度解析器，
//     没解析过的输出不许当读数用——宁可不报，也不猜一个温度给客户；
//   - 没有任何输出。
func powermetricsRefusal(out, errText string) string {
	if strings.Contains(out, "Temperature") || strings.Contains(out, "sensor group") ||
		strings.Contains(out, "Thermal info") {
		return "这一趟它给了数据（跑的是特权身份），但本能力没有经真机验证的温度解析，" +
			"没解析过的数字不许报给客户——要看温度请用系统自带的活动监视器或授权渠道"
	}
	line := firstLine(out)
	if line == "" {
		line = "没有任何输出"
	}
	if errText != "" {
		// Go 那句 "exit status 1" 要翻成人话再上屏幕：这一整条 note 是原样印给客户看的。
		// 「退出码在这里不作证据」是我们自己的判据（上面注释与 §判定 三态里都写着），不是给客户读的话。
		if code := strings.TrimPrefix(errText, "exit status "); code != errText {
			line += "（返回码 " + code + "）"
		} else {
			line += "（" + errText + "）"
		}
	}
	return line
}

// withNote 给一条已经读到的 Fact 补一句说明（不动 Measured/Value）。
func (f Fact) withNote(note string) Fact {
	f.Note = note
	return f
}

// ---------------------------------------------------------------- 3 磁盘与 SMART

type diskTarget struct{ arg, key, label string }

func (a *audit) disks(ctx context.Context) {
	add := func(f Fact) { a.rep.Disks = append(a.rep.Disks, f) }

	listOut := a.out(ctx, "盘的清单读取", cmdDiskutil, "list")
	refs, lerr := ParseDiskutilList(listOut)
	if lerr != nil {
		add(unread("disk.list", "盘清单", cmdDiskutil+" list", lerr.Error()))
	}

	// 先看两个挂载点（根卷与数据卷），再看整盘。/System 单独试一次：本机实测它
	// 根本不是独立挂载点，diskutil 那句 "Could not find disk" 本身就是给客户的答复。
	targets := []diskTarget{
		{"/", "root", "根卷 /"},
		{"/System", "system", "系统卷 /System"},
		{"/System/Volumes/Data", "data", "数据卷 /System/Volumes/Data"},
	}
	skipped := 0
	for _, ref := range refs {
		if !ref.Physical {
			continue // 合成盘/磁盘镜像不是一块盘：算进去会把 1 块盘报成 6 块
		}
		if len(targets) >= DiskMax {
			skipped++
			continue
		}
		targets = append(targets, diskTarget{ref.ID, slug(ref.ID), "整盘 " + ref.ID + "（" + ref.Kind + "）"})
	}
	if skipped > 0 {
		add(measuredFact("disk.capped", "整盘细看数量",
			fmt.Sprintf("只细看了前 %d 块，另有 %d 块整盘没逐个查", DiskMax-1, skipped), cmdDiskutil+" list").
			withNote("上限写在代码里（DiskMax），不是这台机器我们读不动"))
	}

	for _, t := range targets {
		src := cmdDiskutil + " info " + t.arg
		out := a.out(ctx, "盘信息读取", cmdDiskutil, "info", t.arg)
		facts := ParseDiskutilInfo(out)
		if len(facts) == 0 {
			why := firstLine(out)
			if why == "" {
				why = "diskutil info 没有任何输出"
			}
			if t.arg == "/System" {
				why += "——/System 不是独立挂载点：系统跑在根卷那份只读快照上（见 APFS 结构那条）"
			}
			add(unread(t.key+".info", t.label, src, why))
			continue
		}
		for _, f := range facts {
			f.Key = t.key + "." + f.Key
			f.Label = t.label + "·" + f.Label
			f.Source = src
			add(f)
		}
	}

	// APFS 的"容器 / 卷 / 快照"三层是这台机器上最容易讲错的一格：客户看到根卷只用了
	// 14.6 GB 会以为盘小了，其实那是只读系统快照，数据在另一个卷上。
	root := factsWithPrefix(a.rep.Disks, "root.")
	if cont, ok1 := root["root.container"]; ok1 && cont.Measured {
		if store, ok2 := root["root.store"]; ok2 && store.Measured {
			snap := root["root.volume"]
			add(measuredFact("root.apfs.layout", "APFS 结构（容器/卷/物理存储）",
				fmt.Sprintf("挂载点 / 是卷 %s，它在容器 %s 上，容器落在物理存储 %s 上",
					orUnread(snap), cont.Value, store.Value), cmdDiskutil+" info /").
				withNote("容器与卷不是一块盘：容量与剩余都按容器给，别把某个卷的已用量当成整盘用量"))
		}
	} else {
		add(unread("root.apfs.layout", "APFS 结构（容器/卷/物理存储）", cmdDiskutil+" info /",
			"diskutil info / 的输出里没有 APFS Container / APFS Physical Store 这两行"))
	}

	storageSec, stWhy := a.section("Storage")
	volFacts, verr := ParseStorageVolumes(storageSec)
	if verr != nil {
		why := verr.Error()
		if stWhy != "" {
			why = stWhy
		}
		add(unread("storage.volumes", "卷与 SMART（第二来源）", a.profSrc()+" 的 SPStorageDataType 段", why))
	} else {
		a.rep.Disks = append(a.rep.Disks, volFacts...)
	}

	// 外接盘：只有真插着时才可能有 SMART 结论。没插就说这一趟没有外接盘可测，
	// 插着但苹果不给就说苹果不给——两种都不是"盘是好的"。
	ext := 0
	for _, f := range a.rep.Disks {
		if strings.HasSuffix(f.Key, ".location") && f.Measured && strings.Contains(f.Value, "External") {
			ext++
		}
	}
	switch {
	case ext > 0:
		add(unread("disk.external", "外接存储的 SMART 明细", cmdDiskutil+" info",
			fmt.Sprintf("这一趟看见 %d 块外置盘，但外接接口上苹果只给 Verified/Failing 两级，厂商属性表（盘温、通电时长、重映射扇区）不给", ext)))
	case lerr == nil:
		add(measuredFact("disk.external", "外接存储", "这一趟 diskutil list 里没有外置整盘", cmdDiskutil+" list").
			withNote("插上 USB/雷雳硬盘后再查一次才有它的数据；外接盘走桥接芯片时苹果常常连 SMART 都不给"))
	default:
		add(unread("disk.external", "外接存储", cmdDiskutil+" list", "盘清单这一路没读成，外置盘有无都判不出"))
	}
}

func factsWithPrefix(facts []Fact, prefix string) map[string]Fact {
	res := map[string]Fact{}
	for _, f := range facts {
		if strings.HasPrefix(f.Key, prefix) {
			res[f.Key] = f
		}
	}
	return res
}

func orUnread(f Fact) string {
	if f.Measured {
		return f.Value
	}
	return "（卷名读不到）"
}

// ---------------------------------------------------------------- 4 唤醒源与睡眠历史

func (a *audit) wakes(ctx context.Context) {
	add := func(f Fact) { a.rep.Wakes = append(a.rep.Wakes, f) }

	srcSched := cmdPmset + " -g sched"
	entries, serr := ParsePmsetSched(a.out(ctx, "定时唤醒读取", cmdPmset, "-g", "sched"))
	switch {
	case serr != nil:
		add(unread("wake.sched", "定时唤醒计划", srcSched, serr.Error()))
	case len(entries) == 0:
		add(measuredFact("wake.sched", "定时唤醒计划",
			"没有登记任何定时唤醒（pmset -g sched 回答 no events）", srcSched))
	default:
		add(measuredFact("wake.sched", "定时唤醒计划",
			fmt.Sprintf("%d 条：%s", len(entries), strings.Join(entries, "；")), srcSched).
			withNote("这些是别的软件向系统登记的唤醒：机器半夜自己醒，第一嫌疑人就是它"))
	}

	// 唤醒历史：`pmset -g log` 本机 396,610 行 / 96MB（2026-09-28 实测跑完要 39.9 秒），
	// 而且苹果的事件类型过滤与 -t 时间范围在 15.6 上被完全忽略（亲测三种写法输出一字不差），
	// 所以只能在管道里用 awk 截尾。
	// awk 额外在 END 里印一行回读标记：标记在，才可以说"这一段真的跑完了"，
	// 退出码在这里不作证据。
	script := wakeLogScript()
	cctx, cancel := context.WithTimeout(ctx, pmsetLogBudget)
	defer cancel()
	logOut := a.out(cctx, "唤醒历史读取", cmdSh, "-c", script)
	wakes, note, lerr := ParsePmsetLog(logOut)
	// 预算到点时把原因换成一句人话：这一路是被限时掐掉的，不是这台机器没有唤醒记录。
	if lerr != nil {
		lerr = errors.New(wakeLogWhy(lerr, cctx.Err() != nil))
	}
	srcLog := cmdPmset + " -g log（awk 截尾，最多 " + strconv.Itoa(WakeTailLines) + " 条）"
	switch {
	case lerr != nil:
		add(unread("wake.history", "唤醒历史", srcLog, lerr.Error()))
	case len(wakes) == 0:
		add(measuredFact("wake.history", "唤醒历史", note, srcLog))
	default:
		add(measuredFact("wake.history", "唤醒历史",
			fmt.Sprintf("这一趟认出 %d 条唤醒事件；%s", len(wakes), note), srcLog))
		last := wakes[len(wakes)-1]
		add(measuredFact("wake.last", "最近一次唤醒",
			fmt.Sprintf("%s ｜ %s ｜ 触发源：%s", last.When, last.Kind, last.Reason), srcLog))
		add(measuredFact("wake.reasons", "唤醒触发源归纳", SummarizeWakeReasons(wakes), srcLog).
			withNote("把上面那批事件的 due to 字段按词归堆得到的，不是推测"))
		list := make([]string, 0, len(wakes))
		for _, w := range wakes {
			list = append(list, fmt.Sprintf("%s %s ← %s", w.When, w.Kind, w.Reason))
		}
		add(measuredFact("wake.events", "唤醒事件明细", strings.Join(list, " ｜ "), srcLog))
	}

	// 此刻谁在拦着睡眠：直接复用 sysinfo，不在这里第二遍实现正则。
	raw, aerr := sysinfo.Probe{R: a.r}.PMSetGAssertions(ctx)
	if aerr != nil && !strings.Contains(raw, "Assertion status system-wide") {
		add(unread("wake.assertions", "此刻谁在阻止睡眠", cmdPmset+" -g assertions", aerr.Error()))
	} else if !strings.Contains(raw, "Assertion status system-wide") {
		why := firstLine(raw)
		if why == "" {
			why = "没有任何输出"
		}
		add(unread("wake.assertions", "此刻谁在阻止睡眠", cmdPmset+" -g assertions",
			"输出里没有「Assertion status system-wide」那一段（原话："+why+"）"))
	} else {
		as := sysinfo.Assertions(raw)
		held := map[string]int{}
		for _, one := range as {
			held[one.Process]++
		}
		who := make([]string, 0, len(held))
		for name, n := range held {
			who = append(who, fmt.Sprintf("%s×%d", name, n))
		}
		sort.Strings(who)
		v := fmt.Sprintf("%d 条进程断言", len(as))
		if len(as) > 0 {
			v += "（持有者：" + strings.Join(who, "、") + "）"
		}
		f := measuredFact("wake.assertions", "此刻谁在阻止睡眠", v, cmdPmset+" -g assertions")
		switch syswideFlag(raw, sysinfo.AssertPreventUserIdleSystemSleep) {
		case "1":
			f.Note = "系统级 PreventUserIdleSystemSleep=1：这台现在不会被闲置定时器睡下去"
		case "0":
			f.Note = "系统级 PreventUserIdleSystemSleep=0：此刻没人拦着它睡（只报此刻，不报历史）"
		default:
			f.Note = "系统级 PreventUserIdleSystemSleep 那一行没读到，拦不拦睡眠这一条只能留空"
		}
		add(f)
	}

	settings := ParsePmsetSettings(a.out(ctx, "电源设置读取", cmdPmset, "-g"))
	for _, k := range []struct{ key, label string }{
		{"hibernatemode", "休眠模式 hibernatemode"},
		{"powernap", "Power Nap（睡眠中继续干活）"},
		{"womp", "网络唤醒 Wake on LAN"},
		{"ttyskeepawake", "有终端连接时不睡"},
		{"hibernatefile", "休眠镜像位置"},
	} {
		v, ok := settings[k.key]
		if !ok {
			add(unread("wake.cfg."+k.key, k.label, cmdPmset+" -g",
				"pmset -g 的输出里没有 "+k.key+" 这一行（这一版系统没印它，或整段没读到）"))
			continue
		}
		val, appleLabel, _ := strings.Cut(v, "\t")
		label := k.label
		if appleLabel != "" {
			label = k.label + "（苹果标签：" + appleLabel + "）"
		}
		add(measuredFact("wake.cfg."+k.key, label, val, cmdPmset+" -g"))
	}

	// 统一日志那一路：本机实测很慢，给死预算，跑不完就明说跑不完并继续。
	lsCtx, lsCancel := context.WithTimeout(ctx, logShowBudget)
	defer lsCancel()
	lsOut, lsStderr, lsErr := a.r.Run(lsCtx, cmdLogShow, "show", "--last", "1h",
		"--predicate", `eventMessage CONTAINS "Wake"`)
	srcShow := cmdLogShow + ` show --last 1h --predicate 'eventMessage CONTAINS "Wake"'`
	switch {
	case lsCtx.Err() == context.DeadlineExceeded:
		add(unread("wake.logshow", "统一日志里的唤醒记录", srcShow,
			fmt.Sprintf("这条命令在 %s 内没跑完（本机实测确实这么慢），这一趟没用上它", logShowBudget)))
	case strings.TrimSpace(lsOut) == "":
		why := firstLine(lsStderr)
		if why == "" && lsErr != nil {
			why = lsErr.Error()
		}
		if why == "" {
			why = "log show 没有任何输出"
		}
		add(unread("wake.logshow", "统一日志里的唤醒记录", srcShow, why))
	default:
		n := countLogRows(lsOut)
		v := fmt.Sprintf("最近 1 小时里有 %d 行带 Wake 字样的系统日志", n)
		if n == 0 {
			v = "最近 1 小时里没有一行带 Wake 字样的日志（这条命令跑完了，表头之外什么都没有）"
		}
		add(measuredFact("wake.logshow", "统一日志里的唤醒记录", v, srcShow).
			withNote("这些行不等于唤醒事件，只是带这个字的记录；次数以上面 pmset -g log 的判定为准"))
	}
}

// countLogRows 数统一日志的证据行数。第一行是苹果自己印的表头
// （"Timestamp Thread Type Activity PID TTL"），它不是一条记录：
// 直接按换行数算会把"有多少行"虚高一行。
func countLogRows(out string) int {
	n := 0
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "Timestamp ") {
			continue
		}
		n++
	}
	return n
}

var reSyswideTemplate = `(?m)^\s*%s\s+(\d+)\s*$`

// wakeLogScript 是唤醒历史那一条只读管道。它单独成函数，是因为测试要用同一个字符串
// 去认领命令（Fake 按"绝对路径 + 参数"精确匹配）：脚本写两遍必有一天不一致，
// 那种不一致在测试里表现为"这一格读不到"，很容易被误当成解析器的问题。
//
// 尾部的 ##PMSETLOGDONE 由 awk 的 END 印出来：它是这段的"回读凭据"，
// 有它才可以说"管道真的跑完了、行数是这些"；没有它整段按读不到处理。
func wakeLogScript() string {
	return cmdPmset + " -g log 2>&1 | " + cmdAwk + " -v tail=" + strconv.Itoa(WakeTailLines) +
		" '/Wake from|DarkWake|[Hh]ibernate/{c++; line[c]=$0} " +
		"END{n = c < tail ? c : tail; s = c - n + 1; if (s < 1) s = 1; " +
		"for (i = s; i <= c; i++) print line[i]; " +
		"printf \"" + logMarker + " lines=%d matches=%d shown=%d\\n\", NR, c, n}'"
}

// wakeLogWhy 把"唤醒历史这一格为什么没读到"合成一句话。
//
// 单独立一个函数的理由：解析器那句原因（"没有输出""没有回读标记"）讲的是形状，
// 而预算到点讲的是**为什么**——两句直接套在一起会印成"读不到（读不到（…））"，
// 客户读到的是套娃，不是解释。到点这一档换成一句完整的人话，没到点时原话不动。
func wakeLogWhy(lerr error, expired bool) string {
	if lerr == nil {
		return ""
	}
	if !expired {
		return lerr.Error()
	}
	return fmt.Sprintf("这一路只给了 %v 就被限时掐掉（本机满载实测要 30 秒以上）——是来不及读，不是这台机器没有唤醒记录",
		pmsetLogBudget)
}

// syswideFlag 读 `pmset -g assertions` 系统级那一段里某个断言的 0/1。
// 认不到返回空串——调用方必须把它当"这格没读到"，不许当 0。
func syswideFlag(out, typ string) string {
	m := regexp.MustCompile(fmt.Sprintf(reSyswideTemplate, regexp.QuoteMeta(typ))).FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	return m[1]
}

// ---------------------------------------------------------------- 5 外设清单

// periphSections 是外设那四段在 SplitProfilerSections 里的键名。
var periphSections = []string{"USB", "Thunderbolt/USB4", "Bluetooth", "Graphics/Displays"}

func (a *audit) peripherals() {
	var all []Fact
	trunc := 0
	var missing []string
	for _, name := range periphSections {
		sec, why := a.section(name)
		if strings.TrimSpace(sec) == "" {
			missing = append(missing, name+"（"+why+"）")
			continue
		}
		// SplitProfilerSections 把根段名（"USB:"）当分隔符吃掉了，而外设段的类别
		// 正是从那一行来的：不放回去，USB / 蓝牙 / 显示器的键会全挤成"外设"一类，
		// 客户看到的清单就分不出谁是谁，display.* 那几条也无从判定。
		facts, t, err := ParseSystemProfilerTrunc(name + ":\n" + sec)
		if err != nil {
			missing = append(missing, name+"（"+err.Error()+"）")
			continue
		}
		all = append(all, facts...)
		trunc += t
	}
	a.rep.Periphs = append(a.rep.Periphs, all...)
	if len(all) == 0 {
		a.rep.Periphs = append(a.rep.Periphs, unread("dev.none", "外设清单", a.profSrc(),
			"四段一台设备都没读出来："+joinOrEmpty(missing)))
	}
	if len(missing) > 0 && len(all) > 0 {
		a.rep.Periphs = append(a.rep.Periphs, unread("dev.sections", "外设分类覆盖", a.profSrc(),
			fmt.Sprintf("%d 类没读到：%s", len(missing), strings.Join(missing, "；"))))
	}
	if trunc > 0 {
		a.rep.Periphs = append(a.rep.Periphs, measuredFact("dev.capped", "外设数量闸门",
			fmt.Sprintf("只留了前 %d 台，另有 %d 个节点被压掉", MaxPeriphDevices, trunc), a.profSrc()).
			withNote("上限在代码里（MaxPeriphDevices），防的是大总线把 JSON 撑爆；不是这台机器读不动"))
	}

	connected, evidence := HeadlessCheck(a.rep.Periphs)
	f := Fact{
		Key:      DisplayVerdictKey,
		Label:    "有没有接显示器",
		Value:    evidence,
		Measured: connected || !strings.HasPrefix(evidence, "读不到"),
		Source:   a.profSrc() + " 的 SPDisplaysDataType 段",
	}
	if !f.Measured {
		f.Value = ""
		f.Note = unreadNote(strings.TrimSuffix(strings.TrimPrefix(evidence, "读不到（"), "）"))
	} else {
		f.Note = "无头渲染那一行以这条为准：内置屏在线不等于接了外接屏幕，上面已把内置/外接分开写"
	}
	a.rep.Periphs = append(a.rep.Periphs, f)
}

// joinOrEmpty 是 strings.Join 的一个带空表保护的写法（空表时给一句人话而不是空串）。
func joinOrEmpty(list []string) string {
	if len(list) == 0 {
		return "（没记下具体是哪一段）"
	}
	return strings.Join(list, "；")
}

// ---------------------------------------------------------------- 收尾

// lineOf 生成界面直接印的那一句中文：读到几项、哪几项读不到。
func lineOf(rep Report) string {
	var ok, bad int
	var badLabels []string
	for _, s := range [][]Fact{rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs} {
		for _, f := range s {
			if f.Measured {
				ok++
				continue
			}
			bad++
			badLabels = append(badLabels, f.Label)
		}
	}
	if len(badLabels) > 6 {
		badLabels = append(append([]string{}, badLabels[:6]...), "…")
	}
	tail := ""
	if len(rep.Errors) > 0 {
		tail = fmt.Sprintf("；另有 %d 处整段来源没跑成（逐条列在下面）", len(rep.Errors))
	}
	if bad == 0 {
		return fmt.Sprintf("硬件与外设：%d 项全部读到，0 项读不到%s。", ok, tail)
	}
	return fmt.Sprintf("硬件与外设：%d 项读到、%d 项读不到（读不到：%s）%s。",
		ok, bad, strings.Join(badLabels, "、"), tail)
}
