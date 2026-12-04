//go:build darwin

package tray

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"unsafe"

	"github.com/yuhox/steward/internal/windows"
)

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#import <ApplicationServices/ApplicationServices.h>
#import <CoreFoundation/CoreFoundation.h>
#include <math.h>

static int ax_trusted(void) { return AXIsProcessTrusted() ? 1 : 0; }

static void ax_prompt(void) {
	CFStringRef keys[] = { kAXTrustedCheckOptionPrompt };
	CFTypeRef vals[] = { kCFBooleanTrue };
	CFDictionaryRef opts = CFDictionaryCreate(NULL, (const void **)keys, (const void **)vals, 1,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	if (opts) {
		AXIsProcessTrustedWithOptions(opts);
		CFRelease(opts);
	}
}

static void cf_to_buf(CFTypeRef ref, char *buf, int cap) {
	if (!buf || cap <= 0) return;
	buf[0] = 0;
	if (!ref || CFGetTypeID(ref) != CFStringGetTypeID()) return;
	CFStringGetCString((CFStringRef)ref, buf, cap, kCFStringEncodingUTF8);
}

// 列出这家应用「菜单栏额外项」里的每一格：位置、尺寸、identifier / title / description。
// 返回格数；-1 没放行辅助功能；-2 建不成应用对象；-3 没有可访问的额外菜单栏。
static int ax_list_extras(int pid,
	double *xs, double *ys, double *ws, double *hs,
	char *ids, char *titles, char *descs,
	int stride, int cap) {
	if (!AXIsProcessTrusted()) return -1;
	AXUIElementRef app = AXUIElementCreateApplication(pid);
	if (!app) return -2;

	CFTypeRef bar = NULL;
	AXError e = AXUIElementCopyAttributeValue(app, kAXExtrasMenuBarAttribute, &bar);
	if (e != kAXErrorSuccess || !bar) {
		CFRelease(app);
		return -3;
	}
	CFTypeRef children = NULL;
	e = AXUIElementCopyAttributeValue((AXUIElementRef)bar, kAXChildrenAttribute, &children);
	if (e != kAXErrorSuccess || !children || CFGetTypeID(children) != CFArrayGetTypeID()) {
		CFRelease(bar);
		CFRelease(app);
		return -3;
	}
	CFArrayRef arr = (CFArrayRef)children;
	CFIndex n = CFArrayGetCount(arr);
	int out = 0;
	for (CFIndex i = 0; i < n && out < cap; i++) {
		AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(arr, i);
		if (!child) continue;
		CFTypeRef posRef = NULL, sizeRef = NULL;
		if (AXUIElementCopyAttributeValue(child, kAXPositionAttribute, &posRef) != kAXErrorSuccess || !posRef) continue;
		if (AXUIElementCopyAttributeValue(child, kAXSizeAttribute, &sizeRef) != kAXErrorSuccess || !sizeRef) {
			CFRelease(posRef);
			continue;
		}
		CGPoint p; CGSize s;
		if (!AXValueGetValue((AXValueRef)posRef, kAXValueCGPointType, &p) ||
			!AXValueGetValue((AXValueRef)sizeRef, kAXValueCGSizeType, &s)) {
			CFRelease(posRef);
			CFRelease(sizeRef);
			continue;
		}
		CFRelease(posRef);
		CFRelease(sizeRef);
		xs[out] = p.x; ys[out] = p.y; ws[out] = s.width; hs[out] = s.height;
		CFTypeRef idRef = NULL, titleRef = NULL, descRef = NULL;
		if (AXUIElementCopyAttributeValue(child, kAXIdentifierAttribute, &idRef) == kAXErrorSuccess && idRef) {
			cf_to_buf(idRef, ids + out * stride, stride);
			CFRelease(idRef);
		} else if (ids) {
			ids[out * stride] = 0;
		}
		if (AXUIElementCopyAttributeValue(child, kAXTitleAttribute, &titleRef) == kAXErrorSuccess && titleRef) {
			cf_to_buf(titleRef, titles + out * stride, stride);
			CFRelease(titleRef);
		} else if (titles) {
			titles[out * stride] = 0;
		}
		if (AXUIElementCopyAttributeValue(child, kAXDescriptionAttribute, &descRef) == kAXErrorSuccess && descRef) {
			cf_to_buf(descRef, descs + out * stride, stride);
			CFRelease(descRef);
		} else if (descs) {
			descs[out * stride] = 0;
		}
		out++;
	}
	CFRelease(children);
	CFRelease(bar);
	CFRelease(app);
	return out;
}

// 把第 index 格挪到 (dx,dy)。返回：0 成功；1 没放行；2 建不成对象；3 下标对不上；4 系统拒绝改位置。
static int ax_set_extra_pos(int pid, int index, double dx, double dy) {
	if (!AXIsProcessTrusted()) return 1;
	if (index < 0) return 3;
	AXUIElementRef app = AXUIElementCreateApplication(pid);
	if (!app) return 2;
	CFTypeRef bar = NULL;
	AXError e = AXUIElementCopyAttributeValue(app, kAXExtrasMenuBarAttribute, &bar);
	if (e != kAXErrorSuccess || !bar) {
		CFRelease(app);
		return 3;
	}
	CFTypeRef children = NULL;
	e = AXUIElementCopyAttributeValue((AXUIElementRef)bar, kAXChildrenAttribute, &children);
	if (e != kAXErrorSuccess || !children || CFGetTypeID(children) != CFArrayGetTypeID()) {
		CFRelease(bar);
		CFRelease(app);
		return 3;
	}
	CFArrayRef arr = (CFArrayRef)children;
	if ((CFIndex)index >= CFArrayGetCount(arr)) {
		CFRelease(children);
		CFRelease(bar);
		CFRelease(app);
		return 3;
	}
	AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(arr, index);
	int rc = 3;
	if (child) {
		CGPoint dest = { .x = dx, .y = dy };
		AXValueRef destRef = AXValueCreate(kAXValueCGPointType, &dest);
		if (destRef) {
			AXError se = AXUIElementSetAttributeValue(child, kAXPositionAttribute, destRef);
			CFRelease(destRef);
			// 本机 2026-11-15 实测：格子已经挪到目标，系统仍回 kAXErrorFailure (-25200)。
			// 成没成只认回读坐标，不认这条错误码。容差与对格同一把尺子（24 点）。
			CFTypeRef gotRef = NULL;
			if (AXUIElementCopyAttributeValue(child, kAXPositionAttribute, &gotRef) == kAXErrorSuccess && gotRef) {
				CGPoint got;
				if (AXValueGetValue((AXValueRef)gotRef, kAXValueCGPointType, &got) &&
					fabs(got.x - dx) <= 24 && fabs(got.y - dy) <= 24) {
					rc = 0;
				} else if (se == kAXErrorSuccess) {
					rc = 0;
				} else {
					rc = 4;
				}
				CFRelease(gotRef);
			} else if (se == kAXErrorSuccess) {
				rc = 0;
			} else {
				rc = 4;
			}
		}
	}
	CFRelease(children);
	CFRelease(bar);
	CFRelease(app);
	return rc;
}
*/
import "C"

// 藏起来时把格子挪到屏幕左边很远的地方。不改 y，避免系统按竖方向重排。
const hideOffX = -20000

func AxTrusted() bool { return C.ax_trusted() == 1 }

func AxPrompt() { C.ax_prompt() }

func ListExtras(pid int) ([]Extra, error) {
	if pid <= 0 {
		return nil, fmt.Errorf("没有可用的进程号，读不了这一家的额外菜单栏")
	}
	const capN, stride = 32, 256
	xs := make([]C.double, capN)
	ys := make([]C.double, capN)
	ws := make([]C.double, capN)
	hs := make([]C.double, capN)
	ids := make([]byte, capN*stride)
	titles := make([]byte, capN*stride)
	descs := make([]byte, capN*stride)
	n := int(C.ax_list_extras(
		C.int(pid),
		(*C.double)(unsafe.Pointer(&xs[0])),
		(*C.double)(unsafe.Pointer(&ys[0])),
		(*C.double)(unsafe.Pointer(&ws[0])),
		(*C.double)(unsafe.Pointer(&hs[0])),
		(*C.char)(unsafe.Pointer(&ids[0])),
		(*C.char)(unsafe.Pointer(&titles[0])),
		(*C.char)(unsafe.Pointer(&descs[0])),
		C.int(stride), C.int(capN),
	))
	switch {
	case n == -1:
		return nil, fmt.Errorf("还没放行辅助功能：到「系统设置 › 隐私与安全性 › 辅助功能」里放行昱弘设备管家，放行后可能要再开一次本软件")
	case n == -2:
		return nil, fmt.Errorf("没能连上 pid %d 这一家的辅助功能对象", pid)
	case n == -3:
		return nil, fmt.Errorf("pid %d 这一家没有可访问的额外菜单栏（有的应用不把格子交给辅助功能）", pid)
	case n < 0:
		return nil, fmt.Errorf("读额外菜单栏时遇到不认识的返回码 %d", n)
	}
	out := make([]Extra, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, Extra{
			X:     float64(xs[i]),
			Y:     float64(ys[i]),
			W:     float64(ws[i]),
			H:     float64(hs[i]),
			ID:    cstr(ids, i, stride),
			Title: cstr(titles, i, stride),
			Desc:  cstr(descs, i, stride),
		})
	}
	return out, nil
}

