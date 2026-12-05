package hardware

import (
	"os"
	"strings"
	"testing"
)

// Windows 侧解析层的夹具测试：全部吃 testdata/cim_win.json（按 PowerShell 5.1
// ConvertTo-Json 的形状构造，null / 空数组 / 尾部空格都照真机会给的样式来）。
// 真机抓回原始 JSON 后应原样替换这个夹具并补出处（与 bootitem 的 schtasks 夹具同一批规矩）。

func loadCimWin(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/cim_win.json")
	if err != nil {
		t.Fatalf("夹具读不到：%v", err)
	}
	return string(b)
}

func TestParseWinCimOK(t *testing.T) {
	cim, err := ParseWinCim(loadCimWin(t))
	if err != nil {
		t.Fatalf("正经的 CIM JSON 不该解析失败：%v", err)
	}
	if got := psStr(cim.OS.Caption); got != "Microsoft Windows 11 专业版" {
		t.Errorf("Caption = %q", got)
	}
	if got := psStr(cim.CS.Manufacturer) + " " + psStr(cim.CS.Model); got != "LENOVO ThinkPad E14 Gen 5" {
		t.Errorf("机型 = %q", got)
	}
	if len(cim.CPU) != 1 || psStr(cim.CPU[0].Name) == "" {
		t.Fatalf("CPU 解析不对：%+v", cim.CPU)
	}
	if cim.CPU[0].NumberOfCores == nil || *cim.CPU[0].NumberOfCores != 12 ||
		cim.CPU[0].NumberOfLogicalProcessors == nil || *cim.CPU[0].NumberOfLogicalProcessors != 16 {
		t.Errorf("核心数解析不对：%+v", cim.CPU[0])
	}
	var total uint64
	for _, m := range cim.Mem {
		if m.Capacity != nil {
			total += *m.Capacity
		}
	}
	if total != 8589934592*2 {
		t.Errorf("内存总量 = %d，要 %d", total, 8589934592*2)
	}
	if len(cim.Disks) != 2 {
		t.Fatalf("盘数 = %d，要 2", len(cim.Disks))
	}
	if cim.Disks[1].SerialNumber != nil {
		t.Errorf("USB 盘的 SerialNumber 是 null，要解成 nil 才能走「读不到」那档")
	}
	if cim.Disks[0].SerialNumber == nil || *cim.Disks[0].SerialNumber != "S6ZANE0R123456" {
		t.Errorf("内置盘的序列号解析不对")
	}
	if len(cim.Batt) != 1 || *cim.Batt[0].EstimatedChargeRemaining != 86 {
		t.Fatalf("电池解析不对：%+v", cim.Batt)
	}
	if len(cim.GPU) != 2 {
		t.Fatalf("显卡数 = %d，要 2", len(cim.GPU))
	}
}

// 带 BOM 的输出（PowerShell UTF-8 管道偶发带头）也要认。
func TestParseWinCimToleratesBOM(t *testing.T) {
	if _, err := ParseWinCim("\ufeff" + loadCimWin(t)); err != nil {
		t.Fatalf("带 BOM 的 JSON 不该失败：%v", err)
	}
}

func TestParseWinCimNoOSMeansWholeTripUnread(t *testing.T) {
	// CIM 半瘫的形状：六个键都在、os 是 null。这必须整趟拒绝——
	// 把空数组说成「没有盘、没有电池」是一整屏假话。
	bad := `{"os":null,"cs":null,"cpu":[],"mem":[],"disks":[],"batt":[],"gpu":[]}`
	_, err := ParseWinCim(bad)
	if err == nil {
		t.Fatal("os 为空的输出必须报错，不许把空数组当「没有」")
	}
	if !strings.Contains(err.Error(), "Win32_OperatingSystem") {
		t.Errorf("错误要点名 Win32_OperatingSystem：%v", err)
	}
}

func TestParseWinCimGarbageAndEmpty(t *testing.T) {
	if _, err := ParseWinCim(""); err == nil {
		t.Fatal("空输出必须报错")
	}
	if _, err := ParseWinCim("powershell.exe : 无法将术语识别为…"); err == nil {
		t.Fatal("非 JSON 输出必须报错（PowerShell 被截/报错时印的就是这种）")
	}
}

func TestWinBatteryStateHuman(t *testing.T) {
	cases := map[int64]string{
		1: "放电中", 2: "接着市电", 3: "已充满", 6: "充电中",
	}
	for code, want := range cases {
		if got := winBatteryStateHuman(code); !strings.Contains(got, want) {
			t.Errorf("状态码 %d = %q，要含 %q", code, got, want)
		}
	}
	if got := winBatteryStateHuman(77); !strings.Contains(got, "77") {
		t.Errorf("没见过的状态码要原样带上：%q", got)
	}
}

func TestWinRunTimeHuman(t *testing.T) {
	// 71582788 是微软的「未知/接电」哨兵值：按秒换算成 827 天是编造。
	if got := winRunTimeHuman(71582788); !strings.Contains(got, "不适用") {
		t.Errorf("哨兵值要按不适用处理：%q", got)
	}
	if got := winRunTimeHuman(600); !strings.Contains(got, "10 分钟") {
		t.Errorf("600 秒要翻成 10 分钟：%q", got)
	}
}

// 取数脚本与 Source 必须同源：脚本改了而出处没改，界面上的出处就是假话。
func TestWinPSCmdShape(t *testing.T) {
	name, args := winPSCmd()
	if name != "powershell" {
		t.Errorf("执行器 = %q（Windows PowerShell 5.1 系统自带，pwsh 不保证在）", name)
	}
	if len(args) != 4 || args[0] != "-NoProfile" || args[1] != "-NonInteractive" {
		t.Fatalf("参数形状不对：%v", args)
	}
	for _, want := range []string{"UTF8", "Win32_OperatingSystem", "Win32_Processor",
		"Win32_PhysicalMemory", "Win32_DiskDrive", "Win32_Battery", "Win32_VideoController",
		"ConvertTo-Json"} {
		if !strings.Contains(args[3], want) {
			t.Errorf("脚本里缺 %s：%s", want, args[3])
		}
	}
	if winSrcPS != name+" -NoProfile -NonInteractive（Win32 CIM 六个类一次问全）" {
		t.Errorf("Fact.Source 与取数命令不同源：%q", winSrcPS)
	}
}
