//go:build darwin

package windows

// 这一半只搬数字，一条结论都不下：判定全在 windows.go 的 Build 里，
// 这样"没有显示器清单被算成满屏假案"那一条能在任何机器上考（windows_test.go）。
//
// 用的是 CoreGraphics 的窗口清单接口：不要管理员、也不需要任何权限就能拿到
// 归属应用、进程号、层、矩形、alpha 和显示器边界（本机 2026-09-28 实测：33 扇窗、1 块屏，全程零提示）。
// 唯独"窗里开着什么"（标题）要屏幕录制权限 —— 没给就是读不到，
// 这个档由 CGPreflightScreenCaptureAccess 当场问出来，随报告一起出去，
// 界面上才有话可说："读不到（没给屏幕录制权限）"而不是"这台机器没有标题"。

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
#import <CoreGraphics/CoreGraphics.h>
#import <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

// 苹果把这些键声明成 extern const CFStringRef，Go 侧拼不出来，所以每个键给一个入口。
static CFStringRef k_owner(void)   { return kCGWindowOwnerName; }
static CFStringRef k_pid(void)     { return kCGWindowOwnerPID; }
static CFStringRef k_number(void)  { return kCGWindowNumber; }
static CFStringRef k_layer(void)   { return kCGWindowLayer; }
static CFStringRef k_alpha(void)   { return kCGWindowAlpha; }
static CFStringRef k_bounds(void)  { return kCGWindowBounds; }
static CFStringRef k_title(void)   { return kCGWindowName; }

static void release_arr(CFArrayRef a) { if (a) CFRelease(a); }

static CFArrayRef onscreen_list(void) {
	// kCGWindowListOptionAll 而不是 OnScreenOnly： minimized / 被别的窗盖住的窗
	// 恰恰是这一页要挑的东西（"跑不掉的窗"），只看在屏上的会把它们整个漏掉。
	return CGWindowListCopyWindowInfo(kCGWindowListOptionAll, kCGNullWindowID);
}

static int arr_count(CFArrayRef a) { return a ? (int)CFArrayGetCount(a) : 0; }
static CFDictionaryRef arr_dict(CFArrayRef a, int i) {
	if (!a || i < 0 || i >= (int)CFArrayGetCount(a)) return NULL;
	return (CFDictionaryRef)CFArrayGetValueAtIndex(a, (CFIndex)i);
}

static long long dict_int(CFDictionaryRef d, CFStringRef k) {
	if (!d) return -1;
	CFNumberRef n = (CFNumberRef)CFDictionaryGetValue(d, k);
	if (!n) return -1;
	long long v = 0;
	if (!CFNumberGetValue(n, kCFNumberLongLongType, &v)) return -1;
	return v;
}

static double dict_double(CFDictionaryRef d, CFStringRef k) {
	if (!d) return 0;
	CFNumberRef n = (CFNumberRef)CFDictionaryGetValue(d, k);
	if (!n) return 0;
	double v = 0;
	if (!CFNumberGetValue(n, kCFNumberDoubleType, &v)) return 0;
	return v;
}

// dict_bounds 把嵌套的那层 CGRect 拆成四个数。取不到任何一个就返 0，
// Go 侧按"这一扇的尺寸读不到"处理，不拿 0 当成"它真的在 (0,0) 这么大"。
static int dict_bounds(CFDictionaryRef d, double *x, double *y, double *w, double *h) {
	if (!d) return 0;
	CFDictionaryRef b = (CFDictionaryRef)CFDictionaryGetValue(d, kCGWindowBounds);
	if (!b) return 0;
	CFNumberRef n;
	n = (CFNumberRef)CFDictionaryGetValue(b, CFSTR("X"));
	if (!n || !CFNumberGetValue(n, kCFNumberDoubleType, x)) return 0;
	n = (CFNumberRef)CFDictionaryGetValue(b, CFSTR("Y"));
	if (!n || !CFNumberGetValue(n, kCFNumberDoubleType, y)) return 0;
	n = (CFNumberRef)CFDictionaryGetValue(b, CFSTR("Width"));
	if (!n || !CFNumberGetValue(n, kCFNumberDoubleType, w)) return 0;
	n = (CFNumberRef)CFDictionaryGetValue(b, CFSTR("Height"));
	if (!n || !CFNumberGetValue(n, kCFNumberDoubleType, h)) return 0;
	return 1;
}

