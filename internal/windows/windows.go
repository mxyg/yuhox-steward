// Package windows 是能力矩阵 G 节里「别人的桌面」那一半在 macOS 上的只读审计：
// 此刻屏幕上摊着哪些窗、属于哪几家、有没有窗跑到所有显示器范围外、有没有窗画不出东西。
// （侧栏那一格叫 H，对应关系见 docs/能力矩阵.md「侧栏那一格 ↔ 本文那一节」。）
//
// 三条立身规矩（沿 internal/netaudit、internal/healthcheck 的口径）：
//
//  1. 只读。这一趟不调任何写接口：不置顶别人的窗、不移动不缩放、不整理 Dock 与菜单栏。
//     苹果在这一块也没给公开手段（矩阵 G 节写死了：改别人的窗口 level 无公开 API），
//     所以「处置」那半截界面上只有话、没有片子。
//  2. 取数与判定切开。cgo 那一半只负责把系统给的原始数字搬进 Snapshot（collect_darwin.go），
//     所有结论都在 Build 这个纯函数里算（本文件）。这样最容易出事的那三条假话能在任何机器上考：
//     「没有显示器清单」被算成「每一扇窗都在屏外」、「一份空窗口清单」被算成「这台机器没窗口」、
//     「没给屏幕录制权限」被算成「没有标题」。
//  3. 读不到就说读不到，并且说清是哪一路没读到。空表 + 无说明会被界面读成一句好话。
//
// 判定只看 0 层（kCGWindowLevelNormal，普通应用窗）：菜单栏状态项、桌面层、浮层那些窗
// 的矩形和可见性不归操作者管，把它们算进「屏外」会每天早上一开机就报一轮假案。
// 系统层的窗照样进清单、照样数给出（SystemWindows），只是不下结论。
package windows

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/redact"
)

// 三态那三个词与 F 组同一套（界面用的就是同一个解码器）。
// 有一条用例专门盯着这里别漂：TestWordsMatchHealthcheck。
const (
	StatusOK     = "ok"
	StatusWarn   = "warn"
	StatusUnread = "unread"
)

// appLayer 是普通应用窗那一层。判定只用它。
const appLayer = 0

// Rect 是一个矩形，单位是「点」（CoreGraphics 的全局桌面坐标：原点在主屏左上角，y 往下增大）。
// 窗口清单和显示器边界用的是同一套坐标，所以「在不在屏内」直接比数字就行，不用换算。
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Overlaps 判两个矩形有没有公共面积。贴着边不算（宽或高为 0 的矩形谁也不盖）。
func (r Rect) Overlaps(o Rect) bool {
	if r.W <= 0 || r.H <= 0 || o.W <= 0 || o.H <= 0 {
		return false
	}
	return r.X < o.X+o.W && o.X < r.X+r.W && r.Y < o.Y+o.H && o.Y < r.Y+r.H
}

// Display 是一块显示器。ID 是 CGDirectDisplayID，只在同一台机器这一趟里有意义。
// PixelW/PixelH 是这块屏当前模式的像素尺寸；Retina 上它比逻辑尺寸大一倍，
// 客户问「我的屏到底跑在多少分辨率」要的就是这一格。
// ResolutionKnown 为 false 时不许拿逻辑点当像素印 —— 照着那个数去调分辨率会调错档。
type Display struct {
	ID              int  `json:"id"`
	Main            bool `json:"main"`
	Bounds          Rect `json:"bounds"`
	PixelW          int  `json:"pixelW"`
	PixelH          int  `json:"pixelH"`
	ResolutionKnown bool `json:"resolutionKnown"`
	// Name 是核心给这一行起的那句人话（displayName 算出来的）。
	// 放在同一行里而不是另发一份平行数组：界面数几块屏和印几块屏才是同一件事。
	Name string `json:"name"`
}

// WindowRaw 是系统交回来的那一行原始数据（cgo 层的形状，不含任何结论）。
type WindowRaw struct {
	Owner  string
	Pid    int
	Number int
	Layer  int
	Bounds Rect
	Alpha  float64
	Title  string
}

// Snapshot 是一趟取数的全部材料。ListErr / DisplayErr 是那两路自己说的话：
// 空切片加上错误串就是「这一路没读到」，界面据此决定印哪一句。
type Snapshot struct {
	Windows        []WindowRaw
	Displays       []Display
	TitlesReadable bool
	ListErr        string
	DisplayErr     string
	// Notes 是取数那一层不得不补的话（"清单太长，只搬了前 N 扇"）。
	// 截断必须留话：默默少一半和"一共就这么几扇"在报告里长得一模一样。
	Notes []string
}

