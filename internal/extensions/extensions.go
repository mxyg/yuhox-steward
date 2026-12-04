// Package extensions 是「扩展中心」的后半截：浏览器扩展只读盘点。
//
// 前半截（发现哪些浏览器、哪些 profile）与 internal/security 的浏览器那一路
// 是同一套目录约定（Chromium 家五家 + Default/Profile N 的命名），但这里
// 故意不复用它的代码：安全页判的是「主页与搜索」白名单字段，扩展页判的是
// Extensions 目录与 manifest —— 要读的东西不一样，共用一个函数只会让两边的
// 白名单搅在一起。两边各自保持各自的口径。
//
// 只摊开不动手：不卸载、不禁用、不改任何一份 Preferences。
// 装卸动作在浏览器自己的扩展页做（chrome://extensions），管家不代劳。
package extensions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// jsonUnpack 收敛一处解析入口：出错时带上「哪一份形状不对」由调用方补上下文。
func jsonUnpack(raw []byte, v any) error {
	return json.Unmarshal(raw, v)
}

// Ext 是一条已装扩展。读不到的字段如实写「读不到（原因）」，不编空值。
type Ext struct {
	ID          string   `json:"id"`          // 扩展目录名（Chromium 的 32 位扩展 id）
	Name        string   `json:"name"`        // 本地化解析后的名字；解析不出就写扩展 id
	Version     string   `json:"version"`
	Browser     string   `json:"browser"`     // 归属：单 profile 是「Chrome」，多 profile 是「Chrome/Profile 2」
	ManifestV   int      `json:"manifestV"`   // 2 = 老一代（权限笼统），3 = 新一代
	Permissions []string `json:"permissions"` // manifest 里的 permissions，原样抄
	Hosts       []string `json:"hosts"`       // host_permissions / manifest v2 的 permissions 里像主机的
	BroadHosts  bool     `json:"broadHosts"`  // 能读写所有网站（<all_urls> 或全站通配）
	NativeMsg   bool     `json:"nativeMsg"`   // 能与本机原生程序通信
	Enabled     string   `json:"enabled"`     // 「开」「关」或「读不到（原因）」
	Where       string   `json:"where"`       // 从哪个文件读出来的
}

// BrowserLine 是一家浏览器的小结行：装没装、几个 profile、几个扩展、
// 读不到的话为什么。界面第一层先摆这几行，展开才看明细。
type BrowserLine struct {
	Browser   string `json:"browser"`
	Installed bool   `json:"installed"`
	Profiles  int    `json:"profiles"`
	Exts      int    `json:"exts"`
	Note      string `json:"note"`
}

// Report 是一趟盘点的全部产出。
type Report struct {
	Line     string        `json:"line"`
	Items    []Ext         `json:"items"`
	Browsers []BrowserLine `json:"browsers"`
	Scope    string        `json:"scope"`
	Errors   []string      `json:"errors"`
	TookMs   int64         `json:"tookMs"`
}

// 名单与 internal/security 的 chromiumFamily 同源同序（侧栏安全页也是这一家五口）。
// Rel 是 macOS 的相对路径；Windows/Linux 的各家目录位置在 familyRoot 里按名字映射。
// Firefox 的扩展账在 prefs.js 里，是另一种格式，这一版没做 —— Scope 里说，不装作查过。
var chromiumFamily = []struct{ Name, Rel string }{
	{"Chrome", "Google/Chrome"},
	{"Edge", "Microsoft Edge"},
	{"Chromium", "Chromium"},
	{"Brave", "BraveSoftware/Brave-Browser"},
	{"Vivaldi", "Vivaldi"},
}

// winRelMap 是 Windows 下各家的 User Data 位置（相对 %LOCALAPPDATA%）。
// macOS 叫 Application Support，Windows 叫 User Data —— 同一家数据，两种摆法。
var winRelMap = map[string]string{
	"Chrome":   "Google/Chrome",
	"Edge":     "Microsoft/Edge",
	"Chromium": "Chromium",
	"Brave":    "BraveSoftware/Brave-Browser",
	"Vivaldi":  "Vivaldi",
}

