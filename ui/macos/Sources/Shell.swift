import AppKit
import SwiftUI

// 界面唯一的状态来源：每次都是核心回读出来的那份。
// 读不出就把 copy 清空 —— 宁可面板上只有一句"核心读不出"，也不沿用上一次的状态显示。
final class Model: ObservableObject {
    @Published var copy: PanelCopy?
    @Published var assertionRows: [String]?
    @Published var error: String?
    @Published var notice: String?

    func refresh(_ then: (() -> Void)? = nil) {
        DispatchQueue.global(qos: .userInitiated).async {
            let r = Core.status()
            DispatchQueue.main.async {
                switch r {
                case .ok(let st):
                    self.error = nil
                    self.copy = panelCopy(st)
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
        it.button?.title = "盾"
        it.button?.toolTip = "昱弘设备管家"
        it.button?.target = self
        it.button?.action = #selector(toggle)
        item = it

        pop.behavior = .transient
        pop.delegate = self
        // 高度不写死：写死就会在内容少的时候留一大块空白，看着像坏了一半。
        pop.contentViewController = NSHostingController(rootView: Panel(model: model))
        model.refresh()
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
            self?.writeProbe("""
            probe=shown
            frame_x=\(f.origin.x)
            frame_y=\(f.origin.y)
            frame_w=\(f.size.width)
            frame_h=\(f.size.height)

            """)
        }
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
