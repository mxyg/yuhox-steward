package tray

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/windows"
)

// 下面这份 raw 是 2026-09-28 本机真读数的 21 扇 layer 25 窗口，一格都没编：
// 归属名字、x、宽、高都是 CGWindowList 当场给的。改过的只有两处，都不影响判定：
// pid 换成本地造的连续号（真 pid 每次读都变，控制中心被我重启一次就从 542 变 17311，
// 拿它当身份会做出"同一家在两台机器上算两家"的判词），可执行路径里的家目录换成
// /Users/example（真路径带本机用户名）。
//
// 期望值全部按这份表手算，不是跑一遍代码抄回来的：
//
//	x 从右往左：1907/1873/1803/1761 控制中心(苹果) 1841 聚焦(苹果) 1717 TextInputMenuAgent(苹果)
//	1679 SystemUIServer(苹果) 1445 PasswordsMenuBarExtra(苹果，comm 是反向域名不是路径)
//	1641 微信 1571 LemonMonitor 1533 PostgresMenuHelper 1478 钉钉 1411 贝锐向日葵 1373 ToDesk
//	297 百度输入法 259 昱弘设备管家 0 UTM 0 与 0 WPS(两格) —— 第三方
//	333 宽 1040 昱弘播控 = 整条覆盖层；百度输入法另有一格 0×0 = 没尺寸的占位窗
//	→ 图标 19 格（苹果 8 + 第三方 11）、覆盖层 1、占位窗 1、16 家
func liveRaw() []windows.WindowRaw {
	row := func(owner string, pid, num, x, w, h int) windows.WindowRaw {
		return windows.WindowRaw{
			Owner: owner, Pid: pid, Number: num, Layer: menuLayer,
			Bounds: windows.Rect{X: x, Y: 0, W: w, H: h},
		}
	}
	return []windows.WindowRaw{
		row("控制中心", 1, 101, 1907, 151, 43),
		row("控制中心", 1, 102, 1873, 34, 43),
		row("聚焦", 2, 103, 1841, 32, 43),
		row("控制中心", 1, 104, 1803, 38, 43),
		row("控制中心", 1, 105, 1761, 42, 43),
		row("TextInputMenuAgent", 3, 106, 1717, 44, 43),
		row("SystemUIServer", 4, 107, 1679, 38, 43),
		row("微信", 5, 108, 1641, 38, 43),
		row("LemonMonitor", 6, 109, 1571, 70, 43),
		row("PostgresMenuHelper", 7, 110, 1533, 38, 43),
		row("钉钉", 8, 111, 1478, 55, 43),
		row("PasswordsMenuBarExtra", 9, 112, 1445, 33, 43),
		row("贝锐向日葵", 10, 113, 1411, 34, 43),
		row("ToDesk", 11, 114, 1373, 38, 43),
		row("昱弘播控", 12, 115, 333, 1040, 43),
		row("百度输入法", 13, 116, 297, 36, 43),
		row("昱弘设备管家", 14, 117, 259, 38, 43),
		row("UTM", 15, 118, 0, 32, 43),
		row("WPS Office Service", 16, 119, 0, 32, 43),
		row("百度输入法", 13, 120, 0, 0, 0),
		row("WPS Office Service", 16, 121, 0, 48, 43),
	}
}