// familyRoot 按「这份代码跑在哪个系统」取一家的 profile 根目录。
// 三种摆法都有官方出处（各浏览器文档的 User Data 目录）；拿不到环境变量的
// 按默认位置推，推不出来这一家如实报「没装」。
func familyRoot(goos, home, rel, name string) string {
	switch goos {
	case "windows":
		la := os.Getenv("LOCALAPPDATA")
		if la == "" {
			la = filepath.Join(home, "AppData", "Local")
		}
		r := winRelMap[name]
		if r == "" {
			r = rel
		}
		return filepath.Join(la, filepath.FromSlash(r), "User Data")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", filepath.FromSlash(rel))
	default: // linux：~/.config 下同 mac 的相对路径
		return filepath.Join(home, ".config", filepath.FromSlash(rel))
	}
}

// Scan 跑一趟只读盘点。单家塌了不进 Errors：原因写在那一家的 Note 里，
// Errors 只装「整趟采集都进行不了」的那种。
func Scan(ctx context.Context, now time.Time) (*Report, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start := time.Now()
	home := os.Getenv("HOME")
	if home == "" {
		return nil, fmt.Errorf("拿不到家目录（HOME 没设）")
	}
	rep := &Report{
		Scope: "只读盘点：Chromium 家五家（Chrome / Edge / Chromium / Brave / Vivaldi）各 profile 的已装扩展，" +
			"加 Safari 容器目录的尝试。只报不动手：装卸在浏览器自己的扩展页做。Firefox 这一版没做（账在 prefs.js，另一种格式）。",
	}
	for _, b := range chromiumFamily {
		base := familyRoot(runtime.GOOS, home, b.Rel, b.Name)
		bl := BrowserLine{Browser: b.Name}
		if !isDir(base) {
			bl.Note = "没装（目录不存在）"
			rep.Browsers = append(rep.Browsers, bl)
			continue
		}
		bl.Installed = true
		profiles := chromeProfiles(base)
		if len(profiles) == 0 {
			bl.Note = "装了，但 " + scrubHome(base) + " 下面找不到任何 profile 目录"
			rep.Browsers = append(rep.Browsers, bl)
			continue
		}
		for _, p := range profiles {
			items, err := scanProfile(b.Name, p, len(profiles) > 1)
			if err != nil {
				// 单家塌了写在这一家的 Note 里（原因原话），Errors 不收 ——
				// 与安全页同一口径：Errors 只装整趟都进行不了的那种。
				bl.Profiles++
				bl.Note = "profile " + filepath.Base(p) + "：" + err.Error()
				continue
			}
			bl.Profiles++
			bl.Exts += len(items)
			rep.Items = append(rep.Items, items...)
		}
		if bl.Note == "" && bl.Exts == 0 {
			bl.Note = "profile 在，一个扩展都没盘出来（装了扩展的话，看条目区那几条读不到的）"
		}
		rep.Browsers = append(rep.Browsers, bl)
	}
	if runtime.GOOS == "darwin" {
		rep.Items = append(rep.Items, safariScan(home)...)
	}
	rep.Line = fmt.Sprintf("五家 Chromium 共盘点出 %d 条已装扩展，Safari 那一格单独说（只报不动手）", len(chromiumItems(rep.Items)))
	rep.TookMs = time.Since(start).Milliseconds()
	return rep, nil
}

// chromiumItems 只数 Chromium 家的条目（Safari 那一路成功时也进 Items，但要分开说）。
func chromiumItems(items []Ext) []Ext {
	var out []Ext
	for _, it := range items {
		if it.Browser != "Safari" {
			out = append(out, it)
		}
	}
	return out
}