func cstr(b []byte, i, stride int) string {
	s := b[i*stride : (i+1)*stride]
	if n := bytes.IndexByte(s, 0); n >= 0 {
		s = s[:n]
	}
	return string(s)
}

func HideItem(pid int, b windows.Rect) error {
	return moveItem(pid, b, hideOffX, b.Y)
}

// ShowItem 按 match 在辅助功能里对上这一格，再挪回 dest（藏起来时记下的原位）。
// match 必须是这一趟看得见的位置：已经藏到屏幕外时，不能拿原位去对，对不上就挪不回来。
func ShowItem(pid int, match, dest windows.Rect) error {
	if err := moveItem(pid, match, dest.X, dest.Y); err == nil {
		return nil
	}
	off := windows.Rect{X: hideOffX, Y: dest.Y, W: dest.W, H: dest.H}
	if err := moveItem(pid, off, dest.X, dest.Y); err == nil {
		return nil
	}
	return moveItem(pid, dest, dest.X, dest.Y)
}

func moveItem(pid int, b windows.Rect, dx, dy int) error {
	if pid <= 0 {
		return fmt.Errorf("没有可用的进程号，动不了这一格")
	}
	extras, err := ListExtras(pid)
	if err != nil {
		return err
	}
	idx := MatchExtraIndex(b.X, b.Y, b.W, b.H, extras)
	if idx < 0 {
		return fmt.Errorf("在 pid %d 这一家的额外菜单栏里对不上 x=%d %d×%d 这一格（有的应用不把格子交给辅助功能）", pid, b.X, b.W, b.H)
	}
	code := int(C.ax_set_extra_pos(C.int(pid), C.int(idx), C.double(dx), C.double(dy)))
	switch code {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("还没放行辅助功能：到「系统设置 › 隐私与安全性 › 辅助功能」里放行昱弘设备管家，放行后可能要再开一次本软件")
	case 2:
		return fmt.Errorf("没能连上 pid %d 这一家的辅助功能对象", pid)
	case 3:
		return fmt.Errorf("在 pid %d 这一家的额外菜单栏里对不上 x=%d %d×%d 这一格（有的应用不把格子交给辅助功能）", pid, b.X, b.W, b.H)
	case 4:
		return fmt.Errorf("系统拒绝改 pid %d 这一格的位置", pid)
	default:
		return fmt.Errorf("挪格子时遇到不认识的返回码 %d", code)
	}
}