func liveExe() map[int]string {
	return map[int]string{
		1:  "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter",
		2:  "/System/Library/CoreServices/Spotlight.app/Contents/MacOS/Spotlight",
		3:  "/System/Library/CoreServices/TextInputMenuAgent.app/Contents/MacOS/TextInputMenuAgent",
		4:  "/System/Library/CoreServices/SystemUIServer.app/Contents/MacOS/SystemUIServer",
		5:  "/Applications/WeChat.app/Contents/MacOS/WeChat",
		6:  "/Applications/Tencent Lemon.app/Contents/Library/LoginItems/LemonMonitor.app/Contents/MacOS/LemonMonitor",
		7:  "/Applications/Postgres.app/Contents/MacOS/PostgresMenuHelper.app/Contents/MacOS/PostgresMenuHelper",
		8:  "/Applications/DingTalk.app/Contents/MacOS/DingTalk",
		9:  "com.apple.Passwords.MenuBarExtra",
		10: "/Applications/AweSun.app/Contents/MacOS/AweSun",
		11: "/Applications/ToDesk.app/Contents/MacOS/ToDesk",
		12: "/Users/example/stage/node_modules/electron/dist/Electron.app/Contents/MacOS/Electron",
		13: "/Library/Input Methods/BaiduIM.app/Contents/MacOS/BaiduIM",
		14: "/Users/example/build/昱弘设备管家.app/Contents/MacOS/steward-ui",
		15: "/Applications/UTM.app/Contents/MacOS/UTM",
		16: "/Applications/wpsoffice.app/Contents/SharedSupport/wpscloudsvr.app/Contents/MacOS/wpscloudsvr",
	}
}

func build(t *testing.T, in Input) Report {
	t.Helper()
	return Build(in, 12, "2026-09-28T10:00:00Z")
}

func Test真读数那21格算出19格图标(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), RawTotal: 214, Exe: liveExe(),
		ManageNote: "macOS 收起图标没有我们能用的口子"})
	if len(rep.Items) != 21 {
		t.Errorf("搬回来 %d 格，要 21 格（真读数就是 21 扇 layer 25）", len(rep.Items))
	}
	if rep.Icons != 19 || rep.Overlays != 1 || rep.Placeholders != 1 {
		t.Errorf("形状数不对：图标 %d 覆盖层 %d 占位 %d，要 19/1/1", rep.Icons, rep.Overlays, rep.Placeholders)
	}
	if rep.Owners != 16 {
		t.Errorf("一家挂两格在本机是真事，家数要 16，实测 %d", rep.Owners)
	}
	if rep.AppleCount != 8 || rep.ThirdPartyCount != 11 || rep.UnknownOwnerCount != 0 {
		t.Errorf("归属分布不对：苹果 %d 第三方 %d 读不到 %d，要 8/11/0",
			rep.AppleCount, rep.ThirdPartyCount, rep.UnknownOwnerCount)
	}
	// 那句人话整句钉：单位（格）和家数同时出现在一句里，最容易印成加总对不上的那句。
	want := "菜单栏上 19 格图标（苹果自带 8 格、第三方 11 格），来自 16 家；另有 1 条整条覆盖层、1 格没尺寸的占位窗；macOS 收起图标没有我们能用的口子"
	if rep.Line != want {
		t.Errorf("line 不对：\n got %q\nwant %q", rep.Line, want)
	}
	if rep.Scope != "菜单栏那一层（layer 25）21 格，来自整张清单的 214 扇" {
		t.Errorf("scope 不对：%q", rep.Scope)
	}
	if rep.Manageable {
		t.Error("平台给了那句原话，报告里却还写着能动）")
	}
}

// 这一条钉的是我自己刚犯过的错：归属三个数原先数的是全部格子，
// 于是印出「19 格图标（苹果自带 8、第三方 13）」—— 8+13=21 跟 19 对不上。
// 光钉上面那个期望值不够：换个夹具加总照样能错，所以这里直接钉不变式本身。
func Test归属三态加总必须等于图标格数(t *testing.T) {
	raw := liveRaw()
	// 三种格子数各造一档来考：全砍掉图标格、只留覆盖层、只留占位窗，
	// 加总都必须等于图标格数（前两档应当是 0）。
	cases := []struct {
		name string
		raw  []windows.WindowRaw
	}{
		{"真读数原样", raw},
		{"只剩覆盖层", []windows.WindowRaw{raw[14]}},
		{"只剩占位窗", []windows.WindowRaw{raw[19]}},
		{"一格都没有", nil},
	}
	for _, c := range cases {
		rep := build(t, Input{Raw: c.raw, Exe: liveExe()})
		if got := rep.AppleCount + rep.ThirdPartyCount + rep.UnknownOwnerCount; got != rep.Icons {
			t.Errorf("%s：归属三态加起来 %d，图标格 %d，对不上", c.name, got, rep.Icons)
		}
		if rep.Icons+rep.Overlays+rep.Placeholders != len(rep.Items) {
			t.Errorf("%s：三种形状加起来 %d，格子总数 %d，对不上",
				c.name, rep.Icons+rep.Overlays+rep.Placeholders, len(rep.Items))
		}
	}
}

