package security

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/yuhox/steward/internal/healthcheck"
)

// 浏览器这一节判的是"主页与搜索被谁定了"。
//
// 为什么只按白名单字段解码，不整份 walk：本机实测 Chrome 那 390 KB 的
// Preferences 里，同一个文件装着 profile 的内容设置、账号头像地址，还装着
// Safety Hub 扫出来的**几十个真实后台登录地址**（含公网 IP 和端口）。
// 我们要的那几个键只占其中几十十字节；把整份读进结构再打印，
// 就等于把别人的登录入口抄进我们的报告里。这条规矩和别处"凭据只按字段读"是同一件事。
type chromePrefs struct {
	Homepage          string `json:"homepage"`
	HomepageIsNewtab  bool   `json:"homepage_is_newtabpage"`
	HomepageIsManaged bool   `json:"homepage_is_managed"`
	Session           struct {
		RestoreOnStartup int      `json:"restore_on_startup"`
		StartupURLs      []string `json:"startup_urls"`
	} `json:"session"`
	DefaultSearchProviderData struct {
		MirroredTemplateURLData struct {
			URL              string `json:"url"`
			Keyword          string `json:"keyword"`
			OriginatingURL   string `json:"originating_url"`
			SuggestionsURL   string `json:"suggestions_url"`
			EnforcedByPolicy bool   `json:"enforced_by_policy"`
			FeaturedByPolicy bool   `json:"featured_by_policy"`
		} `json:"mirrored_template_url_data"`
	} `json:"default_search_provider_data"`
	Extensions struct {
		ChromeURLOverrides map[string]string `json:"chrome_url_overrides"`
	} `json:"extensions"`
	SearchProviderOverrides json.RawMessage `json:"search_provider_overrides"`
	SiteSearchSettings      struct {
		OverriddenKeywords json.RawMessage `json:"overridden_keywords"`
	} `json:"site_search_settings"`
}

// BrowserRead 是一家浏览器这一趟读到的东西。
//
// Prefs 与 SecurePrefs 分开给：本机实测这两份文件**分工不同**（Chrome 的
// session.startup_urls 在 Secure Preferences 里，default_search_provider_data 在
// Preferences 里）—— 合成一份读会有一半字段读成空，然后屏幕上印"这台机器没设过主页"，
// 那句是假话。
// Exists 是"这台机器装过这家浏览器吗"：没装是一条独立的话，不许和装了但没设过混在一起。
type BrowserRead struct {
	Name    string
	Exists  bool
	ReadErr string
	Prefs   string
	Secure  string
	// Where 是采集层实际去读的那个位置，由它自己写：判据层不知道 Safari 在容器里、
	// 也不知道 Chrome 读的是哪个 profile。出处这一格说错了地方，下一个人就会
	// 去一个根本没有文件的路径里找答案（本机实测过一次：Safari 那格的出处
	// 印成了 Application Support，而文件在 Containers 里）。
	Where string
}

// BrowserFacts 是从白名单字段里合并出来的那一份。
type BrowserFacts struct {
	Homepage       string
	NewtabOverride string
	Startup        string
	StartupURLs    []string
	Search         string
	SearchKeyword  string
	SearchOrigin   string
	Forced         bool
	OverrideCount  int
}

