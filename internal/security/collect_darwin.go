package security

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 几把预算。为什么分开写而不是整趟一个 deadline：
// 五道防线本机实测合起来 1.5 秒，逐家 assess 最坏十几秒，而界面那一侧最多等 25 秒
// （与硬件页同一口径）—— 合成一把，前面慢的那一路会把后面便宜的那几路全拖成"读不到"，
// 屏幕上就会出现"这台机器查不出防线状态"这种其实是我们自己掐掉的假话。
//
// 苹果那本常驻账不在这把页预算里：它要先拿到一次系统授权才给（见 btmcache.go 那段实测），
// 而在显式重读那一趟里等的是**人**在弹窗上打字。给它 25 秒等于替老板决定"不点了"，
// 所以单独一把 120 秒；这一路平时读的是落盘的那一份，不在这几把预算里。
const (
	pageBudget       = 25 * time.Second
	defenseBudget    = 4 * time.Second
	btmRefreshBudget = 120 * time.Second
	sigBudget        = 5 * time.Second

	// 签名那一路一家一次（批量会断，见 signature.go 那段），最多查这么多家。
	// 线定在这儿是因为本机实测一家 0.06~2.9 秒：真到手上是"时间到了就停"，
	// 剩下的记在 Skipped 里说明白，不默默少一半。
	sigMaxBundles = 12
)

// Scan 跑一趟安全盘点。只有"整趟一个材料都没拿到"才返 error；
// 单路塌了进那一路的 unread。
//
// btmCachePath 与 refreshBTM 这对参数是这一路唯一一条"要不要动手碰系统授权"的开关，
// 理由全写在 btmcache.go 顶部那段实测里：进这一页默认只读落盘的那一份，
// 现读只跟着显式那颗按钮走。
func Scan(ctx context.Context, r execx.Runner, now time.Time,
	btmCachePath string, refreshBTM bool) (Report, error) {
	started := time.Now()
	// 整页一把闸，路上的每一路再各拿一把小的：
	// 大的那把保证界面不会无限等，小的那把保证"谁慢了"这件事能具体到一路。
	pageCtx, cancel := context.WithTimeout(ctx, pageBudget)
	defer cancel()

	in := Input{}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); in.Defenses = collectDefenses(pageCtx, r) }()
	go func() { defer wg.Done(); in.Hosts = readHosts() }()
	go func() { defer wg.Done(); in.Browsers = collectBrowsers() }()

	// 常驻账这一路的时间线单独一条：活读要等人在弹窗上打字，不能跟着页面那 25 秒一起掐。
	btStart := time.Now()
	btm, takenAt, live := readBTM(ctx, r, btmCachePath, refreshBTM)
	btmWaited := time.Since(btStart)
	in.BTM = btm
	if live && btm.Err == "" && strings.TrimSpace(btm.Out) != "" {
		if err := SaveBTM(btmCachePath, BTMCache{TakenAt: takenAt, Raw: btm.Out}); err != nil {
			in.Notes = append(in.Notes, "活读这一趟苹果给了账，但缓存没写下去（"+err.Error()+
				"）——屏幕上这份只在这一趟有效，下次进来还是旧的那一份")
		}
	}
	in.BTMProvenance = btmProvenance(live, takenAt, now)
	wg.Wait()

	// 签名：可查的包从 BTSS 那一路来 —— 那一路塌了这一路没有材料，
	// 这里要说的是"因为上一路没读到"，不是"这台机器没有要查的包"。
	switch sections, err := ParseBTM(in.BTM.Out); {
	case in.BTM.Err != "":
		in.Sigs = SigRaw{Err: "自启来源那一路没读到，签名这一格没有可查的包：" + in.BTM.Err}
	case err != nil:
		in.Sigs = SigRaw{Err: fmt.Sprintf("自启来源那份认不出形状，签名这一格没有可查的包：%v", err)}
	default:
		// 剩多少给多少：签名这一路不许把整页拖过 25 秒那条线，
		// 一点不剩就直说"页预算用完了"，也不拿一个 0 秒的预算去跑十二家。
		//
		// 等苹果授权那一段要从这条线里**扣掉**：那条线是给"界面自己刷新"设的，
		// 而活读这一趟是人按了按钮、已经站在屏幕前等着了 —— 拿它去扣，
		// 结果就是等得越久越查不到签名，等于惩罚那个真去点按钮的人。
		// 也因为同样的理由，这一路传的是 ctx 而不是 pageCtx：pageCtx 在那一段等待里
		// 早就到点了，拿它去开 assess 只会得到一句"被取消"，而那不是这台机器的实情。
		left := sigBudgetFor(pageElapsed(time.Since(started), btmWaited))
		if left <= 0 {
			in.Sigs = SigRaw{Err: fmt.Sprintf(
				"整页 %v 的预算在前面几路上用完了，签名这一格一家都没查（按没判处理）", pageBudget)}
		} else {
			in.Sigs = collectSignatures(ctx, r, AppBundlesFromRecords(sections), left)
		}
	}

	return Build(in, time.Since(started).Milliseconds(), now.Format(time.RFC3339)), nil
}

