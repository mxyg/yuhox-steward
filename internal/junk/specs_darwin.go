//go:build darwin

package junk

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// 编目表分组：同一组的路径合成一次 du 进程，组与组之间并行跑。
const (
	groupRoots   = 0 // 空间地图的固定根
	groupDev     = 1 // Xcode / 模拟器 / 浏览器 / pip 这些静态位置
	groupTools   = 2 // 要问 brew / npm 才知道路径的那几坨 + Docker 镜像
	groupCaches  = 3 // ~/Library/Caches 逐条目
	groupModules = 4 // node_modules 树
)

// specsFor 展开整张编目表（见 catalog.go 的编排说明）。
//
// 第二个返回值是进 Map.Errors 的话：路径展开阶段失败（读不了目录列表、find 没跑成、
// brew 没装）都要在那儿留一句，不能悄悄变成「这一节没有条目」。
func specsFor(ctx context.Context, r execx.Runner, home string) ([]specDef, []string, error) {
	var specs []specDef
	var notes []string

	// —— 1. 磁盘空间地图：固定的高价值根 ——
	specs = append(specs,
		specDef{Key: "root.caches", Name: "用户缓存（~/Library/Caches）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Caches")},
			Why:   "各个应用留下的可再生数据。这一行是缓存区的总量，真正敢动手的是下面按条目摊开的那些——整坨搬走会把正在运行的应用的缓存目录连根拔掉。"},
		specDef{Key: "root.developer", Name: "开发者目录（~/Library/Developer）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Developer")},
			Why:   "Xcode、模拟器、命令行工具的家。总量吓人，但里面既有能清的构建产物也有用户配置，要按下面的子条目分别决定。"},
		specDef{Key: "root.containers", Name: "沙盒容器（~/Library/Containers）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Containers")},
			Why:   "每个沙盒应用的数据都在这儿，Docker 的虚拟磁盘、备忘录、邮件的真实数据也在这儿。删错等于删掉某个应用的全部资料，所以只报数，动手的只有下面明确列出的那几坨。"},
		specDef{Key: "root.groupcontainers", Name: "共享容器（~/Library/Group Containers）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Group Containers")},
			Why:   "同一厂商多个应用之间共享的数据（iCloud 同步目录、Office 协作文件常见）。这里放的是用户的文档副本，不是垃圾。"},
		specDef{Key: "root.appsupport", Name: "应用数据（~/Library/Application Support）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Application Support")},
			Why:   "应用的账号、配置、数据库、离线包都在这里。聊天软件的记录、浏览器书签都算这一节，删了回不来。"},
		specDef{Key: "root.downloads", Name: "下载（~/Downloads）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Downloads")},
			Why:   "用户自己下载的东西。这一节只做展示和大文件指路，程序无权替用户决定哪些安装包可以扔。"},
		specDef{Key: "root.documents", Name: "文档（~/Documents）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Documents")},
			Why:   "用户文档。只报数、不动手，任何情况下都不给这一条按钮。"},
		specDef{Key: "root.trash", Name: "废纸篓（~/.Trash）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, ".Trash")},
			Why:   "已经扔进去、还没清空的东西。本产品只往这儿放、不从这儿拿：清空废纸篓不可逆，必须由用户在访达里自己按。"},
		specDef{Key: "root.logstore", Name: "系统与用户日志（/var/log + ~/Library/Logs）", Group: groupRoots, Reclaim: ReclaimReportOnly,
			Paths: []string{"/var/log", joinHome(home, "Library/Logs")},
			Why:   "排障时唯一的现场记录。macOS 自己会轮转，删了只是让下次出问题查不到，所以只报数。"},
	)
	// 空间地图这九条各自占一次 du（Solo）。理由是本机实测到的一个硬事实：
	// `du -sk 一批路径` 的输出是块缓冲的，一条没量完就把进程掀掉时，
	// **同批里已经量完的那些行也一起没了**——2026-09-28 把 Caches(24 秒) 与 Containers(>5 分钟)
	// 放一批、25 秒掀掉，收到的行数是 0。合批因此不是"慢的那条没数"，而是整节空间地图永远空白
	//（本机上一趟 213 秒的扫描就是这么把 root.* 九条全读成"没轮到它"的）。
	// 摊开成一条一坨之后：慢的那条只砸自己，其余八条拿到的是真数。
	// 按 key 前缀认（不按位置）：往后谁再往这张表里插条目，不该被这一句顺手带走。
	for i := range specs {
		if strings.HasPrefix(specs[i].Key, "root.") {
			specs[i].Solo = true
		}
	}

	// —— 2. 开发垃圾编目：真实痛点最集中的一节 ——
	specs = append(specs,
		specDef{Key: "dev.deriveddata", Name: "Xcode 构建中间产物（DerivedData）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Developer/Xcode/DerivedData")},
			Why:   "全是编译出来的中间物：索引、产物、日志。搬走不丢源码，代价是每个工程下一次构建要全量重编（大工程慢几分钟）。"},
		specDef{Key: "dev.ios-devicesupport", Name: "iOS 设备支持符号（iOS DeviceSupport）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Developer/Xcode/iOS DeviceSupport")},
			Why:   "每个连过的 iOS 版本一份符号表。搬走后连同版本真机会自动再抓一份，代价是那一次调试启动变慢。"},
		specDef{Key: "dev.watchtvos-devicesupport", Name: "watchOS / tvOS / macOS 支持符号", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{
				joinHome(home, "Library/Developer/Xcode/watchOS DeviceSupport"),
				joinHome(home, "Library/Developer/Xcode/tvOS DeviceSupport"),
				joinHome(home, "Library/Developer/Xcode/macOS DeviceSupport"),
				joinHome(home, "Library/Developer/watchOS DeviceSupport"),
				joinHome(home, "Library/Developer/tvOS DeviceSupport"),
			},
			Why: "和 iOS 那份同理，只是不同系统；连上设备会再生成。没连过对应设备时这一格是空的，属正常。"},
		specDef{Key: "dev.ios-devicestores", Name: "iOS DeviceStores（新版 Xcode 设备缓存）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Developer/Xcode/iOS DeviceStores")},
			Why:   "Xcode 16 以后放设备镜像与诊断数据的地方，可重新取得。老 Xcode 没这个目录，读成「空的」是正常的。"},
		specDef{Key: "sim.caches", Name: "模拟器缓存（CoreSimulator/Caches）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Developer/CoreSimulator/Caches")},
			Why:   "模拟器的共享缓存（符号、字典、下载下来的安装包）。搬走后模拟器会重新下载需要的那部分。"},
		specDef{Key: "sim.devices", Name: "模拟器设备数据（CoreSimulator/Devices）", Group: groupDev, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Developer/CoreSimulator/Devices")},
			Why:   "每个模拟器里装的应用、照片、定位记录、钥匙串都在这里。搬走等于把所有模拟器恢复出厂，要清请在 Xcode 的模拟器管理器里按台删。"},
		specDef{Key: "dev.archives", Name: "Xcode 打包存档（Archives）", Group: groupDev, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Developer/Xcode/Archives")},
			Why:   "已发布版本的 .xcarchive，是唯一能复原线上崩溃符号化的东西。删了旧版本崩溃就再也解析不出来，所以只报数。"},
		specDef{Key: "dev.userdata", Name: "Xcode 个人设置（UserData）", Group: groupDev, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Developer/Xcode/UserData")},
			Why:   "快捷键、代码片段（Code Snippets）、字体与主题设置。这是用户配出来的东西，不是垃圾，删了不可再生。"},
		specDef{Key: "dev.diskimages", Name: "开发者磁盘镜像（DeveloperDiskImages）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Developer/DeveloperDiskImages")},
			Why:   "真机调试要挂载的系统镜像，Xcode 会按需重新下载。搬走只影响下一次真机调试的首次连接。"},
		specDef{Key: "dev.xctestdevices", Name: "XCTest 托管设备", Group: groupDev, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Developer/XCTestDevices")},
			Why:   "自动化测试用的托管设备运行时。搬走正在跑的测试环境需要重建，值不值得清由项目决定。"},
		specDef{Key: "dev.pip-cache", Name: "pip 缓存（~/Library/Caches/pip）", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Caches/pip")},
			Why:   "下载过的 wheel 包。搬走后 pip 重新联网拉；靠离线装依赖的机器别动。"},
		specDef{Key: "browser.chrome-cache", Name: "Chrome 缓存", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Caches/Google/Chrome"), joinHome(home, "Library/Application Support/Google/Chrome/Default/Cache")},
			Why:   "网页图片与脚本的本地副本，会自动重建。动手前必须先退出 Chrome，否则会留下半截缓存索引，首次启动变慢甚至个别标签报错。书签、密码、历史在 Application Support，不在这里。"},
		specDef{Key: "browser.safari-cache", Name: "Safari 缓存", Group: groupDev, Reclaim: ReclaimReportOnly,
			Paths: []string{joinHome(home, "Library/Caches/com.apple.Safari")},
			Why:   "系统自己管这一块：本机没有完整磁盘访问权限时连读都读不到，更别提动。这一行只报存在与读到的部分，不给按钮。"},
		specDef{Key: "browser.edge-cache", Name: "Edge 缓存", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Caches/Microsoft Edge")},
			Why:   "同 Chrome：可再生的网页副本，动手前先退出浏览器。没装 Edge 时这一格是空的。"},
		specDef{Key: "browser.arc-cache", Name: "Arc 缓存", Group: groupDev, Reclaim: ReclaimTrash,
			Paths: []string{joinHome(home, "Library/Caches/company.thebrowser.Browser"), joinHome(home, "Library/Caches/com.dfsd123.Arc")},
			Why:   "同 Chrome：可再生的网页副本，动手前先退出浏览器。Arc 的书签与空间在 Application Support，搬走这里不会丢收藏。"},
	)

	// —— 3. 要问命令本身才知道路径的缓存 ——
	// 找不到命令时**照样出一行**，measured=false + 原因：
	// 「这台机器没装 brew」是一个读数，但「brew 缓存 0 字节」是一句谎话，
	// 而把这一行整个删掉客户会以为程序漏了。
	if p, note := askCacheDir(ctx, r, "brew", "--cache"); p != "" {
		specs = append(specs, specDef{Key: "tool.brew-cache", Name: "Homebrew 下载缓存", Group: groupTools, Reclaim: ReclaimTrash,
			Paths: []string{p},
			Why:   "brew 下载下来的 bottle 压缩包，装完就没用了，brew 会按需重下。搬走不影响已装软件，代价是下次 install/upgrade 重新联网。"})
	} else {
		notes = append(notes, "brew 缓存没量到："+note)
		specs = append(specs, specDef{Key: "tool.brew-cache", Name: "Homebrew 下载缓存", Group: groupTools, Reclaim: ReclaimReportOnly,
			AbsentMeansUnknown: true, AbsentNote: note,
			Why: "brew 下载下来的 bottle 压缩包，装完就没用了。这一格现在没量到，原因见说明——没量到不等于没有。"})
	}
	if p, note := askCacheDir(ctx, r, "npm", "config", "get", "cache"); p != "" {
		specs = append(specs, specDef{Key: "tool.npm-cache", Name: "npm 缓存", Group: groupTools, Reclaim: ReclaimTrash,
			Paths: []string{p},
			Why:   "npm 的本地 tarball 仓库，等价于 `npm cache clean` 想清的东西。搬走后 install 重新联网拉；做离线构建的机器别动。"})
	} else {
		notes = append(notes, "npm 缓存没量到："+note)
		specs = append(specs, specDef{Key: "tool.npm-cache", Name: "npm 缓存", Group: groupTools, Reclaim: ReclaimReportOnly,
			AbsentMeansUnknown: true, AbsentNote: note,
			Why: "npm 的本地 tarball 仓库。这一格现在没量到，原因见说明——没量到不等于没有。"})
	}
	specs = append(specs, specDef{Key: "tool.docker-image", Name: "Docker 磁盘镜像", Group: groupTools, Reclaim: ReclaimReportOnly, FirstOnly: true,
		Paths: []string{
			joinHome(home, "Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw"),
			joinHome(home, "Docker"),
			joinHome(home, "Library/Containers/com.docker.docker/Data/vms/0/data"),
		},
		Why: "里面是所有镜像、容器和数据卷。搬走等于把整个 Docker 环境清空，而且这是稀疏文件——报出来的必须是实占而不是表观，否则用户以为能腾出 64G。要清请在 Docker Desktop 的 Troubleshoot→Clean/Purge data 或 `docker system prune` 里让 Docker 自己动手。"})

	// —— 4. ~/Library/Caches 逐条目 ——
	cs, cnotes := cacheEntrySpecs(home)
	specs = append(specs, cs...)
	notes = append(notes, cnotes...)

	// —— 5. node_modules 树 ——
	ms, mnotes := nodeModuleSpecs(ctx, r, home)
	specs = append(specs, ms...)
	notes = append(notes, mnotes...)

	// 根条目和子条目是包含关系，不是并列关系。
	notes = append(notes, "空间地图（root.*）与开发垃圾编目（dev.*/sim.*/cache.*/tool.*）是包含关系，两节相加会重复计数；要总和时间地图那一节就够。")
	return specs, dedupStrings(notes), nil
}