// Window 是落到报告里的一扇窗：原始数据加三条派生标记。
type Window struct {
	Owner         string  `json:"owner"`
	Pid           int     `json:"pid"`
	Number        int     `json:"number"`
	Layer         int     `json:"layer"`
	AppWindow     bool    `json:"appWindow"` // 0 层：这一扇归判定管
	Bounds        Rect    `json:"bounds"`
	Alpha         float64 `json:"alpha"`
	Title         string  `json:"title"`
	TitleRedacted bool    `json:"titleRedacted"` // 标题里的凭证在读取层就被换掉了
	OnDisplay     bool    `json:"onDisplay"`     // 与任一显示器有公共面积
	DisplayKnown  bool    `json:"displayKnown"`  // 有可用的显示器清单，OnDisplay 才有意义
	Offscreen     bool    `json:"offscreen"`
	Ghost         bool    `json:"ghost"`    // 有面积却全透明：画不出东西的普通窗
	ZeroArea      bool    `json:"zeroArea"` // 苹果没给尺寸的那一族，只数不判
}

// AppGroup 是「哪家开了几扇窗」那一行。
type AppGroup struct {
	Owner     string `json:"owner"`
	Windows   int    `json:"windows"`
	Pids      []int  `json:"pids"`
	Offscreen int    `json:"offscreen"`
	Ghost     int    `json:"ghost"`
}

// Finding 是一条结论。字段名与 F 组那份契约一字不差，界面用的就是同一个解码器。
type Finding struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Value  string `json:"value"`
	Source string `json:"source"`
	Fix    string `json:"fix"`
	Group  string `json:"group"`
}

// Report 是 steward windows --json 的那一份契约。
type Report struct {
	GeneratedAt string    `json:"generatedAt"`
	TookMs      int64     `json:"tookMs"`
	Items       []Finding `json:"items"`
	Total       int       `json:"total"`
	Errors      []string  `json:"errors"`
	Line        string    `json:"line"`
	Scope       string    `json:"scope"`
	Worst       string    `json:"worst"`

	Windows        []Window   `json:"windows"`
	Apps           []AppGroup `json:"apps"`
	Displays       []Display  `json:"displays"`
	WindowCount    int        `json:"windowCount"`
	AppWindows     int        `json:"appWindows"`
	SystemWindows  int        `json:"systemWindows"`
	Offscreen      int        `json:"offscreen"`
	Ghost          int        `json:"ghost"`
	ZeroSized      int        `json:"zeroSized"` // 0×0 那一族：数得出，但故意不判
	Titled         int        `json:"titled"`
	TitlesReadable bool       `json:"titlesReadable"`
	DisplayKnown   bool       `json:"displayKnown"`
}

// Build 把一趟取数的材料算成报告。纯函数：不碰系统、不看时钟。
func Build(s Snapshot, tookMs int64, generatedAt string) Report {
	r := Report{
		GeneratedAt:    generatedAt,
		TookMs:         tookMs,
		Errors:         []string{},
		Items:          []Finding{},
		Windows:        []Window{},
		Apps:           []AppGroup{},
		Displays:       []Display{},
		TitlesReadable: s.TitlesReadable,
		Scope:          scope(s),
	}

	// 两路材料各自塌各自的那半截：窗口清单塌了不影响显示器的话，反之也一样。
	listOK := s.ListErr == "" && len(s.Windows) > 0
	r.DisplayKnown = s.DisplayErr == "" && len(s.Displays) > 0

	if r.DisplayKnown {
		for _, d := range s.Displays {
			d.Name = displayName(d)
			r.Displays = append(r.Displays, d)
		}
	}
	if s.ListErr != "" {
		r.Errors = append(r.Errors, "窗口清单："+s.ListErr)
	}
	if s.DisplayErr != "" {
		r.Errors = append(r.Errors, "显示器清单："+s.DisplayErr)
	}
	if len(s.Windows) == 0 && s.ListErr == "" {
		r.Errors = append(r.Errors, "窗口清单：系统答了一份空表（这台机器不可能一扇窗都没有）")
	}
	r.Errors = append(r.Errors, s.Notes...)

	for _, w := range s.Windows {
		dw := derive(w, s.Displays, r.DisplayKnown)
		if dw.TitleRedacted {
			r.Errors = append(r.Errors, fmt.Sprintf("%s 的窗标题里有凭证形状，已在读取层换掉", dw.Owner))
		}
		r.Windows = append(r.Windows, dw)
		if dw.AppWindow {
			r.AppWindows++
			if dw.ZeroArea {
				r.ZeroSized++
			}
			if dw.Offscreen {
				r.Offscreen++
			}
			if dw.Ghost {
				r.Ghost++
			}
		} else {
			r.SystemWindows++
		}
		if strings.TrimSpace(dw.Title) != "" {
			r.Titled++
		}
	}
	r.WindowCount = len(r.Windows)
	if listOK {
		r.Apps = groupByApp(r.Windows)
	}

	r.Items = []Finding{
		fList(r),
		fDisplays(s, r),
		fOffscreen(r),
		fGhost(r),
		fTitles(s, r),
	}
	r.Total = len(r.Items)
	r.Worst = worst(r.Items)
	r.Line = line(r, listOK)
	return r
}

