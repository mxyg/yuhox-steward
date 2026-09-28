package security

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/healthcheck"
)

// TestParseHostsOnRealFile 用的就是本机 /etc/hosts 的原样那 212 字节。
func TestParseHostsOnRealFile(t *testing.T) {
	text := fixture(t, "hosts-apple.txt")
	lines, err := ParseHosts(text)
	if err != nil {
		t.Fatalf("真机这份 hosts 没认出来：%v", err)
	}
	if len(lines) != 3 {
		t.Errorf("认出 %d 条映射，应为 3 条：%v", len(lines), lines)
	}
	it := JudgeHosts(text, "")
	if it.Status != healthcheck.StatusOK {
		t.Errorf("出厂形状判成 %s：%s", it.Status, it.Value)
	}
	if !strings.Contains(it.Value, "没动过") {
		t.Errorf("这一格要直说没动过：%q", it.Value)
	}
}

func TestParseHostsInlineCommentAndTabs(t *testing.T) {
	// 行内注释与制表符都是真机会出现的排版：本机 /etc/hosts 里
	// "127.0.0.1\tlocalhost" 用制表符，"::1             localhost" 用一串空格。
	lines, err := ParseHosts("1.2.3.4\tsite.example # 某个安装脚本加的\n5.6.7.8 ads.example another.example\n")
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if len(lines) != 2 || lines[0].Names[0] != "site.example" || len(lines[1].Names) != 2 {
		t.Errorf("行没拆对：%v", lines)
	}
	if strings.Contains(lines[0].Names[0], "#") {
		t.Errorf("行内注释没切掉：%v", lines[0])
	}
	// 上面那一支只看第一个名字是不够的：注释没切时它照样是 "site.example"，
	// 脏东西是从第二个名字开始混进来的（本机实测这条变异就是这么活下来的）。
	for _, l := range lines {
		for _, n := range l.Names {
			if strings.Contains(n, "#") {
				t.Errorf("行内注释没切掉：%v", l)
			}
		}
	}
}

func TestJudgeHostsSeparatesTwoFamilies(t *testing.T) {
	// 这台机器上造不出"被人改过的 hosts"（要管理员权限写这个文件），
	// 下面这份是手写的：只验这两族的说法分不分得开。
	it := JudgeHosts("127.0.0.1 ads.example\n185.99.99.99 bank.example\n", "")
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("改过的 hosts 判成 %s", it.Status)
	}
	for _, want := range []string{"指回本机", "查不到", "指到别台机器上", "ads.example", "bank.example", "线 ="} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("这句话里缺 %q：%q", want, it.Value)
		}
	}
	if it.Fix == "" {
		t.Error("报了要紧却没说这一页动不动手")
	}
	// 两族的数目要各自对得上：混成一个"改过 2 行"就把轻重丢了。
	if !strings.Contains(it.Value, "1 条指回本机") || !strings.Contains(it.Value, "1 条指到别台机器上") {
		t.Errorf("两族没分开数：%q", it.Value)
	}
}

func TestJudgeHostsUnreadThreeWays(t *testing.T) {
	// 三种"这一格没法判"必须长成三句不同的话。
	cases := []struct {
		name, text, readErr, want string
	}{
		{"没权限", "", "open /etc/hosts: permission denied", "permission denied"},
		{"空文件", "   \n", "", "一个字都没有"},
		{"形状认不出", "# 只有注释\n1.2.3.4\n", "", "判据要更新"},
	}
	for _, c := range cases {
		it := JudgeHosts(c.text, c.readErr)
		if it.Status != healthcheck.StatusUnread {
			t.Errorf("%s 判成 %s，应为 unread", c.name, it.Status)
		}
		if !strings.Contains(it.Value, c.want) {
			t.Errorf("%s 这句话里缺 %q：%q", c.name, c.want, it.Value)
		}
		if it.Fix != "" {
			t.Errorf("%s 没判出来不许开药方：%q", c.name, it.Fix)
		}
	}
	// 出厂形状之外的一条也不许被"没动过"那句话盖掉：
	// 反向检查 —— 全零地址那一族要算指回本机，不能算出厂。
	it := JudgeHosts("0.0.0.0 track.example\n", "")
	if it.Status != healthcheck.StatusWarn || !strings.Contains(it.Value, "指回本机") {
		t.Errorf("0.0.0.0 那一族没归到指回本机：%s %q", it.Status, it.Value)
	}
}
