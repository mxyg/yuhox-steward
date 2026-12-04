import AppKit
import SwiftUI

// 界面唯一的状态来源：每次都是核心回读出来的那份。
// 读不出就把 copy 清空 —— 宁可面板上只有一句"核心读不出"，也不沿用上一次的状态显示。
final class Model: ObservableObject {
    @Published var copy: PanelCopy?
    @Published var status: CoreStatus?
    @Published var assertionRows: [String]?
    @Published var error: String?
    @Published var notice: String?
    @Published var busy = false
    @Published var keepDisplayWanted = false
    // 球：要的那一档与**实测**那颗在不在屏上，分开两个读数（G 页两行都得印）。
    @Published var ballWanted = BallController.wanted
    @Published var ballShown = false
    @Published var ballYielding: String? = nil
    // 三份实采各自是独立的一趟读：stats 塌了不许把上一轮的数留在台上。
    @Published var statsRead: Read<StatsSnapshot> = .none
    @Published var historyRead: Read<History> = .none
    @Published var ledgerRead: Read<Ledger> = .none
    // B/C 两组各是一趟独立的读，而且比 stats 贵（disk 那一路要走 du 扫盘），
    // 所以只在人停在那一页时才取；上一轮的数不许留在台上撑着"看起来有内容"。
    @Published var procsRead: Read<ProcsReport> = .none
    @Published var bootRead: Read<BootReport> = .none
    @Published var diskRead: Read<DiskReport> = .none
    /// C 页那一趟还在不在跑，以及跑的是哪一趟（本机实测：du 整盘要一分多钟）。
    /// 没有这一句的话，屏幕上一直是上一轮的数，人看不出它已经是旧的了。
    @Published var diskRunning = ""
    // D/E 两组各是一趟独立的读。D 那一路尤其贵：本机实测 15.6 秒（每个应用要开 Info.plist 加 codesign），
    // 所以它也必须带一句"这一趟还在跑"，否则人盯着的是上一轮的装机清单。
    @Published var appsRead: Read<AppsReport> = .none
    @Published var appsRunning = ""
    /// 残留一次只问一个应用（编目是按包名推的位置清单，全机器一起推会把别人的目录报成残留）。
    @Published var residue: Read<ResidueReport> = .none
    @Published var residueBundle = ""
    @Published var netRead: Read<NetReport> = .none
    /// I 组那一趟最贵（本机实测 17 秒：system_profiler 七类 + pmset -g log 十一秒），
    /// 只在人按「现在查一次」时跑；跑的时候台上必须挂着"这一趟还在跑"。
    @Published var hwRead: Read<HWReport> = .none
    @Published var hwRunning = ""
    /// F 组那一趟（七条判据，本机实测 2 秒）。跟着进页取，但**不**跟着 3 秒的 ticker 跑：
    /// 它两秒一趟，挂在 ticker 上等于让软件自己一直在体检，还把常驻启动项那些读反复问系统要。
    @Published var checkRead: Read<CheckReport> = .none
    @Published var checkRunning = ""
    /// 去重期间来的等待者：见 loadCheck 的注释，不许当场放行。
    var checkWaiters: [() -> Void] = []
    /// H 组那一趟（本机实测 47 毫秒：两次指针查询，不起子进程、不扫盘）。
    /// 它跟 E 页同一个待遇 —— 进页取一次，不挂 3 秒的 ticker：
    /// 快不等于该一直问，桌面没变的时候问十次得到的是同一份清单。
    @Published var windowsRead: Read<WindowsReport> = .none
    /// 菜单栏那一格（本机实测 82 毫秒：同一份窗口清单 + 一次 ps）。
    /// 与 windowsRead 同待遇：进页取一次，不挂 ticker。
    @Published var trayRead: Read<TrayReport> = .none
    /// J 组那一趟（本机实测 37 毫秒：九路里贵的那一路读的是落盘那份常驻账）。
    /// 进页取，不挂 ticker —— 快不等于该一直问，防线状态两秒内不会变。
    @Published var secRead: Read<SecurityReport> = .none
    /// 活读那一趟在跑：必须挂着说，因为它要人在屏幕上点一次系统授权，
    /// 点与不点的差别是"这一页那两格有没有内容"，不是"卡了"。
    @Published var secRunning = ""
    /// 去重期间来的等待者：见 loadCheck 的注释，不许当场放行。
    var secWaiters: [() -> Void] = []
    var diskWaiters: [() -> Void] = []
    // 人刚勾过的，3 秒一次的刷新不许替他取消（早先的 ticker 会盖掉没落地的输入）。
    private var keepDisplayEdited = false
    // 实采流的生死：有人看才开（球/主窗口/面板），没人看就收掉那条子进程。
    private var statsHeld = false
    private var statsSub: UUID?

    // 下面这些全是**派生读数**：判定在 Metrics.swift / Status.swift 各一处，
    // 这里只做"把已判好的结果摆给视图"，视图里不许再出现 if 状态。
    // 状态没读到时整块是 nil —— 台面宁可一句"读不到"，也不摆四格上一轮的数。
    var surface: [String]? { status.map { surfaceReads($0, statsRead) } }
    var spark: [[CGPoint]] { sparkPoints(historyRead, width: 100, height: 100) }
    var liveTitles: [(label: String, value: String)] { liveReads(statsRead) }
    var historyNote: String? { if case .value(let h) = historyRead { return h.note }; return nil }
    var loadReason: String? { statsRead.val?.loadReason ?? statsRead.reason }
    var ledgerRows: [String] { ledgerRead.val.map { ledgerLines($0.records) } ?? [] }
    var ledgerNote: String {
        switch ledgerRead {
        case .value(let l): return l.note
        case .broken(let why): return "读不到（\(why)）"
        case .none: return "还没取台账"
        }
    }

    /// 实采只有一个来源：`stats --watch` 那条流（核心注释也写明界面走流，不自己攒基线）。
    /// on＝有人在看（主窗口、菜单栏面板、球）；关掉最后一个观众就把子进程收掉。
    func setStatsNeeded(_ on: Bool) {
        if on, statsSub == nil {
            statsSub = StatStream.shared.subscribe { [weak self] r in self?.statsRead = r }
        }
        guard on != statsHeld else { return }
        statsHeld = on
        if on { StatStream.shared.retain() } else { StatStream.shared.release() }
    }

    /// 面板首开的那一发单采：流从冷起到第一个点要 1~3 秒，这中间台面是空的，
    /// 人看到的就是"正在采第一轮"。这里先跑一发 `stats`（单发，几百毫秒）把上一刻的样子
    /// 先摆上台，流接上后自然把它盖掉。只在还没数的时候写，跟流的第一个点不打架；
    /// 这一发落空就当没发过 —— 台面继续走流的节奏，不因为补这一下多出一条错误文案。
    func warmStats() {
        DispatchQueue.global(qos: .userInitiated).async {
            let r = Core.stats()
            DispatchQueue.main.async {
                if case .none = self.statsRead { self.statsRead = r }
            }
        }
    }

    /// 深浅两档各自的答案：这里只把已判好的结果摆出来。
    func setBallState(wanted: Bool, shown: Bool, yielding: String?) {
        ballWanted = wanted
        ballShown = shown
        ballYielding = yielding
    }

    func setKeepDisplay(_ v: Bool) {
        keepDisplayEdited = true
        keepDisplayWanted = v
    }

    func beginAction() {
        busy = true
        notice = nil
    }

    func endAction(_ text: String) {
        busy = false
        notice = text
        refresh()
        refreshMetrics()
    }

