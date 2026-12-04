package tray

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/yuhox/steward/internal/windows"
)

// 下面这几句是「能不能动手」的原话，界面只照抄。改措辞要连测试一起改。
const (
	NoteAppleClose   = "苹果自带的这一格不从这里关：关它等于动系统组件。"
	NoteSelfClose    = "这是设备管家自己的格子：关掉等于把管家退出，不从这里关。"
	NoteUnknown      = "归属读不到，不许猜该关哪一家。"
	NoteNotIcon      = "这一格不是图标（覆盖层或占位窗），不作为开关对象。"
	NoteNeedAX       = "把图标藏起来但让应用继续跑，需要辅助功能权限。"
	NoteHidden       = "已经记在隐藏名单里（应用还在跑，随时可以再显示）。"
	NoteHiddenAbsent = "记在隐藏名单里；这一趟菜单栏上没有它的窗口（这类格子用到时才出现，出现时会自动收起来）。"
	NoteNoAXExtra    = "这一格没有交给辅助功能，藏不了。"
	NoteReadyAX      = "菜单栏图标可以隐藏（含苹果自带的）；第三方还可以关掉对应应用。苹果自带的不从这里关。"
	NoteNeedAXLong   = "第三方图标可以关掉对应应用；把图标藏起来（含苹果自带的）需要辅助功能权限（系统会弹窗，或到「系统设置 › 隐私与安全性 › 辅助功能」里放行昱弘设备管家，放行后可能要再开一次本软件）。苹果自带的不从这里关。"
	NoteNoTarget     = "这一台没有可以关或藏的图标。"
)

// Extra 是辅助功能里「菜单栏额外项」的一格。CG 窗口矩形和它不是同一把尺子：
// 本机 2026-11-15 实测窗口常见 43 点高，AX 图标约 22 点，宽也常差 8–16 点，
// 按四边 12 点去对会整格对不上、图标挪不走。
type Extra struct {
	X, Y, W, H float64
	ID         string
	Title      string
	Desc       string
}

// 横坐标容差：本机控制中心各格 CG 与 AX 的左缘差大约 4–8 点。
const extraMaxDx = 24.0

// MatchExtraIndex 按横坐标重叠对上最接近的一格。高度故意不计：
// CG 窗口是整条菜单栏高，AX 是图标本体。对不上返回 -1。
func MatchExtraIndex(x, y, w, h int, extras []Extra) int {
	_ = y
	_ = h
	best := -1
	bestDx := math.MaxFloat64
	bestDw := math.MaxFloat64
	b0, b1 := float64(x), float64(x+w)
	for i, ex := range extras {
		dx := math.Abs(ex.X - float64(x))
		if dx > extraMaxDx {
			continue
		}
		a0, a1 := ex.X, ex.X+ex.W
		if a1 < b0 || b1 < a0 {
			continue
		}
		dw := math.Abs(ex.W - float64(w))
		if best < 0 || dx < bestDx || (dx == bestDx && dw < bestDw) {
			best = i
			bestDx = dx
			bestDw = dw
		}
	}
	return best
}

// IsSelf 认的是我们自己的壳。Pid 每次启动都会变，不能当身份。
func IsSelf(it Item) bool {
	if it.Owner == "昱弘设备管家" {
		return true
	}
	exe := it.Exe
	switch {
	case strings.Contains(exe, "昱弘设备管家.app"),
		strings.Contains(exe, "com.yuhox.steward"),
		strings.HasSuffix(exe, "/steward-ui"),
		strings.Contains(exe, "/Steward.app/"):
		return true
	default:
		return false
	}
}

// ItemKey 是隐藏名单里的身份：用盘上的路径（或归属名），不用 pid、也不用窗口号。
// 同一家第三方的两格（本机 WPS 就是这样）共用一把钥匙，关一次、藏一次，两格一起算。
// 苹果自带的同一进程常挂多格（控制中心的时钟、Wi-Fi、电池），钥匙在 Annotate 里
// 再按辅助功能的 identifier 拆开，免得藏一格把全家都挪走。
func ItemKey(it Item) string {
	if it.Exe != "" {
		return it.Exe
	}
	if it.Owner != "" {
		return "owner:" + it.Owner
	}
	return ""
}

func appleCellKey(base string, ex *Extra, x int) string {
	if ex != nil {
		if id := strings.TrimSpace(ex.ID); id != "" {
			return id
		}
		if t := strings.TrimSpace(ex.Title); t != "" {
			return base + "#" + t
		}
		if d := extraLabel(ex.Desc); d != "" {
			return base + "#" + d
		}
	}
	if base == "" {
		return fmt.Sprintf("x=%d", x)
	}
	return fmt.Sprintf("%s#x=%d", base, x)
}