// 归属读不到必须单独是一态。这一档在本机不是假设：ps 少一列、或者某一家是
// 我们认不出的形状（不是路径也不是域名）都会落到这里。
func Test归属读不到不许悄悄算进第三方(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: map[int]string{}, ExeErr: "ps 没输出"})
	if rep.UnknownOwnerCount != 19 {
		t.Errorf("归属读不到要 19 格，实测 %d", rep.UnknownOwnerCount)
	}
	if rep.AppleCount != 0 || rep.ThirdPartyCount != 0 {
		t.Errorf("归属都没读到还分出苹果 %d 第三方 %d，那是界面自己编的", rep.AppleCount, rep.ThirdPartyCount)
	}
	if !strings.Contains(rep.Line, "其中 19 格归属读不到") {
		t.Errorf("line 里没把「归属读不到」说出来：%q", rep.Line)
	}
	if len(rep.Errors) != 1 || rep.Errors[0] != "ps 没输出" {
		t.Errorf("采集那句原话丢了，errors=%v", rep.Errors)
	}
}

// 一家挂几格、一格属于哪家，全靠 owner 名对上。这里钉的是"家数按 owner 去重、
// 格数不去重"：真读数里控制中心一家 4 格、WPS 一家 2 格、百度输入法 2 格。
func Test一家几格与几家是两件事(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe()})
	byOwner := map[string]int{}
	for _, it := range rep.Items {
		byOwner[it.Owner]++
	}
	if byOwner["控制中心"] != 4 || byOwner["WPS Office Service"] != 2 || byOwner["百度输入法"] != 2 {
		t.Errorf("一家几格数错了：%v", byOwner)
	}
	if rep.Owners != len(byOwner) {
		t.Errorf("Owners=%d，按 owner 去重是 %d", rep.Owners, len(byOwner))
	}
}

// 顺序是给人对着屏幕看的：从右往左。真菜单栏从右边长起来，最左边那几格
// 恰恰是最容易"挂着但看不见"的，排在最后才对得上人扫屏幕的顺序。
func Test格子按从右往左排(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe()})
	for i := 1; i < len(rep.Items); i++ {
		if rep.Items[i-1].Bounds.X < rep.Items[i].Bounds.X {
			t.Fatalf("第 %d 格 x=%d 比前一格 x=%d 还靠右，序反了",
				i, rep.Items[i].Bounds.X, rep.Items[i-1].Bounds.X)
		}
	}
	if rep.Items[0].Owner != "控制中心" || rep.Items[0].Bounds.X != 1907 {
		t.Errorf("最右那格应是控制中心 x=1907，实测 %s x=%d", rep.Items[0].Owner, rep.Items[0].Bounds.X)
	}
}

// 空清单那句必须是"读不到"，不是"这台机器菜单栏上没东西"。
// 苹果那一层一格都没给时（权限没给、或者这一趟 CGWindowList 塌了），
// 屏幕上印"没东西"就是一次把事故报成结论。
func Test一格都没读到要说读不到(t *testing.T) {
	rep := build(t, Input{Raw: nil, ExeErr: "CGWindowList 返回空"})
	if rep.Scope != "连一份窗口清单都没拿到（按读不到处理，不是「菜单栏上没东西」）" {
		t.Errorf("scope 没落到读不到那句：%q", rep.Scope)
	}
	if rep.Line != rep.Scope {
		t.Errorf("格子为空时 line 要和 scope 同一句，实测 %q", rep.Line)
	}
	if rep.Icons != 0 || rep.Owners != 0 {
		t.Errorf("空清单还数出图标 %d 家 %d", rep.Icons, rep.Owners)
	}
}