func joinHome(home, rel string) string { return filepath.Join(home, filepath.FromSlash(rel)) }

// cacheEntrySpecs 把 ~/Library/Caches 每一条摊成一行。
//
// 摊开而不是只给总量，是因为「哪个应用吃了 20G」才是客户真正的问题。
// 目录清单本身读不出来时，仍然出一行（AbsentMeansUnknown），而不是给一个空列表——
// 空列表在界面上等于「这台机器没有缓存条目」。
func cacheEntrySpecs(home string) ([]specDef, []string) {
	dir := joinHome(home, "Library/Caches")
	ds, err := os.ReadDir(dir)
	if err != nil {
		return []specDef{{Key: "cache.listing", Name: "缓存条目清单（~/Library/Caches 逐条）", Group: groupCaches,
				Reclaim: ReclaimReportOnly, AbsentMeansUnknown: true,
				AbsentNote: "缓存目录的清单读不出来：" + err.Error(),
				Why:        "这一格本来该列出每个应用各自占了多少；现在列不出来，原因见说明。"}},
			[]string{"~/Library/Caches 条目清单读不出来：" + err.Error()}
	}
	var names []string
	for _, d := range ds {
		if strings.HasPrefix(d.Name(), ".") {
			continue // 隐藏项（.DS_Store 之类）不值得单独占一行
		}
		names = append(names, d.Name())
	}
	sort.Strings(names)
	var out []specDef
	for _, n := range names {
		reclaim := ReclaimTrash
		why := "这是 " + n + " 留下的可再生缓存：搬走后应用会自己重新生成，代价是首次启动/首次加载变慢。动手前请先退出对应应用，否则可能留下半截缓存索引。"
		if strings.HasPrefix(n, "com.apple.") || n == "CloudKit" || n == "FamilyCircle" {
			// 苹果自己那批：本机没授权时 du 都读不到，更不要说动；就算读到了也不该由我们搬。
			reclaim = ReclaimReportOnly
			why = "系统组件（" + n + "）的缓存，由 macOS 自己管理：本机没有完整磁盘访问权限时读不全，动了还可能影响系统功能，所以只报数。"
		}
		out = append(out, specDef{
			Key: "cache." + n, Name: "缓存条目：" + n, Group: groupCaches,
			Paths: []string{filepath.Join(dir, n)}, Reclaim: reclaim, Why: why,
		})
	}
	return out, nil
}

