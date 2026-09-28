//go:build darwin

package security

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/healthcheck"
)

// keyOf 复刻 execx 内部那把 Fake 查表用的键（它是小写的，测不了就得自己拼）：
// 拼错了就是"这一路压根没被调用过"，那种假绿比红更坏 —— 下面每条都靠它对上号。
func keyOf(name string, args []string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}

// 这一份测的是采集层怎么把命令的下场搬进材料。命门只有一条：
// 苹果把结论放在哪儿，我们就得去哪儿取 —— 放错了地方就会读成"一个字没印"。

func TestAssessTextTakesStderrBecauseThatIsWhereApplePrints(t *testing.T) {
	// 本机实测（2026-09-29，Docker / Chrome / Calculator / ToDesk 四个真包）：
	// accepted 退 0、rejected 退 3、"sealed resource…"退 1，**stdout 全是空**，
	// 判词全在 stderr。拿 stdout 会把 Docker 读成"没印字"，
	// 拿退出码非零当失败会把最该报的那几档整族丢掉。
	cases := []struct {
		name   string
		out    string
		stderr string
		err    error
		want   string
	}{
		{"accepted 那档判词在 stderr", "", "/Applications/Docker.app: accepted\nsource=Notarized Developer ID\n",
			nil, "accepted"},
		{"rejected 退 3 也是答案", "", "/System/Applications/Calculator.app: rejected\norigin=Software Signing",
			errors.New("exit status 3"), "rejected"},
		{"损坏退 1 也是答案", "", "/Applications/ToDesk.app: a sealed resource is missing or invalid",
			errors.New("exit status 1"), "sealed resource"},
		{"两个流都空才叫没读到", "", "", errors.New("fork/exec /usr/sbin/spctl: no such file or directory"),
			"no such file"},
		{"退 0 却一个字没印", "", "", nil, "stdout 与 stderr 都空"},
	}
	for _, tc := range cases {
		got := assessText(tc.out, tc.stderr, tc.err)
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s：assessText = %q，要含 %q", tc.name, got, tc.want)
		}
	}
}

func TestCollectSignaturesKeepsEveryFamilyAndSaysWhich(t *testing.T) {
	// 三家：一家干净、一家损坏、一家苹果不放行。三家的判词都得进 Out，
	// 一家都不许因为退出码非零就消失 —— 少了那一家，屏幕上"查了 1 家，全都签得好"就是假话。
	fake := &execx.Fake{Results: map[string]execx.Result{
		keyOf("/usr/sbin/spctl", []string{"-a", "-vv", "-t", "install", "/Applications/Docker.app"}): {
			Stderr: "/Applications/Docker.app: accepted\nsource=Notarized Developer ID\norigin=Developer ID Application: Docker Inc (9BNSXJN65R)"},
		keyOf("/usr/sbin/spctl", []string{"-a", "-vv", "-t", "install", "/Applications/ToDesk.app"}): {
			Stderr: "/Applications/ToDesk.app: a sealed resource is missing or invalid",
			Err:    errors.New("exit status 1")},
		keyOf("/usr/sbin/spctl", []string{"-a", "-vv", "-t", "install", "/System/Applications/Calculator.app"}): {
			Stderr: "/System/Applications/Calculator.app: rejected\norigin=Software Signing",
			Err:    errors.New("exit status 3")},
	}}
	raw := collectSignatures(context.Background(), fake,
		[]string{"/Applications/Docker.app", "/Applications/ToDesk.app", "/System/Applications/Calculator.app"},
		sigBudget)
	if raw.Err != "" {
		t.Fatalf("三家都给了答案，这一路不该整体报错：%q", raw.Err)
	}
	if raw.Checked != 3 {
		t.Errorf("Checked=%d，应为 3", raw.Checked)
	}
	recs, err := ParseAssess(raw.Out)
	if err != nil {
		t.Fatalf("采集层拼出来的这份判据层认不出：%v —— 原文 %q", err, raw.Out)
	}
	if len(recs) != 3 {
		t.Fatalf("认出 %d 家，应为 3 家：%q", len(recs), raw.Out)
	}
	// 每家都得带自己的路径：不带的话屏幕上"这一家被动过"没人知道说的是谁。
	for _, r := range recs {
		if !strings.HasPrefix(r.Path, "/") {
			t.Errorf("这一家的路径不像话：%q", r.Path)
		}
	}
	// 三家的类必须各不相同地留下来。句子里印的是我们归好的类（"封好之后被动过"），
	// 不是苹果原话 —— 原话那一份要留在 unread 那一档才用，签得好/签坏这一档要的是能读的结论。
	items := JudgeSignatures(raw)
	if items.Status != healthcheck.StatusWarn {
		t.Errorf("有一家封好之后被动过，这一格判成 %s", items.Status)
	}
	for _, want := range []string{"查了 3 家", "ToDesk.app", "封好之后被动过"} {
		if !strings.Contains(items.Value, want) {
			t.Errorf("Value 里少了 %q：%q", want, items.Value)
		}
	}
	// Docker 那一家签得好，不许出现在异常名单里：它一进去，"1 家在线外"这个数就假了。
	if strings.Contains(items.Value, "Docker.app") {
		t.Errorf("已公证那家被列进异常名单：%q", items.Value)
	}
	// Calculator 是 rejected：它不算签名异常，但必须作为"另一件事"在场，
	// 不许悄悄从句子消失。
	if !strings.Contains(items.Value, "苹果不放行") {
		t.Errorf("不放行那一族没说明白：%q", items.Value)
	}
}