// BuildWith 给取数那一层用：材料、用时、「此刻」。
func BuildWith(s Snapshot, tookMs int64, now time.Time) Report {
	return Build(s, tookMs, now.Format(time.RFC3339))
}

func derive(w WindowRaw, ds []Display, displayKnown bool) Window {
	out := Window{
		Owner: w.Owner, Pid: w.Pid, Number: w.Number, Layer: w.Layer,
		Bounds: w.Bounds, Alpha: w.Alpha, AppWindow: w.Layer == appLayer,
		DisplayKnown: displayKnown,
	}
	// 有没有面积是这一格的分水岭（本机 2026-09-28 真机读数：188 扇里 9 扇 0×0）：
	// 输入法、拼写检查、缩略图服务那类后台辅助窗就没有尺寸，
	// 按矩形比它们永远"在屏外"，按 alpha 看它们又永远"透明"——两条判据一起报九条假案。
	// 所以：零面积只数不判（ZeroSized，并在清单那条里说出来），两条判据只认有面积的窗。
	hasArea := w.Bounds.W > 0 && w.Bounds.H > 0
	if out.AppWindow {
		out.ZeroArea = !hasArea
		out.Ghost = hasArea && w.Alpha <= 0
	}
	if displayKnown {
		for _, d := range ds {
			if w.Bounds.Overlaps(d.Bounds) {
				out.OnDisplay = true
				break
			}
		}
		out.Offscreen = out.AppWindow && hasArea && !out.OnDisplay
	}
	// 凭证在落地这一刻就换掉，不留到界面上藏：这一份 JSON 会被贴进工单。
	t, changed := redact.Secrets(w.Title)
	out.Title = t
	out.TitleRedacted = changed
	return out
}

// displayName 是这一趟里唯一给屏起名字的地方。像素尺寸没读到就照实少那一格。
func displayName(d Display) string {
	tag := "副屏"
	if d.Main {
		tag = "主屏"
	}
	size := "像素尺寸读不到"
	if d.ResolutionKnown {
		size = fmt.Sprintf("%d×%d 像素", d.PixelW, d.PixelH)
	}
	return fmt.Sprintf("%s %d：%d×%d 点（%s）", tag, d.ID, d.Bounds.W, d.Bounds.H, size)
}

func groupByApp(ws []Window) []AppGroup {
	idx := map[string]int{}
	// pid 去重必须按「这一家」去重，不能全局去重：同一台机器上两家常共用 pid 区间，
	// 全局那张表会让第二位以后的应用报出空的进程号。
	seen := map[string]bool{}
	apps := []AppGroup{}
	for _, w := range ws {
		i, ok := idx[w.Owner]
		if !ok {
			apps = append(apps, AppGroup{Owner: w.Owner, Pids: []int{}})
			i = len(apps) - 1
			idx[w.Owner] = i
		}
		a := &apps[i]
		a.Windows++
		if w.Offscreen {
			a.Offscreen++
		}
		if w.Ghost {
			a.Ghost++
		}
		k := w.Owner + "/" + fmt.Sprint(w.Pid)
		if w.Pid > 0 && !seen[k] {
			seen[k] = true
			a.Pids = append(a.Pids, w.Pid)
		}
	}
	// 窗多的在前，一样多按名字排：同一台机器连查两次给出同一份顺序，
	// 界面那条「第一名是谁」的判据才不会随采样抖动。
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].Windows != apps[j].Windows {
			return apps[i].Windows > apps[j].Windows
		}
		return apps[i].Owner < apps[j].Owner
	})
	return apps
}