// dict_string 交出来的是 UTF-8 缓冲，由调用方 free。读不出来返 NULL。
static char *dict_string(CFDictionaryRef d, CFStringRef k) {
	if (!d) return NULL;
	CFStringRef s = (CFStringRef)CFDictionaryGetValue(d, k);
	if (!s || CFGetTypeID(s) != CFStringGetTypeID()) return NULL;
	CFIndex len = CFStringGetLength(s);
	if (len <= 0) return NULL;
	// 先要精确字节数：中文标题在 UTF-8 下每个字 3 字节，按字符数给缓冲会截断。
	CFIndex bytes = CFStringGetMaximumSizeForEncoding(len, kCFStringEncodingUTF8) + 1;
	char *buf = (char *)calloc((size_t)bytes, 1);
	if (!buf) return NULL;
	if (!CFStringGetCString(s, buf, bytes, kCFStringEncodingUTF8)) { free(buf); return NULL; }
	return buf;
}

static int preflight_screen_capture(void) {
	// 只问不给：这一条不弹框、不打扰（CGPreflightScreenCaptureAccess，10.15 起）。
	return CGPreflightScreenCaptureAccess() ? 1 : 0;
}

static unsigned int active_displays(CGDirectDisplayID *ids, unsigned int cap) {
	uint32_t n = 0;
	if (CGGetActiveDisplayList(cap, ids, &n) != kCGErrorSuccess) return 0;
	return n;
}

// display_count 先用一次"只问数量"的调用（cap 传 0 时苹果就只回填条数），
// 这样 Go 侧按真实块数分配缓冲，不存在"第 9 块屏被默默丢掉"这种事。
static unsigned int display_count(void) {
	uint32_t n = 0;
	if (CGGetActiveDisplayList(0, NULL, &n) != kCGErrorSuccess) return 0;
	return n;
}

static int display_bounds(CGDirectDisplayID id, double *x, double *y, double *w, double *h) {
	CGRect r = CGDisplayBounds(id);
	*x = r.origin.x; *y = r.origin.y; *w = r.size.width; *h = r.size.height;
	return 1;
}

static int display_is_main(CGDirectDisplayID id) { return CGDisplayIsMain(id) ? 1 : 0; }

// display_pixels 取的是这块屏**当前模式**的像素尺寸。
// GetPixelWidth/Height 是 10.15 起的接口（Retina 上它才是真像素，GetPixelsWide 给的是点那一档）；
// 任何一个环节没给，就返 0，Go 侧据此把这一格标成"像素尺寸读不到"。
static void display_pixels(CGDirectDisplayID id, long long *w, long long *h) {
	*w = 0; *h = 0;
	CGDisplayModeRef m = CGDisplayCopyDisplayMode(id);
	if (!m) return;
	*w = (long long)CGDisplayModeGetPixelWidth(m);
	*h = (long long)CGDisplayModeGetPixelHeight(m);
	CFRelease(m);
}
*/
import "C"

import (
	"context"
	"fmt"
	"time"
	"unsafe"
)

// windowCap 是往报告里搬窗的兜底上限。真实机器在几十到几百之间（本机 2026-09-28 实测 33 扇），
// 到几千的量级就是有人在造窗（泄漏的辅助窗）。上限只为防 JSON 撑爆，
// 一旦真撞上必须留话：默默少一半和"一共就这么几扇"在报告里长得一模一样。
const windowCap = 4000

// Audit 跑一趟 H 格「桌面与窗口」的只读审计。
//
// 返回的 error 只有一条路会走：CoreGraphics 连一份窗口清单对象都没交出来（进程级失败）。
// 那种情况下印一份空报告会被读成"这台机器没有窗口"，所以宁可让出口去说"这一格没读到"。
// 至于"清单是空的""一块屏都没报出来"这类**形状**问题，属于材料本身的话，
// 一律进 Report.Items 里当"读不到"那一条，不塌整份报告。
func Audit(ctx context.Context, now time.Time) (Report, error) {
	started := time.Now()
	s, err := List(ctx)
	if err != nil {
		return Report{}, err
	}
	return BuildWith(s, time.Since(started).Milliseconds(), now), nil
}

