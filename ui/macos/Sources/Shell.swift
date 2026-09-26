import AppKit
import SwiftUI

// 界面唯一的状态来源：每次都是核心回读出来的那份。
// 读不出就把 copy 清空 —— 宁可面板上只有一句"核心读不出"，也不沿用上一次的状态显示。
final class Model: ObservableObject {
    @Published var copy: PanelCopy?
    @Published var assertionRows: [String]?
    @Published var error: String?
    @Published var notice: String?
    @Published var busy = false
    @Published var keepDisplayWanted = false
    // 人刚勾过的，3 秒一次的刷新不许替他取消（早先的 ticker 会盖掉没落地的输入）。
    private var keepDisplayEdited = false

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
    }

    func refresh(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            let r = Core.status()
            DispatchQueue.main.async {
                switch r {
                case .ok(let st):
                    self.error = nil
                    self.copy = panelCopy(st)
                    if !self.keepDisplayEdited { self.keepDisplayWanted = st.keepDisplay }
                    // 逐条列出来自核心的实测行，视图不参与拼判据。
                    self.assertionRows = st.assertions.map { a in
                        "pid \(a.pid) · \(a.process ?? "?") · \(a.type ?? "?") · 已挂 \(a.elapsed ?? "?")"
                    }
                case .no(let m):
                    self.copy = nil
                    self.assertionRows = nil
                    self.error = m
                }
                then?()
            }
        }
    }
}

final class Shell: NSObject, NSApplicationDelegate, NSPopoverDelegate {
    let model = Model()
    var item: NSStatusItem?
    let pop = NSPopover()
    var timer: Timer?
    var probeOut: String?

    func applicationDidFinishLaunching(_ note: Notification) {
        let it = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        // 单色剪影 + isTemplate：深浅菜单栏由系统染色，产品不许自己挑一个色压上去。
        it.button?.image = Mark.barImage()
        it.button?.imageScaling = .scaleProportionallyDown
        it.button?.toolTip = Brand.productName
        it.button?.target = self
        it.button?.action = #selector(toggle)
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
        if pop.isShown {
            pop.close()
        } else {
            pop.show(relativeTo: b.bounds, of: b, preferredEdge: .minY)
            NSApp.activate(ignoringOtherApps: true)
            startTicker()
            model.refresh()
        }
    }

    // 面板没开着就不去白烧 `pmset -g assertions`。
    private func startTicker() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 3, repeats: true) { [weak self] _ in
            self?.model.refresh()
        }
    }

    func popoverDidClose(_ note: Notification) {
        timer?.invalidate()
        timer = nil
        // 上一次操作的结果只在开着的那一回里有效：面板一关就清，
        // 下次打开不许拿旧提示冒充当前状态。
        model.notice = nil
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

    private func writeProbe(_ text: String) {
        let path = probeOut ?? (ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"] ?? "/tmp/steward-render-probe.txt")
        try? text.write(toFile: path, atomically: true, encoding: .utf8)
    }
}

func runShell(probeSeconds: Double?) -> Never {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    let shell = Shell()
    shell.probeOut = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"]
    app.delegate = shell
    if let s = probeSeconds {
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { shell.probeShow() }
        DispatchQueue.main.asyncAfter(deadline: .now() + s) { NSApp.terminate(nil) }
    }
    app.run()
    exit(0)
}