// readBTM 拿苹果那本常驻账。
//
// 返回的三个值是"材料 / 这份材料是什么时候取的 / 是不是这一趟现读的"。
// 取不到材料时 takenAt 必须是零值：那句"采于几点"跟在一个读不到后面说，
// 就成了"读到了一份读不到的账"那种自相矛盾的假话。
func readBTM(ctx context.Context, r execx.Runner, cachePath string,
	refresh bool) (Cmd, time.Time, bool) {
	if !refresh {
		c, ok, why := LoadBTM(cachePath)
		if !ok {
			return Cmd{Err: why}, time.Time{}, false
		}
		return Cmd{Out: c.Raw}, c.TakenAt, false
	}
	cmd := runCmdCtx(ctx, r, btmRefreshBudget, "/usr/bin/sfltool", "dumpbtm")
	if cmd.Err != "" {
		// 到点没回来光说"预算用尽"不够：真相是那一层密码框没人点，而我们代点不了。
		// 更要紧的是客户端被杀掉那层弹窗并不会跟着消失（本机实测），
		// 所以这一句得把下一步动作说出口，而不是留一句让人重新理解一遍的话。
		cmd.Err += "—— 屏幕上那层系统授权窗还留着（我们掐掉客户端不会把弹窗一起带走），" +
			"要么点「允许」再跑一次，要么手动关掉它"
		return cmd, time.Time{}, true
	}
	if strings.TrimSpace(cmd.Out) == "" {
		return Cmd{Err: "这一条退 0 但一个字没印（那一层授权窗被点了取消也会这样，按没判处理）"},
			time.Time{}, true
	}
	return cmd, time.Now(), true
}

// pageElapsed 把"人站在授权弹窗前那一段"从页预算的计时里扣出去。
//
// 扣这一段是有条件的：只有活读那一趟才可能长到人去打字，而那条 25 秒的线
// 是给"界面自己刷新、没人等着"设的。不扣的话，等得越久签名这一格越查不到，
// 等于惩罚真去点了按钮的人。
// waited 比 total 还大（时钟被往回拨过也会这样）时按 0 算，不返回负数 ——
// 负数进了 sigBudgetFor 会变成"越过整页那条线"。
func pageElapsed(total, waited time.Duration) time.Duration {
	if waited >= total {
		return 0
	}
	return total - waited
}

// sigBudgetFor 把"整页跑了多久"折成签名这一路能用的预算。
//
// 上限是 sigBudget，但永不越过 pageBudget 剩下的那截 —— 越过去就会让界面在
// 25 秒那条线上等到一半被掐，而那一屏上"读不到"的原因会变成我们自己。
// 返回 0 或负数表示一点不剩，调用方要把这句话说明白，不许拿负数去开 timer。
func sigBudgetFor(elapsed time.Duration) time.Duration {
	left := sigBudget
	if rest := pageBudget - elapsed; rest < left {
		left = rest
	}
	return left
}