    func refresh(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            let r = Core.status()
            DispatchQueue.main.async {
                switch r {
                case .ok(let st):
                    self.error = nil
                    self.status = st
                    self.copy = panelCopy(st)
                    if !self.keepDisplayEdited { self.keepDisplayWanted = st.keepDisplay }
                    // 逐条列出来自核心的实测行，视图不参与拼判据。
                    self.assertionRows = st.assertions.map { a in
                        "pid \(a.pid) · \(a.process ?? "?") · \(a.type ?? "?") · 已挂 \(a.elapsed ?? "?")"
                    }
                case .no(let m):
                    self.status = nil
                    self.copy = nil
                    self.assertionRows = nil
                    self.error = m
                }
                then?()
            }
        }
    }

    /// B/C/D/E/F/I 几页的读：只有停在那一页才取那一趟（disk 那一路要走 du 扫整盘、
    /// apps 那一路要走 150 个 bundle，白跑一次就是十几秒的盘）。
    /// 取不到一律 .broken 带一句原因，界面就印"读不到（…）"—— 不许留上一轮的数在台上。
    ///
    /// 坑在这里记一笔：`then` 必须回主线程再调。探针拿它会去碰 NSView（截图、采色、数视图树），
    /// 在非主线程碰 AppKit 会把那条线程和主线程一起锁死 —— 本机实测就是这么把 C、D 两页的
    /// 探针挂住十几分钟没出文件的，当时还以为"是 du 太慢"，判错了方向。
    func refreshGroups(for page: String, _ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            if page == "B" {
                let pr = Core.procs()
                let br = Core.boot()
                DispatchQueue.main.async {
                    self.procsRead = pr
                    self.bootRead = br
                    then?()
                }
            } else if page == "C" {
                self.loadDisk(then)
            } else if page == "D" {
                self.loadApps(then)
            } else if page == "E" {
                let nr = Core.net()
                DispatchQueue.main.async {
                    self.netRead = nr
                    then?()
                }
            } else if page == "I" {
                self.loadHW(then)
            } else if page == "F" {
                self.loadCheck(then)
            } else if page == "H" {
                // 两路一趟走：windows 与 tray 用的是同一份 CGWindowList（只差层号），
                // 分开取会数出两个"这台机器有几扇窗"，而它们随时可以不一样。
                let wr = Core.windows()
                let tr = Core.tray()
                DispatchQueue.main.async {
                    self.windowsRead = wr
                    self.trayRead = tr
                    if case .value(let report) = tr {
                        TrayCover.shared.sync(items: report.items)
                        TrayStash.shared.sync(items: report.items, axTrusted: report.axTrusted)
                    }
                    then?()
                }
            } else if page == "J" {
                // 进页只跑不带 --refresh 的那一路：现问苹果那本账要一次系统授权、
                // 没人点就挂着（实测五分钟 0 字节），把它放在进页上等于每次翻到这页
                // 就往人屏幕上摞一层密码框。活读只跟那颗按钮走（loadSecurityRefresh）。
                let sr = Core.security()
                DispatchQueue.main.async {
                    self.secRead = sr
                    then?()
                }
            } else {
                DispatchQueue.main.async { then?() }
            }
        }
    }

    /// D 页的装机清单那一趟。带 appsRunning 的写法，和 loadDisk 的 diskRunning 是同一个理由：
    /// 这一趟在本机要 15 秒多，不喊出来就等于把上一轮的清单摆在台上等人误信。
    func loadApps(_ then: (() -> Void)? = nil) {
        DispatchQueue.main.async { self.appsRunning = "正在清点这台机器上的应用（每个都要开一次 Info.plist 与签名）" }
        DispatchQueue.global(qos: .userInitiated).async {
            let ar = Core.apps()
            DispatchQueue.main.async {
                self.appsRunning = ""
                self.appsRead = ar
                then?()
            }
        }
    }

    /// 查一个应用的残留：勾"连带残留"时才走这一趟，结果跟着清单一起摆出来。
    func loadResidue(bundleID: String, _ then: (() -> Void)? = nil) {
        DispatchQueue.main.async {
            self.residueBundle = bundleID
            self.residue = .none
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let rr = Core.residue(bundleID: bundleID)
            DispatchQueue.main.async {
                self.residue = rr
                then?()
            }
        }
    }

    /// C 页进页那一路：读上一趟存下来的实测。这一趟在本机是几百毫秒，所以它跟着进页取。
    /// 为什么不再现扫：完整一趟 du + find 本机满载实测 230 秒，比界面等得起的 25 秒长一个量级，
    /// 把它放在进页上，屏幕上永远只有"正在加载"或者一片空白。
    func loadDisk(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            let dr = Core.disk()
            DispatchQueue.main.async {
                self.diskRead = dr
                then?()
            }
        }
    }

    /// 那颗「扫一趟」/「重新扫」。dupes=true 才带上 --dupes：
    /// 找重复要把整棵树走一遍再对同大小的文件算哈希，比扫盘更久，所以它只跟那颗按钮走。
    /// 跑之前先立一句"正在扫"：这一趟要几分钟，不喊出来人会把上一轮的数当新的用，
    /// 也会以为那颗按钮没生效再去按一次——两个核心同时扫同一块盘才是真卡。
    func rescanDisk(dupes: Bool, _ then: (() -> Void)? = nil) {
        DispatchQueue.main.async {
            if !self.diskRunning.isEmpty {
                if let t = then { self.diskWaiters.append(t) }
                return
            }
            self.diskRunning = dupes ? "正在查重复文件（要把整棵树走一遍，比扫盘更久）" : "正在扫整盘（du）"
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let dr = Core.diskScan(dupes: dupes)
            DispatchQueue.main.async {
                self.diskRunning = ""
                self.diskRead = dr
                let waiting = self.diskWaiters
                self.diskWaiters.removeAll()
                then?()
                for w in waiting { w() }
            }
        }
    }

    /// I 页那一趟硬件审计。跑之前先立一句"正在查"：这一趟在本机 17 秒，
    /// 不喊出来的话屏幕上一直是上一轮那份（盘、电池、外设都会看错）。
    func loadHW(_ then: (() -> Void)? = nil) {
        DispatchQueue.main.async { self.hwRunning = "正在查这台机器的硬件与外设（system_profiler 与 pmset 日志，本机实测十几秒）" }
        DispatchQueue.global(qos: .userInitiated).async {
            let hr = Core.hw()
            DispatchQueue.main.async {
                self.hwRunning = ""
                self.hwRead = hr
                then?()
            }
        }
    }

    /// F 页那一趟体检。本机实测 2 秒：比守护那几格贵，比 I 组那趟便宜得多，
    /// 所以它进页就取，但仍要挂一句"正在查" —— 连点两颗按钮会起两个核心，
    /// 后回来的那份盖掉先回来的，屏幕上到底是哪一趟没人说得清。
    ///
    /// 去重那一路不许把等待者当场放行：`then` 的意思是"这一页的数落地之后再动手"，
    /// 提前调等于让调用方拍着一张"还没取"的树自证通过（2026-09-30 §7 的 F 页就是这么
    /// 读到 views=97 的：探针自己那一趟撞上进页那趟，被去重挡回来当场写了盘）。
    /// 等待者攒起来，跟着真落地那一趟一起放。
    func loadCheck(_ then: (() -> Void)? = nil) {
        DispatchQueue.main.async {
            if !self.checkRunning.isEmpty {
                if let t = then { self.checkWaiters.append(t) }
                return
            }
            self.checkRunning = "正在体检（七条判据，本机实测约 2 秒）"
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let cr = Core.check()
            DispatchQueue.main.async {
                self.checkRunning = ""
                self.checkRead = cr
                let waiting = self.checkWaiters
                self.checkWaiters.removeAll()
                then?()
                for w in waiting { w() }
            }
        }
    }

    /// J 页那一趟。两条路共用一个闸门：
    /// · refresh=false —— 进页与「重新查一次」走的便宜那一路（本机实测 37 毫秒，常驻账读落盘那一份）。
    /// · refresh=true —— 那颗「重新读苹果那本账」，会去要一次系统授权：屏幕上弹的那层密码框只有人能点，
    ///   核心最多等 120 秒，到点照实报「读不到（是我们掐的）」。
    /// 为什么两条挤同一个 secRunning：并发跑这两条会出"屏幕上这一份是哪一趟"没人说得清 ——
    /// 便宜那一路几十毫秒就回来，会把还在等授权的那一份盖掉，而人正盯着密码框等自己点允许。
    /// 所以这一处先在主线程问闸门再起工（F 页那写法是先把活派出去再问，两道都会跑起来）。
    func loadSecurity(refresh: Bool, _ then: (() -> Void)? = nil) {
        DispatchQueue.main.async {
            if !self.secRunning.isEmpty {
                if let t = then { self.secWaiters.append(t) }
                return
            }
            self.secRunning = refresh
                ? "正在等系统授权重读苹果那本账：屏幕上会弹一层密码框，只有您能点（没人点 120 秒我们掐掉，"
                    + "那一层弹窗不会跟着一起关，要您自己关掉它）"
                : "正在重查这一页（九路取数，本机实测几十毫秒）"
            DispatchQueue.global(qos: .userInitiated).async {
                let sr = refresh ? Core.securityRefresh() : Core.security()
                DispatchQueue.main.async {
                    self.secRunning = ""
                    self.secRead = sr
                    let waiting = self.secWaiters
                    self.secWaiters.removeAll()
                    then?()
                    for w in waiting { w() }
                }
            }
        }
    }

    /// 实采三份只在主窗口开着的时候取：菜单栏那一屏用不上，每 3 秒白烧三趟核心不值。
    /// 折线/台账各是一趟一次性读；实采那一趟**不**在这里重跑 —— 流一直活着，
    /// 只有流还没出第一个点时才在这儿等一把（等不到照实说"没等到"，不许沿用上一轮、更不许印 0）。
    func refreshMetrics(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            // 判断走流的读数（那条路是加过锁的），不读 @Published：后台线程碰 UI 状态是竞态。
            var waited: Read<StatsSnapshot>?
            if case .none = StatStream.shared.latest { waited = StatStream.shared.waitFirst(secs: 6) }
            let h = Core.history(minutes: 5)
            let l = Core.actions(limit: 20)
            DispatchQueue.main.async {
                // 等来的一律是"第一个点"或"没等到"那句；流自己后面还会继续推，这里不接管。
                if let w = waited, case .none = self.statsRead { self.statsRead = w }
                self.historyRead = h
                self.ledgerRead = l
                then?()
            }
        }
    }

    /// 探针用：这一页的实采现在是什么状态。"没取"、"取砸了"、"取到了但只有两行"在视图树上
    /// 长得几乎一样（本机实测 C 页两种情况都读 views=102），只有这里能分开。
    /// 取砸了要把原因原话带回来 —— 不然判不出是核心的锅还是界面的锅。
    func groupReads(page: String) -> String {
        func one<T>(_ name: String, _ r: Read<T>, _ rows: (T) -> Int) -> String {
            switch r {
            case .none: return "\(name)=没取"
            case .broken(let w): return "\(name)=读不到(" + oneLine(w) + ")"
            case .value(let v):
                let n = rows(v)
                // 0 行的原文是「拿到的这份报告一条都没有」，不是「没取」「读不到」：
                // §7 那种「没取|读不到」的字面判据看不见它，会当成过了一页在出数的页。
                // 这一路是核心返空表/返错 JSON 时长出来的，界面对它印的是另一句话，读数也得单说。
                return n == 0 ? "\(name)=0行（拿到了，但一条都没有）" : "\(name)=\(n)行"
            }
        }
        // 读数是要上屏幕给人看的，也是脚本按 `键=值` 行的语法读的：核心原话里混进换行、`=`、`|`
        // 都会把这一行的语法顶坏（判据读到自己那一行都分不清哪个是键哪个是值），
        // 所以三条都折成全角或空格。长度留 120：够看清是哪条命令塌了，又不至于把一行撑成一段。
        func oneLine(_ s: String) -> String {
            String(s.prefix(120))
                .replacingOccurrences(of: "\n", with: " ")
                .replacingOccurrences(of: "=", with: "＝")
                .replacingOccurrences(of: "|", with: "｜")
        }
        // status 那一路没有 Read<> 包着（它是 copy + error 两个字段），这里折成同一口径。
        func statusOne() -> String {
            if copy != nil { return "status=有" }
            if let e = error, !e.isEmpty { return "status=读不到(" + oneLine(e) + ")" }
            return "status=没取"
        }
        switch page {
        case "A":
            // A 页的数据面是台面那四格（status 那一路）＋ 实时负载（stats 流）。
            // 这一路以前不报，于是 §7 只能把它整体豁免 —— 豁免就是洞：
            // status 没回来的那一趟，页面会印一句「读不到」，树还是满的，判据看不见。
            return statusOne() + " " + one("stats", statsRead) { $0.procs.count }
        case "G":
            // G 页吃两份：status 回来的那句「开机常驻」，和悬浮球那两档（要的与实测的）。
            return statusOne() + " ball=" + (ballWanted ? "要开" : "要关")
                + "/" + (ballShown ? "在" : "不在")
        case "B":
            return one("procs", procsRead) { $0.apps.count + $0.procs.count }
                + " " + one("boot", bootRead) { $0.items.count }
        case "C":
            // C 页有两种都算正常的形状：有上一趟的实测（表里有行），和这台机器还没扫过
            // （表是空的，但屏幕上印的是"还没扫过"那句，不是"这台机器没垃圾"）。
            // 光数行分不出这两者——只报 0 行的判据会把后者当事故、把前者当常态，
            // 所以这里把「这一页的数是哪来的」单独报一条。
            var s = one("disk", diskRead) { $0.entries.count + $0.large.count }
            switch diskRead {
            case .value(let d):
                s += " diskScan=" + (d.hasScan ? (d.fromCache ? "上一趟" : "刚扫的") : "没扫过")
            case .broken: break   // 塌了的原因 one() 已经原样带出来了，这儿不重复判
            case .none: s += " diskScan=没取"
            }
            return s
        case "D":
            // 光数行分不出这一页的三档：149 行在"全部当场量""大部分用上次实测""存档塌了"
            // 三档里一模一样，而这一页要给人看的正是「这些字节数是哪来的」。所以把屏幕上
            // 那句原话（sizesLine，界面自己算的）一起报回来 —— 报字段不行：判据就得在脚本里
            // 把界面那句话重算一遍，那等于没判界面。
            var s = one("apps", appsRead) { $0.apps.count }
            if case .value(let a) = appsRead { s += " appsSrc=" + oneLine(a.sizesLine) }
            return s
        case "E": return one("net", netRead) { $0.talk.count }
        case "I":
            return one("hw", hwRead) {
                $0.system.count + $0.power.count + $0.disks.count + $0.wakes.count + $0.periphs.count
            }
        case "F": return one("check", checkRead) { $0.items.count }
        case "J":
            // 光报行数判不到这一页最要紧的那件事：常驻账在「读到的是缓存」「这台机器还没活读过」
            // 「活读被我们掐掉」三档里行数可以一模一样，只有那一格的原文不一样。
            // 所以把屏幕上实际印出来的那句原话报回去（与 H 页 traySrc 同一个写法：
            // 判据读的是界面画出来的字，不是在脚本里把核心的判定重算一遍）。
            var s = one("security", secRead) { $0.items.count }
            if case .value(let r) = secRead {
                s += " secLine=" + oneLine(r.line)
                s += " secBTM=" + oneLine(r.btmValue)
                if r.sigChecked > 0 || r.sigSkipped > 0 {
                    s += " secSig=" + oneLine("查了 \(r.sigChecked) 家，预算外用掉 \(r.sigSkipped) 家")
                }
            }
            return s
        case "H":
            // 两路各报各的：windows 那一路的条数与 tray 那一路的格数是两件事，
            // 合成一个数就会出"菜单栏那一路整个没取，页面照样绿"的那种洞。
            var s = one("windows", windowsRead) { $0.items.count }
                + " " + one("tray", trayRead) { $0.items.count }
            // 卡片标题那两个数与"能不能动手"那句是**界面自己算的**：
            // 光报行数判不到"数对了但话说反了"（manageable 那一对最容易反）。
            if case .value(let t) = trayRead {
                s += " traySrc=" + oneLine(t.cardTitle + " ‖ " + t.manageLine
                        + (t.items.isEmpty ? " ‖ " + t.emptyLine : ""))
                // 归属那一路塌了时，核心把原因放在 errors 里，卡片最后一行原样印它。
                // 这一条要单独报：光看 tray=22行 分不清"22 格全认得家"和
                // "22 格一家都不认得、旁边挂一句少了一处"—— 而那正是 ps 整路塌掉的形状。
                // errors 为空时不报这一条，判据按"没有这一条 = 没少东西"读。
                if !t.errors.isEmpty {
                    s += " trayErr=" + oneLine(t.errors.joined(separator: " ‖ "))
                }
            }
            return s
        default: return "这一页没有实采"
        }
    }
}

