package security

import (
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/healthcheck"
)

func TestChromeFactsFromRealShapes(t *testing.T) {
	f, err := mergeChrome(fixture(t, "chrome-preferences.txt"), fixture(t, "chrome-secure.txt"))
	if err != nil {
		t.Fatalf("真机形状合不出来：%v", err)
	}
	// 这几条就是本机这台 Chrome 的真读数（2026-09-29）：
	// 搜索引擎走百度、启动时打开指定的页、那条页是 baidu 首页、没人强制。
	if !strings.Contains(f.Search, "www.baidu.com") {
		t.Errorf("搜索引擎没从 default_search_provider_data 里认出来：%q", f.Search)
	}
	if f.Startup != "打开指定的页" {
		t.Errorf("启动档位读成 %q，应为「打开指定的页」（真机 restore_on_startup=4）", f.Startup)
	}
	if len(f.StartupURLs) != 1 || f.StartupURLs[0] != "https://www.baidu.com/" {
		t.Errorf("启动页读成 %v", f.StartupURLs)
	}
	if f.Forced {
		t.Error("这台机器的 Chrome 没有被强制设定，判成强制是假警报")
	}
	if f.Homepage != "" {
		t.Errorf("这台机器没单独设过主页，读成 %q", f.Homepage)
	}
	if f.NewtabOverride != "" {
		t.Errorf("新标签页没被占，读成 %q", f.NewtabOverride)
	}
	if f.OverrideCount != 0 {
		t.Errorf("覆盖条目这台机器是 0，读成 %d", f.OverrideCount)
	}
}

func TestJudgeBrowsersRealShapeIsOkAndSaysWhom(t *testing.T) {
	items := JudgeBrowsers([]BrowserRead{{
		Name: "Chrome", Exists: true,
		Prefs:  fixture(t, "chrome-preferences.txt"),
		Secure: fixture(t, "chrome-secure.txt"),
	}})
	if len(items) != 1 {
		t.Fatalf("判出 %d 条", len(items))
	}
	it := items[0]
	if it.Status != healthcheck.StatusOK {
		t.Errorf("这台机器的 Chrome 判成 %s：%s", it.Status, it.Value)
	}
	// 就算判正常，也要把"是谁定的"摊开：来源为空串时这一格要明说，
	// 不许留一行让人以为是浏览器自己默认的。
	for _, want := range []string{"搜索走", "启动时 打开指定的页", "启动页 https://www.baidu.com/"} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("这句话里缺 %q：%q", want, it.Value)
		}
	}
	if it.Source == "" {
		t.Error("没写出处")
	}
}

func TestBrowserItemNeverCarriesNonWhitelistedFields(t *testing.T) {
	// 这是隐私那一格的命门。夹具里**故意**埋了三样白名单外的东西：
	// Safety Hub 扫出来的后台登录地址、账号邮箱、头像地址 —— 真机上那些
	// 是老板自己几十个真实管理后台入口。先量尺子（确认夹具里真有），
	// 再看报告里有没有。
	prefs := fixture(t, "chrome-preferences.txt")
	for _, decoy := range []string{"192.0.2.7", "someone@example.com", "passwordCheckOrigins", "SIGNATURE=s96-c"} {
		if !strings.Contains(prefs, decoy) {
			t.Fatalf("夹具里的诱饵字段 %q 不在了，这一条考不到白名单那道线", decoy)
		}
	}
	it := browserItem(BrowserRead{Name: "Chrome", Exists: true, Prefs: prefs,
		Secure: fixture(t, "chrome-secure.txt")})
	for _, decoy := range []string{"192.0.2.7", "someone@example.com", "passwordCheckOrigins",
		"SIGNATURE", "safety_hub", "account_info", "guid", "824EA224"} {
		if strings.Contains(it.Value, decoy) || strings.Contains(it.Fix, decoy) || strings.Contains(it.Title, decoy) {
			t.Errorf("白名单外的字段漏进了报告（%q）：%q", decoy, it.Value)
		}
	}
}

func TestBrowserItemWarnsOnBareIPStartup(t *testing.T) {
	// 这台机器上造不出"主页被助手改了"（要真装一个），这一份是手写的，
	// 形状照 Chrome 那两份文件。裸 IP 当启动页是装机现场最常见的劫持形状。
	hijack := `{"session":{"restore_on_startup":4,"startup_urls":["http://203.0.113.66:8080/homesearch"]}}`
	it := browserItem(BrowserRead{Name: "Chrome", Exists: true, Prefs: hijack})
	if it.Status != healthcheck.StatusWarn {
		t.Fatalf("裸 IP 启动页判成 %s：%s", it.Status, it.Value)
	}
	for _, want := range []string{"线 =", "203.0.113.66", "http://203.0.113.66:8080/homesearch"} {
		if !strings.Contains(it.Value, want) {
			t.Errorf("这句话里缺 %q：%q", want, it.Value)
		}
	}
	if it.Fix == "" {
		t.Error("要紧却没说这一页动不动手")
	}
}