// List 只把系统给的那份原始材料搬进 Snapshot，一条结论都不下。
//
// 单独开这个口是给菜单栏那一格（internal/tray）用的：状态项就在同一份
// CGWindowList 里，只是层号不同（本机实测 layer 25 那 21 扇）。如果两个页面各跑一遍 cgo，
// "这台机器上有几扇窗"就有了两个答案，而它随时可以不一样（两次采样之间有人开了窗）。
// 取数只在这一处，判定各自在自己的包里做。
func List(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	arr := C.onscreen_list()
	if uintptr(arr) == 0 {
		return Snapshot{}, fmt.Errorf("CoreGraphics 没交出窗口清单（CGWindowListCopyWindowInfo 返回空对象）")
	}
	defer C.release_arr(arr)

	n := int(C.arr_count(arr))
	s := Snapshot{TitlesReadable: C.preflight_screen_capture() == 1}
	if n == 0 {
		// 锁屏、无登录会话时会走到这里。这句话由报告自己说，界面上不另起一套。
		return s, nil
	}
	if n > windowCap {
		s.Notes = append(s.Notes, fmt.Sprintf(
			"窗口清单有 %d 扇，这一趟只搬了前 %d 扇（兜底上限）：计数与判定都只按搬回来的这些算", n, windowCap))
		n = windowCap
	}
	for i := 0; i < n; i++ {
		d := C.arr_dict(arr, C.int(i))
		if uintptr(d) == 0 {
			continue
		}
		w := WindowRaw{}
		if o := C.dict_string(d, C.k_owner()); o != nil {
			w.Owner = C.GoString(o)
			C.free(unsafe.Pointer(o))
		}
		if w.Owner == "" {
			w.Owner = "（系统没报归属）"
		}
		if t := C.dict_string(d, C.k_title()); t != nil {
			w.Title = C.GoString(t)
			C.free(unsafe.Pointer(t))
		}
		if v := C.dict_int(d, C.k_pid()); v >= 0 {
			w.Pid = int(v)
		}
		if v := C.dict_int(d, C.k_number()); v >= 0 {
			w.Number = int(v)
		}
		if v := C.dict_int(d, C.k_layer()); v >= 0 {
			w.Layer = int(v)
		} else {
			// 没有层号的行不是应用窗：按系统窗处理，别让它进判定（0 层那条线）。
			w.Layer = -1
		}
		w.Alpha = float64(C.dict_double(d, C.k_alpha()))
		var x, y, bw, bh C.double
		if C.dict_bounds(d, &x, &y, &bw, &bh) == 1 {
			w.Bounds = Rect{int(x), int(y), int(bw), int(bh)}
		} else {
			// 尺寸读不到的窗按"零尺寸"落进去：它确实画不出东西，而这不是我们的缺——
			// 系统这一行就没给矩形。幽灵那条判据会数到它，出处里写的是同一句话。
			w.Bounds = Rect{}
		}
		s.Windows = append(s.Windows, w)
	}

	// 先问数量再要清单：按真实块数分配缓冲，不存在"第 9 块屏被默默丢掉"这种事。
	want := int(C.display_count())
	if want == 0 {
		s.DisplayErr = "CGGetActiveDisplayList 一块屏都没报出来（无头跑、或远程会话里会这样）"
	}
	if want > 0 {
		ids := make([]C.CGDirectDisplayID, want)
		cnt := int(C.active_displays(&ids[0], C.uint(want)))
		if cnt == 0 {
			s.DisplayErr = "CGGetActiveDisplayList 第二次要清单时一个也没报出来（先问到了 " +
				fmt.Sprint(want) + " 块）"
		}
		for i := 0; i < cnt && i < want; i++ {
			var x, y, w, h C.double
			C.display_bounds(ids[i], &x, &y, &w, &h)
			var pw, ph C.longlong
			C.display_pixels(ids[i], &pw, &ph)
			s.Displays = append(s.Displays, Display{
				ID:     int(ids[i]),
				Main:   C.display_is_main(ids[i]) == 1,
				Bounds: Rect{int(x), int(y), int(w), int(h)},
				PixelW: int(pw), PixelH: int(ph),
				ResolutionKnown: pw > 0 && ph > 0,
			})
		}
		if cnt > 0 && cnt < want {
			s.Notes = append(s.Notes, fmt.Sprintf("屏数先问成 %d 块、清单交回 %d 块：按交回的那几块算", want, cnt))
		}
	}
	return s, nil
}
