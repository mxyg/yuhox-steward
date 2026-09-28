package tray

import (
	"strings"
	"testing"
)

// 每一行都照本机 `/bin/ps -axww -o pid=,comm=` 的真形状排（见 ps.go 那段实测）：
// 前导空格、pid 与路径之间恰好一个空格、路径里可以带空格。
func TestPs常见形状各落对位(t *testing.T) {
	out := "    1 /sbin/launchd\n" +
		"  542 /System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter\n" +
		"  901 com.apple.Passwords.MenuBarExtra\n" +
		" 1234 /Library/Input Methods/BaiduIM.app/Contents/MacOS/BaiduIM\n" +
		"  305 Core Audio Driver (FilmageAudioDevice.driver)\n"
	exe, skipped, err := ParsePsComm(out)
	if err != nil {
		t.Fatalf("五行都在，报了什么错：%v", err)
	}
	if skipped != 0 {
		t.Errorf("跳过了 %d 行，这五行的形状本机都真实存在", skipped)
	}
	if len(exe) != 5 {
		t.Fatalf("认出 %d 家，要 5 家：%v", len(exe), exe)
	}
	// 带空格的那条是这一节最容易断的：按第二个空格切就只剩 "/Library/Input"。
	if got := exe[1234]; got != "/Library/Input Methods/BaiduIM.app/Contents/MacOS/BaiduIM" {
		t.Errorf("comm 里带空格就切错了：%q", got)
	}
	if got := exe[901]; !strings.HasPrefix(got, "com.apple.") {
		t.Errorf("launchd 服务那条反向域名丢了：%q", got)
	}
	// 本机 pid 305 的 comm 压根不是路径，是一个驱动显示名。
	// 这一条存进表里（而不是当坏行丢掉），让 Build 去判它「读不到归属」——
	// 丢在这里等于屏幕上一个数字都不剩，谁也不知道少了一格。
	if got := exe[305]; !strings.HasPrefix(got, "Core Audio Driver") {
		t.Errorf("非路径那行没进表：%q", got)
	}
}

// 形状不认识的不许静悄悄消失：那是「我们坏了」和「这家认不出」的分界线。
func TestPs坏行计数而不是丢进表里(t *testing.T) {
	out := "  542 /System/a\n" +
		"abc not-a-pid\n" +
		"  777\n" +
		"  888    \n" +
		"\n"
	exe, skipped, err := ParsePsComm(out)
	if err != nil {
		t.Fatalf("有一行是好的，不该整路报错：%v", err)
	}
	if len(exe) != 1 || exe[542] != "/System/a" {
		t.Errorf("好行没进表：%v", exe)
	}
	// 三行各有各的坏法：pid 不是数字、只有 pid、comm 是空白。
	// 换行与空行不算坏行（那是排版，不是形状变了）。
	if skipped != 3 {
		t.Errorf("坏行数 %d，要 3（abc/只有 pid/空白 comm）", skipped)
	}
}

// 一份空输出必须是「这一路塌了」，不是一张空表。
// 空表会让 Build 把每一格都判成「读不到归属」，
// 屏幕上就成了「这台机器挂着 19 家我们都认不出的图标」——
// 真相是 ps 没答话（命令被拦、被超时掀掉、或者这平台的 ps 根本不认 -o）。
func TestPs整路没答话要报错(t *testing.T) {
	for _, out := range []string{"", "   \n\n", "ps: unknown option"} {
		exe, skipped, err := ParsePsComm(out)
		if err == nil {
			t.Errorf("%q 没报错，Interface 会当成「全都读到了但一家都不认识」", out)
		}
		if len(exe) != 0 {
			t.Errorf("%q 读出了东西：%v", out, exe)
		}
		_ = skipped
	}
}
