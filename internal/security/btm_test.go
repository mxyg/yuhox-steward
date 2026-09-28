package security

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 夹具是本机 /usr/bin/sfltool dumpbtm 的真机输出切出来的：
// 值脱过敏（UUID 换成合成段、家目录换成 /Users/example），形状一个字符没动。
// 为什么是切片不是整份：整份 93 KB 里绝大多数记录形状重复，切片的口径是
// 「9 种 Type 各至少一条、5 种 Disposition 各至少一条、有/无 Executable Path、
// 有/无 Parent Identifier、绝对与相对 URL、三个 UID 段」，一条不多带。
func btmFixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "btm-real.txt"))
	if err != nil {
		t.Fatalf("夹具读不到：%v", err)
	}
	return string(raw)
}

func TestParseBTMSections(t *testing.T) {
	secs, err := ParseBTM(btmFixture(t))
	if err != nil {
		t.Fatalf("整份都没认出来：%v", err)
	}
	if len(secs) != 3 {
		t.Fatalf("认出 %d 个 UID 段，应为 3", len(secs))
	}
	// UID 号留着不脱敏：它不是身份（501 就是第一个人类用户，每台机器都是这个数），
	// 而「哪一段是当前用户 / 哪一段是 root」这句判词全靠它。
	want := []int{-2, 0, 501}
	counts := []int{6, 1, 5}
	for i, s := range secs {
		if s.UID != want[i] {
			t.Errorf("第 %d 段 UID=%d，应为 %d", i, s.UID, want[i])
		}
		if len(s.Records) != counts[i] {
			t.Errorf("UID %d 段认出 %d 条，应为 %d 条", s.UID, len(s.Records), counts[i])
		}
	}
	total := 0
	for _, s := range secs {
		total += len(s.Records)
	}
	if total != 12 {
		t.Errorf("三段加起来 %d 条，应为 12 条", total)
	}
}

func TestParseBTMRecordFields(t *testing.T) {
	secs, err := ParseBTM(btmFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	// Sideloadly 那一条是这一节里字段最全的一条：legacy agent + 用户目录里的 plist +
	// 被系统禁掉（disallowed）+ 父项是 Unknown Developer。这四件事正好就是
	// 「来源审计」要摊开给人看的那一副形状，所以拿它当全字段的靶子。
	var r *Record
	for i := range secs {
		for j := range secs[i].Records {
			if secs[i].Records[j].Identifier == "8.io.sideloadly.daemon" {
				r = &secs[i].Records[j]
			}
		}
	}
	if r == nil {
		t.Fatal("夹具里那条 io.sideloadly.daemon 没被认出来")
	}
	checks := []struct{ name, got, want string }{
		{"Number", strconv.Itoa(r.Number), "3"},
		{"Name", r.Name, "Sideloadly"},
		{"Type", r.Type, "legacy agent"},
		{"TypeHex", r.TypeHex, "0x10008"},
		{"Flags", r.Flags, "legacy"},
		{"Disposition", r.Disposition, "[enabled, disallowed, visible, notified] (0x9)"},
		{"URL", r.URL, "file:///Users/example/Library/LaunchAgents/io.sideloadly.daemon.plist"},
		{"ExecPath", r.ExecPath, "/Applications/Sideloadly.app/Contents/Resources/sideloadly-daemon"},
		{"Parent", r.Parent, "Unknown Developer"},
		{"Developer", r.Developer, ""},
		{"TeamID", r.TeamID, ""},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %q，应为 %q", c.name, c.got, c.want)
		}
	}
	if r.Generation != 2 {
		t.Errorf("Generation = %d，应为 2", r.Generation)
	}
	// 那四个布尔是从 Disposition 那一串里拆出来的：界面要说「用户在系统设置里
	// 把它关了但注册表里还在」，靠的就是 enabled+disallowed 这一对，
	// 所以拆错了就是一句假话，不能只比字符串。
	if !r.Enabled {
		t.Error("Disposition 里的 enabled 没拆出来")
	}
	if r.Allowed {
		t.Error("Disposition 里的 disallowed 被读成了 allowed")
	}
	if !r.Visible || !r.Notified {
		t.Errorf("visible/notified 拆错：visible=%v notified=%v", r.Visible, r.Notified)
	}
}

