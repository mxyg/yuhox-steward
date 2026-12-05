package hardware

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Windows 侧硬件盘点的解析层。全部是纯函数：吃 PowerShell / CIM 吐回来的
// JSON 文本，不碰系统 —— 跟 bootitem 的 parse_win.go 同一个待遇，在 darwin
// 开发机上就能拿真机夹具（testdata/cim_win.json）直接测。
//
// 取数口径：一次 `powershell -NoProfile -NonInteractive` 问全 Win32 CIM 的
// 六个类（OperatingSystem / ComputerSystem / Processor / PhysicalMemory /
// DiskDrive / Battery / VideoController），ConvertTo-Json 一次交回来。
// 拆七次调用 = 七次 CIM 会话开销；一次问全的 JSON 也就几十 KB。

// winPwshScript 是硬件那一路的 PowerShell 脚本本体。
// 单独成常量是因为：它要进 Fact.Source 给客户看出处，测试也要拿同一份字符串
// 去认领命令 —— 脚本写两遍必有一天不一致。
//
// 三件必须交代的事：
//  1. [Console]::OutputEncoding=UTF8 在前：PowerShell 5.1 默认往管道里写 OEM
//     代码页（中文系统是 GBK），Go 这边按 UTF-8 读，机型名里的中文必成乱码；
//  2. -NoProfile：不加载用户 profile，既快也不受用户脚本影响；
//  3. $ErrorActionPreference='SilentlyContinue'：单个类查询失败时那个数组就是
//     空的，解析层靠「os 为空」判整趟失败、靠「batt 为空」判没有电池——
//     而不是靠退出码（execx 的铁律：退出码不作证据）。
const winPwshScript = `[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; ` +
	`$ProgressPreference='SilentlyContinue'; $ErrorActionPreference='SilentlyContinue'; ` +
	`$o=[ordered]@{}; ` +
	`$o.os=Get-CimInstance Win32_OperatingSystem | Select-Object Caption,Version,BuildNumber,CSDVersion,OSArchitecture; ` +
	`$o.cs=Get-CimInstance Win32_ComputerSystem | Select-Object Manufacturer,Model,SystemFamily,NumberOfLogicalProcessors; ` +
	`$o.cpu=@(Get-CimInstance Win32_Processor | Select-Object Manufacturer,Name,NumberOfCores,NumberOfLogicalProcessors,MaxClockSpeed); ` +
	`$o.mem=@(Get-CimInstance Win32_PhysicalMemory | Select-Object Manufacturer,Capacity,Speed,ConfiguredClockSpeed,PartNumber,DeviceLocator); ` +
	`$o.disks=@(Get-CimInstance Win32_DiskDrive | Select-Object Index,Model,Size,InterfaceType,MediaType,SerialNumber); ` +
	`$o.batt=@(Get-CimInstance Win32_Battery | Select-Object Name,EstimatedChargeRemaining,BatteryStatus,EstimatedRunTime); ` +
	`$o.gpu=@(Get-CimInstance Win32_VideoController | Select-Object Name,AdapterRAM,DriverVersion,Status,CurrentHorizontalResolution,CurrentVerticalResolution); ` +
	`ConvertTo-Json ([pscustomobject]$o) -Depth 4 -Compress`

// winPSCmd 是给 execx.Runner 与 Fact.Source 用的同一条命令（绝对形状对齐）。
func winPSCmd() (string, []string) {
	return "powershell", []string{"-NoProfile", "-NonInteractive", "-Command", winPwshScript}
}

// winPSBudget 是这一路 PowerShell 的预算。CIM 冷启动本机没有实测数据，
// 30 秒是照着「硬件页一次取数」的口径给的宽限；到点按读不到报，不填 0。
const winPSBudget = 30 * time.Second

// winSrcPS 是这一路的 Fact.Source：取数命令与出处同源（测试钉着这一条）。
const winSrcPS = "powershell -NoProfile -NonInteractive（Win32 CIM 六个类一次问全）"

// ---------------------------------------------------------------- CIM JSON 的形状

// 六个类各取回的字段都收进指针：ConvertTo-Json 对 null / 缺键 / 0 是三种不同
// 的输出，指针能分开它们 —— 硬件盘点最忌讳把「读不到」塌成 0。
type cimOS struct {
	Caption        *string `json:"Caption"`
	Version        *string `json:"Version"`
	BuildNumber    *string `json:"BuildNumber"`
	CSDVersion     *string `json:"CSDVersion"`
	OSArchitecture *string `json:"OSArchitecture"`
}

type cimCS struct {
	Manufacturer              *string `json:"Manufacturer"`
	Model                     *string `json:"Model"`
	SystemFamily              *string `json:"SystemFamily"`
	NumberOfLogicalProcessors *int64  `json:"NumberOfLogicalProcessors"`
}

type cimCPU struct {
	Manufacturer              *string `json:"Manufacturer"`
	Name                      *string `json:"Name"`
	NumberOfCores             *int64  `json:"NumberOfCores"`
	NumberOfLogicalProcessors *int64  `json:"NumberOfLogicalProcessors"`
	MaxClockSpeed             *int64  `json:"MaxClockSpeed"`
}