func collectDefenses(ctx context.Context, r execx.Runner) Raw {
	// defenseBudget 是这条防线一路的**总**时间，不是每条命令各这么多：
	// 本机实测五道加起来 1.5 秒，真慢起来是 netstat 那种一挂就挂满的，
	// 每条各给 4 秒会把这一路拖到 24 秒、把签名那一格的预算整个吃掉。
	// 每次只把剩下的那截给它，屏幕上那句"给这一路 X"才是当时真给的那个数。
	deadline := time.Now().Add(defenseBudget)
	run := func(name string, args ...string) Cmd {
		left := time.Until(deadline)
		if left <= 0 {
			return Cmd{Err: fmt.Sprintf(
				"预算用尽（防线这一路一共 %v，跑到这一条时一点不剩，是我们掐的，不是这台机器读不到）",
				defenseBudget)}
		}
		return runCmdCtx(ctx, r, left, name, args...)
	}
	const fw = "/usr/libexec/ApplicationFirewall/socketfilterfw"
	return Raw{
		SIP:        run("/usr/bin/csrutil", "status"),
		FileVault:  run("/usr/bin/fdesetup", "status"),
		Gatekeeper: run("/usr/sbin/spctl", "--status"),
		Firewall:   run(fw, "--getglobalstate"),
		BlockAll:   run(fw, "--getblockall"),
		Listen:     run("/usr/sbin/netstat", "-an", "-p", "tcp"),
	}
}

// runCmdCtx 一路一跑，并把这一路的预算自己上紧：到点写成"这一路预算用尽"，
// 不许写成"这台机器没有这道防线"，也不许留一句 "signal: killed" 让人去猜是谁杀的。
//
// 预算在函数内部上闸而不是靠调用方传对 ctx：调用方手滑传一个没截止的 ctx 时，
// 界面那一侧会一直等下去（本机实测就是这样卡住一小时），而这一路的读数里
// 连"是我们掐的"这句话都不会留下。
func runCmdCtx(ctx context.Context, r execx.Runner, budget time.Duration,
	name string, args ...string) Cmd {
	cctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	out, stderr, err := r.Run(cctx, name, args...)
	if err != nil {
		msg := cmdFailure(cctx, budget, err)
		if strings.TrimSpace(stderr) != "" {
			msg += "；stderr：" + strings.TrimSpace(stderr)
		}
		return Cmd{Err: msg}
	}
	// 退 0 但答案在标准错误里：这几条命令本机实测都把结论印在 stdout，
	// 真出现印错地方的那一天，Out 为空会走"一个字没印"那一档，不会被读成"没问题"。
	return Cmd{Out: out}
}

// cmdFailure 把"我们掐的"和"它自己跑挂的"分成两句话。
//
// 这一句非分不可：execx 到点时把整组进程掀掉，Go 交回来的只有 "signal: killed"，
// 谁看都会以为是需要管理员权限 —— 而真相是我们给的时间不够（本机实测：
// sfltool 冷机器 23.7 秒，第一版给 8 秒，屏幕上就只剩一句 "signal: killed"）。
func cmdFailure(ctx context.Context, budget time.Duration, err error) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("预算用尽（给这一路 %v，它到点还没跑完，是我们掐的，不是这台机器读不到）", budget)
	case errors.Is(ctx.Err(), context.Canceled):
		return "这一趟被取消（不是这台机器读不到）"
	default:
		return err.Error()
	}
}

func readHosts() Cmd {
	b, err := os.ReadFile("/etc/hosts")
	if err != nil {
		return Cmd{Err: err.Error()}
	}
	return Cmd{Out: string(b)}
}