// extraLabel 只取描述里逗号/顿号前的短名（「电池」「Wi-Fi」），不要整句状态。
func extraLabel(desc string) string {
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return ""
	}
	for _, sep := range []string{"，", ",", "、", " "} {
		if i := strings.Index(desc, sep); i > 0 {
			desc = desc[:i]
			break
		}
	}
	desc = strings.TrimSpace(desc)
	if desc == "" || utf8.RuneCountInString(desc) > 24 {
		return ""
	}
	return desc
}

// AnnotateOpts 是给报告逐格打上「能不能关、能不能藏」的材料。
type AnnotateOpts struct {
	Hidden map[string]bool
	// HiddenItems 是隐藏名单原文。格子藏到屏外后，CG 矩形还在原位、AX 已经在 -20000，
	// 对不上 identifier 时，要用名单里记下的原位把「已隐藏、可以再显示」认回来。
	HiddenItems []HiddenItem
	AxTrusted   bool
	// Extras 按 pid 列出这一趟辅助功能里的格子。nil 表示没去问（测试夹具，或还没放行）；
	// 有这个 pid 但切片为空，表示问过了、这一家没有可访问的额外项。
	Extras map[int][]Extra
}

// Annotate 在 Build 之后打能力标记，不改格子的归属与形状（那两样已经由纯函数钉死）。
func Annotate(rep *Report, opt AnnotateOpts) {
	if opt.Hidden == nil {
		opt.Hidden = map[string]bool{}
	}
	hiddenN := 0
	any := false
	seenHidden := map[string]bool{}
	routes := map[string]string{}
	for _, hi := range opt.HiddenItems {
		if hi.Key != "" {
			routes[hi.Key] = hi.RouteOf()
		}
	}
	for i := range rep.Items {
		it := &rep.Items[i]
		it.Key = ItemKey(*it)
		unmatched := false
		var ex *Extra
		if extras, listed := opt.Extras[it.Pid]; listed && it.Shape == ShapeIcon && it.Pid > 0 {
			if idx := MatchExtraIndex(it.Bounds.X, it.Bounds.Y, it.Bounds.W, it.Bounds.H, extras); idx >= 0 {
				ex = &extras[idx]
			} else {
				unmatched = true
			}
		}
		if it.Kind == KindApple && it.Shape == ShapeIcon {
			it.Key = appleCellKey(ItemKey(*it), ex, it.Bounds.X)
		}
		// 辅助功能认出的名字一起带上：控制中心一家的归属全是「控制中心」，
		// 分不出哪格是谁；描述里的短名（「音频和视频控制」「电池」）才是给人看的。
		if ex != nil {
			if t := strings.TrimSpace(ex.Title); t != "" {
				it.Label = t
			} else {
				it.Label = extraLabel(ex.Desc)
			}
		}
		it.Hidden = it.Key != "" && opt.Hidden[it.Key]
		if !it.Hidden {
			if hi, ok := matchHiddenHome(*it, opt.HiddenItems); ok {
				// 位置只是认回的兜底：辅助功能已经认出这一格是谁（有 identifier）
				// 而名单记的是别家时，不许拿位置压过身份 —— 图标挪个位置，
				// 这条就会把别的格错标成「已隐藏」。两种情况分开判，别并成一句。
				if ex == nil || strings.TrimSpace(ex.ID) == "" || ex.ID == hi.Key {
					it.Key = hi.Key
					it.Hidden = true
					// 屏外的 AX 格对不上当前 CG 矩形，但不能改口说「藏不了」。
					unmatched = false
				}
			}
		}
		if it.Hidden {
			it.Route = routes[it.Key]
			hiddenN++
			seenHidden[it.Key] = true
		}
		fillCap(it, opt.AxTrusted, unmatched)
		if it.CanHide || it.CanClose {
			any = true
		}
	}
	for _, hi := range leftoverHidden(opt.HiddenItems, seenHidden) {
		it := itemFromHidden(hi)
		it.Phantom = true
		it.Label = hi.Label
		it.Route = hi.RouteOf()
		fillCap(&it, opt.AxTrusted, false)
		rep.Items = append(rep.Items, it)
		hiddenN++
		if it.CanHide || it.CanClose {
			any = true
		}
	}
	rep.AxTrusted = opt.AxTrusted
	rep.HiddenCount = hiddenN
	if any {
		rep.Manageable = true
		rep.ManageNote = NoteReadyHide
	} else {
		rep.Manageable = false
		if rep.ManageNote == "" {
			rep.ManageNote = NoteNoTarget
		}
	}
	rep.Line = line(*rep)
}

