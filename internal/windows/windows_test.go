package windows

// 这一份考卷只考纯推导那一层（Build）：cgo 那一半在本机上另有一条 live 用例。
// 之所以把判定与取数切开，是因为这里最容易出的假话全在推导里 ——
// 「没有显示器清单」被算成「每一扇窗都在屏外」、「一份空窗口清单」被算成「这台机器没窗口」、
// 「没给屏幕录制权限」被算成「没有标题」。三条都是读起来像结论的谎。

import (
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/healthcheck"
)

// 一块再普通不过的屏：所有窗都装得下，屏外判定不会自己触发。
var oneDisplay = []Display{{ID: 1, Main: true, Bounds: Rect{0, 0, 1600, 1000},
	PixelW: 3456, PixelH: 2234, ResolutionKnown: true}}

func win(owner string, layer int, b Rect, alpha float64) WindowRaw {
	return WindowRaw{Owner: owner, Pid: 700, Layer: layer, Bounds: b, Alpha: alpha}
}

func snap(ws []WindowRaw, ds []Display) Snapshot {
	return Snapshot{Windows: ws, Displays: ds, TitlesReadable: true}
}

func item(t *testing.T, r Report, key string) Finding {
	t.Helper()
	for _, it := range r.Items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("报告里没有 %q 这一条：%+v", key, r.Items)
	return Finding{}
}

// 三态那三个词必须和 F 组用同一套：界面是一套解码器，两处各写一遍迟早打架。
func TestWordsMatchHealthcheck(t *testing.T) {
	if StatusOK != healthcheck.StatusOK || StatusWarn != healthcheck.StatusWarn ||
		StatusUnread != healthcheck.StatusUnread {
		t.Errorf("三态词表和 F 组不同了：%q/%q/%q vs %q/%q/%q",
			StatusOK, StatusWarn, StatusUnread,
			healthcheck.StatusOK, healthcheck.StatusWarn, healthcheck.StatusUnread)
	}
}

func TestEmptyWindowListIsUnread(t *testing.T) {
	r := Build(snap(nil, oneDisplay), 12, "2026-09-28T00:00:00+08:00")
	if got := item(t, r, "windows").Status; got != StatusUnread {
		t.Errorf("一份空窗口清单被报成 %q：应报读不到（这台机器不可能一扇窗都没有）", got)
	}
	if strings.Contains(r.Line, "没有窗口") || strings.Contains(r.Line, "0 扇窗") &&
		strings.Contains(r.Line, "一切正常") {
		t.Errorf("空清单被总结成假安心句：%q", r.Line)
	}
	// 空清单时两条几何判据一律不许下结论：它们没有材料，报"没事"就是假绿。
	for _, k := range []string{"offscreen", "ghost"} {
		if s := item(t, r, k).Status; s != StatusUnread {
			t.Errorf("%s 在空清单上报成 %q，应为读不到", k, s)
		}
	}
}

func TestListErrorUnreadsEverything(t *testing.T) {
	s := snap(nil, oneDisplay)
	s.ListErr = "CGWindowListCopyWindowInfo 返回空"
	r := Build(s, 12, "")
	if item(t, r, "windows").Status != StatusUnread {
		t.Error("取数失败却没说读不到")
	}
	if len(r.Errors) == 0 || !strings.Contains(r.Errors[0], "CGWindowList") {
		t.Errorf("取数失败的原因没落到 Errors：%q", r.Errors)
	}
}

// ★ 屏外判据两头都要钉：这一条钉"该放过"的那一头。
// 菜单栏那一排状态项（layer≠0）本来就挂在贴着屏边的窄条上，
// 把它们算进屏外会每天早上一开机就报一轮假案。
func TestSystemLayerWindowsAreNotJudged(t *testing.T) {
	ws := []WindowRaw{
		win("ControlCenter", 25, Rect{1900, -40, 40, 24}, 1), // 菜单栏状态项，故意在屏外
		win("Wallpaper", 1, Rect{-100, -100, 2000, 2000}, 1), // 桌面层，同理
	}
	r := Build(snap(ws, oneDisplay), 12, "")
	if got := item(t, r, "offscreen"); got.Status != StatusOK {
		t.Errorf("系统层的窗被判成屏外（%s）：%q", got.Status, got.Value)
	}
	if len(r.Windows) != 2 {
		t.Errorf("清单少了行：%d", len(r.Windows))
	}
	if r.SystemWindows != 2 {
		t.Errorf("系统层窗数读成 %d，应为 2", r.SystemWindows)
	}
}