/// 状态格那扇窗口的矩形，落不落在任何一块屏里。
///
/// 这一条只当"几何来路"读数用，**不当可见性判据**。为什么：
/// 2026-09-29 本机实测，菜单栏右半边排满时，系统把新来的格子整个挪到屏幕左半边
/// 那些应用菜单的底下去（实测 x=234、x=272 两回），而按坐标截那一格 —— 那里只有菜单字，
/// 图标根本没画出来。所以"矩形在屏内"不等于看得见（H 组更早那条实测同形：x=0、259、297
/// 三格都在清单里，截图上一格都没画）。
/// 另一条试过的路也不可用：状态格那扇窗口的 occlusionState 读数是 8192，
/// 而**同一进程里真开出来、真画在屏上的主窗口**读的是 8194 —— 两边都不含 `.visible` 那一位，
/// 拿它判"格子画没画"会把画出来的也判成没画。
/// 结论：这台机器上没法可靠回答"我那格在不在"，所以界面不许据此说话，
/// 入口一律走"双击 .app 就把窗口开出来"这条不依赖菜单栏的路（见 revealAtLaunch）。
func barSlotReading(_ item: NSRect?, _ screens: [NSRect]) -> String {
    guard let f = item else { return "读不到" }
    guard !screens.isEmpty else { return "读不到" }
    guard f.width > 0, f.height > 0 else { return "屏外" }
    for s in screens where s.intersects(f) { return "屏内" }
    return "屏外"
}

final class Shell: NSObject, NSApplicationDelegate, NSPopoverDelegate, NSWindowDelegate {
    let model = Model()
    let nav = Nav()
    let ball = BallController()
    // 这一跑"要求停在哪一页"的留底：和实测的 page= 成对看，见 probeWindow。
    var probePage = "A"
    var item: NSStatusItem?
    let pop = NSPopover()
    var timer: Timer?
    var probeOut: String?
    /// --reopen-probe 收窗之后、外面的重开事件到达之前的读数。见 probeReopenStage。
    var reopenBefore = "未采"
    /// 只有"人把 app 点起来"那一路才在启动时开主窗口。验收探针带着自己的 flag 起来，
    /// 它要量的是球、面板、某一页的树，不是"双击有没有反应"—— 跟着开一档就等于
    /// 每跑一遍验收都在老板屏幕上摞一扇没人要的窗口（2026-09-30 他抓的正是这一句），
    /// 而且开窗会让 nav.selection 的 onChange 抢先去取那一页的实采，把探针自己那一趟挤成去重早退。
    var revealOnLaunch = true
    /// 验收探针不许顺手去藏真图标：那是替身核心也认不得的命令，而且会动到用户的菜单栏。
    var autoApplyTrayHidden = true
    /// 探针写完读数就自己退（脚本给的那点秒数只当上限用）。见 writeProbe。
    var probeWritesExit = false
    var win: NSWindow?

    func applicationDidFinishLaunching(_ note: Notification) {
        // 品牌 token 目前只有一套浅色值（Brand.C 全是实色，没有深色对应档）。
        // 不钉死的话系统切到深色：AppKit 的控件（分段选择、滚动条、菜单）变深，
        // 我们自己铺的面还是浅的，半深半浅看着像坏了一半。深色版等品牌出 token 再开。
        NSApp.appearance = NSAppearance(named: .aqua)
        let it = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        // 单色剪影 + isTemplate：深浅菜单栏由系统染色，产品不许自己挑一个色压上去。
        it.button?.image = Mark.barImage()
        it.button?.imageScaling = .scaleProportionallyDown
        it.button?.toolTip = Brand.productName
        it.button?.target = self
        it.button?.action = #selector(toggle)
        // 没有 Dock 图标的应用，主窗口得有一条从菜单栏进来的路；右键那颗就是。
        it.button?.sendAction(on: [.leftMouseUp, .rightMouseUp])
        item = it
        TrayCover.shared.statusButton = it.button
        // 收纳格：真隐藏第三方与没有官方开关的系统格（盖板只兜拖拽失败的尾巴）。
        // 探针那几档 autoApplyTrayHidden 已经是 false，这里同一道闸，绝不在验收里动真菜单栏。
        if autoApplyTrayHidden {
            TrayStash.shared.install()
        }

        pop.behavior = .transient
        pop.delegate = self
        // 高度不写死：写死就会在内容少的时候留一大块空白，看着像坏了一半。
        pop.contentViewController = NSHostingController(
            rootView: Panel(model: model,
                            onAction: { [weak self] a in self?.perform(a) },
                            onOpenWindow: { [weak self] in
                                // 柠檬同款：点了「打开管家」，弹窗顺手收掉，别盖在主窗口上。
                                self?.pop.performClose(nil)
                                self?.showMainWindow()
                            }))
        // 球：装卡 → 按用户上一回要的那一档开不开。开关只有一条路（setBall），
        // 菜单那颗和 G 页那颗都走它，免得两处各记一份状态、对不上时没人知道。
        ball.install(model: model,
                     onAction: { [weak self] a in self?.perform(a) },
                     onOpenWindow: { [weak self] in self?.showMainWindow() },
                     onBallChanged: { [weak self] in self?.syncBall() })
        if BallController.wanted { _ = ball.setWanted(true) }
        syncBall()
        model.refresh()
        // 双击 .app 起来那一下，屏上必须多出一个能点的东西。
        // 为什么不"先判菜单栏那一格在不在、不在才开窗"：那一格在不在今天判不准
        // （见 barSlotReading 上面那两条实测），而一旦判错，用户看到的就是
        // 「我点了，没反应」—— 2026-09-29 老板本机撞的正是这一句。
        // 开窗这条路不依赖任何几何读数，每台机器都成立；菜单栏那一格退成第二个入口。
        // 但这条路只认"人点的这一下"：验收探针自己带 flag，那一档不许开窗（理由见 revealOnLaunch）。
        if revealOnLaunch { showMainWindow() }
        TrayCover.shared.enabled = autoApplyTrayHidden
        TrayCover.shared.onReport = { [weak self] report in
            self?.model.trayRead = .value(report)
            TrayStash.shared.sync(items: report.items, axTrusted: report.axTrusted)
        }
        applyTrayHiddenIfNeeded()
        if autoApplyTrayHidden {
            model.refreshGroups(for: "H")
        }
    }