func TestCollectSignaturesRecordsAFamilyThatPrintedNothing(t *testing.T) {
	// 一家命令跑挂且一个字没印：这一家要留一行"这一家没读到"，
	// 不能整格 unread（那样会把另外两家查出来的东西一起丢）。
	fake := &execx.Fake{Results: map[string]execx.Result{
		keyOf("/usr/sbin/spctl", []string{"-a", "-vv", "-t", "install", "/Applications/A.app"}): {
			Stderr: "/Applications/A.app: accepted\nsource=Notarized Developer ID"},
		keyOf("/usr/sbin/spctl", []string{"-a", "-vv", "-t", "install", "/Applications/B.app"}): {
			Err: errors.New("exit status 1")},
	}}
	raw := collectSignatures(context.Background(), fake,
		[]string{"/Applications/A.app", "/Applications/B.app"}, sigBudget)
	recs, err := ParseAssess(raw.Out)
	if err != nil {
		t.Fatalf("认不出：%v —— %q", err, raw.Out)
	}
	if len(recs) != 2 {
		t.Fatalf("认出的家是 %d，应为 2 —— 塌那家也必须在场", len(recs))
	}
	items := JudgeSignatures(raw)
	if items.Status != healthcheck.StatusWarn {
		t.Errorf("有一家没归类却判成 %s", items.Status)
	}
	if !strings.Contains(items.Value, "B.app") {
		t.Errorf("没说是哪一家没读到：%q", items.Value)
	}
}

func TestCollectSignaturesCapsAndSaysHowManyWereLeft(t *testing.T) {
	// 家数超过上限：多出来的不许默默丢掉，Skipped 要写清几家没查，
	//  Checked 只数真查过的。
	var bundles []string
	for i := 0; i < sigMaxBundles+7; i++ {
		bundles = append(bundles, "/Applications/包"+itoaP(i)+".app")
	}
	raw := collectSignatures(context.Background(), &execx.Fake{}, bundles, sigBudget)
	if raw.Checked != sigMaxBundles {
		t.Errorf("查了 %d 家，上限是 %d", raw.Checked, sigMaxBundles)
	}
	if raw.Skipped != 7 {
		t.Errorf("Skipped=%d，应为 7", raw.Skipped)
	}
	items := JudgeSignatures(raw)
	// 上限外的一家都没查 + 上限内的全是"没有 stderr 没有 stdout"（Fake 空表）：
	// 这一格只能是 unread 或 warn，绝不能是 ok。
	if items.Status == healthcheck.StatusOK {
		t.Errorf("一份什么都没查到的材料判成了 ok：%q", items.Value)
	}
}