// nodeModuleSpecs 找 home 下最多 4 层的 node_modules 树。
//
// `-not -path "*/node_modules/*"` 是必须的：不剪掉嵌套树就会把同一个工程的
// 依赖数两遍（顶层一份、子包一份），报出来的数字比实际大，用户清完发现没腾出空间。
//
// 编辑器扩展目录里的 node_modules 标 report-only：那是 Cursor/Trae/Yarn 全局扩展自己的运行依赖，
// 搬走会立刻让正在用的扩展坏掉，而它并不是「工程垃圾」。
func nodeModuleSpecs(ctx context.Context, r execx.Runner, home string) ([]specDef, []string) {
	findBinPath := findBin
	if _, err := os.Stat(findBinPath); err != nil {
		findBinPath = "find" // 有的安装 find 不在 /usr/bin；退而求其次让 PATH 找，找不到就是没量到
	}
	out, errOut, err := r.Run(ctx, findBinPath, home, "-maxdepth", "4", "-type", "d", "-name", "node_modules", "-not", "-path", "*/node_modules/*")
	if err != nil && strings.TrimSpace(out) == "" {
		reason := strings.TrimSpace(errOut)
		if reason == "" {
			reason = err.Error()
		}
		return []specDef{{Key: "nodemodules.listing", Name: "node_modules 树清单", Group: groupModules,
				Reclaim: ReclaimReportOnly, AbsentMeansUnknown: true,
				AbsentNote: "没扫出 node_modules 清单：" + reason,
				Why:        "这一格本来该列出各个工程的依赖树占了多少；现在扫不出来，原因见说明。"}},
			[]string{"node_modules 扫描没跑成：" + reason}
	}
	var dirs []string
	for _, ln := range strings.Split(out, "\n") {
		p := strings.TrimRight(ln, "\r")
		if p == "" || !filepath.IsAbs(p) || strings.HasPrefix(p, findPrefixDenials) {
			continue
		}
		dirs = append(dirs, filepath.Clean(p))
	}
	if len(dirs) == 0 {
		// 扫完了但一个都没有：这是读数，不是失败。
		return []specDef{{Key: "nodemodules.listing", Name: "node_modules 树（4 层以内）", Group: groupModules,
			Reclaim: ReclaimReportOnly, AbsentMeansUnknown: false,
			Why: "工程依赖树。这一格是空的说明 4 层以内没有 node_modules，重装依赖即可再来一份。"}}, nil
	}
	sort.Strings(dirs)
	var out2 []specDef
	for _, d := range dirs {
		rel, err := filepath.Rel(home, d)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = d
		}
		reclaim := ReclaimTrash
		why := "这是工程 " + rel + " 的依赖树：搬走后项目还能跑，但要重新 npm/yarn/pnpm install（需要网络，且 lockfile 得在）。"
		if isEditorExtensionTree(d) {
			reclaim = ReclaimReportOnly
			why = "这是编辑器/全局工具自带的依赖树（" + rel + "），不是工程垃圾：搬走会让对应的扩展或全局命令立刻坏掉，需要重装扩展才能恢复。"
		}
		out2 = append(out2, specDef{Key: "nodemodules." + rel, Name: "node_modules：" + rel,
			Group: groupModules, Paths: []string{d}, Reclaim: reclaim, Why: why})
	}
	return out2, nil
}