func extraMatchesKey(ex Extra, key, exe string) bool {
	if key == "" {
		return false
	}
	if strings.TrimSpace(ex.ID) == key {
		return true
	}
	bases := []string{exe}
	if exe == "" {
		bases = []string{""}
	} else if !containsString(bases, "") {
		bases = append(bases, "")
	}
	for _, base := range bases {
		if appleCellKey(base, &ex, int(math.Round(ex.X))) == key {
			return true
		}
	}
	return false
}

func containsString(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// ShowByKey 不靠当前 CG 窗口矩形：按钥匙（或已经在屏外的那一格）把图标挪回 dest。
func ShowByKey(pid int, key, exe string, dest windows.Rect) error {
	if pid <= 0 {
		return fmt.Errorf("没有可用的进程号，显示不回来")
	}
	extras, err := ListExtras(pid)
	if err != nil {
		return err
	}
	idx, off, nOff := -1, -1, 0
	for i, ex := range extras {
		if extraMatchesKey(ex, key, exe) {
			idx = i
			break
		}
		if math.Abs(ex.X-float64(hideOffX)) <= extraMaxDx {
			nOff++
			if off < 0 {
				off = i
			}
		}
	}
	if idx < 0 && off >= 0 && (nOff == 1 || len(extras) == 1) {
		idx = off
	}
	if idx < 0 {
		return fmt.Errorf("在 pid %d 这一家的额外菜单栏里对不上 key=%s 这一格", pid, key)
	}
	code := int(C.ax_set_extra_pos(C.int(pid), C.int(idx), C.double(dest.X), C.double(dest.Y)))
	switch code {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("还没放行辅助功能：到「系统设置 › 隐私与安全性 › 辅助功能」里放行昱弘设备管家，放行后可能要再开一次本软件")
	case 4:
		return fmt.Errorf("系统拒绝改 pid %d 这一格的位置", pid)
	default:
		return fmt.Errorf("在 pid %d 这一家把 key=%s 挪回来时遇到返回码 %d", pid, key, code)
	}
}

// RestoreOffscreenExtras 把还停在屏外的辅助功能格子挪回名单记下的原位。
// 只是为了对得上钥匙；不改变菜单栏上真正看得见的窗口。
func RestoreOffscreenExtras(items []Item, homes []HiddenItem) {
	for _, hi := range homes {
		dest := windows.Rect{X: hi.X, Y: hi.Y, W: hi.W, H: hi.H}
		pid := 0
		for _, it := range items {
			if (hi.Key != "" && it.Key == hi.Key) || (hi.Exe != "" && it.Exe == hi.Exe) || (hi.Owner != "" && it.Owner == hi.Owner) {
				if it.Pid > 0 {
					pid = it.Pid
					break
				}
			}
		}
		if pid == 0 {
			continue
		}
		_ = ShowByKey(pid, hi.Key, hi.Exe, dest)
		_ = ShowItem(pid, windows.Rect{X: hideOffX, Y: dest.Y, W: dest.W, H: dest.H}, dest)
	}
}