func TestScanPageReadUsesCacheAndNeverAsksApple(t *testing.T) {
	// 这一条钉的是那一趟实测逼出来的规矩：**进这一页不许碰 sfltool**。
	// 它走的是 SFAuthorization → AuthorizationCopyRights（本机 sample 抓到的栈），
	// 一碰就会在用户屏幕上叠一层密码框，没人点就永不返回（实测五分钟 0 字节），
	// 而我们掐掉客户端那层弹窗还留着。界面那边只是"刷新"，没人预期它要密码。
	path := t.TempDir() + "/security-btm.json"
	taken := time.Now().Add(-9 * time.Minute)
	if err := SaveBTM(path, BTMCache{TakenAt: taken, Raw: fixture(t, "btm-real.txt")}); err != nil {
		t.Fatalf("缓存存不下去：%v", err)
	}
	fake := &execx.Fake{}
	rep, err := Scan(context.Background(), fake, time.Now(), path, false)
	if err != nil {
		t.Fatalf("单路没材料不该带走整趟：%v", err)
	}
	for _, c := range fake.Calls {
		if strings.Contains(c, "sfltool") {
			t.Errorf("进这一页去问苹果了：%q —— 那一条会在用户屏幕上弹一层密码框", c)
		}
	}
	var it healthcheck.Item
	for _, x := range rep.Items {
		if x.Key == "btm" {
			it = x
			break
		}
	}
	if it.Status == healthcheck.StatusUnread {
		t.Errorf("缓存里明明有账，这一格还读不到：%q", it.Value)
	}
	// 出处那一句必须跟着印：没有它，读者会把九分钟前那份账当成现状。
	if !strings.Contains(it.Value, "9 分钟") || !strings.Contains(it.Value, "缓存") {
		t.Errorf("「这份账采于何时」那句没印出来：%q", it.Value)
	}
	// 签名那一路的材料来自同一份缓存 —— 不活读也得真去 assess 那几家。
	if rep.SigChecked == 0 {
		t.Errorf("缓存里有五家 app 包，签名这一路一家都没查（Checked=%d）：%q",
			rep.SigChecked, sigValue(rep))
	}
	if strings.Contains(sigValue(rep), "自启来源那一路没读到") {
		t.Errorf("上一路明明从缓存读到了，签名这格还赖它：%q", sigValue(rep))
	}
}

func TestScanWithoutCacheSaysNotReadYet(t *testing.T) {
	// 第一次用这台机器（还没有缓存）：三格都必须以"没活读过"在场，
	// 一句都不许写成"这台机器没有常驻项"或"0 条登记"——那是把我们的
	// 文件还没生成说成机器干净，而客户看完这一屏就不会去点那颗按钮了。
	fake := &execx.Fake{}
	rep, err := Scan(context.Background(), fake, time.Now(), t.TempDir()+"/不在这里的.json", false)
	if err != nil {
		t.Fatalf("没缓存不是错误：%v", err)
	}
	for _, c := range fake.Calls {
		if strings.Contains(c, "sfltool") {
			t.Errorf("没有缓存也不许自己去问苹果（那要用户点授权）：%q", c)
		}
	}
	want := map[string]bool{"btm": false, "btm-unsigned": false, "signature": false}
	for _, it := range rep.Items {
		if _, ok := want[it.Key]; !ok {
			continue
		}
		want[it.Key] = true
		if it.Status != healthcheck.StatusUnread {
			t.Errorf("%s 没缓存却判成 %s：%q", it.Key, it.Status, it.Value)
		}
		// 第二格故意不重复那句原因，只说"同上一格"（一格一句原话，
		// 两格都印就变成同一件事在这屏上出现两次）。
		needle := "还没活读"
		if it.Key == "btm-unsigned" {
			needle = "同上一格"
		}
		if !strings.Contains(it.Value, needle) {
			t.Errorf("%s 那句要带 %q：%q", it.Key, needle, it.Value)
		}
		if strings.Contains(it.Value, "0 条登记") || strings.Contains(it.Value, "没有常驻项") {
			t.Errorf("%s 把「没采过」说成了「这台机器没有常驻项」：%q", it.Key, it.Value)
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("%s 那一格从列表里消失了", k)
		}
	}
	if rep.SigChecked != 0 {
		t.Errorf("上一路没材料，签名这一路却查了 %d 家", rep.SigChecked)
	}
}