// scanProfile 读一个 profile 的 Extensions 目录 + 两份偏好里的开关状态。
//
// 为什么开关要翻 Preferences：Extensions 目录只回答「装过什么」，
// 「现在还开着吗」的账在 Preferences / Secure Preferences 的
// extensions.settings.<id>.state（1=开 0=关；键不存在就是读不到，
// 不拿「装了」冒充「开着」）。
func scanProfile(browser, profile string, multi bool) ([]Ext, error) {
	extDir := filepath.Join(profile, "Extensions")
	entries, err := os.ReadDir(extDir)
	if err != nil {
		return nil, fmt.Errorf("扩展目录读不到：%v", err)
	}
	states := readStates(profile)
	label := browser
	if multi {
		label = browser + "/" + filepath.Base(profile)
	}
	var out []Ext
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || id == "Temp" || strings.Contains(id, "/") {
			continue
		}
		ver := pickVersion(filepath.Join(extDir, id))
		if ver == "" {
			out = append(out, Ext{ID: id, Name: id, Browser: label,
				Enabled: "读不到（版本目录是空的）",
				Where:   scrubHome(extDir) + "/" + id})
			continue
		}
		mPath := filepath.Join(extDir, id, ver, "manifest.json")
		m, err := readManifest(mPath)
		if err != nil {
			// manifest 没读出来不等于这条扩展没话说：开关账（偏好里）还在就照报，
			// 读失败的原因缀在后面；两处都没有才写「读不到」。
			en := "读不到（manifest.json：" + err.Error() + "）"
			if st := states[id]; st != "" {
				en = st + "（manifest.json 没读出来：" + err.Error() + "）"
			}
			out = append(out, Ext{ID: id, Name: id, Browser: label,
				Enabled: en,
				Where:   scrubHome(mPath)})
			continue
		}
		it := Ext{
			ID: id, Browser: label,
			Name:        resolveName(m.Name, m.DefaultLocale, filepath.Join(extDir, id, ver)),
			Version:     ver,
			ManifestV:   m.ManifestVersion,
			Permissions: m.Permissions,
			Where:       scrubHome(mPath),
		}
		it.Hosts, it.BroadHosts, it.NativeMsg = judge(m)
		it.Enabled = states[id]
		if it.Enabled == "" {
			it.Enabled = "读不到（两份偏好里都没有这一条的开关账）"
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// safariScan 试读 Safari 的扩展容器。本机口径与安全页 Safari 那格同因：
// 容器外读多数情况是权限拒绝，那是苹果的沙盒设计 —— 读不到就如实写原话，
// 不报「0 个扩展」。
func safariScan(home string) []Ext {
	dir := filepath.Join(home, "Library", "Containers", "com.apple.Safari", "Data", "Library", "Extensions")
	fs, err := os.ReadDir(dir)
	if err != nil {
		return []Ext{{ID: "safari", Name: "Safari 扩展", Browser: "Safari",
			Enabled: "读不到（" + err.Error() + "）：容器外读不到是苹果的沙盒设计，不是少给了权限",
			Where:   scrubHome(dir)}}
	}
	var out []Ext
	for _, f := range fs {
		if !strings.HasSuffix(f.Name(), ".appex") {
			continue
		}
		out = append(out, Ext{ID: f.Name(), Name: strings.TrimSuffix(f.Name(), ".appex"),
			Browser: "Safari", Where: scrubHome(dir) + "/" + f.Name(),
			Enabled: "读不到（容器内清单没展开）"})
	}
	return out
}

// pickVersion 一个扩展 id 下可能叠着几个版本目录，取最大的那个
// （按点分数字比，比不过的按字典序兜底，不按目录返回顺序碰运气）。
func pickVersion(extDir string) string {
	fs, err := os.ReadDir(extDir)
	if err != nil {
		return ""
	}
	best := ""
	for _, f := range fs {
		if !f.IsDir() {
			continue
		}
		if best == "" || versionLess(best, f.Name()) {
			best = f.Name()
		}
	}
	return best
}

func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, xe := strconv.Atoi(as[i])
		y, ye := strconv.Atoi(bs[i])
		if xe != nil || ye != nil {
			return a < b
		}
		if x != y {
			return x < y
		}
	}
	return len(as) < len(bs)
}

// manifest 是我们真正要的那几个字段。整个 manifest.json 巨大，
// 只按这几个键抄，别的一律不进内存里的报告。
type manifest struct {
	Name            string   `json:"name"`
	ManifestVersion int      `json:"manifest_version"`
	Version         string   `json:"version"`
	Permissions     []string `json:"permissions"`
	HostPermissions []string `json:"host_permissions"`
	OptionalHostPer []string `json:"optional_host_permissions"`
	DefaultLocale   string   `json:"default_locale"`
}

func readManifest(path string) (*manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := jsonUnpack(raw, &m); err != nil {
		return nil, fmt.Errorf("形状不对：%v", err)
	}
	return &m, nil
}

// judge 从权限清单里判两条：能不能读写所有网站、能不能与本机程序通信。
// 判据钉死在这里（核心），界面只照抄布尔值，不自己再判一遍。
func judge(m *manifest) (hosts []string, broad, native bool) {
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		hosts = append(hosts, s)
	}
	for _, p := range m.Permissions {
		if looksLikeHost(p) {
			add(p)
		}
		if p == "nativeMessaging" {
			native = true
		}
	}
	for _, h := range m.HostPermissions {
		add(h)
	}
	for _, h := range m.OptionalHostPer {
		add(h)
	}
	sort.Strings(hosts)
	for _, h := range hosts {
		if h == "<all_urls>" || strings.Contains(h, "://*") || strings.HasSuffix(h, ":/*") || h == "*/*" {
			broad = true
		}
	}
	return hosts, broad, native
}