// chromiumFamily 是我们要看的浏览器和它在 Application Support 下的目录名。
//
// 名单写死在这一处：Safari 不在列（它的偏好实测在沙盒容器外读不到，走单独那一档），
// 而 Firefox 的 prefs.js 是另一种格式，这一版没做 —— 没做要在 Scope 里说，
// 不许让界面自己数出"这家浏览器没设过主页"。
var chromiumFamily = []struct{ Name, Rel string }{
	{"Chrome", "Google/Chrome"},
	{"Edge", "Microsoft Edge"},
	{"Chromium", "Chromium"},
	{"Brave", "BraveSoftware/Brave-Browser"},
	{"Vivaldi", "Vivaldi"},
}

func collectBrowsers() []BrowserRead {
	root := filepath.Join(os.Getenv("HOME"), "Library", "Application Support")
	var reads []BrowserRead
	for _, b := range chromiumFamily {
		base := filepath.Join(root, b.Rel)
		if _, err := os.Stat(base); err != nil {
			reads = append(reads, BrowserRead{Name: b.Name, Exists: false})
			continue
		}
		profiles := chromeProfiles(base)
		if len(profiles) == 0 {
			// 装了却一个 profile 都没有：那是"这一格没读到"，不是"没设过主页"。
			reads = append(reads, BrowserRead{Name: b.Name, Exists: true,
				ReadErr: "装了，但 " + scrubHome(b.Rel) + " 下面找不到任何 profile 目录",
				Where:   scrubHome(base) + "（一家 profile 目录都没找到）"})
			continue
		}
		for _, p := range profiles {
			label := b.Name
			if len(profiles) > 1 {
				label = b.Name + "/" + filepath.Base(p)
			}
			r := BrowserRead{Name: label, Exists: true,
				Where: scrubHome(p) + " 下的 Preferences 与 Secure Preferences（只按白名单字段读）"}
			if raw, err := os.ReadFile(filepath.Join(p, "Preferences")); err == nil {
				r.Prefs = string(raw)
			}
			if raw, err := os.ReadFile(filepath.Join(p, "Secure Preferences")); err == nil {
				r.Secure = string(raw)
			}
			if r.Prefs == "" && r.Secure == "" && !anyFile(p) {
				r.ReadErr = "两份偏好文件都读不到：" + scrubHome(p)
			}
			reads = append(reads, r)
		}
	}
	reads = append(reads, safariRead())
	return reads
}

// scrubHome 把串里的家目录换成 ~（整串与串中出现的都换）。
//
// 报告里印 /Users/某个用户名/… 是把机器身份抄进了给客户看的每一格：截图发给别人时
// 那句话就跟着走了，而 ~/… 一样能指到同一个地方。判据不依赖这一串前缀，换掉不丢信息。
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

func anyFile(dir string) bool {
	fs, err := os.ReadDir(dir)
	return err == nil && len(fs) > 0
}

// chromeProfiles 找一家浏览器下的 profile 目录：Default 加上 "Profile N"。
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

// safariRead 试读 Safari 的偏好。
//
// 本机实测：那份文件在容器里，容器外读是 "Operation not permitted"，
// 而且这是苹果的沙盒设计，不是我们少给了权限。所以这一格交付的是 unread + 原话。
// 出处单独写容器的路径：那一格印的是"从哪儿读的"，跟着别家浏览器的话说就是错话
// （第一版就是这么印的，屏幕上 Safari 的出处指向了一个根本没有文件的地方）。
func safariRead() BrowserRead {
	p := filepath.Join(os.Getenv("HOME"), "Library", "Containers", "com.apple.Safari",
		"Data", "Library", "Preferences", "com.apple.Safari.plist")
	where := scrubHome(p) + "（苹果沙盒容器里的那份 plist，不是 Application Support 下的 JSON）"
	if _, err := os.Stat(p); err != nil {
		return BrowserRead{Name: "Safari", Exists: false, Where: where}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return BrowserRead{Name: "Safari", Exists: true, ReadErr: scrubHome(err.Error()), Where: where}
	}
	// 真读到了（换台机器可能给了完全磁盘访问）也不整份进报告：
	// 那份 plist 里是书签与历史入口，我们只要主页/搜索那两把键，
	// 而那两把键的格式是 plist 不是 JSON，这一版没解 —— 明说，不猜。
	_ = b
	return BrowserRead{Name: "Safari", Exists: true, Where: where,
		ReadErr: "读到了 plist 但这一版不解它的格式（只做 JSON 那两家的事），按没判处理"}
}