func fList(r Report) Finding {
	return Finding{
		Key: "windows", Title: "屏幕上的窗", Source: "CGWindowListCopyWindowInfo（含不在屏上的那些）",
		Status: func() string {
			if r.WindowCount == 0 {
				return StatusUnread
			}
			return StatusOK
		}(),
		Value: func() string {
			if r.WindowCount == 0 {
				return "读不到（这一趟没拿到窗口清单）"
			}
			tail := ""
			if r.ZeroSized > 0 {
				tail = fmt.Sprintf("；另有 %d 扇没有面积（输入法、拼写检查那类后台辅助窗，苹果没给它们尺寸，故意不判）",
					r.ZeroSized)
			}
			return fmt.Sprintf("共 %d 扇窗：%d 扇是普通应用窗（判定只看这些），%d 扇是菜单栏/桌面/浮层那些系统窗（只数不判）%s",
				r.WindowCount, r.AppWindows, r.SystemWindows, tail)
		}(),
		Fix: "屏外与画不出来两条只判 0 层应用窗；系统窗不归操作者管，故意不下结论",
	}
}

func fDisplays(s Snapshot, r Report) Finding {
	f := Finding{
		Key: "displays", Title: "显示器范围", Source: "CGGetActiveDisplayList + CGDisplayBounds",
	}
	switch {
	case s.DisplayErr != "":
		f.Status = StatusUnread
		f.Value = "读不到（" + s.DisplayErr + "）"
		f.Fix = "没有可用的显示器范围，屏外那一条就判不了 —— 它会跟着这一条一起变成读不到"
	case len(s.Displays) == 0:
		f.Status = StatusUnread
		f.Value = "读不到（系统一块屏都没报出来：无头跑、或远程会话里会这样）"
		f.Fix = "接上屏或用虚拟显示器再查；没有范围的时候，「窗口都挺好」这句话说不出口"
	default:
		f.Status = StatusOK
		names := make([]string, 0, len(r.Displays))
		for _, d := range r.Displays {
			names = append(names, d.Name)
		}
		f.Value = fmt.Sprintf("%d 块屏：%s", len(r.Displays), strings.Join(names, "；"))
		f.Fix = "改排列与缩放这一版不做（能力矩阵 G 节那一行标的是「部分」）"
	}
	return f
}

func fOffscreen(r Report) Finding {
	f := Finding{
		Key: "offscreen", Title: "跑到屏外的窗", Source: "窗口矩形 × 显示器矩形逐个比（同一套全局坐标）",
	}
	switch {
	case !r.DisplayKnown:
		f.Status = StatusUnread
		f.Value = "判不了（没有可用的显示器范围，「在不在屏内」这一回事不存在）"
		f.Fix = "先让「显示器范围」那一条读到，这一条自己就有话了"
	case r.WindowCount == 0:
		f.Status = StatusUnread
		f.Value = "判不了（这一趟没有窗口清单，没有材料）"
	case r.AppWindows == 0:
		f.Status = StatusOK
		f.Value = "没有普通应用窗在屏外 —— 这一趟一扇 0 层窗都没看到，只看到系统窗"
	case r.Offscreen == 0:
		f.Status = StatusOK
		f.Value = fmt.Sprintf("%d 扇有面积的普通应用窗都在某一块屏的范围里（零面积那 %d 扇不比范围，见清单那一条）",
			r.AppWindows-r.ZeroSized, r.ZeroSized)
	default:
		f.Status = StatusWarn
		f.Value = fmt.Sprintf("%d 扇窗落在所有显示器的范围外：%s",
			r.Offscreen, strings.Join(offscreenNames(r.Windows), "、"))
		f.Fix = "把这扇窗拖回屏内，或在那家应用的「窗口」菜单里选中它；" +
			"本软件不动别人的窗口（苹果没给公开手段）"
	}
	return f
}

func fGhost(r Report) Finding {
	f := Finding{
		Key: "ghost", Title: "画不出来的窗", Source: "窗口 alpha 与尺寸（同一趟取数）",
	}
	switch {
	case r.WindowCount == 0:
		f.Status = StatusUnread
		f.Value = "判不了（这一趟没有窗口清单，没有材料）"
	case r.AppWindows == 0:
		f.Status = StatusOK
		f.Value = "没有普通应用窗可判 —— 这一趟只看到系统窗"
	case r.Ghost == 0:
		f.Status = StatusOK
		f.Value = fmt.Sprintf("%d 扇有面积的普通应用窗都不透明（零面积那 %d 扇不比这一条）",
			r.AppWindows-r.ZeroSized, r.ZeroSized)
	default:
		f.Status = StatusWarn
		f.Value = fmt.Sprintf("%d 扇普通窗有面积却全透明（画不出任何东西）：%s",
			r.Ghost, strings.Join(ghostNames(r.Windows), "、"))
		f.Fix = "这种窗占着窗口菜单却点不到；先在那家应用里关掉它，实在关不掉就去 B 组看它属于哪个进程"
		f.Group = "B"
	}
	return f
}