func TestOffscreenWarnsOnlyForAppWindows(t *testing.T) {
	ws := []WindowRaw{
		win("Google Chrome", 0, Rect{0, 0, 800, 600}, 1),
		win("终端", 0, Rect{2400, 120, 900, 500}, 1), // 拔掉外接屏后留在旧坐标上
		win("Sourcetree", 0, Rect{1550, 20, 300, 200}, 1),
	}
	r := Build(snap(ws, oneDisplay), 12, "")
	got := item(t, r, "offscreen")
	if got.Status != StatusWarn {
		t.Errorf("有一扇普通窗在屏外却报 %q：%q", got.Status, got.Value)
	}
	if r.Offscreen != 1 {
		t.Errorf("屏外计数 %d，应为 1", r.Offscreen)
	}
	if !strings.Contains(got.Value, "终端") {
		t.Errorf("屏外那条没说出是哪家的窗：%q", got.Value)
	}
	// 逐窗那一行也得带上标记：界面要能只列有毛病的那几扇。
	for _, w := range r.Windows {
		if w.Owner == "终端" && !w.Offscreen {
			t.Error("终端那扇窗没标 Offscreen")
		}
		if w.Owner == "Google Chrome" && w.Offscreen {
			t.Error("在屏内的窗被标成屏外")
		}
	}
}

// ★ 这一条钉的是最容易出事的那一型：显示器清单读不到时，屏外判不了。
// 按矩形比的话，没有"屏内"这回事，每一扇窗都算屏外 —— 满屏假案。
func TestOffscreenNeedsDisplayList(t *testing.T) {
	ws := []WindowRaw{win("Google Chrome", 0, Rect{2400, 120, 900, 500}, 1)}
	s := snap(ws, nil)
	s.DisplayErr = "CGGetActiveDisplayList 没返任何一块屏"
	r := Build(s, 12, "")
	if got := item(t, r, "offscreen"); got.Status != StatusUnread {
		t.Errorf("没有显示器清单却报成 %q：屏外判不了就只能说判不了", got.Status)
	}
	if r.Offscreen != 0 {
		t.Errorf("判不了却有计数：%d", r.Offscreen)
	}
	if got := item(t, r, "displays"); got.Status != StatusUnread {
		t.Errorf("显示器那一条应报读不到，实报 %q", got.Status)
	}
	// 但窗口清单本身照样有效：一条塌不许把整份报告带走。
	if item(t, r, "windows").Status == StatusUnread {
		t.Error("显示器读不到把窗口清单也拖成了读不到")
	}
}

// "画不出东西"这一条 2026-09-28 换过一次口径：本机真机读数里 9 扇"毛病窗"全是 0×0 的后台辅助窗，
// 它们不是画不出来，是苹果压根没给它们尺寸。老口径把"没有面积"和"有面积却全透明"混成一条，
// 一开机就亮九条假案。现在这条只判有面积而 alpha 为零的窗，零面积那一族另数另说。
func TestGhostWindow(t *testing.T) {
	ws := []WindowRaw{
		win("钉钉", 0, Rect{100, 100, 900, 600}, 0),     // 有面积、全透明：这才是"画不出来的窗"
		win("ToDesk", 0, Rect{100, 100, 0, 0}, 1),     // 零面积：辅助窗那一族，不判（见下一条用例）
		win("访达", 0, Rect{100, 100, 900, 600}, 0.999), // 半透明是正常档，不该报
	}
	r := Build(snap(ws, oneDisplay), 12, "")
	got := item(t, r, "ghost")
	if got.Status != StatusWarn || r.Ghost != 1 {
		t.Errorf("幽灵窗判成 %q（计数 %d），应有 1 扇：%q", got.Status, r.Ghost, got.Value)
	}
	if !strings.Contains(got.Value, "钉钉") || strings.Contains(got.Value, "访达") {
		t.Errorf("点名点错了：%q", got.Value)
	}
	if r.ZeroSized != 1 {
		t.Errorf("ToDesk 那扇零面积窗没数到：%d", r.ZeroSized)
	}
}