    func applicationDidBecomeActive(_ notification: Notification) {
        // 有的应用会把自己的图标挪回来，名单里记过的要再藏一遍。
        // 不弹授权窗：没放行时命令自己照实说，不在每次回到前台时烦人。
        applyTrayHiddenIfNeeded()
        if autoApplyTrayHidden { TrayCover.shared.refreshFromCore() }
    }

    private func applyTrayHiddenIfNeeded() {
        guard autoApplyTrayHidden else { return }
        model.applyTrayHidden()
    }

    /// 状态格实测在哪 —— 只作读数落进探针，不当判据用（判不准，见 barSlotReading）。
    func readBarSlot() -> String {
        barSlotReading(item?.button?.window?.frame, NSScreen.screens.map { $0.frame })
    }

    /// 双击一个已经在跑的 .app：LaunchServices 不再起新进程，只发一次「重开」。
    /// 不接的话默认实现什么都不做（LSUIElement 没有"主窗口"这个概念），
    /// 用户看到的就是「我点了，没反应」。这一条把重开落到唯一那扇门上。
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showMainWindow()
        return true
    }

    /// 球的三个读数一次同步：要的、实测在不在、让路让给了谁。
    func syncBall() {
        model.setBallState(wanted: BallController.wanted, shown: ball.isShown,
                           yielding: ball.yielding)
        model.setStatsNeeded(BallController.wanted || pop.isShown || (win?.isVisible ?? false))
    }

    /// 开/关球：按下去之后回读那颗窗口自己在不在，结果由球自己说（setWanted 的返回句）。
    @objc func toggleBall() { setBall(!BallController.wanted) }

    /// 开关球唯一的一条路：按下去 → 回读 → 结果写进 notice（G 页与菜单都走这里）。
    func setBall(_ on: Bool) {
        model.notice = ball.setWanted(on)
        syncBall()
    }

    /// 按钮的唯一出口：动作层跑完（在非主线程）再回主线程改界面。
    func perform(_ a: Action) {
        model.beginAction()
        runAction(a) { outcome in
            DispatchQueue.main.async { [weak self] in
                self?.model.endAction(outcome.text)
            }
        }
    }

    @objc func toggle() {
        guard let b = item?.button else { return }
        if NSApp.currentEvent?.type == .rightMouseUp {
            pop.close()
            NSMenu.popUpContextMenu(makeStatusMenu(), with: NSApp.currentEvent!, for: b)
            return
        }
        if pop.isShown {
            pop.close()
        } else {
            showPop()
        }
    }

    /// 弹窗展开的那一段只有一条路（toggle 与 --pop-probe 都走它）：
    /// 展开要挂的三件事（ticker/球/刷新）不许两处各记一份。
    private func showPop() {
        guard let b = item?.button else { return }
        pop.show(relativeTo: b.bounds, of: b, preferredEdge: .minY)
        NSApp.activate(ignoringOtherApps: true)
        startTicker(metrics: win?.isVisible ?? false)
        syncBall()
        model.refresh()
        // 冷启动盲区：流要 1~3 秒才有第一个点，先发一发单采把台面垫上。
        model.warmStats()
    }

    /// --pop-probe：替人点开弹窗的那一下。
    func probePop() {
        showPop()
    }

    /// 每次弹出现搭：那颗勾必须是**此刻**的实测，不许留一份建好就再没动过的菜单。
    private func makeStatusMenu() -> NSMenu {
        let m = NSMenu()
        let open = NSMenuItem(title: "打开主窗口", action: #selector(showMainWindow), keyEquivalent: "")
        open.target = self
        // 球也要有一条不打开主窗口就能开关的路：它的开关本来就该在手边。
        let b = NSMenuItem(title: "悬浮性能球", action: #selector(toggleBall), keyEquivalent: "")
        b.target = self
        b.state = BallController.wanted ? .on : .off
        let quit = NSMenuItem(title: "退出 \(Brand.productName)",
                              action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        quit.target = NSApp
        m.addItem(open)
        m.addItem(b)
        m.addItem(.separator())
        m.addItem(quit)
        return m
    }

    /// 主窗口只有一条命：关掉是收起来（见 windowShouldClose），再开还是原来那扇，
    /// 人停在哪个组、滚到哪儿都还在。
    @objc func showMainWindow() {
        let w: NSWindow
        if let e = win {
            w = e
        } else {
            w = NSWindow(
                contentRect: NSRect(x: 0, y: 0, width: Brand.M.winW, height: Brand.M.winH),
                styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
                backing: .buffered, defer: false)
            w.titlebarAppearsTransparent = true
            w.titleVisibility = .hidden
            w.isMovableByWindowBackground = true
            w.isReleasedWhenClosed = false
            w.contentMinSize = NSSize(width: Brand.M.winW, height: 480)
            w.delegate = self
            let host = NSHostingView(
                rootView: MainWindow(model: model, nav: nav,
                                     onAction: { [weak self] a in self?.perform(a) },
                                     onGroup: { [weak self] a in self?.model.runGroupAction(a) },
                                     onBackToMenuBar: { [weak self] in self?.closeMain() },
                                     onBall: { [weak self] on in self?.setBall(on) }))
            // 宿主视图一旦参与定尺寸，SwiftUI 的理想宽高会把窗口撑走（实测撑成 1055×916，
            // 起屏 1040×720 那条判据当场作废）。窗口尺寸只由这一层定。
            host.sizingOptions = []
            w.contentView = host
            w.setContentSize(NSSize(width: Brand.M.winW, height: Brand.M.winH))
            w.center()
            win = w
        }
        // 面板是 transient 的：无焦点激活下它会被系统关掉，这里只在真开着的时候收它。
        if pop.isShown { pop.close() }
        w.makeKeyAndOrderFront(nil)
        // 没有 Dock 图标：不 activate 的话这扇窗口会开在别人家窗口底下。
        NSApp.activate(ignoringOtherApps: true)
        startTicker(metrics: true)
        syncBall()
        model.refresh()
        model.refreshMetrics()
    }

    func closeMain() {
        guard let w = win else { return }
        w.orderOut(nil)
        if !pop.isShown { stopTicker() }
        syncBall()
    }

    /// 关窗＝收起来。守护进程、IOKit 断言、系统开关一颗都不动 ——
    /// 这条在 S1-b 是对 popover 判的，窗口开着的时候同样得成立。
    func windowShouldClose(_ sender: NSWindow) -> Bool {
        closeMain()
        return false
    }

    // 面板与窗口都没开着才停表：两边共用一条 ticker。
    private func startTicker(metrics: Bool) {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 3, repeats: true) { [weak self] _ in
            self?.model.refresh()
            self?.syncBall()
            if metrics { self?.model.refreshMetrics() }
        }
    }

    private func stopTicker() {
        timer?.invalidate()
        timer = nil
    }

    func popoverDidClose(_ note: Notification) {
        // 上一次操作的结果只在开着的那一回里有效：面板一关就清，
        // 下次打开不许拿旧提示冒充当前状态。
        model.notice = nil
        if win?.isVisible ?? false { startTicker(metrics: true) } else { stopTicker() }
        syncBall()
    }

    /// 验收用：状态格那扇窗口的几何读数（只作读数，不当判据，见 barSlotReading 上面那两条实测）
    /// + 启动那一下窗口开没开。
    func probeBar() {
        let w = win
        let f = item?.button?.window?.frame
        writeProbe("""
        bar_slot=\(readBarSlot())
        bar_frame=\(f.map { "x=\(Int($0.origin.x)) y=\(Int($0.origin.y)) w=\(Int($0.size.width)) h=\(Int($0.size.height))" } ?? "nil")
        bar_screens=\(NSScreen.screens.map { "x=\(Int($0.frame.origin.x)) y=\(Int($0.frame.origin.y)) w=\(Int($0.frame.width)) h=\(Int($0.frame.height))" }.joined(separator: " | "))
        bar_window=\((w?.isVisible ?? false) ? "visible" : "hidden")
        bar_notice=\(model.notice ?? "无")

        """)
    }

    /// 验收用：把「回菜单栏」那一步按下之后，等**外面**发一次重开事件，再回读窗口。
    /// 收窗与读数之间不许我们自己调 applicationShouldHandleReopen ——
    /// 自己调判的是"代码能跑通"，不是"双击 .app 有反应"，后者才是那句「打不开」。
    func probeReopenStage() {
        win?.orderOut(nil)
        reopenBefore = (win?.isVisible ?? false) ? "visible" : "hidden"
    }

    func probeReopenRead() {
        writeProbe("""
        reopen_before=\(reopenBefore)
        reopen_after=\((win?.isVisible ?? false) ? "visible" : "hidden")
        reopen_slot=\(readBarSlot())

        """)
    }

    /// 验收用：由代码把面板弹出来，量它自己的窗口，不依赖任何人去点。
    func probeShow() {
        guard let b = item?.button else { writeProbe("probe=no-button"); return }
        pop.behavior = .applicationDefined
        pop.show(relativeTo: b.bounds, of: b, preferredEdge: .minY)
        NSApp.activate(ignoringOtherApps: true)
        model.refresh { [weak self] in
            guard let w = self?.pop.contentViewController?.view.window else {
                self?.writeProbe("probe=no-window"); return
            }
            let f = w.frame
            let n = Self.countButtons(w.contentView)
            // 把核心的读数错误也落进探针文件：它平时只画在面板上（"核心读不出：…"），
            // 脚本 grep 不到的话那条判据就是死的。这里只落原始那句，判据按 error= 非空来断。
            self?.writeProbe("""
            probe=shown
            frame_x=\(f.origin.x)
            frame_y=\(f.origin.y)
            frame_w=\(f.size.width)
            frame_h=\(f.size.height)
            buttons=\(n)
            font_title=\(Brand.probeFont(Brand.familyTitle))
            font_text=\(Brand.probeFont(Brand.familyText))
            font_mono=\(Brand.probeFont(Brand.familyMono))
            error=\(self?.model.error ?? "")

            """)
        }
    }

    /// 面板上真有几颗可按的东西 —— 验收不靠人眼盯截图。
    static func countButtons(_ view: NSView?) -> Int {
        guard let view else { return 0 }
        var n = (view is NSButton) ? 1 : 0
        for sub in view.subviews { n += countButtons(sub) }
        return n
    }

    // === 主窗口探针 ===
    // 三条判据各自要三样东西：内容区的控件数（未做页必须 0）、左栏真渲染出几行、
    // 以及**从渲染出来的像素上采的色**。色按视图身份定位，不硬写窗口坐标。

    /// 界面刚开出来那一下视图树还是空的：SwiftUI 的视图要等窗口真上一次屏才生成
    /// （S1-b 量 popover 时同一尺寸隔一瞬就变了）。探针等它铺出来再采样。
    /// 等不到就在探针里印 views=0 —— 视图树是空的时候 buttons=0 是假绿，这条判据得先站着。
    private func afterRedraw(_ body: @escaping () -> Void) {
        func poll(_ tries: Int) {
            win?.displayIfNeeded()
            win?.contentView?.layoutSubtreeIfNeeded()
            if Self.countViews(win?.contentView) > 8 || tries <= 0 { body(); return }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) { poll(tries - 1) }
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { poll(10) }
    }

    /// 实采落进 model 之后，SwiftUI 还要走一轮才把这一页铺出来。
    /// 同步数树数到的是"上一轮那张脸"——本机实测：C 页 disk 已经带着 113 行到位，
    /// views 仍读 102（＝未做页那棵树），controls 读 1（＝"现在扫一次"那颗，早该换掉了）。
    /// 所以逼一轮 display/layout，再等树连续两次不再变才写读数。
    private func afterSettle(_ body: @escaping () -> Void) {
        var last = -1
        func poll(_ tries: Int) {
            win?.displayIfNeeded()
            win?.contentView?.layoutSubtreeIfNeeded()
            let n = Self.countViews(win?.contentView)
            if n == last || tries <= 0 { body(); return }
            last = n
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) { poll(tries - 1) }
        }
        DispatchQueue.main.async { poll(12) }
    }

    // === 球探针（走产品那条路：BallController + 展开卡）===
    /// 启动那一下球到底在不在：这一条**不**替用户点开，只回读。
    /// 判的是「默认关」那句承诺——装完软件进程起来了，屏上不该多出一颗球，
    /// 后台也不该已经在每秒烧一趟采样。
    func probeBallBoot() {
        let out = ball.probe() + "\n"
            + "ball_stream=\(StatStream.shared.probeLine)\n"
            + "ball_main_window=\(win?.isVisible ?? false ? 1 : 0)\n"
        writeProbe(out)
    }

    /// 球的整条产品路径：开一颗 → 点球展开 → 采卡面 → 再点球收起 →
    /// 点卡上的「收起」→ 点卡上的「主窗口」。
    /// 为什么不走 --ball-shell：那条只量壳的几何，卡与开关都不在那条路上，
    /// 拿它判"点一下有没有用"会永远读出"没反应"（本轮就是这么差点把功能判死）。
    func probeBall() {
        // 摆位档：探针先把"上次记下的位置"写成一条记录，再开球 —— 走的是产品自己那条恢复路径
        // （open → restoreOrigin → clamp），判到的是"球能停在哪儿"这件事本身。
        // 探针自己算一遍坐标就等于给这句断言开了第二副本：clamp 坏了我也照样摆得对。
        // 没给这一档时把记录清掉：探针跑的那几档共用同一个域，上一档摆的位置不许漏给下一档。
        let park = ProcessInfo.processInfo.environment["STEWARD_BALL_PARK"] ?? ""
        if let scr = NSScreen.main {
            let num = (scr.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value ?? 0
            // 记的是**越界**的位置（比屏底还低）：摆位对不对，全看恢复那一步钳不钳。
            // 只摆屏底那一侧：屏顶那一侧系统自己会把面板按回可视区（实测请求 1065 落在 1025），
            // 把我们的上界改坏了也量不出来；屏底这一侧系统不管，Dock 压住的那条带子里球真看不见。
            // 存的是相对屏幕原点的偏移（save 就是这个格式），所以这里一律用宽高，不碰 frame 的原点。
            switch park {
            case "bottom":
                UserDefaults.standard.set(
                    "\(num),\(Int(scr.frame.width - Brand.M.ballDiameter - 40)),-200",
                    forKey: BallShell.frameKey)
            default:
                // 没给这一档时把记录清掉：几档跑的是同一个域，上一档摆的位置不许漏给下一档。
                UserDefaults.standard.removeObject(forKey: BallShell.frameKey)
            }
        }
        if !ball.isShown { setBall(true) }
        ball.tick()
        // 开关那句回读的话是要给人看见的（G 页与菜单都靠它），探针把它连同按下去之前的
        // 那一档一起印出来：只印"球已开（实测在屏）"判不到"意图与实测不一致时不许说开好了"。
        var out = "ball_on_notice=\(model.notice ?? "无")\n" + ball.probe() + "\n"
        guard let p0 = ball.shell.panel else {
            writeProbe(out + "ball_panel=none\n"); return
        }
        out += "ball_panel_w=\(Int(p0.frame.width.rounded()))\n"
            + "ball_panel_h=\(Int(p0.frame.height.rounded()))\n"
        // 球停在哪儿是不许动的基准：每一拍都拿它比，动了就是缺陷。
        let before = ball.shell.ballOrigin()
        // 屏幕这一块和基准点也印出来：shift 只说"挪了几个点"，光凭那个数分不开
        // "贴边钳位造成的"和"面板尺寸没还原造成的"（本轮 -36 与 -144 就是这么混在一起的）。
        // 两个盒子都印：判"卡摊在看不见的带子里没有"要拿可视区比，而可视区只能问系统，
        // 判据自己算不出来（菜单栏多高、Dock 在哪一边，各台机器都不一样）。
        let scr = ball.shell.panel?.screen ?? NSScreen.main
        let scrBox = scr.map { f in
            String(format: "%.0f,%.0f,%.0f,%.0f|%.0f,%.0f,%.0f,%.0f",
                   f.frame.minX, f.frame.minY, f.frame.width, f.frame.height,
                   f.visibleFrame.minX, f.visibleFrame.minY,
                   f.visibleFrame.width, f.visibleFrame.height)
        } ?? "none"
        out += "ball_screen=\(scrBox)\n"
            + "ball_park=\(park.isEmpty ? "默认" : park)\n"
            + String(format: "ball_origin_before=%.0f,%.0f\n", before.x, before.y)
        // 控制器与壳都是活到进程结束的对象：局部常量和 self 指向同一块，
        // 但闭包里写 self 才 compiles（这里只是嫌满屏 self 挡读）。
        let sh = ball.shell

        // 动作与读数各写成常量闭包：探针那一串步骤是逃逸闭包，
        // 里面每引一个本地函数都得写 self.，满屏 self 反而挡读。
        let clickBall: () -> Void = {
            guard let p = sh.panel else { return }
            Self.click(p, at: sh.ballCenter())
        }
        /// 按身份拿到那块按钮自己那块矩形，再送一次**真鼠标**点击（按下 + 抬起）。
        /// 身份只有真 AppKit 视图带得起来：SwiftUI 的标识落不到 NSView、无障碍树在这块面板里是空的
        /// （实测 elements=0），所以卡上那三颗是 CardTap。找不到＝红的，不许拿猜的坐标点一下交差。
        let clickCard: (String) -> Bool = { id in
            guard let p = sh.panel, let v = Self.find(sh.container, id: id) else { return false }
            let r = v.convert(v.bounds, to: nil)
            Self.click(p, at: NSPoint(x: r.midX, y: r.midY))
            return true
        }
        let isExpanded: () -> Bool = { sh.expanded }
        /// 面板与球视图各自的 frame，探针里每一拍都印一份：
        /// shift 只有配上这两个才分得清是"面板被系统按住了"还是"球在面板里的偏移算错了"。
        let frames: () -> String = {
            guard let p = sh.panel else { return "none" }
            return String(format: "panel=%.0f,%.0f,%.0fx%.0f view=%.0f,%.0f",
                          p.frame.origin.x, p.frame.origin.y, p.frame.width, p.frame.height,
                          sh.view.frame.origin.x, sh.view.frame.origin.y)
        }
        /// 球有没有被这一下碰走：卡开合只许面板变尺寸，球留在原地。
        /// 报的是**位移量**（"dx,dy"），不是 0/1：一旦读到"动了"，0/1 只知道动了、
        /// 不知道挪了几个点，是贴边钳位还是整颗弹走，分不开（本轮三条 moved 读数全为 1，
        /// 光看那个 1 就只能猜）。判据按"两轴都 < 1 点"收。
        let ballShift: () -> String = {
            let o = sh.ballOrigin()
            return String(format: "%.1f,%.1f", o.x - before.x, o.y - before.y)
        }

        // 一拍一动作、下一拍读结果：SwiftUI 的开合要过一趟 runloop 才落到面板尺寸上。
        var steps: [() -> Void] = []
        steps.append { clickBall() }
        steps.append {
            guard let p = sh.panel else { return }
            out += "ball_click_expanded=\(isExpanded() ? 1 : 0)\n"
                + "ball_click_shift=\(ballShift())\n"
                + "ball_panel_opened_w=\(Int(p.frame.width.rounded()))\n"
                + "ball_frame_expanded=\(frames())\n"
                + "ball_became_key=\(p.isKeyWindow ? 1 : 0)\n"
            // 卡面到底铺没铺上：按身份找到那块真 NSView，采它自己的像素，不看代码。
            let root = sh.container
            let cardReading: String
            if let v = Self.find(root, id: "ballCard"), let want = Self.colorSpec()["ballCard"] {
                cardReading = Self.spotReading(v, fx: 0.5, fy: 0.9, spec: want)
            } else if Self.find(root, id: "ballCard") == nil {
                cardReading = "missing"
            } else {
                cardReading = "无规格"      // 规格没传这一支：判据得是红的，不许拿 Brand 里的值补上
            }
            out += "ball_card_views=\(Self.countViews(sh.cardHost))\n"
                + "ball_card_buttons=\(Self.countButtons(sh.cardHost))\n"
                + "ball_card_colors=\(cardReading)\n"
                + "ball_stream_at_card=\(StatStream.shared.probeLine)\n"
                // 两条通道分开数：rows 是渲染树里真摆出来的那几行（每行一颗 ball-proc），
                // lines/caption 是核心那份到的地方——只有前者能证明"人看见了这一列"。
                + "ball_proc_rows=\(Self.countIdsExact(root, id: "ball-proc"))\n"
                + "ball_proc_caption=\(ballProcCaption(self.model.statsRead))\n"
                + "ball_proc_lines=\(ballProcLines(self.model.statsRead, limit: 3).joined(separator: " | "))\n"
            if let path = ProcessInfo.processInfo.environment["STEWARD_SHOT_OUT"] {
                Self.writeShot(root, to: path)
            }
        }
        steps.append { clickBall() }
        steps.append {
            out += "ball_second_click_collapsed=\(isExpanded() ? 0 : 1)\n"
                + "ball_back_shift=\(ballShift())\n"
                // 收回量的是面板宽度回不回 80：卡上的行在收起后仍留在渲染树里
                // （cardHost.isHidden=true，见 Ball.swift 的 setExpanded），按身份数视图数不到"看不看得见"，
                // 拿它判"内容撤没撤"会把隐藏的树读成缺陷。
                + "ball_panel_collapsed_w=\(Int((self.ball.shell.panel?.frame.width ?? 0).rounded()))\n"
                + "ball_frame_collapsed=\(frames())\n"
        }
        steps.append { clickBall() }
        steps.append { out += "ball_reexpanded=\(isExpanded() ? 1 : 0)\n" }
        steps.append { out += "ball_collapse_clicked=\(clickCard("ballCollapse") ? 1 : 0)\n" }
        steps.append {
            out += "ball_collapse_worked=\(isExpanded() ? 0 : 1)\n"
                + "ball_collapse_ball_shift=\(ballShift())\n"
        }
        steps.append { clickBall() }
        steps.append { out += "ball_main_clicked=\(clickCard("ballMain") ? 1 : 0)\n" }
        steps.append {
            out += "ball_main_opened_window=\(self.win?.isVisible ?? false ? 1 : 0)\n"
                + "ball_yield_after=\(self.ball.yielding ?? "none")\n"
                + "ball_stream=\(StatStream.shared.probeLine)\n"
            if self.win?.isVisible ?? false { self.closeMain() }   // 探针不留一个开着的窗口
        }
        // 最后关一次开关：球撤了、实采那路子进程也该跟着收。
        // 这一档不判就等于没说：默认关的产品，如果关掉还在后台每秒烧一次采样，用户看不见。
        // 走 Shell.setBall 这一条路（产品上那颗开关也走它）：直接叫 ball.setWanted 会漏掉
        // syncBall 里那次"观众没了就放流"，关完还剩一个 consumers=1 proc=1 的采集器在烧 ——
        // 上一轮这条探针正是这么读到的，那不是产品行为，是探针抄近路造出来的。
        steps.append { self.setBall(false) }
        steps.append {
            out += "ball_off_wanted=\(BallController.wanted ? 1 : 0)\n"
                + "ball_off_notice=\(self.model.notice ?? "无")\n"
                + "ball_off_open=\(self.ball.shell.isOpen ? 1 : 0)\n"
                + "ball_off_visible=\(self.ball.isShown ? 1 : 0)\n"
                + "ball_stream_off=\(StatStream.shared.probeLine)\n"
            self.writeProbe(out)
            NSApp.terminate(nil)
        }
        // 先等实采回来一个点再动手：卡上的三行要吃数，第一拍就展开只会拍到一排"读不到"
        // （上一轮那排"读不到"就是这么被当成缺陷的）。等点在别的线程 —— 主线程一堵，
        // 流自己的回调也堵死了。等不到也照跑：探针会印 last=none，那是核心的事，不是没测。
        DispatchQueue.global(qos: .userInitiated).async {
            _ = StatStream.shared.waitFirst(secs: 8)
            DispatchQueue.main.async { Self.runSteps(steps) }
        }
    }

    /// 一排放动作为、下一排放读数：动作要过一趟 runloop 才看得见结果，嵌套 asyncAfter 五层读不懂。
    private static func runSteps(_ steps: [() -> Void]) {
        func go(_ i: Int) {
            guard i < steps.count else { return }
            steps[i]()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.45) { go(i + 1) }
        }
        go(0)
    }

    /// 往一个窗口送一次真鼠标点击（按下 + 抬起），位置用**窗口坐标**。
    /// 每次现算现传：球展开后面板变了尺寸，复用旧点会点到别的东西上。
    static func click(_ w: NSWindow, at pt: NSPoint) {
        for t in [NSEvent.EventType.leftMouseDown, .leftMouseUp] {
            if let e = NSEvent.mouseEvent(with: t, location: pt, modifierFlags: [], timestamp: 0,
                                          windowNumber: w.windowNumber, context: nil,
                                          eventNumber: 0, clickCount: 1, pressure: 1) {
                w.sendEvent(e)
            }
        }
    }

    /// 停在哪个组是**开壳之前**定的（无焦点激活下运行时点按钮不重绘），所以逐组判据逐页开关壳。
    func probeWindow(page: String?) {
        if let p = page, let g = navGroups.first(where: { $0.code == p }), g.done { nav.selection = p }
        // "要求停在哪"和"实测停在哪"分开印：两者不一致＝界面自己的导航没到位（产品缺陷）；
        // 两者一致却和脚本点的不一样＝有别的东西在这个探针跑的时候动了这个窗口（本轮 page=B 读成 G 就这么来过一次）。
        probePage = nav.selection
        showMainWindow()
        // 摆到屏幕左上角：验收脚本按探针给的 shot= 截这一块，截到的就是这个窗口，
        // 不必在满桌面的截图里找它（也避免"看着像界面没铺满"其实是截歪了）。
        if let w = win, let sf = NSScreen.main?.frame {
            w.setFrameTopLeftPoint(NSPoint(x: 0, y: sf.maxY))
        }
        // 两件事都得等：视图树等窗口上屏，台面那一格等实采回来。
        afterRedraw { [weak self] in
            guard let self else { return }
            let page = self.nav.selection
            self.model.refresh {
                self.model.refreshMetrics {
                    // B/C/D/E/F/H/I/J 那几页的实采只在停在那一页时取（disk 要走 du 扫盘、apps 要开 150 个 bundle、
                    // hw 要问 system_profiler 七类）。
                    // 探针必须走同一条路：不然拍到的是"还没取"那一格，判不出页面本身对不对。
                    // 这一串名单要跟着页面长：H 组进来的这一轮就差点漏在这儿——漏了的页
                    // 拍到的是空态那张卡（实测 views=98、reads=…=没取），看着像页面坏了。
                    // J 组这一轮是真漏了并被抓到（2026-09-29 §7i 第一跑六档全红：
                    // reads=security=没取，argv 留底里一条 security --json 都没有）——
                    // 加一页就同时补这一串名单，别指望下一个人想起来。
                    if ["B", "C", "D", "E", "F", "H", "I", "J"].contains(page) {
                        // 取回来还要等界面铺出来才数树：理由写在 afterSettle 的注释里。
                        self.model.refreshGroups(for: page) { self.afterSettle { self.writeWindowProbe() } }
                    } else {
                        // 没实采的页也走同一条：两向判据读的是同一个"铺稳了的树"，
                        // 否则"未做页 102"和"做了的页 102"就没法比了。
                        self.afterSettle { self.writeWindowProbe() }
                    }
                }
            }
        }
    }

    private func writeWindowProbe() {
        guard let w = win, let root = w.contentView else { writeProbe("window=no-window\n"); return }
        // 窗口自己拍自己：桌面截图要靠 shot= 那块区域去截，截到的是"当时屏幕上那块区域里的任何东西"
        // —— 别的窗口压过来、缩放档不一样，读数和图就对不上（本轮就这么绕了一圈）。
        if let path = ProcessInfo.processInfo.environment["STEWARD_SHOT_OUT"] {
            Self.writeShot(root, to: path)
        }
        let f = w.frame
        let cells = model.surface ?? []
        var lines = [
            "window=shown",
            // 空树时下面每个数都会"看着对"，所以视图树本身也得是个读数。
            "views=\(Self.countViews(root))",
            "frame_w=\(Int(f.size.width.rounded()))",
            "frame_h=\(Int(f.size.height.rounded()))",
            // 左栏真渲染出几行（按 nav-<组号> 的身份数，不是数数组）。
            "nav_items=\(Self.countIds(root, prefix: "nav-"))",
            "nav_done=\(navGroups.filter { $0.done }.count)",
            "page=\(nav.selection)",
            "page_wanted=\(probePage)",
            "surface_lines=\(cells.count)",
            // 这一页的实采落在哪一格：没取 / 读不到（原话）/ 拿到（几行）。
            // 为什么"状态本身"必须是个读数：光看 views 分不出「disk 那趟扫砸了」和
            // 「扫完了本来就这几行」——本机实测 C 页两种情况都读 102 个视图，结论完全两样。
            "reads=\(model.groupReads(page: nav.selection))",
        ]
        for (i, c) in cells.enumerated() { lines.append("surface_\(i)=\(c)") }
        lines += [
            // 未做页要两通道都读 0。左栏那十行与"回菜单栏"都按 plain 样式摆，实测不落成 NSButton，
            // 所以整窗数的就是当前页的控件数。
            "buttons=\(Self.countButtons(root))",
            // buttons 数不到 SwiftUI 的 Button（实测整窗 0 个），controls 又数不到原生的那颗开关
            // （G 页那颗 Toggle 实测 buttons=1 controls=0）。两通道各瞎一半，判"有没有控件"必须两个都看。
            "controls=\(Self.countIds(root, prefix: "ctl-"))",
            // C 页单独数一颗：这一页有两种都算正常的形状（有上一趟的实测 / 这台机器还没扫过），
            // 差别就在"有没有那一张带勾选框与回收按钮的表"。views 分不出（实测两种都 100 上下），
            // reads 只说核心的答到没到，都不等于人看见的是哪一张卡。
            "ctl_c=\(Self.countIds(root, prefix: "ctl-c-"))",
            // J 页那颗「重新读苹果那本账」单独数一颗：这一页最要紧的一条是
            // 「进页绝不现问苹果（那要人在屏幕上点一次授权），活读只跟这颗按钮走」，
            // 而这颗在整页 controls 里混得下去 —— 少画它，页面照样报「15 行」。
            // 前缀只圈这一颗：ctl-j-scan / ctl-j-rescan 那几颗是便宜那一路的，别把它们算进来
            // 变成「有按钮就行」，那就判不到"有出路的那颗在不在"。
            "ctl_j=\(Self.countIds(root, prefix: "ctl-j-btm-"))",
            // J 页这一页的全部控件：空报告那一档上没有那颗「重新读苹果那本账」（整页没数据，
            // 那颗按下去也读不出东西），但它必须还剩一条出路（再试一次）。
            // 光看 ctl_j 会把"这一档该有几颗"和"这一档一颗都没有＝死路"混成一件事。
            "ctl_jall=\(Self.countIds(root, prefix: "ctl-j-"))",
            // 屏幕上真铺出来几行结论：数的是每行那颗状态点（chip- 身份的真 NSView）。
            // 为什么要有这一行：reads= 取的是 model 里那份数据，它只证明"核心的答到界面了"，
            // 不证明"人看见了"——数据到了却没铺进树，reads 照样报 7 行。
            // 走过的另一条路在这里记一笔，免得下一个人再走：沿渲染树收 accessibility 文本
            // （subviews 的 label/value/title 加宿主视图 vended 的 children）本机实测 axn=0、
            // 一个字都收不到 —— 这一版 SwiftUI 在没有辅助客户端时不铺那棵树。
            "chips=\(Self.countIds(root, prefix: "chip-"))",
            // H 页菜单栏那一张单独数两颗：格子行每铺一扇落一颗 tray-cell- 身份的真 NSView，
            // 「一格都没读到」那一句前面落一颗 tray-none。
            // 为什么不能只看 reads：tray=22行 只证明核心那 22 格进了模型，不证明屏幕上摆了几格 ——
            // 默认只铺前 8 格正是这一张卡的规矩（"不常用的不占默认版面"），
            // 而 8 与 22 的差别、以及那一句空表话摆没摆上树，都没有别的通道量得到
            // （views 会被同一页别的卡淹掉，本机实测两种形状差 74 个视图，全是行给的）。
            "trayCells=\(Self.countIds(root, prefix: "tray-cell-"))",
            "trayNone=\(Self.countIdsExact(root, id: "tray-none"))",
            // 「少了一处」那几行也数一颗：trayErr= 报的是模型里那份原话，它只证明核心把原因送到了，
            // 不证明屏幕上真有那一行 —— 归属整路塌掉时最坏的错法就是把这句吞了、只留一个图标数。
            "trayErrs=\(Self.countIdsExact(root, id: "tray-err"))",
            // J 页那两句同理：secErr= / secSig= 报的是模型里那份原话，只证明核心送到了；
            // 这两颗数的是渲染树里真摆出来的那一行（人看得见）。空表那一档屏幕上换成
            // 「这一路没读到」那张卡，errors 照样逐行上树 —— 没有这一颗就分不出哪张卡。
            // 这三颗一律 countIdsExact：上一版用前缀计数，反证里把 id 改名成 sec-err-off
            // 时屏幕上那行其实已经没人认得了，计数却照旧，判据整轮 ✕=0（2026-09-29 实测）。
            "secErrs=\(Self.countIdsExact(root, id: "sec-err"))",
            "secSigOn=\(Self.countIdsExact(root, id: "sec-sig"))",
            // 带身份的视图数：SwiftUI 的 .accessibilityIdentifier 落不到 NSView 上（实测 0 个），
            // 所以身份只由 SolidPad 那几块真 NSView 带。这个数是采色判据的死活。
            "ids=\(Self.countNamed(root))",
            "fontTitle=\(Brand.probeFont(Brand.familyTitle))",
            "fontMono=\(Brand.probeFont(Brand.familyMono))",
            "colors=\(Self.sampleColors(root, spec: Self.colorSpec()))",
            "stateDots=\(Self.stateDotReadings(root, spec: Self.colorSpec()))",
            // 每块面自己的位置与宽高（换算到窗口内容坐标）。截图上"台面被右边切掉"这类
            // 只能量出来：靠眼睛判断"是不是超宽了"会把 padding 也算成 bug。
            "frames=\(Self.spotFrames(root))",
            // 宿主视图自己的宽高：frames 加起来超过它＝SwiftUI 铺得比窗口宽（溢出），
            // 相等＝布局是被这块尺寸约束住的。分不清这两件事就只能猜。
            "content=\(Int(root.bounds.width.rounded()))x\(Int(root.bounds.height.rounded()))",
            // 截图用的那块（左上原点、点单位）：脚本照它截，截到的就是这个窗口。
            "shot=\(Self.shotRegion(w))",
            "error=\(model.error ?? "")",
        ]
        writeProbe(lines.joined(separator: "\n") + "\n")
    }

    /// 品牌规格：名字=sRGB 十六进制，脚本传进来的。缺哪一支就明说"无规格"，不许拿代码里的值补上。
    static func colorSpec() -> [String: UInt32] {
        var out: [String: UInt32] = [:]
        for pair in (ProcessInfo.processInfo.environment["STEWARD_COLOR_SPEC"] ?? "").split(separator: ",") {
            let kv = pair.split(separator: "=", maxSplits: 1).map(String.init)
            guard kv.count == 2, let v = UInt32(kv[1], radix: 16) else { continue }
            out[kv[0]] = v
        }
        return out
    }

    static func find(_ view: NSView?, id: String) -> NSView? {
        guard let view else { return nil }
        if view.accessibilityIdentifier() == id { return view }
        for sub in view.subviews { if let f = find(sub, id: id) { return f } }
        return nil
    }

    static func countIds(_ view: NSView, prefix: String) -> Int {
        var n = view.accessibilityIdentifier().hasPrefix(prefix) ? 1 : 0
        for sub in view.subviews { n += countIds(sub, prefix: prefix) }
        return n
    }

    /// 逐字相等的计数，给「id 是一个字面量」的那几颗读数用（trayNone / trayErrs /
    /// secErrs / secSigOn）。前缀计数对改名是瞎的 —— 2026-09-29 §7i 反证里把
    /// `id: "sec-err"` 改成 `"sec-err-off"`（屏幕上那行从此不再被任何身份认得），
    /// 判据整轮 ✕=0 全绿逃检，sec-sig 同一支也一样。带序号的通道
    /// （nav-<码>、chip-<id>、ctl-j-btm-<n>）本来就该用前缀那版。
    static func countIdsExact(_ view: NSView, id: String) -> Int {
        var n = view.accessibilityIdentifier() == id ? 1 : 0
        for sub in view.subviews { n += countIdsExact(sub, id: id) }
        return n
    }

    /// 带 accessibility 身份的视图数。`.accessibilityIdentifier()` 在 SwiftUI 那一侧写，
    /// 到底有没有落到 NSView 上，只有这个数说得清 —— 它是 0 的话，按身份找控件的那几条判据全是死的。
    static func countNamed(_ view: NSView?) -> Int {
        guard let view else { return 0 }
        var n = view.accessibilityIdentifier().isEmpty ? 0 : 1
        for sub in view.subviews { n += countNamed(sub) }
        return n
    }

    /// 视图树有没有铺出来：空树时"未做页零控件"会假绿，所以这条得单独是个读数。
    static func countViews(_ view: NSView?) -> Int {
        guard let view else { return 0 }
        return 1 + view.subviews.reduce(0) { $0 + countViews($1) }
    }

    /// 名字,视图身份,横向位置,纵向位置（都是视图自身比例的 0...1，纵向从**下**往上）。
    /// 每处都挑在 padding 带上：压在字上的像素量出来是字的颜色，量不出品牌色。
    static let colorSpots: [(name: String, id: String, fx: CGFloat, fy: CGFloat)] = [
        ("deck", "deck", 0.5, 0.5), ("sidebar", "sidebar", 0.5, 0.5),
        ("mainAction", "mainAction", 0.5, 0.5), ("card", "card", 0.5, 0.5),
    ]

    /// 截图用的那块：左上原点、点单位，"x,y,w,h"。
    /// 探针把窗口摆到左上角，但 AppKit 会按菜单栏约束它的位置 —— 所以报的是**摆完之后实测**的那块。
    static func shotRegion(_ w: NSWindow) -> String {
        let screenH = (w.screen ?? NSScreen.main)?.frame.height ?? w.frame.maxY
        let f = w.frame
        return "\(Int(f.minX.rounded())),\(Int((screenH - f.maxY).rounded())),"
            + "\(Int(f.width.rounded())),\(Int(f.height.rounded()))"
    }

    /// 窗口自己拍自己，落 PNG。判"丑不丑"得看图，但图必须和 frames/colors 是同一时刻的同一块面。
    static func writeShot(_ root: NSView, to path: String) {
        let r = root.bounds
        guard r.width > 2, r.height > 2,
              let rep = root.bitmapImageRepForCachingDisplay(in: r) else { return }
        root.cacheDisplay(in: r, to: rep)
        guard let data = rep.representation(using: .png, properties: [:]) else { return }
        try? data.write(to: URL(fileURLWithPath: path))
    }

    /// 每块铺面自己的位置与宽高（窗口内容坐标，y 从下往上）。
    /// 截图上"台面被右边切掉"这类只能量出来：靠眼睛判超宽，会把 padding 也当成 bug。
    static func spotFrames(_ root: NSView) -> String {
        colorSpots.map { s in
            guard let v = find(root, id: s.id) else { return "\(s.name)=missing" }
            let f = v.convert(v.bounds, to: nil)
            return "\(s.name)=\(Int(f.minX.rounded())),\(Int(f.minY.rounded()))x\(Int(f.width.rounded()))x\(Int(f.height.rounded()))"
        }.joined(separator: ",")
    }

    /// 状态点采色：把视图树上所有 `state-*` 找出来，逐个采中心像素。
    /// 判据两条：实测要等于品牌规格，且**不许等于曦金**（手册：曦金禁作状态色）。
    /// 一条都不许静默：一个点都没找到要印 "none" —— 界面把灯撤了，脚本得看出来是"没有点"，
    /// 而不是把空读数当成"都对了"。
    static func stateDotReadings(_ root: NSView, spec: [String: UInt32]) -> String {
        var ids: [String] = []
        collectStateIds(root, into: &ids)
        guard !ids.isEmpty else { return "none" }
        return ids.sorted().map { id in
            guard let raw = spec[id] else { return "\(id)=无规格" }
            guard let v = find(root, id: id) else { return "\(id)=missing" }
            return "\(id)=\(spotReading(v, fx: 0.5, fy: 0.5, spec: raw))"
        }.joined(separator: ",")
    }

    private static func collectStateIds(_ view: NSView, into out: inout [String]) {
        let id = view.accessibilityIdentifier()
        if id.hasPrefix("state-") { out.append(id) }
        for sub in view.subviews { collectStateIds(sub, into: &out) }
    }

    /// 一处采色 = 两个读数：这块面**实测**的像素，与按同一把尺子品牌规格**应当**的像素。
    /// 期望值不许从 Brand.swift 取：那等于让被验的东西自己出题 —— 把台面改成纯黑也照样绿。
    /// 规格由脚本经 STEWARD_COLOR_SPEC 传进来（"deck=14233C,card=FFFFFF,..."，sRGB 十六进制）。
    static func sampleColors(_ root: NSView, spec: [String: UInt32]) -> String {
        colorSpots.map { spot in
            guard let raw = spec[spot.name] else { return "\(spot.name)=无规格" }
            guard let v = find(root, id: spot.id) else { return "\(spot.name)=missing" }
            return "\(spot.name)=\(spotReading(v, fx: spot.fx, fy: spot.fy, spec: raw))"
        }.joined(separator: ",")
    }

    /// 返回 "<实测>/<规格换算到同一空间>"，两位一色，脚本按通道差判。
    static func spotReading(_ v: NSView, fx: CGFloat, fy: CGFloat, spec: UInt32) -> String {
        let r = v.bounds
        guard r.width > 2, r.height > 2, r.width.isFinite, r.height.isFinite,
              let rep = v.bitmapImageRepForCachingDisplay(in: r),
              rep.bitsPerPixel == 32, rep.bytesPerRow >= rep.pixelsWide * 4,
              let data = rep.bitmapData else { return "unavailable" }
        v.cacheDisplay(in: r, to: rep)
        // 位图按像素给、视图按点给：视网膜屏上差 2 倍，按像素算才不会采到隔壁。
        let px = max(0, min(rep.pixelsWide - 1, Int(CGFloat(rep.pixelsWide) * fx)))
        // cacheDisplay 出的位图是左上原点，AppKit 视图坐标是左下原点。
        let py = max(0, min(rep.pixelsHigh - 1, Int(CGFloat(rep.pixelsHigh) * (1 - fy))))
        let i = py * rep.bytesPerRow + px * 4
        // 直读 buffer 字节，不走 colorAt(...).usingColorSpace(.sRGB)：那条路在这台机器上
        // 把 Color LCD 的变换套了两遍 —— 台面读成 1E304B，屏幕上明明是 17233C。
        let got = String(format: "%02X%02X%02X", data[i], data[i + 1], data[i + 2])
        // 规格换算到 buffer 自己的空间：两边同一把尺子，差多少才是真差多少。
        guard let want = NSColor(hex: spec).usingColorSpace(rep.colorSpace) else { return "\(got)/无换算" }
        let exp = String(format: "%02X%02X%02X",
                         Int((want.redComponent * 255).rounded()),
                         Int((want.greenComponent * 255).rounded()),
                         Int((want.blueComponent * 255).rounded()))
        return "\(got)/\(exp)"
    }

    private func writeProbe(_ text: String) {
        let path = probeOut ?? (ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"] ?? "/tmp/steward-render-probe.txt")
        try? text.write(toFile: path, atomically: true, encoding: .utf8)
        // 写完就走：脚本给窗口留的那点秒数是"最迟多久必须出读数"的上限，不是等够才收工。
        // C 页一路 du 要 63 秒，十页都空等到上限的话，光这一节就要小二十分钟。
        if probeWritesExit {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.2) { NSApp.terminate(nil) }
        }
    }
}