func fillCap(it *Item, ax, unmatched bool) {
	it.CanHide = false
	it.CanClose = false
	it.HideNote = ""
	it.CloseNote = ""
	if it.Shape != ShapeIcon {
		it.HideNote = NoteNotIcon
		it.CloseNote = NoteNotIcon
		return
	}
	if it.Kind == KindUnknown || (it.Kind != KindApple && it.Key == "") {
		it.HideNote = NoteUnknown
		it.CloseNote = NoteUnknown
		return
	}
	if it.Kind == KindApple {
		it.CloseNote = NoteAppleClose
	} else if IsSelf(*it) {
		it.CloseNote = NoteSelfClose
	} else {
		it.CanClose = true
	}
	// 已经记在隐藏名单里的格子要能再显示，哪怕原来那条路后来被证明看不见效果。
	if it.Hidden {
		it.CanHide = true
		// 名单里补出来的那条这一趟没有窗口：它不是「已经收起来了」，
		// 是「现在压根不在」—— 两种话不说清，人会以为盖板盖错了地方。
		// 收纳区那条要照实说「图标不在菜单栏上、点收纳格能临时显示」，
		// 不许拿盖板时代那句「记在名单里」含糊过去。
		switch {
		case it.Phantom:
			it.HideNote = NoteHiddenAbsent
		case it.Route == RouteStash:
			it.HideNote = NoteHiddenStash
		default:
			it.HideNote = NoteHidden
		}
		return
	}
	_ = ax
	_ = unmatched
	r := HideRouteOf(*it)
	if r.Kind != HideUnavailable {
		it.CanHide = true
		return
	}
	it.HideNote = r.Note
}

// matchHiddenHome 用名单里记下的原位，把已经挪到屏外的格子认回当前清单里还在原位的 CG 窗。
func matchHiddenHome(it Item, hidden []HiddenItem) (HiddenItem, bool) {
	if it.Shape != ShapeIcon {
		return HiddenItem{}, false
	}
	for _, h := range hidden {
		if h.Key == "" || (h.W <= 0 && h.H <= 0) {
			continue
		}
		same := (h.Owner != "" && it.Owner == h.Owner) || (h.Exe != "" && it.Exe != "" && h.Exe == it.Exe)
		if !same {
			continue
		}
		home := []Extra{{X: float64(h.X), Y: float64(h.Y), W: float64(h.W), H: float64(h.H)}}
		if MatchExtraIndex(it.Bounds.X, it.Bounds.Y, it.Bounds.W, it.Bounds.H, home) >= 0 {
			return h, true
		}
	}
	return HiddenItem{}, false
}

func leftoverHidden(hidden []HiddenItem, seen map[string]bool) []HiddenItem {
	var out []HiddenItem
	for _, h := range hidden {
		if h.Key == "" || seen[h.Key] {
			continue
		}
		out = append(out, h)
	}
	return out
}

func itemFromHidden(h HiddenItem) Item {
	kind := Classify(h.Exe)
	if kind == KindUnknown {
		kind = Classify(h.Key)
	}
	return Item{
		Owner:  h.Owner,
		Bounds: windows.Rect{X: h.X, Y: h.Y, W: h.W, H: h.H},
		Kind:   kind,
		Shape:  ShapeIcon,
		Exe:    h.Exe,
		Key:    h.Key,
		Hidden: true,
	}
}

// FindPids 按钥匙、盘上的路径、归属名，从 ps 的 comm 表里找出还在跑的进程。
// 格子藏到屏外后，CG 清单里可能暂时没有这一格，显示回来只能靠这一路。
func FindPids(exe map[int]string, owner, key, itemExe string) []int {
	base := key
	if i := strings.LastIndex(key, "#"); i >= 0 {
		base = key[:i]
	}
	seen := map[int]bool{}
	var out []int
	add := func(pid int) {
		if pid > 0 && !seen[pid] {
			seen[pid] = true
			out = append(out, pid)
		}
	}
	for pid, path := range exe {
		if path == "" {
			continue
		}
		switch {
		case path == key, path == base, itemExe != "" && path == itemExe:
			add(pid)
		case owner != "" && pathLooksLikeOwner(path, owner):
			add(pid)
		}
	}
	return out
}

func pathLooksLikeOwner(path, owner string) bool {
	if owner == "" {
		return false
	}
	if path == owner || strings.HasSuffix(path, "/"+owner) || strings.HasSuffix(path, owner) {
		return true
	}
	return strings.Contains(path, "/"+owner+".app/") || strings.Contains(path, "/"+owner+"/")
}