const findPrefixDenials = "find: "

func isEditorExtensionTree(p string) bool {
	for _, seg := range []string{"/.cursor/extensions/", "/.trae/extensions/", "/.vscode/extensions/", "/.config/yarn/", "/.npm/_/", "/Library/Application Support/Code/"} {
		if strings.Contains(p, seg) {
			return true
		}
	}
	return false
}

// askCacheDir 问一个包管理器它的缓存放哪。
//
// 为什么要问而不是写死路径：brew 在 Apple Silicon 上是 /opt/homebrew、Intel 上是 /usr/local，
// npm 的 cache 还能被 .npmrc 改。写死一个路径的后果是「在 Intel 机器上量到一个不存在的目录，
// 报成 0 字节」——那是这台机器上明明有 600M 缓存却被说成没有。
//
// 返回空字符串表示**没量到**（命令找不到、没输出、输出不是绝对路径），
// 第二个返回值是那句话。
func askCacheDir(ctx context.Context, r execx.Runner, tool string, args ...string) (string, string) {
	bin, err := lookupTool(tool)
	if err != nil {
		return "", "这台机器上没有 " + tool + " 这个命令（或不在能找到的位置），没量"
	}
	out, errOut, err := r.Run(ctx, bin, args...)
	if err != nil && strings.TrimSpace(out) == "" {
		return "", tool + " 没答上来：" + strings.TrimSpace(firstLine(errOut, err.Error()))
	}
	p := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
	if p == "" {
		return "", tool + " 答了空，没量"
	}
	if !filepath.IsAbs(p) {
		return "", tool + " 给出的路径不是绝对路径（" + p + "），不敢当作用来动手的位置"
	}
	return filepath.Clean(p), ""
}

// lookupTool 是测试注入点：真机上按 PATH + macOS 上包管理器的实际落点找命令，
// 测试里换成固定路径（不换来，编目测试就会变成「这台机器恰好装了 brew」的测试）。
var lookupTool = discoverTool

func discoverTool(name string) (string, error) {
	if abs, err := exec.LookPath(name); err == nil {
		return abs, nil
	}
	for _, cand := range []string{"/opt/homebrew/bin/" + name, "/usr/local/bin/" + name, "/opt/local/bin/" + name} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	return "", exec.ErrNotFound
}
