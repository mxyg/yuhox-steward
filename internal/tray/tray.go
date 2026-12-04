// Package tray 管的是"菜单栏 / 系统托盘上挂着哪几家图标"这一格。
//
// 这一包的分工和仓库里别处一样：collect_*.go 只把系统给的那份原始清单搬回来，
// 所有结论都在这个文件里由纯函数算出来 —— 于是"哪一格算图标、哪一家算苹果自带"
// 这些判词可以在任何机器上考，不必真有一台挂着 20 个图标的桌面。
package tray

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yuhox/steward/internal/windows"
)

// menuLayer 是 macOS 上菜单栏项所在的那一层。
//
// 本机 2026-09-28 实测：整张窗口清单 214 扇里，layer 0 有 96 扇（普通应用窗）、
// layer 25 有 21 扇，而这 21 扇的归属一家一家数出来正是菜单栏上那排图标
// （控制中心、聚焦、微信、钉钉、ToDesk……）。用层号而不是"宽度小于多少"认它们，
// 是因为宽度那一头分不清图标和覆盖层（见 overlayWidth 那条实测）。
const menuLayer = 25

// overlayWidth 是"这一格太宽，不像图标"的那道线：200 点。
//
// 出处是本机那 21 扇的真读数：真图标的宽度落在 32~70 点（32、33、34、36、38、42、44、55、70），
// 苹果那组时钟加控制中心的整簇是 151 点，而昱弘播控自己画的那一条是 1040 点
// —— 它铺在菜单栏那一层上，把图标段整个往左推，但它不是一格图标。
// 151 与 1040 之间留了 4 倍多的空档，这道线落在空档里，不靠猜。
const overlayWidth = 200

// Kind 是一家图标归谁。三态硬要求：读不到归属必须单独是一态，不许悄悄算进第三方。
type Kind string

const (
	KindApple      Kind = "苹果自带"
	KindThirdParty Kind = "第三方"
	KindUnknown    Kind = "读不到归属"
)

// Shape 是一格在菜单栏上的形状。三态同样硬：0×0 那一族既不是图标也不是"读不到"，
// 它是苹果给的一个没尺寸的窗口，数进图标里就等于把"这台机器菜单栏很空"这句谎说出来。
type Shape string

const (
	ShapeIcon        Shape = "一格图标"
	ShapeOverlay     Shape = "整条覆盖层"
	ShapePlaceholder Shape = "没尺寸的占位窗"
)

// Item 是一格：归属 + 位置 + 这两条判词。
//
// Pid 只是"这一趟里它是哪个进程"的回指，不许当身份存：本机实测我把控制中心的
// 一个显隐键写了一遍并重启了 ControlCenter，它的 pid 就从 542 变成 17311，
// 而菜单栏上什么都没变。
type Item struct {
	Owner  string       `json:"owner"`
	Pid    int          `json:"pid"`
	Number int          `json:"number"`
	Bounds windows.Rect `json:"bounds"`
	Kind   Kind         `json:"kind"`
	Shape  Shape        `json:"shape"`
	// Exe 是归属那一家在盘上的位置，只用来支撑 Kind，界面上不单独印它：
	// 含非 ASCII 的路径 ps 会打成八进制转义（本机实测我们自己的
	// "/Users/<用户名>/<中文目录>/…/昱弘设备管家" 印出来是 /Users/<用户名>/M-eM^HM^X/...)，
	// 那种串给人看是噪声，判前缀够用（前缀全是 ASCII）。
	Exe string `json:"exe,omitempty"`

	// 下面这一组是动手那一半打上去的标记，Build 里全是零值。
	// Key 是隐藏名单的身份（Exe，没有才用归属名），不是 pid、也不是窗口号。
	Key       string `json:"key,omitempty"`
	CanHide   bool   `json:"canHide"`
	CanClose  bool   `json:"canClose"`
	HideNote  string `json:"hideNote,omitempty"`
	CloseNote string `json:"closeNote,omitempty"`
	Hidden    bool   `json:"hidden"`
	// Label 是这一格给人看的名字：辅助功能描述里的短名（本机实测「音频和视频控制」「电池」）。
	// 归属名对控制中心那一族全是「控制中心」，分不出哪格是谁；隐藏时把名字一起记进名单，
	// 名单里那条才是「藏的是什么」，不是一条只有坐标的影子。
	Label string `json:"label,omitempty"`
	// Phantom 表示这一格是从隐藏名单补出来的：这一趟清单里并没有它的窗口
	// （视频格只在相机使用时才有窗口）。它的矩形是记下的旧位置，
	// 那个位置今天可能摆着别人家的图标 —— 盖板不许照它盖，界面要照实说「现在不在菜单栏上」。
	Phantom bool `json:"phantom,omitempty"`
	// Route 是这一格隐藏走的路线（stash=收纳区 / cover=盖板兜底），
	// 由 Annotate 从名单带出来。壳按它分工：收纳区的归拖拽，盖板的归盖板。
	Route string `json:"route,omitempty"`
}