type cimMem struct {
	Manufacturer         *string `json:"Manufacturer"`
	Capacity             *uint64 `json:"Capacity"`
	Speed                *int64  `json:"Speed"`
	ConfiguredClockSpeed *int64  `json:"ConfiguredClockSpeed"`
	PartNumber           *string `json:"PartNumber"`
	DeviceLocator        *string `json:"DeviceLocator"`
}

type cimDisk struct {
	Index         *int64  `json:"Index"`
	Model         *string `json:"Model"`
	Size          *uint64 `json:"Size"`
	InterfaceType *string `json:"InterfaceType"`
	MediaType     *string `json:"MediaType"`
	SerialNumber  *string `json:"SerialNumber"`
}

type cimBatt struct {
	Name                     *string `json:"Name"`
	EstimatedChargeRemaining *int64  `json:"EstimatedChargeRemaining"`
	BatteryStatus            *int64  `json:"BatteryStatus"`
	EstimatedRunTime         *int64  `json:"EstimatedRunTime"`
}

type cimGPU struct {
	Name            *string `json:"Name"`
	AdapterRAM      *uint64 `json:"AdapterRAM"`
	DriverVersion   *string `json:"DriverVersion"`
	Status          *string `json:"Status"`
	CurrentHorizRes *int64  `json:"CurrentHorizontalResolution"`
	CurrentVertRes  *int64  `json:"CurrentVerticalResolution"`
}

// winCim 是整份 payload。OS/CS 是单对象（Select-Object 不套数组），
// 其余六个恒为数组（脚本里 @() 包过，空也是 []，不是 null——空数组才分得清
// 「问到了、答案是 0 条」和「这一路没跑」）。
type winCim struct {
	OS    *cimOS    `json:"os"`
	CS    *cimCS    `json:"cs"`
	CPU   []cimCPU  `json:"cpu"`
	Mem   []cimMem  `json:"mem"`
	Disks []cimDisk `json:"disks"`
	Batt  []cimBatt `json:"batt"`
	GPU   []cimGPU  `json:"gpu"`
}

// ParseWinCim 把 ConvertTo-Json 的原文翻成结构。
//
// 错误只有两种来源：输出根本不是 JSON（powershell 没起来、被安全软件截了），
// 或者 os 这一项是空的 —— Win32_OperatingSystem 在一台能开机的 Windows 上
// 一定有：它都拿不到说明 CIM 这一路整趟没通，六个数组再"看起来正常"也是
// 假话，必须整趟按读不到处理，绝不能把空数组说成「没有盘、没有电池」。
func ParseWinCim(text string) (winCim, error) {
	var out winCim
	t := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")) // 字面 BOM 不许出现在源码里，用转义
	if t == "" {
		return out, fmt.Errorf("PowerShell 一个字都没输出——CIM 这一路整趟读不到")
	}
	if err := json.Unmarshal([]byte(t), &out); err != nil {
		return out, fmt.Errorf("PowerShell 的输出不是认得形状的 JSON（判据要更新）：%v —— 原文前 60 字 %q",
			err, firstLine(t))
	}
	if out.OS == nil {
		return out, fmt.Errorf(
			"CIM 没给出 Win32_OperatingSystem（这台机器的 WMI 服务多半没在好好答话）——整趟按读不到处理，六个数组谁都不许当「没有」报")
	}
	return out, nil
}

// s 是指针安全取串。nil / 空白都归一成空串，由上层决定是「没有」还是「读不到」。
func psStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// ---------------------------------------------------------------- 电池两档翻译

// winBatteryStateHuman 把 Win32_Battery.BatteryStatus 的编号翻成人话。
// 常见几档有正式语义；认不出的编号原样带上——绝不把没见过的编号说成好话。
func winBatteryStateHuman(code int64) string {
	switch code {
	case 1:
		return "放电中（没插电）"
	case 2:
		return "接着市电（AC 在线）"
	case 3:
		return "已充满"
	case 4:
		return "电量偏低"
	case 5:
		return "电量临界"
	case 6:
		return "充电中"
	case 7:
		return "充电中且电量充足"
	case 8:
		return "充电中且电量偏低"
	case 9:
		return "充电中且电量临界"
	case 10:
		return "状态未定义（电池接口没给出可用状态）"
	case 11:
		return "半满"
	default:
		return "状态码 " + strconv.FormatInt(code, 10) + "（没见过这一档，原样带上）"
	}
}

// winRunTimeHuman 把 EstimatedRunTime（秒）翻成人话。
// 71582788 是微软自己定的「未知/接电」哨兵值——它不是「还能跑 827 天」，
// 把它当秒数换算是编造，必须按「不适用」处理。
func winRunTimeHuman(sec int64) string {
	if sec <= 0 || sec == 71582788 {
		return "不适用（系统没给出剩余时间，多半是插着电）"
	}
	return "约 " + strconv.FormatInt(sec/60, 10) + " 分钟（系统按当前功耗估的）"
}

// winGPURes 把显卡的当前分辨率拼成人话（读不到就只说读不到，不猜 0×0）。
func winGPURes(w, h *int64) string {
	if w == nil || h == nil || *w <= 0 || *h <= 0 {
		return ""
	}
	return strconv.FormatInt(*w, 10) + "×" + strconv.FormatInt(*h, 10)
}