func looksLikeHost(s string) bool {
	return strings.Contains(s, "://") || s == "<all_urls>" || strings.HasSuffix(s, "/*")
}

// resolveName 处理 manifest 的本地化名字（__MSG_xxx__）：
// 按声明过的 default_locale 找，找不到就 en、en_US，再不行按目录名第一个兜底。
// 三处都没有就写扩展 id —— 名字这一格宁可是 id，也不是一句猜的英文。
func resolveName(name, defaultLocale, extRoot string) string {
	if name == "" {
		return "(名字没填)"
	}
	key := localeKey(name)
	if key == "" {
		return name
	}
	locales := filepath.Join(extRoot, "_locales")
	if msg, ok := lookupLocale(locales, defaultLocale, key); ok {
		return msg
	}
	for _, fb := range []string{"en", "en_US", "en_GB"} {
		if msg, ok := lookupLocale(locales, fb, key); ok {
			return msg
		}
	}
	fs, err := os.ReadDir(locales)
	if err == nil {
		for _, f := range fs {
			if msg, ok := lookupLocale(locales, f.Name(), key); ok {
				return msg
			}
		}
	}
	return name
}

// localeKey 从 "__MSG_i18n_name__" 里抠出 i18n_name；不是本地化占位就返回空。
func localeKey(name string) string {
	if !strings.HasPrefix(name, "__MSG_") {
		return ""
	}
	inner := strings.TrimPrefix(name, "__MSG_")
	return strings.TrimSuffix(inner, "__")
}

// lookupLocale 按键找消息。Chrome 对 __MSG_ 键的匹配是大小写不敏感的
// （实测真机：占位符是 __MSG_APP_NAME__，消息键是 app_name），
// 这里照它的规矩来：两边都折成小写再比。
func lookupLocale(locales, locale, key string) (string, bool) {
	if locale == "" {
		return "", false
	}
	raw, err := os.ReadFile(filepath.Join(locales, locale, "messages.json"))
	if err != nil {
		return "", false
	}
	var msgs map[string]struct {
		Message string `json:"message"`
	}
	if jsonUnpack(raw, &msgs) != nil {
		return "", false
	}
	for k, m := range msgs {
		if strings.EqualFold(k, key) && m.Message != "" {
			return m.Message, true
		}
	}
	return "", false
}

// readStates 读一个 profile 的两份偏好，合成 id → 「开/关/读不到（原因）」。
// Preferences 与 Secure Preferences 都装着 extensions.settings（装的方式不同
// 落在不同的那份里），合着读；两份都没有这一条，就是读不到。
func readStates(profile string) map[string]string {
	out := map[string]string{}
	for _, f := range []string{"Preferences", "Secure Preferences"} {
		raw, err := os.ReadFile(filepath.Join(profile, f))
		if err != nil {
			continue
		}
		var prefs struct {
			Extensions struct {
				Settings map[string]struct {
					State          int      `json:"state"`
					DisableReasons []string `json:"disable_reasons"`
				} `json:"settings"`
			} `json:"extensions"`
		}
		if jsonUnpack(raw, &prefs) != nil {
			continue
		}
		for id, s := range prefs.Extensions.Settings {
			if _, done := out[id]; done {
				continue
			}
			switch {
			case len(s.DisableReasons) > 0:
				out[id] = "关"
			case s.State == 1:
				out[id] = "开"
			case s.State == 0:
				out[id] = "关"
			default:
				out[id] = "读不到（state 是 " + strconv.Itoa(s.State) + "，认不出）"
			}
		}
	}
	return out
}

func chromeProfiles(base string) []string {
	var out []string
	if isDir(filepath.Join(base, "Default")) {
		out = append(out, filepath.Join(base, "Default"))
	}
	fs, err := os.ReadDir(base)
	if err != nil {
		return out
	}
	for _, e := range fs {
		name := e.Name()
		if strings.HasPrefix(name, "Profile ") && isDir(filepath.Join(base, name)) {
			out = append(out, filepath.Join(base, name))
		}
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// scrubHome 把家目录换成 ~：报告是会给别人截图看的，不把用户名抄进去。
func scrubHome(s string) string {
	home := os.Getenv("HOME")
	if home == "" {
		return s
	}
	if s = strings.ReplaceAll(s, home+"/", "~/"); s == home {
		return "~"
	}
	return s
}