// Report 是 steward tray --json 的那一份契约。
type Report struct {
	GeneratedAt string `json:"generatedAt"`
	TookMs      int64  `json:"tookMs"`
	Items       []Item `json:"items"`

	Icons        int `json:"icons"`
	Overlays     int `json:"overlays"`
	Placeholders int `json:"placeholders"`
	// Owners 是"几家"，Items 是"几格"：一家挂两格在本机是真事
	// （百度输入法 2 格、WPS 2 格、控制中心 4 格），两个数分开报，界面才说得清是几格几家。
	Owners int `json:"owners"`
	// 归属那三个数只数图标格，且三个加起来必须等于 Icons。
	// 原先它们数的是全部格子，于是本机实测印出「19 格图标，来自 16 家（苹果自带 8、第三方 13）」
	// —— 8+13=21 跟 19 对不上，那句关于别人家的话当场就是错的：
	// 覆盖层与占位窗各占一格被算了进去。三态各自留格，加总才对得上。
	AppleCount        int `json:"appleCount"`
	ThirdPartyCount   int `json:"thirdPartyCount"`
	UnknownOwnerCount int `json:"unknownOwnerCount"`

	// Manageable 与 ManageNote 是"这一台能不能动手"的那一对。
	// 它由平台那一半填，不是界面自己猜：界面上那颗按钮在不在，看的就是这个字段。
	Manageable bool   `json:"manageable"`
	ManageNote string `json:"manageNote"`
	// AxTrusted 是这一趟辅助功能放没放行。没放行时隐藏按钮不摆，关闭仍可做。
	AxTrusted   bool `json:"axTrusted"`
	HiddenCount int  `json:"hiddenCount"`

	// RawTotal 是整张窗口清单几扇。它在这里不是为了好看：
	// 「一格菜单栏图标都没读到」有两种完全不同的成因 —— 连一份清单都没拿到，
	// 还是清单拿到了 214 扇里没一扇挂在 25 层（苹果挪了层号）。
	// 只报"读不到"不报是哪一路，第三种错法（把系统的变化说成用户机器空）就抓不出来。
	RawTotal int      `json:"rawTotal"`
	Errors   []string `json:"errors"`
	Line     string   `json:"line"`
	Scope    string   `json:"scope"`
}

// Input 是纯函数要的全部材料。Exe 是 pid→盘上位置；ExeErr 是那份映射自己说的话
// （空数组只许表示"全都读到了"，缺了就写缺了，界面据此印另一句话）。
type Input struct {
	Raw      []windows.WindowRaw
	RawTotal int
	Exe      map[int]string
	ExeErr   string
	// Notes 是取数那一层不得不补的话（"清单太长，这一趟只搬了前 N 扇"）。
	// 截断必须留话：默默少一半和"一共就这么几格"在报告里长得一模一样。
	Notes []string
	// ManageNote 是平台侧那句"能不能动手"的原话；空串表示这一台能动手。
	ManageNote string
	// ScopeNote 是平台侧那句"这一版只看不动"的原话，跟着 scope 一起出去。
	ScopeNote string
}

// Classify 判一家归谁。规则只有三条，每条都对着本机实测的形状：
//   - /System/ 开头：苹果自己的 CoreServices（控制中心、聚焦、TextInputMenuAgent 全在这一条下）；
//   - com.apple. 开头：launchd 服务的 comm 压根不是路径而是反向域名（本机实测 pid 901
//     的 PasswordsMenuBarExtra 印的就是 com.apple.Passwords.MenuBarExtra）；
//   - 其余以 / 开头的：第三方（/Applications/…、/Library/Input Methods/…、~ 下的开发版都在这条里）；
//   - 空串：读不到 —— 这一态单独留着，不并进第三方。
func Classify(exe string) Kind {
	switch {
	case exe == "":
		return KindUnknown
	case strings.HasPrefix(exe, "/System/"), strings.HasPrefix(exe, "com.apple."):
		return KindApple
	case strings.HasPrefix(exe, "/"):
		return KindThirdParty
	default:
		// 既不是路径也不是域名：那是 ps 给的别的形状（本机没遇到过）。
		// 判"读不到归属"而不是硬挑一类 —— 挑错了界面会跟着说一句关于别人家的假话。
		return KindUnknown
	}
}

// ShapeOf 判一格的形状，用的就是上面那两条实测线。
func ShapeOf(b windows.Rect) Shape {
	switch {
	case b.W <= 0 || b.H <= 0:
		return ShapePlaceholder
	case b.W > overlayWidth:
		return ShapeOverlay
	default:
		return ShapeIcon
	}
}

