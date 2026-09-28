package security

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/healthcheck"
)

// 这五份夹具都是本机 2026-09-29 用 /usr/sbin/spctl 当场抓的原话，一个字没改：
//
//	sig-notarized.txt 正经厂商（已公证）
//	sig-sealed.txt    ToDesk —— 封好之后被人动过（本机实测就是这个形状）
//	sig-nores.txt     昱弘核销 —— 我们自己那包（签名声明的资源不在）
//	sig-rejected.txt  系统计算器 —— 苹果不放行，但那是另一件事
//	sig-missing.txt   一个不存在的路径
func sigFixture(t *testing.T, name string) Assess {
	t.Helper()
	recs, err := ParseAssess(fixture(t, name))
	if err != nil {
		t.Fatalf("%s 没拆出来：%v", name, err)
	}
	if len(recs) != 1 {
		t.Fatalf("%s 拆出 %d 家，应为 1 家", name, len(recs))
	}
	return recs[0]
}

func TestParseAssessKeepsOriginOnOneLine(t *testing.T) {
	a := sigFixture(t, "sig-notarized.txt")
	if a.Phrase != "accepted" {
		t.Errorf("结论读成 %q", a.Phrase)
	}
	if a.Source != "Notarized Developer ID" {
		t.Errorf("source 读成 %q", a.Source)
	}
	// 命门在这儿：origin 那句里有两处冒号（"Developer ID Application: 公司名 (TEAMID)"），
	// 拿冒号当分隔符会把厂商名当成第二家的路径，屏幕上就会多出一个不存在的包。
	if !strings.Contains(a.Origin, "FEITIAN Technologies Co.,Ltd.") {
		t.Errorf("origin 里的厂商名被切掉了：%q", a.Origin)
	}
	if strings.HasPrefix(a.Origin, "Developer ID Application:") == false {
		t.Errorf("origin 开头不对：%q", a.Origin)
	}
}

func TestParseAssessRejectsWrongShapes(t *testing.T) {
	for _, in := range []string{"", "\n\n", "source=Notarized Developer ID\n", "这一行根本没有冒号\n"} {
		if _, err := ParseAssess(in); err == nil {
			t.Errorf("这份输入该报错却没报：%q", in)
		}
	}
	// 反过来的那支：多家用换行连着给，一家一行结论 + 各自的附属行，要数出几家就是几家。
	multi := fixture(t, "sig-notarized.txt") + "\n" + fixture(t, "sig-sealed.txt") + "\n" +
		fixture(t, "sig-rejected.txt")
	recs, err := ParseAssess(multi)
	if err != nil {
		t.Fatalf("三家连读失败：%v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("数出 %d 家，应为 3 家", len(recs))
	}
	if recs[1].Source != "" {
		t.Errorf("上一家的 source= 串到下一家了：%q", recs[1].Source)
	}
}

func TestClassifyPerRealShape(t *testing.T) {
	cases := []struct{ file, want string }{
		{"sig-notarized.txt", sigOK},
		{"sig-sealed.txt", sigTampered},
		{"sig-nores.txt", sigNoResource},
		{"sig-rejected.txt", sigBlocked},
		{"sig-missing.txt", sigGone},
	}
	for _, c := range cases {
		cat, known := classifyAssess(sigFixture(t, c.file))
		if !known || cat != c.want {
			t.Errorf("%s 判成 %q（认得出=%v），应为 %q", c.file, cat, known, c.want)
		}
	}
	// "有签名但没公证" 这一档这台机器上造不出来（本机过的包都过了公证），是手写的。
	// 记在这儿：这一档过了不等于真机验过。
	if cat, _ := classifyAssess(Assess{Phrase: "accepted", Source: "Developer ID"}); cat != sigNoNotary {
		t.Errorf("未公证那一档判成 %q", cat)
	}
	// accepted 却没给 source：我们不知道是谁签的，不许硬挑一类。
	if _, known := classifyAssess(Assess{Phrase: "accepted"}); known {
		t.Error("没有 source 的 accepted 不该被归成某一类")
	}
	// 苹果换了一句我们从没见过的好话/坏话：必须落到"没归类"，由界面说出来，
	// 而不是猜一个类别。
	if _, known := classifyAssess(Assess{Phrase: "signature looks lovely these days"}); known {
		t.Error("认不出的句子被硬归类了")
	}
}

func TestJudgeSignaturesRealMachineShapes(t *testing.T) {
	// 一台像本机这样的组合：一家公证好的 + ToDesk 那家被动过的。
	out := fixture(t, "sig-notarized.txt") + "\n" + fixture(t, "sig-sealed.txt")
	it := JudgeSignatures(SigRaw{Out: out, Checked: 2})
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("被动过的包混在里面却判成 %s：%s", it.Status, it.Value)
	}
	for _, want := range []string{"ToDesk.app", sigTampered, "线 =", "查了 2 家", "1 家在线外"} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("这句话里缺 %q：%q", want, it.Value)
		}
	}
	if it.Fix == "" {
		t.Error("要紧却没说这一页动不动手")
	}
	// 干净的那一份单独判：不许顺手点灯。
	clean := JudgeSignatures(SigRaw{Out: fixture(t, "sig-notarized.txt"), Checked: 1})
	if clean.Status != healthcheck.StatusOK || !strings.Contains(clean.Value, sigOK) {
		t.Errorf("已公证那家判成 %s：%s", clean.Status, clean.Value)
	}
	// 系统包 rejected 不算签名异常：第一屏就冤枉苹果是更糟的错。
	sys := JudgeSignatures(SigRaw{Out: fixture(t, "sig-rejected.txt"), Checked: 1})
	if sys.Status != healthcheck.StatusOK || !strings.Contains(sys.Value, "苹果不放行") {
		t.Errorf("系统包那档该另说一件事：%s %q", sys.Status, sys.Value)
	}
	if strings.Contains(sys.Value, "在线外") {
		t.Errorf("把系统包说成了签名异常：%q", sys.Value)
	}
	// 盘上已不在的那家不许被数进"已签名并已公证"：这条是本节最容易顺手犯的错。
	gone := JudgeSignatures(SigRaw{Out: fixture(t, "sig-missing.txt"), Checked: 1})
	if strings.Contains(gone.Value, "1 家已签名并已公证") {
		t.Errorf("包都不在了还说它签得好：%q", gone.Value)
	}
	if !strings.Contains(gone.Value, "盘上已经不在了") {
		t.Errorf("这一族要说清是卸载残留：%q", gone.Value)
	}
}

