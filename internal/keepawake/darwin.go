//go:build darwin

package keepawake

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#import <IOKit/pwr_mgt/IOPMLib.h>
#import <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static int hold(CFStringRef type, const char *name, unsigned int *out_id) {
	CFStringRef reason = CFStringCreateWithCString(NULL, name, kCFStringEncodingUTF8);
	if (!reason) return -1;
	IOPMAssertionID id = 0;
	IOReturn r = IOPMAssertionCreateWithName(type, kIOPMAssertionLevelOn, reason, &id);
	CFRelease(reason);
	if (r != kIOReturnSuccess) return (int)r;
	*out_id = (unsigned int)id;
	return 0;
}

// kIOPMAssertionType* 在苹果头文件里是 extern const CFStringRef，Go 侧拼不出来，
// 所以名字写死在 C 侧，一个模式一个入口。
static int hold_system(const char *name, unsigned int *out_id) {
	return hold(kIOPMAssertionTypePreventUserIdleSystemSleep, name, out_id);
}
static int hold_display(const char *name, unsigned int *out_id) {
	return hold(kIOPMAssertionTypePreventUserIdleDisplaySleep, name, out_id);
}
static void rel(unsigned int id) { IOPMAssertionRelease((IOPMAssertionID)id); }
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// 这两串会原样出现在 `pmset -g assertions` 的 `named:` 后面 —— 客户在系统里
// 看得到的就是它，所以是产品字，不是日志。
//
// 但必须是纯 ASCII：本机实测（2026-09-25 深夜）名字里只要有一个非 ASCII 字符，
// 苹果自己就把它印成 `named: ""`，连"英文前缀 + 中文"这种混排都整个丢掉。
// CFString 是建成功了的（长度按字符数算得对），断言也确实挂在我们 pid 上 ——
// 只是名字在系统里变成匿名，跟别的 App 的断言分不开。中文文案留给自己的界面。
const (
	reasonSystem  = ReasonPrefix + " - prevent idle sleep"
	reasonDisplay = ReasonPrefix + " - keep display on"
)

// New 返回 macOS 的断言持有者。不需要提权，也不会装任何东西。
func New() (Holder, error) {
	return &holder{create: createAssertion, destroy: releaseAssertion}, nil
}

func createAssertion(m Mode) (uint32, error) {
	text := reasonSystem
	if m == ModeDisplayAndSystem {
		text = reasonDisplay
	}
	cname := C.CString(text)
	defer C.free(unsafe.Pointer(cname))

	var id C.uint
	var r C.int
	switch m {
	case ModeDisplayAndSystem:
		r = C.hold_display(cname, &id)
	default:
		r = C.hold_system(cname, &id)
	}
	if r != 0 {
		return 0, fmt.Errorf("IOKit 没能建电源断言（IOReturn=0x%x）", uint32(r))
	}
	return uint32(id), nil
}

func releaseAssertion(id uint32) error {
	C.rel(C.uint(id))
	return nil
}