// Build 把一份原始清单算成报告。
//
// 只搬菜单栏那一层：整张清单 214 扇里 21 扇是这一层，把其余 193 扇一起交给界面，
// 界面就得自己再判一次"哪些算图标"——那是这条线不许有的第二次判定。
func Build(in Input, tookMs int64, generatedAt string) Report {
	rep := Report{
		GeneratedAt: generatedAt,
		TookMs:      tookMs,
		Items:       []Item{},
		Errors:      []string{},
		RawTotal:    in.RawTotal,
		Manageable:  in.ManageNote == "",
		ManageNote:  in.ManageNote,
	}
	if in.ExeErr != "" {
		rep.Errors = append(rep.Errors, in.ExeErr)
	}
	rep.Errors = append(rep.Errors, in.Notes...)
	seen := map[string]bool{}
	for _, w := range in.Raw {
		if w.Layer != menuLayer {
			continue
		}
		exe := in.Exe[w.Pid]
		it := Item{
			Owner: w.Owner, Pid: w.Pid, Number: w.Number, Bounds: w.Bounds,
			Kind: Classify(exe), Shape: ShapeOf(w.Bounds), Exe: exe,
		}
		switch it.Shape {
		case ShapeIcon:
			rep.Icons++
			// 归属三个数只在图标格这一支里加：见 Report 那段注释里那次对不上的加总。
			switch it.Kind {
			case KindApple:
				rep.AppleCount++
			case KindThirdParty:
				rep.ThirdPartyCount++
			case KindUnknown:
				rep.UnknownOwnerCount++
			}
		case ShapeOverlay:
			rep.Overlays++
		case ShapePlaceholder:
			rep.Placeholders++
		}
		if !seen[it.Owner] {
			seen[it.Owner] = true
			rep.Owners++
		}
		rep.Items = append(rep.Items, it)
	}
	// 按 x 从右往左排：菜单栏是从右边往左长的，界面照着这个序印，人扫一眼
	// 就能把屏幕上的顺序和这张表对上；不按这个序的话第一行是屏幕最左边那格，
	// 而最左边恰恰是最容易看不见的那几格。
	sort.SliceStable(rep.Items, func(i, j int) bool {
		return rep.Items[i].Bounds.X > rep.Items[j].Bounds.X
	})
	rep.Scope = scope(rep, in.ScopeNote)
	rep.Line = line(rep)
	return rep
}

// scope 是本产品在这一格里故意没做的事，加上"这一趟读到了什么范围"。
// 由核心说，不由界面自己数这页少了什么。
func scope(rep Report, note string) string {
	tail := ""
	if note != "" {
		tail = "。" + note
	}
	n := len(rep.Items)
	if n == 0 {
		// 两种"一格都没有"分开说：连清单都没有是一路塌了，
		// 清单里有几百扇却没有一层是 25 —— 那是苹果的层号变了，我们的线画错了。
		// 把后者也说成"没读到"会让我们去查权限，而真正该查的是这道判据。
		if rep.RawTotal == 0 {
			return "连一份窗口清单都没拿到（按读不到处理，不是「菜单栏上没东西」）" + tail
		}
		return fmt.Sprintf("整张窗口清单 %d 扇里一格都不在菜单栏那一层（layer %d）："+
			"要么这台机器的菜单栏是空的，要么苹果的层号不再是 25，两种都不许当成「一切正常」",
			rep.RawTotal, menuLayer) + tail
	}
	return fmt.Sprintf("菜单栏那一层（layer %d）%d 格，来自整张清单的 %d 扇%s",
		menuLayer, n, rep.RawTotal, tail)
}

// line 是人话那句。它只报数，不报结论之外的东西：
// 覆盖层与占位窗各留各的数，因为界面要把"另有 1 条整条覆盖层"这句单独说出来
// —— 那一条是把图标挤到看不见的嫌疑人，混进图标数里就没人再去看它。
func line(rep Report) string {
	if len(rep.Items) == 0 {
		return rep.Scope
	}
	s := fmt.Sprintf("菜单栏上 %d 格图标（苹果自带 %d 格、第三方 %d 格），来自 %d 家",
		rep.Icons, rep.AppleCount, rep.ThirdPartyCount, rep.Owners)
	if rep.UnknownOwnerCount > 0 {
		s += fmt.Sprintf("，其中 %d 格归属读不到", rep.UnknownOwnerCount)
	}
	if rep.Overlays > 0 {
		s += fmt.Sprintf("；另有 %d 条整条覆盖层", rep.Overlays)
	}
	if rep.Placeholders > 0 {
		s += fmt.Sprintf("、%d 格没尺寸的占位窗", rep.Placeholders)
	}
	if !rep.Manageable && rep.ManageNote != "" {
		s += "；" + rep.ManageNote
	}
	return s
}