// 另一种"一格都没读到"：清单是好的（本机整张 214 扇），但没有一扇挂在 25 层。
// 这一档的成因不是权限，是苹果改了层号或者这台机器的菜单栏真的空着 ——
// 跟上面那一档印同一句话，我们会去查权限，而该查的是自己画的那道线。
func Test层号没命中要单说一句(t *testing.T) {
	other := []windows.WindowRaw{
		{Owner: "微信", Pid: 5, Number: 900, Layer: 0, Bounds: windows.Rect{X: 100, Y: 100, W: 400, H: 300}},
		{Owner: "Dock", Pid: 67, Number: 902, Layer: 20, Bounds: windows.Rect{X: 0, Y: 1259, W: 2056, H: 70}},
	}
	rep := build(t, Input{Raw: other, RawTotal: 214, Exe: liveExe()})
	if !strings.Contains(rep.Scope, "整张窗口清单 214 扇里一格都不在菜单栏那一层（layer 25）") {
		t.Errorf("清单完好、层号没命中时说成了塌路那句：%q", rep.Scope)
	}
	if !strings.Contains(rep.Scope, "不许当成「一切正常」") {
		t.Errorf("那句「该查自己的线」丢了：%q", rep.Scope)
	}
	if rep.Icons != 0 {
		t.Errorf("没有 25 层的格子还数出 %d 格图标", rep.Icons)
	}
}

// 取数那一路补的话（截断、屏数对不上）必须跟着落到 errors 里，
// 和 windows 那一包同一个口径：默默少一半和"一共就这么几格"在报告里长得一模一样。
func Test取数层的截断说明要跟着出去(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(),
		Notes: []string{"窗口清单有 5000 扇，这一趟只搬了前 4000 扇（兜底上限）"}})
	if len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "只搬了前 4000 扇") {
		t.Errorf("截断那句话没进 errors：%v", rep.Errors)
	}
}

// 平台那句"这一版只看不动"归 scope，不掺进 line：
// line 是人扫一眼要看到的数，范围声明长到把它挤掉就没人读了。
func Test范围声明只进scope不进line(t *testing.T) {
	rep := build(t, Input{Raw: liveRaw(), Exe: liveExe(),
		ScopeNote: "不点别人的菜单、不挪图标位置、不改系统的显隐设置"})
	if !strings.HasSuffix(rep.Scope, "不改系统的显隐设置") {
		t.Errorf("范围声明没跟着 scope 出去：%q", rep.Scope)
	}
	if strings.Contains(rep.Line, "不挪图标位置") {
		t.Errorf("范围声明混进了 line：%q", rep.Line)
	}
}

// 能动与不能动是平台那一半说的话，界面只看这一对字段。
// 空串=能动（Windows 那一半），非空=不能动且原因原话要出现在 line 末尾。
func Test能不能动手由平台给原话(t *testing.T) {
	can := build(t, Input{Raw: liveRaw(), Exe: liveExe()})
	if !can.Manageable || can.ManageNote != "" {
		t.Errorf("没给理由却写着不能动：manageable=%v note=%q", can.Manageable, can.ManageNote)
	}
	if strings.Contains(can.Line, "没有我们能用的口子") {
		t.Error("平台没说不能动，界面这句从哪来的？")
	}
	cannot := build(t, Input{Raw: liveRaw(), Exe: liveExe(), ManageNote: "写进去会被系统改回来"})
	if cannot.Manageable {
		t.Error("平台已经说了不能动，报告里还标 manageable=true")
	}
	if !strings.HasSuffix(cannot.Line, "写进去会被系统改回来") {
		t.Errorf("那句原话没进 line 末尾：%q", cannot.Line)
	}
}