// mergeChrome 把两份文件按字段优先级合起来。
//
// 同一把键两份都给时以安全存储那一份为准 —— 它是浏览器认账的那一份。
func mergeChrome(prefs, secure string) (BrowserFacts, error) {
	var p, s chromePrefs
	var errs []string
	if strings.TrimSpace(prefs) != "" {
		if err := json.Unmarshal([]byte(prefs), &p); err != nil {
			errs = append(errs, "Preferences 那份形状不对")
		}
	}
	if strings.TrimSpace(secure) != "" {
		if err := json.Unmarshal([]byte(secure), &s); err != nil {
			errs = append(errs, "Secure Preferences 那份形状不对")
		}
	}
	if len(errs) > 0 {
		return BrowserFacts{}, fmt.Errorf("%s", strings.Join(errs, "，"))
	}
	f := BrowserFacts{
		Homepage: firstNonEmpty(s.Homepage, p.Homepage),
		Startup:  startupMode(firstNonZero(s.Session.RestoreOnStartup, p.Session.RestoreOnStartup)),
		Search: firstNonEmpty(s.DefaultSearchProviderData.MirroredTemplateURLData.URL,
			p.DefaultSearchProviderData.MirroredTemplateURLData.URL),
		SearchKeyword: firstNonEmpty(s.DefaultSearchProviderData.MirroredTemplateURLData.Keyword,
			p.DefaultSearchProviderData.MirroredTemplateURLData.Keyword),
		SearchOrigin: firstNonEmpty(s.DefaultSearchProviderData.MirroredTemplateURLData.OriginatingURL,
			p.DefaultSearchProviderData.MirroredTemplateURLData.OriginatingURL),
		Forced: s.HomepageIsManaged || p.HomepageIsManaged ||
			s.DefaultSearchProviderData.MirroredTemplateURLData.EnforcedByPolicy ||
			p.DefaultSearchProviderData.MirroredTemplateURLData.EnforcedByPolicy,
	}
	// 启动的网址只在 4（"打开这几页"）这一档才有意义：苹果/谷歌那套编号里
	// 1=继续上次、3=空白页、4=自定义。实测本机是 4 加一条 https://www.baidu.com/。
	if firstNonZero(s.Session.RestoreOnStartup, p.Session.RestoreOnStartup) == 4 {
		f.StartupURLs = append([]string{}, firstStrSlice(s.Session.StartupURLs, p.Session.StartupURLs)...)
	}
	for _, src := range []map[string]string{p.Extensions.ChromeURLOverrides, s.Extensions.ChromeURLOverrides} {
		if v, ok := src["newtab"]; ok && v != "" {
			f.NewtabOverride = v
			break
		}
	}
	f.OverrideCount = jsonLen(p.SearchProviderOverrides) + jsonLen(s.SearchProviderOverrides) +
		jsonLen(p.SiteSearchSettings.OverriddenKeywords) + jsonLen(s.SiteSearchSettings.OverriddenKeywords)
	return f, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstNonZero(vals ...int) int {
	for _, v := range vals {
		if v != 0 {
			return v
		}
	}
	return 0
}

func firstStrSlice(vals ...[]string) []string {
	for _, v := range vals {
		if len(v) > 0 {
			return v
		}
	}
	return nil
}

// jsonLen 数一个"本该是数组"的字段有几项。
// 读不到、不是数组、或者压根没这个键都算 0 项 —— 这一档只在数出大于 0 时才说话，
// 数不出来时不会把"格式不认识"说成"没有覆盖"，因为那一格的判词另有出处。
func jsonLen(raw json.RawMessage) int {
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return 0
	}
	return len(arr)
}

func startupMode(n int) string {
	switch n {
	case 1:
		return "继续上次的标签页"
	case 3:
		return "空白页"
	case 4:
		return "打开指定的页"
	case 0:
		return ""
	default:
		return fmt.Sprintf("未知档位（编号 %d）", n)
	}
}