func TestTitlesPermissionSaysPermission(t *testing.T) {
	s := snap([]WindowRaw{win("访达", 0, Rect{0, 0, 800, 600}, 1)}, oneDisplay)
	s.TitlesReadable = false
	r := Build(s, 12, "")
	got := item(t, r, "titles")
	if got.Status != StatusUnread {
		t.Errorf("权限没给却报 %q", got.Status)
	}
	if !strings.Contains(got.Value, "屏幕录制") {
		t.Errorf("那条没指出是屏幕录制权限：%q", got.Value)
	}
	if strings.Contains(got.Value, "没有窗") || strings.Contains(got.Value, "没有标题的窗=0") {
		t.Errorf("权限没给被印成事实缺失：%q", got.Value)
	}
	if !strings.Contains(got.Fix, "隐私与安全性") {
		t.Errorf("读不到该指一条出路：%q", got.Fix)
	}
	// 权限给了就报"读得到几扇中有标题几扇"：这是陈述，不是好消息。
	r2 := Build(snap([]WindowRaw{win("访达", 0, Rect{0, 0, 800, 600}, 1)}, oneDisplay), 12, "")
	if got2 := item(t, r2, "titles"); got2.Status != StatusOK {
		t.Errorf("权限给了却报 %q", got2.Status)
	}
}

func TestTitleRedactionAtReadLayer(t *testing.T) {
	ws := []WindowRaw{win("终端", 0, Rect{0, 0, 800, 600}, 1)}
	ws[0].Title = "cloudflared --token eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.abcdef"
	r := Build(snap(ws, oneDisplay), 12, "")
	if strings.Contains(r.Windows[0].Title, "eyJ") {
		t.Errorf("标题里的凭证原样出了核心：%q", r.Windows[0].Title)
	}
	if !r.Windows[0].TitleRedacted {
		t.Error("遮了却没说出来：界面与台账都不知道这一格被动过")
	}
}

func TestAppGrouping(t *testing.T) {
	ws := []WindowRaw{
		win("Google Chrome", 0, Rect{0, 0, 800, 600}, 1),
		win("Google Chrome", 0, Rect{2400, 0, 800, 600}, 1),
		win("Google Chrome", 25, Rect{1500, 0, 24, 24}, 1),
		win("访达", 0, Rect{10, 10, 100, 100}, 1),
	}
	r := Build(snap(ws, oneDisplay), 12, "")
	if len(r.Apps) != 2 {
		t.Fatalf("归组成了 %d 家：%+v", len(r.Apps), r.Apps)
	}
	first := r.Apps[0]
	if first.Owner != "Google Chrome" {
		t.Errorf("第一名应是窗最多的那家，实报 %q", first.Owner)
	}
	if first.Windows != 3 || first.Offscreen != 1 {
		t.Errorf("Chrome 报成 %+v，应 3 扇 1 屏外", first)
	}
	if r.Apps[1].Owner != "访达" || r.Apps[1].Windows != 1 {
		t.Errorf("第二位报 %+v", r.Apps[1])
	}
}

func TestDisplayRows(t *testing.T) {
	ds := []Display{
		{ID: 1, Main: true, Bounds: Rect{0, 0, 1600, 1000}, PixelW: 3456, PixelH: 2234, ResolutionKnown: true},
		{ID: 2, Bounds: Rect{1600, 0, 1920, 1080}, ResolutionKnown: false},
	}
	r := Build(snap([]WindowRaw{win("访达", 0, Rect{0, 0, 800, 600}, 1)}, ds), 12, "")
	if got := item(t, r, "displays"); got.Status != StatusOK {
		t.Errorf("两块屏却报 %q", got.Status)
	}
	if len(r.Displays) != 2 || r.Displays[0].Name == "" {
		t.Fatalf("屏的清单没铺出来：%+v", r.Displays)
	}
	if !strings.Contains(r.Displays[1].Name, "读不到") {
		t.Errorf("没读到像素尺寸的屏应照实说，实报 %q", r.Displays[1].Name)
	}
	if !strings.Contains(r.Line, "2 块屏") {
		t.Errorf("总结句里没数屏：%q", r.Line)
	}
}