/// 这台机器可能正在被人用。屏上探针必须真开一扇窗才有像素可采、才有树可数，
/// 而"一扇接一扇地开"＝把老板的桌面当试验台（2026-09-30 他抓的原话：「怎么又来回闪上了，
/// 影响我使用电脑了」）。所以开屏这个动作要一道明闸，而且闸必须在二进制里：
/// 放在脚本里，换一条来路（手工跑、下一份脚本、`open`）就绕过去了。
///
/// 拒开的时候不许静默退：探针文件照样写，里面带 `error=`，判据读到的就是
/// 「这一页报着错：error=STEWARD_ALLOW_SCREEN 没开」—— 那句自家的"没跑"通道，
/// 比"文件是空的（跑满了秒数）"这种会把人引向误判的话准。
func refuseScreenUnlessAllowed(_ flag: String) {
    if ProcessInfo.processInfo.environment["STEWARD_ALLOW_SCREEN"] == "1" { return }
    let why = "STEWARD_ALLOW_SCREEN 没开：这台机器可能正在被人用，屏上探针不放行（这一节是没跑，不是过了，也不是回归）"
    let path = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"]
    if let p = path {
        try? "window=refused\nmode=\(flag)\nerror=\(why)\n"
            .write(toFile: p, atomically: true, encoding: .utf8)
    }
    FileHandle.standardError.write("steward-ui \(flag)：\(why)\n".data(using: .utf8)!)
    exit(3)
}