// domainOf 取一行的归属域名。
// 取不出来返回空串，由调用方处理 —— 这一格不许把"看不懂"当成"没有"。
func domainOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// suspectOf 找一行里"出厂之外"的那些。
// 线只有一条：**裸 IP**。域名可以是任何人家的，裸 IP 当主页/搜索引擎，
// 在装机现场基本都是某个"提速助手"或某个破解补丁塞进去的，
// 而且它没有域名可以查谁注册过。
//
// 除此之外不列任何"可疑黑名单域"：那种表要么年年漏，要么把人家正经站点
// 说成流氓，两种都会让这一格在客户面前失信。宁可只抓这一条能讲清的。
func suspectOf(domains []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range domains {
		if d == "" || seen[d] {
			continue
		}
		if net.ParseIP(d) != nil {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out
}

// browserItem 把一家浏览器读到的东西走成一条条目。
func browserItem(b BrowserRead) healthcheck.Item {
	src := "~/Library/Application Support/ 下这家浏览器的 Preferences 与 Secure Preferences" +
		"（只按白名单字段读）"
	if b.Where != "" {
		// 采集层给了具体位置就用它：出处必须是"这一句是从哪儿读出来的"，
		// 一句通用的话在 Safari 那一格就是错的。
		src = b.Where
	}
	it := healthcheck.Item{
		Key:    "browser-" + strings.ToLower(b.Name),
		Title:  fmt.Sprintf("%s 的主页与搜索", b.Name),
		Source: src,
	}
	if !b.Exists {
		it.Status = healthcheck.StatusOK
		// "没找到它的偏好目录" ≠ "没装"：装了但从没打开过的机器上就这样，
		// 而 Safari 在这一档更常见（它的容器要第一次打开才建）。
		// 上一版这里印的是"这台机器没装这家浏览器"，那句是我们替苹果作的保。
		it.Value = "没在这台机器上找到它的偏好目录（这不等于没装 —— 装了没打开过的机器长这样）"
		return it
	}
	// Safari 单列：它的偏好在这个沙盒容器外读不到，本机实测原话是
	// "Operation not permitted"。这一路只能是 unread 带苹果那句原话 ——
	// 把"没权限读"写成"Safari 没被改过"是我们替苹果撒的谎。
	if b.ReadErr != "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：" + b.ReadErr
		return it
	}
	if strings.TrimSpace(b.Prefs) == "" && strings.TrimSpace(b.Secure) == "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：这家浏览器的两份偏好文件都不在（按没判处理，不是没设过）"
		return it
	}
	f, err := mergeChrome(b.Prefs, b.Secure)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：偏好文件的形状认不出（判据要更新）：%v", err)
		return it
	}
	var facts []string
	domains := []string{}
	if f.Homepage != "" {
		domains = append(domains, domainOf(f.Homepage))
		facts = append(facts, "主页 "+f.Homepage)
	} else {
		facts = append(facts, "主页没单独设过")
	}
	if f.Startup != "" {
		facts = append(facts, "启动时 "+f.Startup)
	}
	for _, s := range f.StartupURLs {
		domains = append(domains, domainOf(s))
		facts = append(facts, "启动页 "+s)
	}
	if f.Search != "" {
		domains = append(domains, domainOf(f.Search))
		facts = append(facts, "搜索走 "+f.Search)
	} else {
		facts = append(facts, "搜索引擎这一格没读到值")
	}
	if f.SearchOrigin != "" {
		facts = append(facts, "这个搜索引擎是谁加的：来源 "+f.SearchOrigin)
	}
	if f.NewtabOverride != "" {
		facts = append(facts, "新标签页被扩展占着："+f.NewtabOverride)
	}
	if f.OverrideCount > 0 {
		facts = append(facts, fmt.Sprintf("搜索覆盖条目 %d 条", f.OverrideCount))
	}
	it.Value = strings.Join(facts, "｜")
	// 三档判词，每档一条能讲清的线。
	bad := suspectOf(domains)
	switch {
	case len(bad) > 0:
		it.Status = healthcheck.StatusWarn
		it.Value = fmt.Sprintf("有线外的东西（线 = 主页/启动/搜索里没有裸 IP）：%s；%s",
			strings.Join(bad, "、"), it.Value)
		it.Fix = "浏览器里的设置我们替不动（要它自己那把锁）：这一页只摊开，改回主页要在浏览器设置里手动来"
	case f.Forced:
		it.Status = healthcheck.StatusWarn
		it.Value = "被强制设定（线 = 用户自己设的东西不该带 managed/policy 标）：" + it.Value
		it.Fix = "这一档通常来自描述文件或某个助手：想知道是哪份，看 B 组后台常驻与 profiles 目录"
	case f.NewtabOverride != "":
		it.Status = healthcheck.StatusWarn
		it.Value = "新标签页被扩展占了（线 = 出厂浏览器不占这一格）：" + it.Value
		it.Fix = "扩展列表在 B 组那一份里，删扩展这一动作这一页不做"
	default:
		it.Status = healthcheck.StatusOK
	}
	return it
}

// JudgeBrowsers 出浏览器这几格。
//
// 传进来的每一家都要出一格，一家都不许多：装了没读、没装、读不到，
// 是三句不同的话，而少了哪一格界面都数不出来。
func JudgeBrowsers(reads []BrowserRead) []healthcheck.Item {
	items := []healthcheck.Item{}
	for _, b := range reads {
		items = append(items, browserItem(b))
	}
	return items
}