// 最坏那一档的排法与 F 页同一条：读不到排在要紧前面。
// 这一条同时钉住 Scope —— 别人的窗口置顶、移动缩放、剪贴板历史都没做，
// 口径句少了那一句，界面就有地方被读成"这页管得挺全"。
func TestWorstAndScope(t *testing.T) {
	s := snap([]WindowRaw{win("钉钉", 0, Rect{100, 100, 900, 600}, 0)}, oneDisplay)
	s.TitlesReadable = false
	r := Build(s, 12, "")
	if r.Worst != StatusUnread {
		t.Errorf("既有要紧又有读不到，最坏应排读不到，实报 %q", r.Worst)
	}
	for _, kw := range []string{"置顶", "缩放", "剪贴板"} {
		if !strings.Contains(r.Scope, kw) {
			t.Errorf("口径句漏了「%s」这一条没做的事：%q", kw, r.Scope)
		}
	}
	if r.Total != len(r.Items) {
		t.Errorf("total=%d 与条数 %d 对不上", r.Total, len(r.Items))
	}
}

// ★ 取数那一层撞上兜底上限时必须留话：默默搬前 4000 扇和"一共就 4000 扇"
// 在报告里长得一模一样，而后者会被读成一句好话。
func TestTruncationNoteSurvives(t *testing.T) {
	s := snap([]WindowRaw{win("访达", 0, Rect{0, 0, 800, 600}, 1)}, oneDisplay)
	s.Notes = []string{"窗口清单有 5120 扇，这一趟只搬了前 4000 扇（兜底上限）：计数与判定都只按搬回来的这些算"}
	r := Build(s, 12, "")
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "前 4000 扇") {
		t.Errorf("截断的话没落到 Errors：%q", r.Errors)
	}
}

// ★ 这一条是真机读数逼出来的（本机 2026-09-28：188 扇窗里 9 扇是 0×0）。
// 输入法、拼写检查、缩略图服务那类后台辅助窗自己就没尺寸，它们既不"跑不掉"也不"画不出东西"：
// 按矩形比，0×0 永远不与任何屏相交，于是九条假案一起报"要紧"。
// 它们必须数得出、说得出理由，但不进两条判据。
func TestZeroAreaWindowsAreCountedButNotJudged(t *testing.T) {
	ws := []WindowRaw{
		win("nsattributedstringagent", 0, Rect{0, 0, 0, 0}, 1), // 后台辅助窗：零面积
		win("通用控制", 0, Rect{478, 724, 0, 0}, 1),                // 有坐标没尺寸，同理
		win("Google Chrome", 0, Rect{0, 0, 1200, 800}, 1),      // 正常窗，当对照
	}
	r := Build(snap(ws, oneDisplay), 12, "")
	if r.Offscreen != 0 {
		t.Errorf("零面积的窗被算成屏外（%d 扇）：它本来就没有面积可落", r.Offscreen)
	}
	if r.Ghost != 0 {
		t.Errorf("零面积的窗被算成画不出东西（%d 扇）：那是辅助窗自己的形状，不是毛病", r.Ghost)
	}
	if r.ZeroSized != 2 {
		t.Errorf("零面积窗数成 %d，应为 2：数不到就是这一格在瞒人", r.ZeroSized)
	}
	if got := item(t, r, "windows"); !strings.Contains(got.Value, "2 扇没有面积") {
		t.Errorf("清单那条没把零面积窗说出来：%q", got.Value)
	}
	// 对照：正常窗一条判据都不该沾。
	if r.AppWindows != 3 {
		t.Errorf("0 层窗数成 %d，应为 3", r.AppWindows)
	}
	for _, w := range r.Windows {
		if w.Owner == "Google Chrome" && (w.Offscreen || w.Ghost) {
			t.Error("正常窗被点名了")
		}
	}
	// 三条判据里两条都判过没事 —— 不许因为"有几扇奇怪的窗"就把整格点亮红灯。
	if got := item(t, r, "offscreen"); got.Status != StatusOK {
		t.Errorf("屏外那条报成 %q", got.Status)
	}
	if got := item(t, r, "ghost"); got.Status != StatusOK {
		t.Errorf("画不出那条报成 %q", got.Status)
	}
	if r.Worst != StatusOK {
		t.Errorf("worst 亮成 %q：这一趟没有一条真毛病", r.Worst)
	}
}

func TestGeneratedAtAndTookMsSurvive(t *testing.T) {
	now := time.Date(2026, 9, 28, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))
	r := BuildWith(snap([]WindowRaw{win("访达", 0, Rect{0, 0, 800, 600}, 1)}, oneDisplay), 41, now)
	if r.TookMs != 41 {
		t.Errorf("tookMs=%d", r.TookMs)
	}
	if !strings.HasPrefix(r.GeneratedAt, "2026-09-28T09:30:00") {
		t.Errorf("时间戳没落在给定的那一刻：%q", r.GeneratedAt)
	}
}