func sigValue(rep Report) string {
	for _, it := range rep.Items {
		if it.Key == "signature" {
			return it.Value
		}
	}
	return ""
}

func TestScanSignatureLaneBlamesTheRightLane(t *testing.T) {
	// 签名那一路的材料来自 BTSS 那一路。上一路塌了，这一格要说的是
	// 「因为上一路没读到」，不是「这台机器没有要查的包」——
	// 后一句会把人支去查苹果，前一句才把人支去查权限。
	btmKey := keyOf("/usr/bin/sfltool", []string{"dumpbtm"})
	guard := func(res map[string]execx.Result) healthcheck.Item {
		fake := &execx.Fake{Results: res}
		// refresh=true：这一档要看的正是"活读那一路塌了签名这格怎么说"。
		// 平时进页不活读（见 btmcache.go 那段的实测），拿 Fake 测不到那条路。
		rep, err := Scan(context.Background(), fake, time.Now(),
			t.TempDir()+"/btm.json", true)
		if err != nil {
			t.Fatalf("Scan 整趟返了 error（单路塌了不该带走整趟）：%v", err)
		}
		for _, it := range rep.Items {
			if it.Key == "signature" {
				return it
			}
		}
		t.Fatal("签名那一格从列表里消失了")
		return healthcheck.Item{}
	}

	// 上一路塌：命令跑挂那一档。
	it := guard(map[string]execx.Result{
		btmKey: {Err: errors.New("sfltool: operation not permitted")},
	})
	if it.Status != healthcheck.StatusUnread {
		t.Errorf("上一路塌了签名这格判成 %s", it.Status)
	}
	if !strings.Contains(it.Value, "operation not permitted") {
		t.Errorf("没把上一路那句原因原样带上：%q", it.Value)
	}
	if strings.Contains(it.Value, "没有可查的包") && !strings.Contains(it.Value, "自启来源") {
		t.Errorf("这句会让人去查苹果而不是查权限：%q", it.Value)
	}

	// 上一路读到了：材料就从那 10 条里来，Checked 不该是 0。
	it = guard(map[string]execx.Result{
		btmKey: {Stdout: fixture(t, "btm-real.txt")},
	})
	if strings.Contains(it.Value, "自启来源那一路没读到") {
		t.Errorf("上一路明明读到了，这一格还赖它：%q", it.Value)
	}
	if it.Status == healthcheck.StatusOK {
		t.Errorf("Fake 一台真包都没 assess 成功（返回全空），这一格不许是 ok：%q", it.Value)
	}
}

func TestCollectDefensesGivesEveryLaneItsOwnOutcome(t *testing.T) {
	// 六路各给一种下场：两路正常、一路跑挂、一路退 0 但空、一路给垃圾、一路超时形状。
	// 这里钉的是"采集层不许替判据层把读不到折算成空字符串"。
	fake := &execx.Fake{Results: map[string]execx.Result{
		keyOf("/usr/bin/csrutil", []string{"status"}):                                          {Stdout: fixture(t, "sip.txt")},
		keyOf("/usr/bin/fdesetup", []string{"status"}):                                         {Err: errors.New("fdesetup: this user must be an admin")},
		keyOf("/usr/sbin/spctl", []string{"--status"}):                                         {Stdout: fixture(t, "gatekeeper.txt")},
		keyOf("/usr/libexec/ApplicationFirewall/socketfilterfw", []string{"--getglobalstate"}): {Stdout: ""},
	}}
	raw := collectDefenses(context.Background(), fake)
	if raw.SIP.Out == "" || raw.SIP.Err != "" {
		t.Errorf("SIP 那一路没搬回原话：%+v", raw.SIP)
	}
	if raw.FileVault.Err == "" {
		t.Error("跑挂那一路的原因被采集层吞了 —— 屏幕上就只剩「这道防线是关的」这种猜话")
	}
	if raw.Firewall.Out != "" || raw.Firewall.Err != "" {
		t.Errorf("命令一个字没印，材料里不该凭空有字：%+v", raw.Firewall)
	}
	// 一个字没印的那一路，判出来必须是 unread，不是"这道防线开着"。
	for _, it := range JudgeDefenses(raw) {
		if it.Key == "firewall" && it.Status != healthcheck.StatusUnread {
			t.Errorf("防火墙那一路退 0 但没印字，判成 %s：%q", it.Status, it.Value)
		}
	}
	// 没在 Fake 里登记的那一路（blockall、listen）拿到全空：也要以 unread 在场。
	if n := len(JudgeDefenses(raw)); n != 5 {
		t.Errorf("防线条目 %d 条，应为 5 条 —— 塌了的不许从列表里消失", n)
	}
}