func fTitles(s Snapshot, r Report) Finding {
	f := Finding{
		Key: "titles", Title: "窗标题（这一路要看权限）", Source: "CGWindowListCopyWindowInfo 的标题字段",
	}
	switch {
	case r.WindowCount == 0:
		f.Status = StatusUnread
		f.Value = "判不了（连窗口清单都没有，标题也无从谈起）"
	case !s.TitlesReadable:
		f.Status = StatusUnread
		f.Value = "读不到（没给屏幕录制权限）—— 这一趟报得出是哪家的窗，报不出窗里开着什么；这不是「这台机器没有标题」"
		f.Fix = "在「系统设置 → 隐私与安全性 → 屏幕录制」里放行昱弘设备管家，然后重开这一页"
	default:
		f.Status = StatusOK
		f.Value = fmt.Sprintf("标题读得到：%d 扇窗里 %d 扇带着标题（没带标题的是系统自己不给，不算读不到）",
			r.WindowCount, r.Titled)
		f.Fix = "标题里出现凭证形状的已在读取层换掉，并且在下面说一句，不悄悄改用户的原文"
	}
	return f
}

func offscreenNames(ws []Window) []string {
	out := []string{}
	for _, w := range ws {
		if w.Offscreen {
			out = append(out, fmt.Sprintf("%s（%d,%d %d×%d）", w.Owner,
				w.Bounds.X, w.Bounds.Y, w.Bounds.W, w.Bounds.H))
		}
	}
	return out
}

func ghostNames(ws []Window) []string {
	out := []string{}
	for _, w := range ws {
		if w.Ghost {
			out = append(out, fmt.Sprintf("%s（alpha %.2f，%d×%d）", w.Owner, w.Alpha, w.Bounds.W, w.Bounds.H))
		}
	}
	return out
}

// worst：读不到排在要紧前面（一条没判出来的事，比一条判坏了的事更该先看见）。
// 与 F 页同一个取向，只是这一处的材料由核心自己算好，界面不再判一遍。
func worst(items []Finding) string {
	w := StatusOK
	for _, it := range items {
		if it.Status != StatusOK && it.Status != StatusWarn {
			return StatusUnread
		}
		if it.Status == StatusWarn {
			w = StatusWarn
		}
	}
	return w
}

// Line 是这一趟的一句话总结。空清单那一档必须自己说「读不到」，
// 不许让这句话长成「这台机器没窗口、一切正常」。
func line(r Report, listOK bool) string {
	if !listOK {
		return "读不到：这一趟没拿到窗口清单，屏幕上有什么我们不知道"
	}
	perm := "标题读得到"
	if !r.TitlesReadable {
		perm = "标题读不到（没给屏幕录制权限）"
	}
	screen := "显示器范围读不到"
	if r.DisplayKnown {
		screen = fmt.Sprintf("%d 块屏", len(r.Displays))
	}
	return fmt.Sprintf("这台机器现在有 %s、%d 扇窗（普通应用窗 %d 扇，其中 %d 扇在屏外、%d 扇全透明、%d 扇没有面积；系统窗 %d 扇），%s",
		screen, r.WindowCount, r.AppWindows, r.Offscreen, r.Ghost, r.ZeroSized, r.SystemWindows, perm)
}

// scope 是本产品在这一格里故意没做的事，由核心说出来。
// 写在这里而不是写进界面文案：界面要是自己数「这页少了什么」，
// 「桌面与窗口到底管几件事」就有了第二个答案。权限那一档也一起报：它决定话能说到哪儿。
func scope(s Snapshot) string {
	t := "窗标题读得到"
	if !s.TitlesReadable {
		t = "窗标题读不到（没给屏幕录制权限，这一趟只报得出哪家的窗）"
	}
	return ScopePrefix + t + ScopeSuffix
}

const (
	ScopePrefix = "这一版只看不动：不改别人的窗口层级、不给别人的窗置顶（苹果没给公开 API）、不移动不缩放窗口、" +
		"不整理 Dock 与菜单栏图标，剪贴板历史、快捷键冲突体检、通知与专注模式审计都还没做。这一趟的口径："
	ScopeSuffix = "。判定只针对 0 层普通应用窗；窗口清单与显示器范围是两条独立的路，塌一条只少那一半话。"
)