// assessText 取一次 assess 的判词。
//
// 本机实测（2026-09-29，四个真包）：spctl -a -vv 把 accepted、rejected、
// "a sealed resource is missing or invalid" 全都印在 **stderr**，stdout 一个字没有，
// 而退出码 0/1/3 三档各不一样。所以这一路只认文本、不认退出码：
// 拿 stdout 会把 Docker 那种"已签名并已公证"读成"一个字没印"，
// 拿退出码非零当失败会把最该报的那几档（rejected、损坏）全丢掉。
//
// 两个流都空才是真没读到：那一家要留一行说"没读到"，不许悄悄跳过 ——
// 跳过了屏幕上就是"查了 11 家，全都签得好"，而第 12 家我们压根没看见。
func assessText(out, stderr string, err error) string {
	if t := strings.TrimSpace(stderr); t != "" {
		return t
	}
	if t := strings.TrimSpace(out); t != "" {
		return t
	}
	if err != nil {
		return err.Error()
	}
	return "这一家退 0 但 stdout 与 stderr 都空（按读不到处理）"
}

// collectSignatures 一家一次地 assess。budget 由调用方按"整页还剩多少"给，
// 所以这一路永远不会把那一页拖过线。
//
// 两种"没查完"分开记：超出家数上限（SigSkipped）与时间到点（Err 里那句
// "预算用尽"会跟着出去）。两者都必须在报告里留话，默默少一半就是骗人。
func collectSignatures(ctx context.Context, r execx.Runner, bundles []string,
	budget time.Duration) SigRaw {
	cctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	raw := SigRaw{Checked: 0}
	limited := bundles
	if len(limited) > sigMaxBundles {
		limited = limited[:sigMaxBundles]
	}
	var b strings.Builder
	for i, p := range limited {
		if cctx.Err() != nil {
			raw.Skipped = len(bundles) - i
			raw.Err = fmt.Sprintf("预算用尽（给签名这一路 %v），第 %d 家起没来得及查，还有 %d 家没查",
				budget, i+1, len(bundles)-i)
			if b.Len() == 0 {
				return raw
			}
			raw.Out = scrubHome(b.String())
			return raw
		}
		out, stderr, err := cctxErr(cctx, r, "/usr/sbin/spctl", "-a", "-vv", "-t", "install", p)
		// 一家一次，一家一句话：这一家塌了要说在这一家里，
		// 整格判 unread 会把已经查出来的别家一起丢掉。
		text := assessText(out, stderr, err)
		// 苹果自己每句都带路径；不带的那几种是我们编的话，得把路径钉回去 ——
		// 否则 ParseAssess 认不出这一行，会把已经查出来的另外十一家一起判成"没读到"。
		if !strings.HasPrefix(text, p) {
			text = p + ": " + text
		}
		fmt.Fprintf(&b, "%s\n", text)
		raw.Checked++
	}
	if len(bundles) > sigMaxBundles {
		raw.Skipped = len(bundles) - sigMaxBundles
	}
	raw.Out = scrubHome(b.String())
	return raw
}

// cctxErr 把 ctx 的检查塞在每一次命令前：execx 那一路本身会尊重 ctx，
// 但已经到点的时候还要再跑一次就会得到一句没头没尾的 "context deadline exceeded"，
// 这一层拦下来是为了给报告留"是哪一家、跑到第几家断的"。
func cctxErr(ctx context.Context, r execx.Runner, name string, args ...string) (string, string, error) {
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	return r.Run(ctx, name, args...)
}