func TestParseBTMNullIsBlank(t *testing.T) {
	// 苹果把"没有值"印成 (null)。这一串要是原样留在字段里，界面上就会印出
	// 「名字：(null)」这种像坏掉的话；而更糟的是判"有没有归属"的代码会以为有值。
	secs, err := ParseBTM(btmFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range secs {
		for _, r := range s.Records {
			if strings.Contains(r.Name, "(null)") || strings.Contains(r.URL, "(null)") ||
				strings.Contains(r.Developer, "(null)") {
				t.Errorf("记录 %s 里 (null) 没换成空串：%q %q %q", r.Identifier, r.Name, r.URL, r.Developer)
			}
		}
	}
	// 反向也要钉住：确实没有值的那几条，不许在别处冒出值来。
	// #1 那条 developer 的 Name 与 URL 都是 (null)。
	first := secs[0].Records[0]
	if first.Name != "" || first.URL != "" {
		t.Errorf("developer 那条的 Name/URL 应为空，实得 %q / %q", first.Name, first.URL)
	}
	if first.ExecPath != "" {
		t.Errorf("developer 那条压根没有 Executable Path 这一行，实得 %q", first.ExecPath)
	}
}

func TestParseBTMOptionalBlocks(t *testing.T) {
	secs, err := ParseBTM(btmFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Record{}
	for _, s := range secs {
		for _, r := range s.Records {
			byID[r.Identifier] = r
		}
	}
	// Embedded Item Identifiers 是 developer 那一条底下挂的清单：
	// 「一家开发者嵌了几个自启项」是来源审计里唯一能从 developer 记录读出的实账，丢了它
	// 就等于把 69 条 developer 记录全读成空壳。
	dev := byID["Unknown Developer"]
	if len(dev.Embedded) != 1 || dev.Embedded[0] != "16.com.apple.PackageKit.DeferredInstallFixup" {
		t.Errorf("developer 那条的 Embedded 没收进来：%v", dev.Embedded)
	}
	// Bundle Identifier 只有 app / 插件那几类才有；Team Identifier 同理。
	// 这两行缺了不许让整条记录作废（它们不是判来源的必要条件）。
	app := byID["2.com.youqu.todesk.mac"]
	if app.BundleID != "com.youqu.todesk.mac" {
		t.Errorf("BundleID = %q，应为 com.youqu.todesk.mac", app.BundleID)
	}
	if app.TeamID != "KM56KD59W4" {
		t.Errorf("TeamID = %q，应为 KM56KD59W4", app.TeamID)
	}
	if app.Generation != 11 {
		t.Errorf("Generation = %d，应为 11（这一家被系统重新登记过 11 次，是个信号，不能丢）", app.Generation)
	}
	// 相对 URL（Contents/Library/LoginItems/…）是"挂在某个父包里面"的形状：
	// 判「这条自启项落在用户目录里」时只认 file:/// 开头那种，相对路径不是用户目录。
	li := byID["4.com.docker.helper"]
	if strings.HasPrefix(li.URL, "file://") {
		t.Errorf("login item 那条的 URL 是相对路径，实得 %q", li.URL)
	}
}

func TestParseBTMRejectsNoSections(t *testing.T) {
	// 这一条是整个解析器的命门：sfltool 报的是"要 root"还是"这台机器一条自启项都没有"，
	// 在屏幕上必须是两句话。如果认不出段头就返回空表不报错，
	// 界面就会拿一个空表印出「这台机器没有任何自启项」——那是我们能编出的最响的谎。
	for _, in := range []string{
		"",
		"sfltool: need a privilege to dump\n",
		"========================\n没有这一行的段头\n========================\n",
	} {
		secs, err := ParseBTM(in)
		if err == nil {
			t.Errorf("这份输入压根没有段头，却返回了 %d 段没报错：%q", len(secs), in)
		}
		if len(secs) != 0 {
			t.Errorf("报错的同时还返回了 %d 条段：%q", len(secs), in)
		}
	}
}

func TestParseBTMDispositionTruthTable(t *testing.T) {
	// 这四个布尔各钉一次「真」和一次「假」。为什么单独写一张表：
	// 反证第一轮就是拿这个洞换出来的 —— 只测 disallowed→false 那一半，
	// 一个「永远把 allowed 判成 false」的解析器照样全绿，
	// 而那种解析器在屏幕上说的是「系统设置里没人关过任何东西」。
	// 表里五行正好是这台机器上出现过的全部五种 Disposition 形状。
	secs, err := ParseBTM(btmFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Record{}
	for _, s := range secs {
		for _, r := range s.Records {
			got[r.Identifier] = r
		}
	}
	for id, want := range map[string][4]bool{
		"Unknown Developer":              {false, true, true, false}, // 0x2 disabled + not notified
		"2.com.youqu.todesk.mac":         {false, true, true, false}, // 0x2 同一形状的另一家
		"16.365VPNDaemon":                {true, true, true, true},   // 0xb 全开
		"512.libtdrccid.dylib":           {true, true, true, true},
		"16.com.baidu.baiduService":      {true, false, true, true}, // 0x9 被用户关掉但还登记着
		"8.io.sideloadly.daemon":         {true, false, true, true},
		"8.com.oray.awesun.desktopagent": {true, true, true, false}, // 0x3 开着、系统还没提示过
		"LetsGo Network Incorporated":    {false, true, true, true}, // 0xa
	} {
		r, ok := got[id]
		if !ok {
			t.Errorf("夹具里没有 %s 这条，这张表就没钉住这一形状", id)
			continue
		}
		is := [4]bool{r.Enabled, r.Allowed, r.Visible, r.Notified}
		if is != want {
			t.Errorf("%s 的 Disposition 拆成 %v，应为 %v（原话 %q）", id, is, want, r.Disposition)
		}
	}
}

func TestParseBTMKeepsUnknownFields(t *testing.T) {
	// 苹果下一版加一个字段，不该让这一整页塌掉，也不该让那条记录消失。
	in := ` Records for UID 501 : X
 Items:

 #1:
                 UUID: Y
                 Name: 某应用
                 Type: legacy agent (0x10008)
                Flags: [ legacy ] (0x1)
          Disposition: [enabled, allowed, visible, notified] (0xb)
           Identifier: 8.com.example.agent
                  URL: file:///Library/LaunchAgents/a.plist
           Generation: 1
      Brand New Field: 苹果以后加的
`
	secs, err := ParseBTM(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(secs) != 1 || len(secs[0].Records) != 1 {
		t.Fatalf("多一行未知字段就把记录弄丢了：%+v", secs)
	}
	if secs[0].Records[0].Identifier != "8.com.example.agent" {
		t.Errorf("Identifier = %q", secs[0].Records[0].Identifier)
	}
}
