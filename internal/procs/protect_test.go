package procs

import (
	"os"
	"strings"
	"testing"
)

// TestCriticalTableCannotShrink 是红线 1 的正面用例：
// 白名单在代码里，调用方能给的只有「往里添」的 extra —— 传空、传垃圾、
// 全都不许让表里的名字脱敏。
func TestCriticalTableCannotShrink(t *testing.T) {
	core := []struct {
		name string
		proc Proc
	}{
		{"kernel_task", Proc{Pid: 0, Comm: "kernel_task", Args: "[kernel_task]"}},
		{"launchd", Proc{Pid: 1, Comm: "/sbin/launchd", Args: "/sbin/launchd"}},
		{"WindowServer", Proc{Pid: 165, Comm: "/System/Library/CoreServices/WindowServer", Args: "/System/Library/CoreServices/WindowServer -daemon"}},
		{"logd", Proc{Pid: 96, Comm: "/usr/libexec/logd", Args: "/usr/libexec/logd"}},
		{"configd", Proc{Pid: 107, Comm: "/usr/libexec/configd", Args: "/usr/libexec/configd"}},
		{"securityd", Proc{Pid: 150, Comm: "/usr/sbin/securityd", Args: "/usr/sbin/securityd"}},
		{"powerd", Proc{Pid: 109, Comm: "/powerd.bundle/powerd", Args: "/powerd.bundle/powerd"}},
	}
	for _, tt := range core {
		if !IsCritical(tt.proc) {
			t.Errorf("%s 没进内置表 —— 白名单缩了", tt.name)
		}
		if !IsCriticalWith(tt.proc, nil) {
			t.Errorf("%s：extra 传空名单竟然能让它不关键（extra 只许加不许减）", tt.name)
		}
		if !IsCriticalWith(tt.proc, []string{"", "全部清空", "nonsense"}) {
			t.Errorf("%s：垃圾 extra 竟能覆盖内置表", tt.name)
		}
		if rej, why := Protected(tt.proc); !rej || why == "" {
			t.Errorf("%s：Protected 没拦住（rej=%v why=%q）", tt.name, rej, why)
		}
	}
	// 改了 CriticalNames 的返回值也不能动判定 —— 它给的是副本。
	names := CriticalNames()
	if len(names) == 0 {
		t.Fatal("表是空的？")
	}
	names[0] = "彻底改掉"
	if CriticalNames()[0] == "彻底改掉" {
		t.Fatal("CriticalNames 交出去的是内部表的引用，不是副本")
	}
	if !IsCritical(Proc{Pid: 4, Comm: "launchd"}) {
		t.Error("launchd 改判了 —— 表被外部动过")
	}
}

func TestIsCriticalWithCanOnlyAdd(t *testing.T) {
	finder := Proc{Pid: 700, Comm: "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder", Args: "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder"}
	if IsCritical(finder) {
		t.Error("Finder 不该被内置表拦住（拦多了「选择性处置」就没法用）")
	}
	if !IsCriticalWith(finder, []string{"Finder"}) {
		t.Error("extra 添加的保护没生效")
	}
	if IsCriticalWith(finder, nil) {
		t.Error("extra 撤掉后必须回到内置表口径")
	}
}

func TestProtectedReasons(t *testing.T) {
	tests := []struct {
		name    string
		proc    Proc
		reject  bool
		whyLike string
	}{
		{"僵尸不收手", Proc{Pid: 413, Comm: "<defunct>", Args: "<defunct>"}, true, "僵尸"},
		{"自己", Proc{Pid: os.Getpid(), Comm: "steward", Args: "steward daemon"}, true, "自己"},
		{"拉我的父进程", Proc{Pid: os.Getppid(), Comm: "ShellShell", Args: "ShellShell"}, true, "父进程"},
		{"普通应用放行", Proc{Pid: 800, Comm: "/Applications/TextEdit.app/TextEdit", Args: "/Applications/TextEdit.app/TextEdit"}, false, ""},
	}
	for _, tt := range tests {
		rej, why := Protected(tt.proc)
		if rej != tt.reject {
			t.Errorf("%s：rej=%v 想要 %v（why=%q）", tt.name, rej, tt.reject, why)
		}
		if tt.whyLike != "" && !strings.Contains(why, tt.whyLike) {
			t.Errorf("%s：why 要给人看，得包含 %q，实际 %q", tt.name, tt.whyLike, why)
		}
		if rej && why == "" {
			t.Errorf("%s：拦了却没给理由", tt.name)
		}
	}
}