func TestJudgeSignaturesCountsAddUp(t *testing.T) {
	// 四家混一份：1 公证 + 1 被动过 + 1 系统不放行 + 1 不在盘上。
	out := strings.Join([]string{
		fixture(t, "sig-notarized.txt"), fixture(t, "sig-sealed.txt"),
		fixture(t, "sig-rejected.txt"), fixture(t, "sig-missing.txt"),
	}, "\n")
	it := JudgeSignatures(SigRaw{Out: out, Checked: 4})
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("判成 %s", it.Status)
	}
	// 数目要对得上：线外 1 家，剩下三家各有归宿，谁都不许被吞进"好"的那一栏。
	if !strings.Contains(it.Value, "1 家在线外") || !strings.Contains(it.Value, "另有 1 家苹果不放行") ||
		!strings.Contains(it.Value, "另有 1 家登记里还在") {
		t.Errorf("三栏数目没分开：%q", it.Value)
	}
}

func TestJudgeSignaturesUnnotarizedIsWarn(t *testing.T) {
	// 这一档这台机器上造不出来（本机过的包都过了公证），是手写的：
	// 只有 classify 那一条测试还不够 —— 类目对了但界面那一格不点灯，客户照样看不见。
	it := JudgeSignatures(SigRaw{Out: "/Applications/某.app: accepted\nsource=Developer ID\n", Checked: 1})
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("有签名没公证判成 %s：%s", it.Status, it.Value)
	}
	if !strings.Contains(it.Value, sigNoNotary) || !strings.Contains(it.Value, "某.app") {
		t.Errorf("这一档要指名是哪一家、缺哪一道手续：%q", it.Value)
	}
	if strings.Contains(it.Value, "已签名并已公证") {
		t.Errorf("没公证还说成公证过：%q", it.Value)
	}
}

func TestJudgeSignaturesTruncationLeavesTrace(t *testing.T) {
	// 预算用尽那一档必须在句子里留话：默默少查一半和"就这几家"长得一样。
	clean := JudgeSignatures(SigRaw{Out: fixture(t, "sig-notarized.txt"), Checked: 1, Skipped: 7})
	if !strings.Contains(clean.Value, "另有 7 家没查") {
		t.Errorf("干净那档没说漏了 7 家：%q", clean.Value)
	}
	bad := JudgeSignatures(SigRaw{Out: fixture(t, "sig-sealed.txt"), Checked: 1, Skipped: 3})
	if !strings.Contains(bad.Value, "另有 3 家没查") {
		t.Errorf("要紧那档没说漏了 3 家：%q", bad.Value)
	}
}

func TestJudgeSignaturesUnclassifiedStaysHonest(t *testing.T) {
	// 苹果以后换句子：这一格要说"这句话我们没归类"并带原话，
	// 既不许说成正常，也不许编一个类别。
	it := JudgeSignatures(SigRaw{Out: "/Applications/某.app: a brand new sentence from Apple", Checked: 1})
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("没归类的那家判成 %s", it.Status)
	}
	for _, want := range []string{"没归类", "a brand new sentence from Apple"} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("缺 %q：%q", want, it.Value)
		}
	}
}

func TestJudgeSignaturesUnreadThreeWays(t *testing.T) {
	cases := []struct{ name, out, err, want string }{
		{"命令跑挂", "", "spctl: operation not permitted", "operation not permitted"},
		{"一个字没印", "  \n", "", "一个字都没印"},
		{"形状认不出", "totally new layout\nwith no colon\n", "", "认不出"},
	}
	for _, c := range cases {
		it := JudgeSignatures(SigRaw{Out: c.out, Err: c.err, Checked: 5})
		if it.Status != healthcheck.StatusUnread {
			t.Errorf("%s 判成 %s，应为 unread", c.name, it.Status)
		}
		if !strings.Contains(it.Value, c.want) {
			t.Errorf("%s 缺 %q：%q", c.name, c.want, it.Value)
		}
		if it.Fix != "" {
			t.Errorf("%s 没判出来不许开药方", c.name)
		}
	}
	// 一家都没查到（Checked 写了数、输出却是空表）——这一档和上面三种都不同：
	// 命令跑成了，但我们给的那批路径一家都没落地，那句"全都签得好"绝对不能说。
	it := JudgeSignatures(SigRaw{Out: "", Err: "", Checked: 0})
	if it.Status != healthcheck.StatusUnread || !strings.Contains(it.Value, "一家都没查到") {
		t.Errorf("空表判成 %s：%q", it.Status, it.Value)
	}
	if strings.Contains(it.Value, "签得好") && !strings.Contains(it.Value, "不是") {
		t.Errorf("把没查到说成了干净：%q", it.Value)
	}
}
