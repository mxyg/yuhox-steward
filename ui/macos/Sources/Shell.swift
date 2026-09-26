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
    // 三份实采各自是独立的一趟读：stats 塌了不许把上一轮的数留在台上。
    @Published var statsRead: Read<StatsSnapshot> = .none
    @Published var historyRead: Read<History> = .none
    @Published var ledgerRead: Read<Ledger> = .none
    // 人刚勾过的，3 秒一次的刷新不许替他取消（早先的 ticker 会盖掉没落地的输入）。
    private var keepDisplayEdited = false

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

    /// 实采三份只在主窗口开着的时候取：菜单栏那一屏用不上，每 3 秒白烧三趟核心不值。
    func refreshMetrics(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            let s = Core.stats()
            let h = Core.history(minutes: 5)
            let l = Core.actions(limit: 20)
            DispatchQueue.main.async {
                self.statsRead = s
                self.historyRead = h
                self.ledgerRead = l
                then?()
            }
        }
    }
}

final class Shell: NSObject, NSApplicationDelegate, NSPopoverDelegate, NSWindowDelegate {
    let model = Model()
    let nav = Nav()
    var item: NSStatusItem?
    let pop = NSPopover()
    var timer: Timer?
    var probeOut: String?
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

        pop.behavior = .transient
        pop.delegate = self
        // 高度不写死：写死就会在内容少的时候留一大块空白，看着像坏了一半。
        pop.contentViewController = NSHostingController(
            rootView: Panel(model: model) { [weak self] a in self?.perform(a) })
        model.refresh()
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
            NSMenu.popUpContextMenu(statusMenu, with: NSApp.currentEvent!, for: b)
            return
        }
        if pop.isShown {
            pop.close()
        } else {
            pop.show(relativeTo: b.bounds, of: b, preferredEdge: .minY)
            NSApp.activate(ignoringOtherApps: true)
            startTicker(metrics: win?.isVisible ?? false)
            model.refresh()
        }
    }

    private lazy var statusMenu: NSMenu = {
        let m = NSMenu()
        let open = NSMenuItem(title: "打开主窗口", action: #selector(showMainWindow), keyEquivalent: "")
        open.target = self
        let quit = NSMenuItem(title: "退出 \(Brand.productName)",
                              action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        quit.target = NSApp
        m.addItem(open)
        m.addItem(.separator())
        m.addItem(quit)
        return m
    }()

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
                                     onBackToMenuBar: { [weak self] in self?.closeMain() }))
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
        model.refresh()
        model.refreshMetrics()
    }

    func closeMain() {
        guard let w = win else { return }
        w.orderOut(nil)
        if !pop.isShown { stopTicker() }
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

    /// 验收用：主窗口由代码开出来，量它自己、数它内容区的控件、采它自己的色。
    /// 停在哪个组是**开壳之前**定的（无焦点激活下运行时点按钮不重绘），所以逐组判据逐页开关壳。
    func probeWindow(page: String?) {
        if let p = page, navGroups.contains(where: { $0.code == p }) { nav.selection = p }
        showMainWindow()
        // 摆到屏幕左上角：验收脚本按探针给的 shot= 截这一块，截到的就是这个窗口，
        // 不必在满桌面的截图里找它（也避免"看着像界面没铺满"其实是截歪了）。
        if let w = win, let sf = NSScreen.main?.frame {
            w.setFrameTopLeftPoint(NSPoint(x: 0, y: sf.maxY))
        }
        // 两件事都得等：视图树等窗口上屏，台面那一格等实采回来。
        afterRedraw { [weak self] in
            guard let self else { return }
            self.model.refresh { self.model.refreshMetrics { self.writeWindowProbe() } }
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
            "surface_lines=\(cells.count)",
        ]
        for (i, c) in cells.enumerated() { lines.append("surface_\(i)=\(c)") }
        lines += [
            // 未做页要读 0。左栏那十行与"回菜单栏"都按 plain 样式摆，实测不落成 NSButton，
            // 所以整窗数的就是当前页的控件数；这条判据靠 ids>0 兜住 —— 空树也会读 0。
            "buttons=\(Self.countButtons(root))",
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
    }
}

func runShell(probeSeconds: Double?, windowProbe: (secs: Double, page: String?)? = nil) -> Never {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    let shell = Shell()
    shell.probeOut = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"]
    app.delegate = shell
    if let wp = windowProbe {
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeWindow(page: wp.page) }
        DispatchQueue.main.asyncAfter(deadline: .now() + wp.secs) { NSApp.terminate(nil) }
    } else if let s = probeSeconds {
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeShow() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    }
    app.run()
    exit(0)
}
