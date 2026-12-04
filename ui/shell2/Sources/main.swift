import SwiftUI

// 设计壳入口：真的原生 NSWindow，不是网页。
// 这一版把《2026-11-26-界面重构-design.md》的 IA（侧栏 → 子页 → 检查器）用真控件落出来，
// 内容先吃夹具；评审通过后按文档 §12 的映射往正壳里搬。

final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
    var window: NSWindow?

    func applicationDidFinishLaunching(_ n: Notification) {
        // 能力契约先暖到（读一趟核心，毫秒级）：侧栏档位闸在第一帧就要用，
        // 不许拖到渲染树里触发（懒加载 static let 会死锁，2026-11-26 实测）。
        CapsStore.warmup()
        let win = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1360, height: 860),
                           styleMask: [.titled, .closable, .miniaturizable, .resizable,
                                       .fullSizeContentView, .unifiedTitleAndToolbar],
                           backing: .buffered, defer: false)
        win.title = Brand.productName + " · 设计壳"
        win.titlebarAppearsTransparent = true
        win.isReleasedWhenClosed = false
        win.minSize = NSSize(width: 1080, height: 680)
        win.setFrameAutosaveName("StewardShell2")
        win.delegate = self
        win.contentView = NSHostingView(rootView: RootView().environmentObject(AppState()))
        win.center()
        win.makeKeyAndOrderFront(nil)
        window = win
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ s: NSApplication) -> Bool { true }
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
