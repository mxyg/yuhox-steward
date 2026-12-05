//go:build windows

package hardware

// Windows 侧的 I 组「硬件与外设」只读审计。两路来源，塌一路不带走其余
//（与 darwin 的 Audit 同一口径）：
//
//  1. Win32 CIM：一次 PowerShell（powershell.exe，不是 pwsh——5.1 是系统自带，
//     pwsh 不一定装）问全六个类。解析在 parse_win.go（纯函数 + 真机夹具可测）。
//     预算 30 秒（winPSBudget），到点整路按读不到报，绝不把空数组说成「没有盘」。
//  2. registry + environment：系统版本（HKLM\SOFTWARE\Microsoft\Windows NT\
//     CurrentVersion 的 ProductName/DisplayVersion/CSDVersion/Build/UBR）与
//     PROCESSOR_ARCHITECTURE。不进进程，读不到按读不到。
//
// 退出码在这里不作证据：PowerShell 被安全软件截了、CIM 没好好答话，
// 靠「os 这一项在不在」判整趟，靠数组空不空分「没有」与「读不到」。
// 全包只读：没有一处写系统状态，也不碰电源计划的设置形式。

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"github.com/yuhox/steward/internal/execx"
)

const (
	winSrcReg = `registry HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	winSrcEnv = "environment（PROCESSOR_ARCHITECTURE）"

	// winDiskMax 是逐块细看的盘数上限。超了必须说「只看了前 N 块」，不默默少
	//（与 darwin 的 DiskMax 同一条规矩）。
	winDiskMax = 8
)

// winVersionReg 读系统版本那几把值。缺 UBR（老系统没有）/缺 CSDVersion（Win10/11
// 常不带）不算失败——那是「这一格 Windows 没有」，不是读不到；
// 键整个打不开才算失败。
func winVersionReg() (prod, display, csd, build, ubr string, err error) {
	k, oerr := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if oerr != nil {
		return "", "", "", "", "", oerr
	}
	defer k.Close()
	grab := func(name string) string {
		v, _, e := k.GetStringValue(name)
		if e != nil {
			return ""
		}
		return strings.TrimSpace(v)
	}
	prod = grab("ProductName")
	display = grab("DisplayVersion")
	csd = grab("CSDVersion")
	build = grab("CurrentBuildNumber")
	if u, _, e := k.GetIntegerValue("UBR"); e == nil {
		ubr = strconv.FormatUint(u, 10)
	}
	if prod == "" && build == "" {
		return "", "", "", "", "", errors.New("键开着，但 ProductName 与 CurrentBuildNumber 都没读到")
	}
	return prod, display, csd, build, ubr, nil
}

// winArchOf 把 environment 的 PROCESSOR_ARCHITECTURE 翻成人话；没见过的值原样带。
func winArchOf(v string) string {
	switch v {
	case "AMD64":
		return "x64（AMD64）"
	case "ARM64":
		return "ARM64"
	case "x86":
		return "x86（32 位进程环境）"
	default:
		if v == "" {
			return ""
		}
		return v + "（没见过的值，原样带上）"
	}
}

// Audit 跑一次 Windows 的硬件只读审计。签名与 darwin 一字不差（出口不分平台）；
// home 在 Windows 侧用不上（全部走系统级来源），留空只记一条说明不拦路。
func Audit(ctx context.Context, r execx.Runner, home string) (Report, error) {
	start := time.Now()
	rep := Report{}
	if r == nil {
		return rep, errors.New("没有可用的命令执行器：这一趟硬件审计一路都没跑，五块内容全是空的")
	}
	if err := ctx.Err(); err != nil {
		return rep, fmt.Errorf("上下文已经取消（%v）：这一趟一路都没跑，这份空报告不该拿去显示", err)
	}
	if strings.TrimSpace(home) == "" {
		rep.Errors = append(rep.Errors, "家目录没传进来：Windows 侧全部走系统级来源，不受影响")
	}

	cim, psOK := aWinPS(ctx, r, &rep)
	aWinSystem(&rep, cim, psOK)
	aWinPower(&rep, cim, psOK)
	aWinDisks(&rep, cim, psOK)
	aWinWakes(&rep)
	aWinPeriphs(&rep, cim, psOK)

	rep.Line = lineOf(rep)
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

// aWinPS 跑那一次 CIM 询问并解析。失败时 psOK=false，各块自己落读不到。
func aWinPS(ctx context.Context, r execx.Runner, rep *Report) (winCim, bool) {
	var zero winCim
	cctx, cancel := context.WithTimeout(ctx, winPSBudget)
	defer cancel()
	name, args := winPSCmd()
	stdout, stderr, err := r.Run(cctx, name, args...)
	raw := strings.TrimSpace(stdout)
	if raw == "" {
		why := firstLine(stderr)
		switch {
		case cctx.Err() == context.DeadlineExceeded:
			why = fmt.Sprintf("这一路只给了 %v 就被限时掐掉——是来不及读，不是这台机器没有硬件", winPSBudget)
		case why == "" && err != nil:
			why = err.Error()
		case why == "":
			why = "PowerShell 一个字都没输出"
		}
		rep.Errors = append(rep.Errors, "硬件来源没跑成（"+winSrcPS+"）："+why+
			"——机型、CPU、内存条、盘、电池、显卡全按读不到处理")
		return zero, false
	}
	cim, perr := ParseWinCim(stdout)
	if perr != nil {
		rep.Errors = append(rep.Errors, "硬件来源读不成（"+winSrcPS+"）："+perr.Error())
		return zero, false
	}
	return cim, true
}

// ---------------------------------------------------------------- 1 机器身份与硬件概况

func aWinSystem(rep *Report, cim winCim, psOK bool) {
	add := func(f Fact) { rep.System = append(rep.System, f) }

	// registry + environment：这一路不依赖 CIM，CIM 塌了它照常出。
	prod, display, csd, build, ubr, rerr := winVersionReg()
	switch {
	case rerr != nil:
		add(unread("system.os", "系统", winSrcReg, "注册表键读不到（"+rerr.Error()+"）"))
	default:
		v := prod
		if display != "" && v != "" {
			v += " " + display
		}
		if build != "" {
			b := "build " + build
			if ubr != "" {
				b += "." + ubr
			}
			if v != "" {
				v += "（" + b + "）"
			} else {
				v = b
			}
		}
		if csd != "" {
			v += "，" + csd
		}
		add(measuredFact("system.os", "系统", v, winSrcReg))
	}
	if arch := winArchOf(os.Getenv("PROCESSOR_ARCHITECTURE")); arch != "" {
		add(measuredFact("system.arch", "架构", arch, winSrcEnv))
	} else {
		add(unread("system.arch", "架构", winSrcEnv, "environment 里没有 PROCESSOR_ARCHITECTURE（不该发生，如实报）"))
	}

	if !psOK {
		add(unread("system.model_id", "机型标识", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("system.cpu", "芯片", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("system.cores", "核心数", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("system.mem", "内存容量", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("system.mem_sticks", "内存条", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		return
	}

	model := strings.TrimSpace(psStr(cim.CS.Manufacturer) + " " + psStr(cim.CS.Model))
	if model != "" {
		v := model
		if fam := psStr(cim.CS.SystemFamily); fam != "" {
			v = model + "（产品族 " + fam + "）"
		}
		add(measuredFact("system.model_id", "机型标识", v, winSrcPS))
	} else {
		add(unread("system.model_id", "机型标识", winSrcPS, "Win32_ComputerSystem 没给出 Manufacturer/Model"))
	}

	var cores, logical int64
	sockets := len(cim.CPU)
	var names []string
	for _, c := range cim.CPU {
		if c.NumberOfCores != nil {
			cores += *c.NumberOfCores
		}
		if c.NumberOfLogicalProcessors != nil {
			logical += *c.NumberOfLogicalProcessors
		}
		if n := psStr(c.Name); n != "" {
			names = append(names, n)
		}
	}
	if len(names) > 0 {
		v := strings.Join(dedupe(names), " / ")
		if sockets > 1 {
			v = fmt.Sprintf("%d 颗 CPU：%s", sockets, v)
		}
		add(measuredFact("system.cpu", "芯片", v, winSrcPS))
	} else {
		add(unread("system.cpu", "芯片", winSrcPS, "Win32_Processor 没给出 Name"))
	}
	switch {
	case cores > 0 || logical > 0:
		add(measuredFact("system.cores", "核心数",
			fmt.Sprintf("%d 物理核 / %d 逻辑核", cores, logical), winSrcPS))
	default:
		add(unread("system.cores", "核心数", winSrcPS, "Win32_Processor 没给出核心数与逻辑处理器数"))
	}

	var total uint64
	var sticks []string
	for _, m := range cim.Mem {
		if m.Capacity != nil {
			total += *m.Capacity
		}
		slot := psStr(m.DeviceLocator)
		part := []string{}
		if slot != "" {
			part = append(part, slot)
		}
		if m.Capacity != nil && *m.Capacity > 0 {
			part = append(part, humanBytes(int64(*m.Capacity)))
		}
		if m.Speed != nil && *m.Speed > 0 {
			part = append(part, strconv.FormatInt(*m.Speed, 10)+" MT/s")
		}
		if pn := psStr(m.PartNumber); pn != "" {
			part = append(part, pn)
		}
		if len(part) > 0 {
			sticks = append(sticks, strings.Join(part, " "))
		}
	}
	if total > 0 {
		add(measuredFact("system.mem", "内存容量", humanBytes(int64(total)), winSrcPS))
	} else {
		add(unread("system.mem", "内存容量", winSrcPS, "Win32_PhysicalMemory 一条 Capacity 都没给出"))
	}
	if len(sticks) > 0 {
		add(measuredFact("system.mem_sticks", "内存条",
			fmt.Sprintf("%d 条：%s", len(sticks), strings.Join(sticks, "；")), winSrcPS).
			withNote("读不到的槽位不在名单里：空槽与读不到在这台接口上分不清，宁可少一条不编一条"))
	} else {
		add(unread("system.mem_sticks", "内存条", winSrcPS,
			"Win32_PhysicalMemory 一条都没列（焊死的内存/虚拟机/接口不给时都长这样）——这不等于「这台机器没有内存条」"))
	}
}

// ---------------------------------------------------------------- 2 电池与供电

func aWinPower(rep *Report, cim winCim, psOK bool) {
	add := func(f Fact) { rep.Power = append(rep.Power, f) }
	if !psOK {
		add(unread("power.battery", "电池", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("power.percent", "电量", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("power.state", "充电状态", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		add(unread("power.timeleft", "剩余时间", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		return
	}
	if len(cim.Batt) == 0 {
		// 台式机常态：这是判定出来的「没有电池」，和「读不到」是两句话。
		add(measuredFact("power.battery", "电池", "这台没有电池（Win32_Battery 一条都没列）", winSrcPS))
		add(measuredFact("power.percent", "电量", "不适用（无电池）", winSrcPS))
		add(measuredFact("power.state", "充电状态", "不适用（无电池）", winSrcPS))
		add(measuredFact("power.timeleft", "剩余时间", "不适用（无电池）", winSrcPS))
		return
	}
	b := cim.Batt[0] // 多电池的机器先看第一块，条数在 Value 里说清
	v := psStr(b.Name)
	if v == "" {
		v = "第 1 块"
	}
	if n := len(cim.Batt); n > 1 {
		v = fmt.Sprintf("%d 块，第 1 块 %s", n, v)
	}
	add(measuredFact("power.battery", "电池", v, winSrcPS))
	if b.EstimatedChargeRemaining != nil && *b.EstimatedChargeRemaining >= 0 {
		add(measuredFact("power.percent", "电量", strconv.FormatInt(*b.EstimatedChargeRemaining, 10)+"%", winSrcPS))
	} else {
		add(unread("power.percent", "电量", winSrcPS, "EstimatedChargeRemaining 没给出"))
	}
	if b.BatteryStatus != nil {
		add(measuredFact("power.state", "充电状态", winBatteryStateHuman(*b.BatteryStatus), winSrcPS))
	} else {
		add(unread("power.state", "充电状态", winSrcPS, "BatteryStatus 没给出"))
	}
	if b.EstimatedRunTime != nil {
		add(measuredFact("power.timeleft", "剩余时间", winRunTimeHuman(*b.EstimatedRunTime), winSrcPS))
	} else {
		add(unread("power.timeleft", "剩余时间", winSrcPS, "EstimatedRunTime 没给出"))
	}
}

// ---------------------------------------------------------------- 3 磁盘

func aWinDisks(rep *Report, cim winCim, psOK bool) {
	add := func(f Fact) { rep.Disks = append(rep.Disks, f) }
	if !psOK {
		add(unread("disk.list", "盘清单", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		return
	}
	if len(cim.Disks) == 0 {
		add(unread("disk.list", "盘清单", winSrcPS,
			"Win32_DiskDrive 一块都没列——能开机的机器不该没有盘，按读不到复核，不当「没有盘」报"))
		return
	}
	add(measuredFact("disk.list", "盘清单", fmt.Sprintf("%d 块物理盘", len(cim.Disks)), winSrcPS))
	skipped := 0
	for i, d := range cim.Disks {
		if i >= winDiskMax {
			skipped++
			continue
		}
		idx := strconv.Itoa(i)
		if d.Index != nil {
			idx = strconv.FormatInt(*d.Index, 10)
		}
		if m := psStr(d.Model); m != "" {
			add(measuredFact("disk."+idx+".model", "盘 "+idx+" 的型号", m, winSrcPS))
		} else {
			add(unread("disk."+idx+".model", "盘 "+idx+" 的型号", winSrcPS, "Model 没给出"))
		}
		if d.Size != nil && *d.Size > 0 {
			add(measuredFact("disk."+idx+".size", "盘 "+idx+" 的容量", humanBytes(int64(*d.Size)), winSrcPS))
		} else {
			add(unread("disk."+idx+".size", "盘 "+idx+" 的容量", winSrcPS, "Size 没给出（USB 读卡器/虚拟盘常见）"))
		}
		iface := psStr(d.InterfaceType)
		media := psStr(d.MediaType)
		switch {
		case iface != "" && media != "":
			add(measuredFact("disk."+idx+".iface", "盘 "+idx+" 的接口与介质", iface+" / "+media, winSrcPS))
		case iface != "":
			add(measuredFact("disk."+idx+".iface", "盘 "+idx+" 的接口与介质", iface, winSrcPS))
		default:
			add(unread("disk."+idx+".iface", "盘 "+idx+" 的接口与介质", winSrcPS, "InterfaceType/MediaType 没给出"))
		}
		if sn := psStr(d.SerialNumber); sn != "" {
			add(measuredFact("disk."+idx+".serial", "盘 "+idx+" 的序列号", sn, winSrcPS))
		} else {
			add(unread("disk."+idx+".serial", "盘 "+idx+" 的序列号", winSrcPS,
				"SerialNumber 没给出（不少桥接芯片不给——这格读不到，不是盘没有序列号）"))
		}
	}
	if skipped > 0 {
		add(measuredFact("disk.capped", "整盘细看数量",
			fmt.Sprintf("只细看了前 %d 块，另有 %d 块整盘没逐个查", winDiskMax, skipped), winSrcPS).
			withNote("上限写在代码里（winDiskMax），不是这台机器我们读不动"))
	}
	// SMART：Win32_DiskDrive 不给 SMART 属性，Windows 侧要 GetStorageReliabilityCounter
	//（要管理员）——这一版没接，如实说，不拿别的字段凑一格「SMART 正常」。
	add(unread("disk.smart", "SMART 健康", winSrcPS,
		"Win32_DiskDrive 不给 SMART 属性；要读得走 GetStorageReliabilityCounter（要管理员），这一版没接"))
}

// ---------------------------------------------------------------- 4 唤醒源与睡眠历史

func aWinWakes(rep *Report) {
	// powercfg -lastwake / 事件日志那一路这一版没接：说「读不到」会让人去查权限，
	// 说「没有唤醒」是假话——原话按「还没做」写。
	rep.Wakes = append(rep.Wakes, unread("wake.history", "唤醒历史", "（这一版没做）",
		"Windows 的唤醒历史要走 powercfg / 事件日志那一路，这一版还没接——不是这台机器没有唤醒记录"))
}

// ---------------------------------------------------------------- 5 显卡与外设

func aWinPeriphs(rep *Report, cim winCim, psOK bool) {
	add := func(f Fact) { rep.Periphs = append(rep.Periphs, f) }
	if !psOK {
		add(unread("dev.gpu", "显卡", winSrcPS, "CIM 这一路没跑成（见上面 Errors）"))
		return
	}
	if len(cim.GPU) == 0 {
		add(unread("dev.gpu", "显卡", winSrcPS,
			"Win32_VideoController 一条都没枚举到——能出画面的机器不该没有显卡，按读不到复核"))
		return
	}
	for i, g := range cim.GPU {
		n := strconv.Itoa(i + 1)
		name := psStr(g.Name)
		if name == "" {
			add(unread("dev.gpu."+n, "显卡 "+n, winSrcPS, "Name 没给出"))
			continue
		}
		parts := []string{}
		if dv := psStr(g.DriverVersion); dv != "" {
			parts = append(parts, "驱动 "+dv)
		}
		if r := winGPURes(g.CurrentHorizRes, g.CurrentVertRes); r != "" {
			parts = append(parts, "当前分辨率 "+r)
		}
		if st := psStr(g.Status); st != "" && !strings.EqualFold(st, "OK") {
			parts = append(parts, "状态 "+st+"（不是 OK，要去看）")
		}
		v := name
		if len(parts) > 0 {
			v += "（" + strings.Join(parts, "，") + "）"
		}
		add(measuredFact("dev.gpu."+n, "显卡 "+n, v, winSrcPS))
		if g.AdapterRAM != nil && *g.AdapterRAM > 0 {
			add(measuredFact("dev.gpu."+n+".mem", "显卡 "+n+" 的显存", humanBytes(int64(*g.AdapterRAM)), winSrcPS).
				withNote("AdapterRAM 是 32 位计数：4 GiB 以上的显存它报不满，这是接口本身的口径，不是显存变小了"))
		}
	}
	// USB/蓝牙/打印机那几路 Windows 还没接（PnP 枚举是另一批的活），如实说没做。
	add(unread("dev.usb", "USB / 蓝牙外设清单", "（这一版没做）",
		"Windows 的外设枚举要走 PnP/SetupAPI 那一路，这一版还没接——不是这台机器没有外设"))
}

// ---------------------------------------------------------------- 小件

// dedupe 保序去重（多颗同名 CPU 只印一份名字，颗数另有地方说）。
func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