func TestChromeProfilesLabelsEveryProfile(t *testing.T) {
	// 这一条不碰真机：造一个临时目录树，钉的是"多 profile 时标签要带 profile 名"。
	base := t.TempDir()
	for _, name := range []string{"Default", "Profile 2", "Profile 10", "NotAProfile"} {
		if err := os.MkdirAll(base+"/"+name, 0o755); err != nil {
			t.Fatalf("%s 建不起来：%v", name, err)
		}
	}
	got := chromeProfiles(base)
	// 钉三件事：Default 永远排第一（标签靠它）、"Profile N" 按字典序进（10 在 2 前面，
	// 界面那一列就是按这个序铺的），而名字里带 profile 的杂目录（NotAProfile、
	// 缓存那类）一个都不许进来 —— 进来了屏幕上就会多出几家不存在的浏览器。
	if strings.Join(got, "|") != base+"/Default|"+base+"/Profile 10|"+base+"/Profile 2" {
		t.Errorf("profile 清单不对：%v", got)
	}
}

// slowRunner 是"这一路慢到点"的那种命令：真起一次 sleep 太慢也不可控，
// 这一路要钉的是我们到点之后说什么话。
type slowRunner struct{ d time.Duration }

func (s slowRunner) Run(ctx context.Context, _ string, _ ...string) (string, string, error) {
	select {
	case <-time.After(s.d):
		return "", "", nil
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
}

func TestCollectDefensesNeverWaitsOnASlowCommand(t *testing.T) {
	// 这一条对着的是本版真踩过的坑：预算只在调用方上闸、runCmdCtx 自己不上的时候，
	// 一条挂住的命令能让整页一直转（本机实测卡了一小时才查出是这里）。
	// 闸挪进 runCmdCtx 之后，这一路最迟 defenseBudget 到点就必须交回来，
	// 而且一条都没读到的那几路仍然要在列表里在场 —— 不许塌成"这台机器没问题"。
	done := make(chan Raw, 1)
	go func() { done <- collectDefenses(context.Background(), slowRunner{d: time.Hour}) }()
	select {
	case raw := <-done:
		if raw.SIP.Err == "" || !strings.Contains(raw.SIP.Err, "预算用尽") {
			t.Errorf("挂住的那一路没留下「预算用尽」这句：%+v", raw.SIP)
		}
		if n := len(JudgeDefenses(raw)); n != 5 {
			t.Errorf("全挂的一趟判出 %d 条，应为 5 条 —— 读不到的那几格不许从列表里消失", n)
		}
	case <-time.After(defenseBudget + 3*time.Second):
		t.Fatal("collectDefenses 超过自己的预算还没交回来 —— 闸没上在这一路里")
	}
}

func TestRunCmdCtxSaysWhoKilledIt(t *testing.T) {
	// 本机实测踩过这一条：sfltool 冷机器 23.7 秒，第一版给 8 秒，
	// execx 到点把整组掀掉，交回来的只有 "signal: killed" ——
	// 屏幕上那句 "读不到：signal: killed" 谁看都会以为要去要权限，
	// 而真相是我们给的时间不够，该改的是预算不是权限。
	c := runCmdCtx(context.Background(), slowRunner{d: time.Hour},
		100*time.Millisecond, "/usr/bin/sfltool", "dumpbtm")
	if c.Err == "" {
		t.Fatal("到点了却没留下原因")
	}
	if !strings.Contains(c.Err, "预算用尽") {
		t.Errorf("这句要把「是我们掐的」说出来：%q", c.Err)
	}
	if !strings.Contains(c.Err, "100ms") {
		t.Errorf("这句要带上给的是多少时间，下一个人才知道该改哪：%q", c.Err)
	}
	if strings.Contains(c.Err, "signal: killed") {
		t.Errorf("还在把内核那句原样往外抛：%q", c.Err)
	}
}

func TestRunCmdCtxKeepsRealFailureVerbatim(t *testing.T) {
	// 反面对照：没到点而命令自己跑挂时，苹果那句原因必须原样留着 ——
	// 两处都改写成"预算用尽"就再没人会去查权限了。
	fake := &execx.Fake{Results: map[string]execx.Result{
		keyOf("/usr/bin/csrutil", []string{"status"}): {
			Err: errors.New("csrutil: 需要管理员权限")},
	}}
	c := runCmdCtx(context.Background(), fake, 4*time.Second, "/usr/bin/csrutil", "status")
	if c.Err != "csrutil: 需要管理员权限" {
		t.Errorf("跑挂那句被改写了：%q", c.Err)
	}
}

func TestCollectSignaturesStopsAtItsOwnDeadline(t *testing.T) {
	// 时间到点那一种"没查完"：Checked 只数真查过的，Skipped 要说还剩几家，
	// 而且这一路已经查出来的那几家不许跟着丢。
	raw := collectSignatures(context.Background(), slowRunner{d: 60 * time.Millisecond},
		[]string{"/A.app", "/B.app", "/C.app", "/D.app"}, 100*time.Millisecond)
	if raw.Err == "" || !strings.Contains(raw.Err, "预算用尽") {
		t.Errorf("到点没留下那句话：%q", raw.Err)
	}
	if raw.Checked >= 4 {
		t.Errorf("四家全查完了？预算只有 100ms，Checked=%d", raw.Checked)
	}
	if raw.Skipped == 0 {
		t.Errorf("没查的家数没记下来：Checked=%d Skipped=%d", raw.Checked, raw.Skipped)
	}
	if raw.Checked > 0 && raw.Out == "" {
		t.Error("已经查到的那几家被整格丢掉了")
	}
}

func TestPageElapsedExcludesTheHumanWait(t *testing.T) {
	// 这一条钉的是"人按了那颗按钮之后就不许再拿页预算去罚他"：
	// 把等待扣出去，sigBudgetFor 才还会给签名留时间。
	cases := []struct {
		total, waited time.Duration
		want          time.Duration
	}{
		{25 * time.Second, 0, 25 * time.Second},                  // 没活读：一分不扣
		{120 * time.Second, 100 * time.Second, 20 * time.Second}, // 等人在弹窗上打字：那一段不算
		{300 * time.Millisecond, 300 * time.Millisecond, 0},      // 全花在等上：剩 0，不是负数
		{5 * time.Second, 30 * time.Second, 0},                   // 时钟回拨也会出这种数：不许把负数喂下去
	}
	for _, tc := range cases {
		if got := pageElapsed(tc.total, tc.waited); got != tc.want {
			t.Errorf("跑了 %v 等了 %v，页计时该算 %v，实得 %v", tc.total, tc.waited, tc.want, got)
		}
	}
	// 反证对着的那一支：不扣这一段（把 pageElapsed 换成直接用 total），
	// 活读等了 100 秒这一趟就会把签名那一格判成"预算用完了"。
	if got := sigBudgetFor(pageElapsed(120*time.Second, 100*time.Second)); got != sigBudget {
		t.Errorf("等过授权之后签名这一路应拿满 %v，实得 %v", sigBudget, got)
	}
	if got := sigBudgetFor(pageElapsed(24*time.Second, 0)); got != time.Second {
		t.Errorf("没活读而前面跑了 24 秒，签名应只剩 1 秒，实得 %v", got)
	}
}

func TestSigBudgetForNeverCrossesThePageLine(t *testing.T) {
	// 这一格钉的是"签名那一路不许把整页拖过线"：给的时间随前面跑掉的秒数缩水，
	// 剩 0 就不许再开 timer（拿负数去 WithTimeout 会立刻到点，屏幕上就只剩一句怪话）。
	cases := []struct {
		elapsed time.Duration
		want    time.Duration
	}{
		{1 * time.Second, sigBudget},         // 前面快：拿满
		{22 * time.Second, 3 * time.Second},  // 前面慢：只剩 3 秒
		{pageBudget, 0},                      // 一点不剩
		{30 * time.Second, -5 * time.Second}, // 超线：负数交给调用方说明白
	}
	for _, tc := range cases {
		if got := sigBudgetFor(tc.elapsed); got != tc.want {
			t.Errorf("跑了 %v 之后签名该拿 %v，实得 %v", tc.elapsed, tc.want, got)
		}
	}
}

func TestSafariLaneSaysWhereItActuallyRead(t *testing.T) {
	// 本机实测：Safari 那份在 Containers 里，容器外读是 operation not permitted。
	// 上一版这一格的出处印的是别家浏览器的 Application Support，那句是错话 ——
	// 出处说错地方，下一个人就会去一个没有文件的路径里找答案。
	r := safariRead()
	if !strings.Contains(r.Where, "Containers") || !strings.Contains(r.Where, "com.apple.Safari") {
		t.Errorf("Safari 那一格的出处没指向容器：%q", r.Where)
	}
	// 出处那一串是"路径（说明）"：路径才是人会去点开的那个位置，
	// 所以钉的是路径那一段 —— 括号里那句"不是 Application Support 下的 JSON"
	// 是特意写给读的人看的澄清，把它算成"跟着别家说"就是把澄清也一并禁掉了。
	pathOnly := r.Where
	if i := strings.IndexRune(pathOnly, '（'); i >= 0 {
		pathOnly = pathOnly[:i]
	}
	if strings.Contains(pathOnly, "Application Support") {
		t.Errorf("Safari 的出处路径跟着别家浏览器说了：%q", pathOnly)
	}
	if !strings.HasSuffix(pathOnly, "com.apple.Safari.plist") {
		t.Errorf("Safari 的出处没指到那份 plist 本身：%q", pathOnly)
	}
	if home := os.Getenv("HOME"); home != "" && strings.Contains(r.Where, home) {
		t.Errorf("出处里带着家目录全名（机器身份）：%q", r.Where)
	}
	it := browserItem(r)
	if it.Source != r.Where {
		t.Errorf("界面那一格的出处没沿用采集层给的位置：%q vs %q", it.Source, r.Where)
	}
	// Safari 在判据里永远是 unread（读不到或格式没解），不许出现"没设过主页"这种结论。
	if it.Status != healthcheck.StatusUnread && it.Status != healthcheck.StatusOK {
		t.Errorf("Safari 判成 %s：%q", it.Status, it.Value)
	}
	if it.Status == healthcheck.StatusOK && !strings.Contains(it.Value, "不等于没装") {
		t.Errorf("那一格 ok 只在「没找到痕迹」这一句上成立：%q", it.Value)
	}
}

func TestScrubHomeOnlyTouchesHome(t *testing.T) {
	home := os.Getenv("HOME")
	if home == "" {
		t.Skip("这台机器没给 HOME")
	}
	if got := scrubHome(home + "/Library/Foo/Google/Chrome"); got != "~/Library/Foo/Google/Chrome" {
		t.Errorf("前缀没换掉：%q", got)
	}
	if got := scrubHome("open " + home + "/x: operation not permitted"); got != "open ~/x: operation not permitted" {
		t.Errorf("句子里的那一段没换：%q", got)
	}
	if got := scrubHome("/Applications/Docker.app"); got != "/Applications/Docker.app" {
		t.Errorf("系统路径被乱改了：%q", got)
	}
	if got := scrubHome(home); got != "~" {
		t.Errorf("整个就是家目录时应印 ~：%q", got)
	}
}