func runShell(probeSeconds: Double?, windowProbe: (secs: Double, page: String?)? = nil,
              ballProbe: Double? = nil, ballBoot: Double? = nil,
              barProbe: Double? = nil, reopenProbe: Double? = nil,
              popProbe: Double? = nil) -> Never {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    // 能力契约先暖到（读一趟核心，毫秒级）：侧栏档位闸在第一帧就要用，
    // 不许拖到渲染树里触发（懒加载 static let 在 SwiftUI 首渲染里死锁，2026-11-26 实测）。
    CapsStore.warmup()
    let shell = Shell()
    shell.probeOut = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"]
    app.delegate = shell
    if windowProbe != nil || probeSeconds != nil || ballBoot != nil || barProbe != nil
        || reopenProbe != nil || ballProbe != nil || popProbe != nil {
        shell.autoApplyTrayHidden = false
        TrayCover.shared.enabled = false
    }
    if let wp = windowProbe {
        shell.probeWritesExit = true
        shell.revealOnLaunch = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeWindow(page: wp.page) }
        DispatchQueue.main.asyncAfter(deadline: .now() + wp.secs) { NSApp.terminate(nil) }
    } else if let s = popProbe {
        shell.revealOnLaunch = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { shell.probePop() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    } else if let s = probeSeconds {
        shell.revealOnLaunch = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeShow() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    } else if let s = ballBoot {
        // 只回读，不替用户点开：这一条判的是"默认关"那句承诺。
        shell.probeWritesExit = true
        shell.revealOnLaunch = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeBallBoot() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    } else if let s = barProbe {
        shell.probeWritesExit = true
        // 1.2 秒＝等过 +0.8 那一档恢复，再量几何与"门开没开"。
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { shell.probeBar() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    } else if let s = reopenProbe {
        shell.probeWritesExit = true
        // +0.8 收窗（模拟人点「回菜单栏」），脚本在这之后从外面发一次重开事件，
        // 到 +s 才回读 —— 中间这一大段全是"等事件"，我们一行代码都不替系统做。
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.8) { shell.probeReopenStage() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { shell.probeReopenRead() }
    } else if let s = ballProbe {
        // 走**产品那条路**验球：球是 BallController 装的（含展开卡），
        // --ball-shell 那条只量壳自己的几何，那里没装卡，点了当然不展开 —— 那不等于"点没用"。
        shell.revealOnLaunch = false
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeBall() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    }
    app.run()
    exit(0)
}
