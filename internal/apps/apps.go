// Package apps 是能力矩阵 D 组「装与卸」：应用清单、残留编目、移到废纸篓式卸载。
//
// 和 stats 包同一条底线：读不到的就写「读不到（原因）」，绝不让一个 0 或
// 「未签名」冒充一次没发生的测量。签名判断宁可多打一次 spctl，也不许在
// codesign 没回答时替它下结论。
package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yuhox/steward/internal/execx"
)

// appWorkers 是同时读几个应用。这个数不是手感，是 2026-09-28 的实测算出来的：
// 这台机器 150 个应用串行读到 65.9 秒（每个四到五条外部命令，du 那条要进包数块），
// 而界面等不起的那条线是 25 秒——串行怎么调预算都装不进去。
// 这些命令的时间大部分花在等 IO，不在等 CPU，所以并发数按"盘还扛得住几个同时开的 du"给：
// 再往上加就是 du 之间互相抢同一块盘，墙钟不再往下走。
const appWorkers = 6

type App struct {
	Name      string `json:"name"`
	BundleID  string `json:"bundleId"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	Bytes     uint64 `json:"bytes"`
	Measured  bool   `json:"measured"` // Bytes 是不是真的量过；false 时 Bytes 无意义
	System    bool   `json:"system"`   // /System 下的苹果应用：只列，永不提供删除
	Signed    string `json:"signed"`   // "签名可读" | "未签名" | "读不到（原因）"
	Arch      string `json:"arch"`
	Modified  string `json:"modified"`
	Removable bool   `json:"removable"`
	Note      string `json:"note,omitempty"`
}

type Report struct {
	Apps       []App    `json:"apps"`
	Duplicates [][]App  `json:"duplicates"`
	Errors     []string `json:"errors"`
	Line       string   `json:"line"`
	TookMs     int64    `json:"tookMs"`
	// 这一路的耗时几乎全是 du（见 sizes.go 里那笔实测），所以体积的来路必须单独报：
	// 哪些是这一趟真走文件树量到的，哪些是"那个包没动过、用的是上次的实测"。
	SizesFresh  int    `json:"sizesFresh"`
	SizesReused int    `json:"sizesReused"`
	SizesNote   string `json:"sizesNote"`
}

// List 扫四个标准安装位置。单个应用读砸只会让它自己带着「读不到」出场，
// 不许把它从清单里抹掉——抹掉等于告诉用户这台机器上没有它。
//
// sizesPath 是体积实测的存档位置（空 = 每次都当场量，见 sizes.go）。存档里放的是这台机器
// 自己的路径与字节数，所以它不进仓库、不带任何身份，只落在用户配置目录里。
func List(ctx context.Context, r execx.Runner, home, sizesPath string) (Report, error) {
	roots := []root{
		{dir: "/Applications"},
		{dir: "/Applications/Utilities"},
		{dir: filepath.Join(home, "Applications")},
		{dir: "/System/Applications", system: true}, // 只读扫描，标系统应用
	}
	rep := scan(ctx, r, roots, newSizeStore(sizesPath))
	if len(rep.Apps) == 0 && len(rep.Errors) > 0 {
		return rep, fmt.Errorf("一个应用都没能读到：%s", strings.Join(rep.Errors, "；"))
	}
	return rep, nil
}

type root struct {
	dir    string
	system bool
}

func scan(ctx context.Context, r execx.Runner, roots []root, sizes *sizeStore) Report {
	t0 := time.Now()
	var rep Report
	type target struct {
		path   string
		system bool
	}
	var jobs []target
	for _, rt := range roots {
		entries, err := os.ReadDir(rt.dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue // ~/Applications 本来就可以不存在，这不是一次失败
			}
			rep.Errors = append(rep.Errors, fmt.Sprintf("读不到目录 %s：%v", rt.dir, err))
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || !strings.HasSuffix(e.Name(), ".app") {
				continue // 只有 .app 才算应用；文件夹、散文件不算（不猜）
			}
			jobs = append(jobs, target{path: filepath.Join(rt.dir, e.Name()), system: rt.system})
		}
	}
	// 结果按槽位装回，不用 append：并发下 append 的先后是随机的，而这份清单要能
	// 连跑两遍对得上（专测钉这一条），也要让界面每次刷新看到的是同一串。
	apps := make([]App, len(jobs))
	workers := appWorkers
	if workers > len(jobs) {
		workers = len(jobs)
	}
	var wg sync.WaitGroup
	next := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range next {
				apps[j] = readApp(ctx, r, jobs[j].path, jobs[j].system, sizes)
			}
		}()
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wg.Wait()
	rep.Apps = apps
	rep.Duplicates = findDuplicates(rep.Apps)
	fresh, reused, note := sizes.tally()
	rep.SizesFresh, rep.SizesReused = fresh, reused
	if note == "" {
		note = sizes.save()
	}
	rep.SizesNote = note
	rep.Line = summaryLine(rep)
	rep.TookMs = time.Since(t0).Milliseconds()
	sort.Slice(rep.Apps, func(i, j int) bool { return strings.ToLower(rep.Apps[i].Name) < strings.ToLower(rep.Apps[j].Name) })
	return rep
}

func readApp(ctx context.Context, r execx.Runner, path string, system bool, sizes *sizeStore) App {
	app := App{
		Name:   strings.TrimSuffix(filepath.Base(path), ".app"),
		Path:   path,
		System: system,
	}
	if fi, err := os.Stat(path); err == nil {
		app.Modified = fi.ModTime().Format("2006-01-02")
	} else {
		app.Modified = "读不到（" + err.Error() + "）"
	}

	// 全部用绝对路径：这些工具的落位在本机逐个验证过（which/ls 确认），
	// 写死路径让「跑的是哪一个二进制」在台账里可复核，也不受 PATH 环境摆布。
	plist := filepath.Join(path, "Contents", "Info.plist")
	so, se, err := r.Run(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", plist)
	var exeName string
	name, id, ver, perr := ParseInfoPlist([]byte(so), plist)
	if perr != nil {
		// 哪怕解析失败也保住认出来的部分（见 ParseInfoPlist 的约定），
		// 但原因必须落在 Note 上——界面不许出现「版本为空但也没说为什么」。
		if name != "" {
			app.Name = name
		}
		app.BundleID, app.Version = id, ver
		// 分清两种失败：plutil 整个没吐出东西（读不到），和 plist 能读但缺字段
		// （不全）。混成一句话会让用户以为连文件都打不开。
		prefix, reason := "Info.plist 不全", perr.Error()
		if err != nil || strings.TrimSpace(so) == "" {
			prefix = "读不到 Info.plist"
			reason = firstNonEmpty(se, errError(err), reason)
		}
		app.Note = prefix + "（" + oneLine(reason) + "）"
		// 无论哪种失败，没拿到 bundle id 就没法谈签名——但话要说准：
		// 有的 plist（本机 Android Emulator）是能读的，只是压根没写 id。
		app.Signed = "读不到（没拿到 bundle id，签名没查）"
		app.Arch = "读不到（拿不到可执行文件名）"
		measure(ctx, r, &app, exeName, sizes)
		// 身份都读不全的东西不敢替用户判断它能不能删：留在清单里，但只提供报告。
		app.Removable = false
		if !system {
			app.Note = strings.TrimSpace(app.Note + " 身份读不到，不敢提供卸载")
		}
		return app
	}
	// plist 里没有 CFBundleName 的少数真家伙（本机的 Wireshark 就是一个）：
	// 保住目录名这个看得见的事实，不许界面上出现空名字。
	if name != "" {
		app.Name = name
	}
	app.BundleID, app.Version = id, ver
	exeName = executableName([]byte(so))

	// 签名：codesign 先答，答不出来才轮到 spctl；谁答的要写进 Note 尾巴，
	// 因为两者口径不同（codesign 看签名本身，spctl 看 Gatekeeper 放行）。
	// 两个都没给出可裁决的输出时，Signed 是「读不到（原因）」而不是「未签名」。
	csOut, csErr, csRunErr := r.Run(ctx, "/usr/bin/codesign", "-dv", "--verbose=2", path)
	signed, source, decided := classifyCodesign(csOut, csErr, csRunErr)
	if !decided {
		pso, pse, perr := r.Run(ctx, "/usr/sbin/spctl", "-a", "-vv", path)
		if s2, src2, ok2 := classifySpctl(pso, pse, perr); ok2 {
			signed, source, decided = s2, src2, true
		} else {
			reason := oneLine(firstNonEmpty(pse, pso, errError(csRunErr), errError(perr), "两个工具都没吐出可判断的输出"))
			signed = "读不到（codesign 与 spctl 都没给出结论：" + reason + "）"
		}
	}
	app.Signed = signed
	if decided {
		app.Note = strings.TrimSpace(app.Note + " 签名来源：" + source)
	}

	// 架构：只有从 plist 拿到可执行文件名才量得到；拿不到就说拿不到。
	if exeName == "" {
		app.Arch = "读不到（plist 里没有 CFBundleExecutable）"
	} else if out, lerr := lipoArchs(ctx, r, path, exeName); lerr != nil {
		app.Arch = "读不到（" + oneLine(lerr.Error()) + "）"
	} else {
		app.Arch = out
	}

	measure(ctx, r, &app, exeName, sizes)
	app.Removable = decideRemovable(&app)
	return app
}

// measure 用 du 量真实体积。du 拒读（权限、盘睡了）时 Measured=false，
// Bytes 留 0 但界面上必须配「没量到」的标记，不许被读成 0 字节。
//
// 先问存档：那两个指纹（Info.plist 与包内可执行文件的 mtime+size）原样对上，说明这个包
// 自上次量过之后没动过，du 再走一遍只会得到同一个数（本机实测这一步值 14.7 秒）。
// 指纹拿不到（plist 读砸、CFBundleExecutable 缺失、stat 失败）就不许命中，老老实实当场量。
func measure(ctx context.Context, r execx.Runner, app *App, exeName string, sizes *sizeStore) {
	plistSig, exeSig := bundleSigs(app.Path, exeName)
	if b, ok := sizes.hit(app.Path, plistSig, exeSig); ok {
		app.Bytes, app.Measured = b, true
		return
	}
	out, se, err := r.Run(ctx, "/usr/bin/du", "-sk", app.Path)
	if n, derr := ParseDU(out); derr == nil {
		app.Bytes, app.Measured = n, true
		sizes.record(app.Path, plistSig, exeSig, n)
		return
	}
	app.Measured = false
	app.Note = strings.TrimSpace(app.Note + " 体积读不到（" + oneLine(duFailReason(out, se, err)) + "）")
}

func duFailReason(out, se string, err error) string {
	if s := strings.TrimSpace(se); s != "" {
		return s
	}
	if err != nil {
		return err.Error()
	}
	return "du 的输出不认识：" + oneLine(out)
}

// decideRemovable 回答「我们敢不敢提供卸载这一项」。每个否定的理由都写进 Note，
// 界面不许只显示一个灰掉的勾选框却说不为什么。
func decideRemovable(app *App) bool {
	if app.System {
		app.Note = strings.TrimSpace(app.Note + " 系统应用，只列不删")
		return false
	}
	if strings.HasPrefix(app.BundleID, "com.apple.") {
		app.Note = strings.TrimSpace(app.Note + " 苹果自带（卸了可能永远装不回来），不提供卸载")
		return false
	}
	ok, err := writableByUser(filepath.Dir(app.Path))
	if err != nil {
		app.Note = strings.TrimSpace(app.Note + " 可卸性读不到（" + err.Error() + "）")
		return false
	}
	if !ok {
		app.Note = strings.TrimSpace(app.Note + " 这个目录当前用户写不动，不提供卸载")
		return false
	}
	return true
}

func lipoArchs(ctx context.Context, r execx.Runner, appDir, exeName string) (string, error) {
	// CFBundleExecutable 偶尔带相对路径（老应用写成 "MacOS/Foo"），不带斜杠的才补前缀。
	p := filepath.Join(appDir, "Contents", "MacOS", exeName)
	if strings.Contains(exeName, string(os.PathSeparator)) {
		p = filepath.Join(appDir, "Contents", exeName)
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("可执行文件 %s 不在", p)
	}
	out, se, err := r.Run(ctx, "/usr/bin/lipo", "-archs", p)
	if err != nil && strings.TrimSpace(out) == "" {
		return "", errors.New(oneLine(firstNonEmpty(se, err.Error())))
	}
	return ParseLipo(out)
}

// ParseInfoPlist 是纯函数：输入 plutil -convert json 的字节，不许碰磁盘。
// 返回的 error 说「哪里没读到」，但已认出的字段照常带回——调用方可以既显示
// 名字又标注 bundle id 缺失，比整条丢弃诚实。
func ParseInfoPlist(raw []byte, path string) (name, bundleID, version string, err error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return "", "", "", fmt.Errorf("%s 的 Info.plist 是空的或 plutil 没吐出 JSON", path)
	}
	var m map[string]any
	if e := json.Unmarshal(raw, &m); e != nil {
		return "", "", "", fmt.Errorf("不是合法的 plutil JSON 输出（%v）", e)
	}
	name = jsonStr(m, "CFBundleDisplayName")
	if name == "" {
		name = jsonStr(m, "CFBundleName")
	}
	bundleID = jsonStr(m, "CFBundleIdentifier")
	version = jsonStr(m, "CFBundleShortVersionString")
	if version == "" {
		version = jsonStr(m, "CFBundleVersion")
	}
	switch {
	case bundleID == "" && version == "":
		return name, "", "", fmt.Errorf("plist 里没有 CFBundleIdentifier，也没有版本号")
	case bundleID == "":
		return name, "", version, fmt.Errorf("plist 里没有 CFBundleIdentifier")
	case version == "":
		return name, bundleID, "", fmt.Errorf("plist 里没有 CFBundleShortVersionString/CFBundleVersion")
	}
	return name, bundleID, version, nil
}

func executableName(raw []byte) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	return jsonStr(m, "CFBundleExecutable")
}

func jsonStr(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case float64:
		return strconv.FormatFloat(s, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(s)
	default:
		return ""
	}
}

// ParseDU 认 `du -sk` 的首列（KB）。这是回读口径：du 有时会退出 0 却一行不出，
// 没有可信数字就报错，而不是返回 0。
func ParseDU(out string) (uint64, error) {
	f := strings.Fields(out)
	if len(f) == 0 {
		return 0, errors.New("du 什么都没输出")
	}
	n, err := strconv.ParseUint(f[0], 10, 64)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("du 的首列不是可信的 KB 数：%q", f[0])
	}
	return n * 1024, nil
}

// classifyCodesign 读 codesign -dv --verbose=2 的输出（注意它写在 stderr）。
// decided=false 意味着这份输出不足以裁决签名——交给 spctl，绝不默认「未签名」。
func classifyCodesign(stdout, stderr string, err error) (verdict, source string, decided bool) {
	combined := stdout + stderr
	switch {
	case strings.Contains(combined, "not signed at all"):
		return "未签名", "codesign", true
	case strings.Contains(combined, "Authority=") || strings.Contains(combined, "Signature size="):
		return "签名可读", "codesign", true
	case strings.Contains(combined, "Signature=adhoc"):
		// ad-hoc 签名是真实的读取结果：有签名字节，但没有可核验的颁发者。
		return "签名可读（ad-hoc，无开发者证书）", "codesign", true
	}
	return "", "", false
}

// classifySpctl 读 spctl -a -vv 的输出。注意 rejected ≠ 未签名：
// Gatekeeper 拦截的原因可能只是没公证，签名本身完好——所以只有 accepted
// 才敢下「签名可读」，rejected 交回给上层标「读不到」，不替系统编结论。
func classifySpctl(stdout, stderr string, err error) (verdict, source string, decided bool) {
	combined := stdout + stderr
	if strings.Contains(combined, ": accepted") {
		return "签名可读", "spctl", true
	}
	return "", "", false
}

// ParseLipo 认 `lipo -archs` 输出：一串架构 token。空输出/含 unknown 一律报错，
// 因为猜一个 "arm64" 出来是这产品最不能犯的错误。
func ParseLipo(out string) (string, error) {
	toks := strings.Fields(out)
	if len(toks) == 0 {
		return "", errors.New("lipo 什么都没输出")
	}
	for _, t := range toks {
		if t == "unknown" {
			return "", fmt.Errorf("lipo 认不出这个二进制（输出 %q）", strings.TrimSpace(out))
		}
		if !isArchToken(t) {
			return "", fmt.Errorf("lipo 输出里有不像架构的词：%q", t)
		}
	}
	return strings.Join(toks, " + "), nil
}

func isArchToken(t string) bool {
	for _, r := range t {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

// findDuplicates 按 bundle id 认「同一个应用装了两份」。没有 bundle id 的
// 不参与——两个都读不到 id 的应用像不像都不算数。
func findDuplicates(apps []App) [][]App {
	byID := map[string][]App{}
	for _, a := range apps {
		if a.BundleID == "" {
			continue
		}
		byID[a.BundleID] = append(byID[a.BundleID], a)
	}
	var out [][]App
	for _, g := range byID {
		if len(g) > 1 {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0].BundleID < out[j][0].BundleID })
	return out
}

func summaryLine(rep Report) string {
	var nSystem, nNoSize, nNoSign, nNoPlist int
	for _, a := range rep.Apps {
		if a.System {
			nSystem++
		}
		if !a.Measured {
			nNoSize++
		}
		if strings.HasPrefix(a.Signed, "读不到") {
			nNoSign++
		}
		if strings.Contains(a.Note, "读不到 Info.plist") || strings.Contains(a.Note, "Info.plist 不全") {
			nNoPlist++
		}
	}
	line := fmt.Sprintf("扫了 %d 个应用（含系统应用 %d 个，只列不删）", len(rep.Apps), nSystem)
	if nNoSize > 0 {
		line += fmt.Sprintf("；%d 个的体积没量到", nNoSize)
	}
	if nNoSign > 0 {
		line += fmt.Sprintf("；%d 个的签名读不到", nNoSign)
	}
	// 体积的来路自己报名。这一路的耗时几乎全是 du（见 sizes.go 那笔实测），把
	// 「刚才走文件树量到的」和「那个包没动过、用的是上次的实测」混在一列里，
	// 用户无从判断这一屏是几点的数。存档出问题时两个数照印、后面补那句原话：
	// 只印原因不印数，界面就说不清这一屏到底有几个数是当场量出来的。
	line += fmt.Sprintf("；体积 %d 个当场量、%d 个用的是包没动过的上次实测", rep.SizesFresh, rep.SizesReused)
	if rep.SizesNote != "" {
		line += "（" + rep.SizesNote + "）"
	}
	if nNoPlist > 0 {
		line += fmt.Sprintf("；%d 个的 Info.plist 读不到或不全", nNoPlist)
	}
	if len(rep.Duplicates) > 0 {
		line += fmt.Sprintf("；%d 组重复安装（大小都列出来，人来选）", len(rep.Duplicates))
	}
	if len(rep.Errors) > 0 {
		line += fmt.Sprintf("；%d 个目录整体读不到", len(rep.Errors))
	} else {
		line += "；目录都能读"
	}
	return line + "。"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// fmtMB 给行汇总用：读不到的数不走这个函数，所以这里不需要 0 的分支。
func fmtMB(b uint64) string {
	return strconv.FormatFloat(float64(b)/1024/1024, 'f', 1, 64) + " MB"
}