// 覆盖层与占位窗各判各的：这两条线是本机实测宽度分布逼出来的
// （真图标 32~70、时钟簇 151、播控那条 1040），跨过线一格就要重新对表。
func Test形状那道线钉在实测分布的空档里(t *testing.T) {
	cases := []struct {
		w, h int
		want Shape
		why  string
	}{
		{32, 43, ShapeIcon, "真图标最窄那一档（UTM、聚焦）"},
		{70, 43, ShapeIcon, "真图标最宽那一档（LemonMonitor 网速两行）"},
		{151, 43, ShapeIcon, "苹果那组时钟簇，看得见，不许判成覆盖层"},
		{200, 43, ShapeIcon, "线本身：等于线还不算覆盖层"},
		{1040, 43, ShapeOverlay, "昱弘播控那条整条铺开的"},
		{38, 0, ShapePlaceholder, "百度输入法那格 0×0"},
		{0, 43, ShapePlaceholder, "宽 0 同样不许当图标"},
	}
	for _, c := range cases {
		if got := ShapeOf(windows.Rect{X: 100, W: c.w, H: c.h}); got != c.want {
			t.Errorf("%s：判成 %s，要 %s", c.why, got, c.want)
		}
	}
}

// 归属那三条前缀规则各钉一个真形状，尤其 com.apple. 那条：
// ps 对 launchd 服务给的是反向域名，不是路径。把它当"读不到"会白丢一格苹果自带，
// 把它当第三方更是替苹果编了一句关于别人家的话。
func Test归属三条前缀各钉一个真形状(t *testing.T) {
	cases := []struct {
		exe  string
		want Kind
		why  string
	}{
		{"/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter", KindApple, "苹果 CoreServices 路径"},
		{"com.apple.Passwords.MenuBarExtra", KindApple, "launchd 服务给的是反向域名"},
		{"/Applications/WeChat.app/Contents/MacOS/WeChat", KindThirdParty, "装到 /Applications 的"},
		{"/Library/Input Methods/BaiduIM.app/Contents/MacOS/BaiduIM", KindThirdParty, "输入法住在 /Library 下"},
		{"/Users/example/stage/electron/dist/Electron.app/Contents/MacOS/Electron", KindThirdParty, "家目录里跑起来的开发版"},
		{"", KindUnknown, "ps 没给这一行"},
		{"Core Audio Driver (FilmageAudioDevice.driver)", KindUnknown, "本机 pid 305 的 comm 压根不是路径"},
		{"Electron", KindUnknown, "既不是路径也不是域名，不许硬挑一类"},
	}
	for _, c := range cases {
		if got := Classify(c.exe); got != c.want {
			t.Errorf("%s（%q）判成 %s，要 %s", c.why, c.exe, got, c.want)
		}
	}
}

// 非这一层的格子一格都不许进报告：本机整张清单 214 扇，layer 0 有 96 扇。
// 混进来的话"菜单栏上 19 格"当场变成一句大话。
func Test只搬菜单栏那一层(t *testing.T) {
	raw := append(liveRaw(),
		windows.WindowRaw{Owner: "微信", Pid: 5, Number: 900, Layer: 0, Bounds: windows.Rect{X: 100, Y: 100, W: 400, H: 300}},
		windows.WindowRaw{Owner: "Finder", Pid: 66, Number: 901, Layer: -1, Bounds: windows.Rect{X: 0, Y: 0, W: 2056, H: 1329}},
		windows.WindowRaw{Owner: "Dock", Pid: 67, Number: 902, Layer: 20, Bounds: windows.Rect{X: 0, Y: 0, W: 2056, H: 70}},
	)
	rep := build(t, Input{Raw: raw, Exe: liveExe()})
	if len(rep.Items) != 21 {
		t.Errorf("报告里混进了别的层的格子：%d 格（要 21）", len(rep.Items))
	}
	for _, it := range rep.Items {
		if it.Bounds.W == 400 && it.Owner == "微信" && it.Number == 900 {
			t.Fatal("layer 0 那扇微信窗被当成图标了")
		}
	}
}

// Items 与 Errors 必须是数组而不是 null：界面那一份解码器对 null 数组会整份丢掉。
func Test空报告的两个数组也得是数组(t *testing.T) {
	rep := build(t, Input{Raw: nil, Exe: nil})
	if rep.Items == nil {
		t.Error("Items 是 nil（JSON 里会印成 null，界面那份解码器接不住）")
	}
	if rep.Errors == nil {
		t.Error("Errors 是 nil，同上")
	}
}