func TestBrowserItemWarnsOnForcedAndNewtabOverride(t *testing.T) {
	// 两档各一支，红法不同：强制（managed/policy）那一档说的是
	// "用户在浏览器里改了也不生效"，新标签页那一档说的是"某个扩展占了这一格"。
	forced := browserItem(BrowserRead{Name: "Chrome", Exists: true,
		Prefs: `{"homepage":"https://start.example/","homepage_is_managed":true}`})
	if forced.Status != healthcheck.StatusWarn || !strings.Contains(forced.Value, "被强制设定") {
		t.Errorf("强制设定那一档没抓到：%s %q", forced.Status, forced.Value)
	}
	tab := browserItem(BrowserRead{Name: "Edge", Exists: true,
		Prefs: `{"extensions":{"chrome_url_overrides":{"newtab":"mfemflcdjfojppjgmbhjbccjndoekhcj"}}}`})
	if tab.Status != healthcheck.StatusWarn || !strings.Contains(tab.Value, "新标签页被扩展占了") {
		t.Errorf("新标签页被占那一档没抓到：%s %q", tab.Status, tab.Value)
	}
	// 搜索引擎被策略按着头那一支：enforced_by_policy 单独也够。
	policy := browserItem(BrowserRead{Name: "Chrome", Exists: true,
		Prefs: `{"default_search_provider_data":{"mirrored_template_url_data":{"url":"https://s.example/?q={searchTerms}","enforced_by_policy":true}}}`})
	if policy.Status != healthcheck.StatusWarn || !strings.Contains(policy.Value, "被强制设定") {
		t.Errorf("搜索引擎强制那一档没抓到：%s %q", policy.Status, policy.Value)
	}
}

func TestSafariUnreadCarriesAppleReason(t *testing.T) {
	// 本机实测：Safari 那份偏好在这个沙盒容器外读不到，苹果原话是
	// "Operation not permitted"。这一档不许写成"Safari 没被改过"。
	it := browserItem(BrowserRead{Name: "Safari", Exists: true,
		ReadErr: "cat: ~/Library/Containers/com.apple.Safari/Data/.../com.apple.Safari.plist: Operation not permitted"})
	if it.Status != healthcheck.StatusUnread {
		t.Fatalf("判成 %s，应为 unread", it.Status)
	}
	if !strings.Contains(it.Value, "Operation not permitted") {
		t.Errorf("苹果那句原话没原样带上：%q", it.Value)
	}
	for _, lie := range []string{"没被改过", "没设过", "没动过"} {
		if strings.Contains(it.Value, lie) {
			t.Errorf("把读不到说成了 %q：%q", lie, it.Value)
		}
	}
}

func TestBrowserNotInstalledAndMissingFiles(t *testing.T) {
	items := JudgeBrowsers([]BrowserRead{
		{Name: "Brave", Exists: false},
		{Name: "Vivaldi", Exists: true},
		{Name: "Chrome", Exists: true, Prefs: `{}`},
	})
	if len(items) != 3 {
		t.Fatalf("出了 %d 条，传几家就该出几家", len(items))
	}
	if items[0].Status != healthcheck.StatusOK || !strings.Contains(items[0].Value, "没装") {
		t.Errorf("没装那一家要说没装：%s %q", items[0].Status, items[0].Value)
	}
	// 装了但两份文件都不在 —— 这是"读不到"，不是"没设过"：
	// 一家开着过的浏览器一定有这两份文件，文件不在说明我们找错了地方。
	if items[1].Status != healthcheck.StatusUnread || !strings.Contains(items[1].Value, "不在") {
		t.Errorf("文件不在要说读不到：%s %q", items[1].Status, items[1].Value)
	}
	// 有一份合法但空的偏好文件：那是"这家浏览器读了，什么都没设"。
	if items[2].Status != healthcheck.StatusOK {
		t.Errorf("空偏好判成 %s：%s", items[2].Status, items[2].Value)
	}
}

func TestMergeChromeRejectsGarbage(t *testing.T) {
	// 半截 JSON 不许读成"这台机器浏览器干净"：那是把解析失败说成没设置。
	if _, err := mergeChrome("{不是 JSON", ""); err == nil {
		t.Error("畸形偏好没报错")
	}
	f, err := mergeChrome("", fixture(t, "chrome-secure.txt"))
	if err != nil {
		t.Fatalf("只有一份文件时不该报错：%v", err)
	}
	// 只给 Secure 也要能出启动页；只给 Preferences 也要能出搜索引擎 ——
	// 这两把键分别在两份文件里，任何一路漏了都会印出"没设过"那句假话。
	if len(f.StartupURLs) != 1 {
		t.Errorf("只有 Secure 时启动页丢了：%v", f.StartupURLs)
	}
	f2, err := mergeChrome(fixture(t, "chrome-preferences.txt"), "")
	if err != nil || !strings.Contains(f2.Search, "baidu") {
		t.Errorf("只有 Preferences 时搜索引擎丢了：%q, %v", f2.Search, err)
	}
}
