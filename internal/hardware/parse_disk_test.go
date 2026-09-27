package hardware

import (
	"strings"
	"testing"
)

func TestParseDiskutilList只把物理盘当一块盘(t *testing.T) {
	refs, err := ParseDiskutilList(fixture(t, "diskutil_list.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var phys []string
	for _, r := range refs {
		if r.Physical {
			phys = append(phys, r.ID)
		}
	}
	if len(phys) != 1 || phys[0] != "disk0" {
		t.Errorf("本机只有一块内置盘（disk3 是合成的 APFS 容器、disk4/5/6 是磁盘镜像）：%v", refs)
	}
	for _, r := range refs {
		if r.ID == "disk3" && r.Physical {
			t.Error("synthesized 容器不能算一块盘：那是把 1 块盘报成 2 块")
		}
		if r.ID == "disk4" && r.Physical {
			t.Error("disk image 不能算物理盘")
		}
	}
	if _, err := ParseDiskutilList(""); err == nil {
		t.Error("空输出必须报错，不是「这台机器没有盘」")
	}
	if _, err := ParseDiskutilList("Could not find disk images.\n"); err == nil {
		t.Error("认不出盘头必须报错")
	}
}

func TestParseDiskutilInfo根卷(t *testing.T) {
	facts := ParseDiskutilInfo(fixture(t, "diskutil_info_root.txt"))
	if len(facts) == 0 {
		t.Fatal("根卷这份真机输出至少该认出一串字段")
	}
	assertHonest(t, "diskutil info /", facts)
	got := map[string]Fact{}
	for _, f := range facts {
		got[f.Key] = f
	}
	if v := got["mount"]; v.Value != "/" {
		t.Errorf("挂载点 got %q want /", v.Value)
	}
	if v := got["smart"]; !v.Measured || !strings.Contains(v.Value, "Verified") {
		t.Errorf("SMART 这一格本机就该读到 Verified：%+v", v)
	} else if !strings.Contains(v.Note, "只给") {
		t.Errorf("Verified 也要说清苹果的口径只有两级：%q", v.Note)
	}
	if v := got["size"]; !v.Measured || !strings.Contains(v.Value, "2.0 TB") || !strings.Contains(v.Value, "1995218165760 字节") {
		t.Errorf("容量要同时给苹果口径与字节原值：%+v", v)
	}
	if v := got["container"]; v.Value != "disk3" {
		t.Errorf("APFS 容器 got %q want disk3", v.Value)
	}
	if v := got["store"]; v.Value != "disk0s2" {
		t.Errorf("物理存储 got %q want disk0s2", v.Value)
	}
	if v := got["location"]; !strings.Contains(v.Value, "Internal") {
		t.Errorf("位置：%+v", v)
	}
}

// 外接/虚拟盘这一格是本任务点名的诚实性场景：disk4 是磁盘镜像，
// 苹果对它直接回答 Not Supported / Info not available。
func TestParseDiskutilInfo苹果不给的就是读不到(t *testing.T) {
	facts := ParseDiskutilInfo(fixture(t, "diskutil_info_disk4_virtual.txt"))
	assertHonest(t, "diskutil info disk4", facts)
	got := map[string]Fact{}
	for _, f := range facts {
		got[f.Key] = f
	}
	sm, ok := got["smart"]
	if !ok {
		t.Fatal("SMART 这一格必须出现在报告里——哪怕是读不到，也不能消失")
	}
	if sm.Measured || sm.Value != "" {
		t.Fatalf("Not Supported 的盘不许报成读到了：%+v", sm)
	}
	if !strings.Contains(sm.Note, "苹果不给") || !strings.Contains(sm.Note, "Not Supported") {
		t.Errorf("读不到（原因）里要带上 diskutil 的原话：%q", sm.Note)
	}
	if ssd, ok := got["ssd"]; !ok || ssd.Measured {
		t.Errorf("Solid State: Info not available 同样只能读不到：%+v", ssd)
	}
	if loc := got["location"]; !loc.Measured || !strings.Contains(loc.Value, "External") {
		t.Errorf("位置是读得到的（苹果答了 External）：%+v", loc)
	}
}

func TestParseDiskutilInfo整盘与坏输出(t *testing.T) {
	facts := ParseDiskutilInfo(fixture(t, "diskutil_info_disk0.txt"))
	assertHonest(t, "diskutil info disk0", facts)
	if len(facts) == 0 {
		t.Fatal("整盘 disk0 该有一串事实")
	}
	// `Could not find disk: /System` 这种一句话输出：认不出任何键 ⇒ 空表，
	// 由调用方落成一条读不到（本机 /System 确实不是独立挂载点）。
	if got := ParseDiskutilInfo("Could not find disk: /System\n"); len(got) != 0 {
		t.Errorf("报错句子不该被当成字段：%v", got)
	}
	if got := ParseDiskutilInfo(""); len(got) != 0 {
		t.Error("空输出就是没有事实，不许造字段")
	}
}

func TestHumanBytesLine两种单位都给(t *testing.T) {
	got := humanBytesLine("2.0 TB (1995218165760 Bytes) (exactly 3896910480 512-Byte-Units)")
	if !strings.Contains(got, "2.0 TB") || !strings.Contains(got, "TiB") || !strings.Contains(got, "1995218165760 字节") {
		t.Errorf("got %q（苹果的 TB 是十进制，必须同时给二进制量与字节原值）", got)
	}
	if v := humanBytesLine("乱七八糟"); v != "乱七八糟" {
		t.Errorf("认不出的形状要原样带回去而不是编一个：%q", v)
	}
}

func TestParseStorageVolumes第二来源(t *testing.T) {
	facts, err := ParseStorageVolumes(fixture(t, "storage_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(facts) == 0 {
		t.Fatal("SPStorageDataType 本机有四个卷，一条都没认出来就是解析器的问题")
	}
	assertHonest(t, "SPStorageDataType", facts)
	var smart, internal int
	for _, f := range facts {
		if strings.HasSuffix(f.Key, ".smart") && f.Measured {
			smart++
		}
		if strings.HasSuffix(f.Key, ".internal") && f.Measured {
			internal++
		}
	}
	if smart == 0 || internal == 0 {
		t.Errorf("SMART 与内置标记都要有第二来源：%d/%d", smart, internal)
	}
	if _, err := ParseStorageVolumes("Storage:\n"); err == nil {
		t.Error("只有一个根段：必须报错，不能报「这台机器没有卷」")
	}
}

func TestParseIOPlatformSerial(t *testing.T) {
	got, err := ParseIOPlatformSerial(fixture(t, "ioreg_expert.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got == "" || strings.Contains(got, "<") {
		t.Errorf("序列号 got %q（十六进制那串 serial-number 不该被吃进来）", got)
	}
	if _, err := ParseIOPlatformSerial(`"model" = <"Mac16,5">`); err == nil {
		t.Error("没有 IOPlatformSerialNumber 就是读不到")
	}
	if _, err := ParseIOPlatformSerial(`"IOPlatformSerialNumber" = ""`); err == nil {
		t.Error("苹果给的是空串也算读不到，不许把空序列号印出去")
	}
}

// ------------------------------------------------------------------ system_profiler 各段

func TestSplitProfilerSections一次调用七段(t *testing.T) {
	secs, err := SplitProfilerSections(fixture(t, "combined_profiler.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hardware", "Power", "Storage", "USB", "Thunderbolt/USB4", "Bluetooth", "Graphics/Displays"} {
		if len(strings.TrimSpace(secs[want])) == 0 {
			t.Errorf("少了 %s 段——Audit 里那几块都靠它喂", want)
		}
	}
	if hw := secs["Hardware"]; !strings.Contains(hw, "MacBook Pro") {
		t.Errorf("Hardware 段被切坏了：%q", firstLine(hw))
	}
	if _, err := SplitProfilerSections(""); err == nil {
		t.Error("空输出必须报错")
	}
	if _, err := SplitProfilerSections("system_profiler: error: unable to open device repo\n"); err == nil {
		t.Error("命令报错那一行必须当读不到，不能当成一段空清单")
	}
	// 分割器只负责「按段切开」，它看不见某一段内部被截断了——那是各段
	// 解析器的职责（见 TestParsePowerData无电池与截断：半份 SPPowerDataType
	// 必须返回 measured=false + 点名缺哪几项，绝不让半份清单悄悄漏过去）。
	if secs, err := SplitProfilerSections("Power:\n    Battery Information:\n      Cycle Cou\n"); err != nil {
		t.Errorf("切分器不该替段解析器下结论：%v", err)
	} else if !strings.Contains(secs["Power"], "Cycle Cou") {
		t.Errorf("半截内容必须原样交给段解析器：%q", secs["Power"])
	}
}

func TestParseHardwareData(t *testing.T) {
	m, err := ParseHardwareData(fixture(t, "hardware_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if m["Model Name"] != "MacBook Pro" || m["Model Identifier"] != "Mac16,5" {
		t.Errorf("机型 got %q/%q", m["Model Name"], m["Model Identifier"])
	}
	if m["Chip"] != "Apple M4 Max" || m["Memory"] != "64 GB" {
		t.Errorf("芯片/内存 got %q/%q", m["Chip"], m["Memory"])
	}
	if m["Serial Number (system)"] == "" {
		t.Error("本机序列号这一行是读得到的，测试要把它和 ioreg 那条对上")
	}
	if _, err := ParseHardwareData("Hardware:\n"); err == nil {
		t.Error("只有一段标题：读不到，不是「这台机器没有型号」")
	}
}

func TestParseSystemProfilerUSB与雷雳(t *testing.T) {
	usb, err := ParseSystemProfiler(fixture(t, "usb_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	assertHonest(t, "USB", usb)
	if len(usb) != 3 {
		t.Fatalf("本机 SPUSBDataType 实测只有 3 条 USB 3.1 总线、没插任何设备，got %d", len(usb))
	}
	for _, f := range usb {
		if !strings.Contains(f.Value, "Host Controller Driver=") {
			t.Errorf("总线要带着它的属性：%+v", f)
		}
	}
	tb, trunc, err := ParseSystemProfilerTrunc(fixture(t, "thunderbolt_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if trunc != 0 {
		t.Errorf("雷雳这段不该触发闸门：%d", trunc)
	}
	assertHonest(t, "Thunderbolt", tb)
	var withSpeed int
	for _, f := range tb {
		if strings.Contains(f.Value, "Speed=Up to 120 Gb/s") {
			withSpeed++
		}
	}
	if withSpeed != 3 {
		t.Errorf("三个雷雳口都该带上速率（无头机器判断插了什么全靠它），got %d", withSpeed)
	}
}

func TestParseSystemProfiler蓝牙把没连和已连分开(t *testing.T) {
	bt, err := ParseSystemProfiler(fixture(t, "bluetooth_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	assertHonest(t, "Bluetooth", bt)
	var ctrl bool
	for _, f := range bt {
		if strings.Contains(f.Label, "Bluetooth Controller") {
			ctrl = true
		}
		if strings.Contains(f.Label, "Not Connected") && !strings.Contains(f.Value, "Minor Type=Keyboard") &&
			strings.Contains(f.Label, "Keychron") {
			t.Errorf("Keychron 该挂在 Not Connected 这条链上说清没连：%+v", f)
		}
	}
	if !ctrl {
		t.Error("蓝牙控制器本身也是一条设备事实")
	}
}

func TestParseSystemProfiler一个节点都没有就报错(t *testing.T) {
	if _, err := ParseSystemProfiler("USB:\n"); err == nil {
		t.Error("只有根段：报错，不许返回空表让界面印「这台机器没插东西」")
	}
	if _, err := ParseSystemProfiler("USB:\n\n    USB 3.1 Bus:\n\n      Host Controlle"); err == nil {
		t.Error("被截断的属性行也要报错（半份清单会被读成「只插了这些」）")
	}
}

// ------------------------------------------------------------------ 无头判定

func TestHeadlessCheck内置屏在线但不是外接(t *testing.T) {
	facts, err := ParseSystemProfiler(fixture(t, "displays_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	assertHonest(t, "Displays", facts)
	connected, evidence := HeadlessCheck(facts)
	if !connected {
		t.Fatalf("本机内屏是 Online: Yes，必须判为有屏：%q", evidence)
	}
	if !strings.Contains(evidence, "内置 1") || !strings.Contains(evidence, "没看到外接显示器") {
		t.Errorf("证据里必须把内置/外接分开说：%q", evidence)
	}
}

func TestHeadlessCheck读不到时不许说没接(t *testing.T) {
	cases := []struct {
		name  string
		facts []Fact
	}{
		{"外设清单整段是空的", nil},
		{"只有别的设备", []Fact{{Key: "dev.usb.bus", Label: "USB", Value: "Speed=Up to 120 Gb/s", Measured: true, Source: "x"}}},
		{"屏幕列出来了但在线状态读不到", []Fact{{
			Key: "display.dell", Label: "显示器", Value: "Display Type=External;Resolution=3840 x 2160",
			Measured: true, Source: "x"}}},
	}
	for _, c := range cases {
		connected, evidence := HeadlessCheck(c.facts)
		if connected {
			t.Errorf("%s：不能凭空判成接了屏", c.name)
		}
		if !strings.HasPrefix(evidence, "读不到（") {
			t.Errorf("%s：这一格的 shipped 答案必须是读不到（原因），got %q", c.name, evidence)
		}
	}
}

func TestHeadlessCheck真的没接屏幕时说没有而不是读不到(t *testing.T) {
	facts := []Fact{{
		Key: "display.none", Label: "显示器", Value: "显卡段读到了，下面没列出任何显示器",
		Measured: true, Source: "system_profiler",
	}}
	connected, evidence := HeadlessCheck(facts)
	if connected {
		t.Error("这段读到了：确实一台屏都没接")
	}
	if strings.HasPrefix(evidence, "读不到") {
		t.Errorf("读到了「没有」就该说没有：%q", evidence)
	}
}

func TestHeadlessCheck外接屏要单独点出来(t *testing.T) {
	facts, _, err := ParseSystemProfilerTrunc("" +
		"Graphics/Displays:\n" +
		"    Apple M4 Max:\n" +
		"      Chipset Model: Apple M4 Max\n" +
		"      Displays:\n" +
		"        DELL U2723QE:\n" +
		"          Display Type: LED Cinema Display\n" +
		"          Resolution: 3840 x 2160 (2.19M)\n" +
		"          Main Display: Yes\n" +
		"          Online: Yes\n" +
		"          Connection Type: Thunderbolt\n")
	if err != nil {
		t.Fatal(err)
	}
	connected, evidence := HeadlessCheck(facts)
	if !connected {
		t.Fatal("外接屏在线就该判有屏")
	}
	if !strings.Contains(evidence, "外接 1") {
		t.Errorf("无头渲染那一行要知道的是外接屏数量：%q", evidence)
	}
}

func TestCompactProps闸门留下的是能下结论的字段(t *testing.T) {
	props := [][2]string{
		{"Series", "C02XYZ"},
		{"Vendor", "Apple"},
		{"Product ID", "0x024F"},
		{"Vendor ID", "0x05AC"},
		{"Speed", "Up to 480 Mb/s"},
		{"Status", "Visible"},
		{"Manufacturer", "Apple Inc."},
		{"Model Number", "A2348"},
		{"Firmware Revision", "1.0"},
		{"Location ID", "1a120000"},
	}
	got := compactProps(props)
	if !strings.Contains(got, "Speed=Up to 480 Mb/s") || !strings.Contains(got, "Status=Visible") {
		t.Errorf("速率/状态要排在前面（它们才是判断插了什么的依据）：%q", got)
	}
	if !strings.Contains(got, "另有 4 条属性没列") {
		t.Errorf("压掉的条数必须说出来，不能默默少：%q", got)
	}
	if n := len(strings.Split(got, "；")); n > MaxPeriphProps+1 {
		t.Errorf("属性条数没压住：%d 段：%q", n, got)
	}
}

func TestPropValue取键值(t *testing.T) {
	v := "Online=Yes；Connection Type=Internal；Resolution=3456 x 2234 Retina"
	if got := PropValue(v, "online"); got != "Yes" {
		t.Errorf("大小写不敏感才对（苹果那几段的大小写不统一）：%q", got)
	}
	if got := PropValue(v, "NoSuch"); got != "" {
		t.Errorf("没有的键给空串：%q", got)
	}
}
