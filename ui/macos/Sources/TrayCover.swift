import AppKit
import CoreGraphics

/// 把还留在菜单栏上的已隐藏图标按用户指定的菜单栏底色收起来。
/// Wi-Fi / 聚焦 / VPN / 密码 / 输入法菜单 / 小助手走系统显隐键会真正拿走格子；
/// 微信、钉钉这类主程序，以及没有官方开关的系统格，不能靠重启主程序来藏，
/// 所以盖一块用户指定的菜单栏底色（#4B4C38），不用退出应用，也可以再揭开。
final class TrayCover {
    static let shared = TrayCover()

    /// 用户从菜单栏上取下的底色，sRGB #4B4C38。
    static let menuBarFill = NSColor(srgbRed: 75.0 / 255.0, green: 76.0 / 255.0, blue: 56.0 / 255.0, alpha: 1)

    /// 验收探针不许盖到用户的真图标上。
    var enabled = true
    /// 刷新到新的盘点时，把报告回给模型（H 页上的「已隐藏」要跟着变）。
    var onReport: ((TrayReport) -> Void)?
    /// 管家自己那一格的按钮；面板外观跟它走。
    weak var statusButton: NSStatusBarButton?

    private var panels: [String: NSPanel] = [:]
    private var timer: Timer?
    private let fill = TrayCover.menuBarFill

    private init() {
        NotificationCenter.default.addObserver(
            self, selector: #selector(screensChanged),
            name: NSApplication.didChangeScreenParametersNotification, object: nil)
        DistributedNotificationCenter.default().addObserver(
            self, selector: #selector(screensChanged),
            name: NSNotification.Name("AppleInterfaceThemeChangedNotification"),
            object: nil)
    }

    func sync(items: [TrayRow]) {
        guard enabled else {
            removeAll()
            return
        }
        var seen = Set<String>()
        for it in items {
            guard shouldCover(it) else { continue }
            seen.insert(it.key)
            place(key: it.key, x: it.x, y: it.y, w: it.w, h: it.h)
        }
        for key in panels.keys where !seen.contains(key) {
            panels[key]?.orderOut(nil)
            panels[key]?.close()
            panels.removeValue(forKey: key)
        }
        adjustTimer()
    }

    func refreshFromCore() {
        guard enabled else { return }
        DispatchQueue.global(qos: .utility).async {
            let tr = Core.tray()
            DispatchQueue.main.async {
                if case .value(let report) = tr {
                    self.onReport?(report)
                    self.sync(items: report.items)
                }
            }
        }
    }

    @objc private func screensChanged() {
        refreshFromCore()
    }

    private func shouldCover(_ it: TrayRow) -> Bool {
        if !it.hidden || it.key.isEmpty { return false }
        // 收纳区路线的格子归 TrayStash：还没拖进去的在排队、拖进去的真消失，
        // 都不许再盖板。只有拖不动认输的那几格（failed）盖板才接手兜底。
        if it.route == "stash" && TrayStash.shared.wantsStash(it.key) { return false }
        // 名单里补出来的「幽灵格」这一趟清单里没有它的窗口，坐标是记下的旧位置：
        // 那个位置今天可能摆着别人家的图标，照它盖就是把别的图标藏起来
        // （本机踩过：视频格只在相机使用时才有窗口，旧坐标上后来摆的是别家的格）。
        if it.phantom { return false }
        if it.w < 16 || it.h < 16 { return false }
        // 官方藏掉的小助手窗口常停在 (0,0)，会压到苹果菜单上，绝不能在那儿盖一块。
        if it.x <= 80 { return false }
        if it.y < -40 || it.y > 80 { return false }
        return true
    }

    private func place(key: String, x: Int, y: Int, w: Int, h: Int) {
        let frame = cocoaFrame(cgX: x, cgY: y, w: w, h: h)
        if let p = panels[key] {
            if p.frame != frame {
                p.setFrame(frame, display: true)
            }
            paint(p)
            if !p.isVisible { p.orderFrontRegardless() }
            return
        }
        let panel = makePanel(frame: frame)
        panels[key] = panel
        panel.orderFrontRegardless()
    }

    private func makePanel(frame: NSRect) -> NSPanel {
        let p = TrayCoverPanel(
            contentRect: frame,
            styleMask: [.borderless, .nonactivatingPanel],
            backing: .buffered,
            defer: false)
        p.isFloatingPanel = true
        p.becomesKeyOnlyIfNeeded = false
        p.level = NSWindow.Level(rawValue: Int(CGWindowLevelForKey(.statusWindow)) + 1)
        p.collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle, .fullScreenAuxiliary]
        p.hasShadow = false
        p.hidesOnDeactivate = false
        p.ignoresMouseEvents = false
        p.animationBehavior = .none
        p.title = ""
        p.identifier = NSUserInterfaceItemIdentifier("yuhox.tray-cover")
        paint(p)
        return p
    }

    private func paint(_ p: NSPanel) {
        p.appearance = NSAppearance(named: .darkAqua)
        p.isOpaque = true
        p.backgroundColor = fill
        let bounds = p.contentView?.bounds ?? p.frame
        let view = NSView(frame: bounds)
        view.autoresizingMask = [.width, .height]
        view.wantsLayer = true
        view.layer?.backgroundColor = fill.cgColor
        p.contentView = view
    }

    /// kCGWindowBounds 原点在主屏左上；AppKit 原点在主屏左下。
    private func cocoaFrame(cgX: Int, cgY: Int, w: Int, h: Int) -> NSRect {
        let main = NSScreen.screens.first { $0.frame.origin == .zero } ?? NSScreen.main
        let mh = main?.frame.height ?? 0
        return NSRect(
            x: CGFloat(cgX),
            y: mh - CGFloat(cgY) - CGFloat(h),
            width: CGFloat(w),
            height: CGFloat(h))
    }

    private func adjustTimer() {
        if panels.isEmpty {
            timer?.invalidate()
            timer = nil
            return
        }
        if timer != nil { return }
        let t = Timer.scheduledTimer(withTimeInterval: 1.5, repeats: true) { [weak self] _ in
            self?.refreshFromCore()
        }
        t.tolerance = 0.4
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    private func removeAll() {
        timer?.invalidate()
        timer = nil
        for p in panels.values {
            p.orderOut(nil)
            p.close()
        }
        panels.removeAll()
    }
}

final class TrayCoverPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }
}
