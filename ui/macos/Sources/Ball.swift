import AppKit
import Foundation

// 悬浮性能球的读数层。直径 80 的球要回答两问：现在有多忙、刚才有没有人在烧。
//
// 判定只在这一处：视图拿到的已经是"画多少度、印哪句话"，不许在 draw 里再算一遍百分比。
// 为什么"读不到"要单独占一档而不是画成 0：0 会被扫一眼的人读成"这块没问题"，
// 而球是常驻在桌面上给人瞟的，一个假的 0 比那一圈空着更坏。
// 数据来源仍然只有核心那一份 stats --json，界面一颗数都不自己采。

struct BallRead {
    var cpuFrac: Double?      // 0...1；nil＝这一圈不画
    var memFrac: Double?
    var downFrac: Double?     // 箭头长度：满档 ballNetFull
    var upFrac: Double?
    var center: String        // 球心那行字（mono 10.5）
    var why: String?          // 整球塌了的原因，一句话；nil＝没塌
    var dead: Bool            // CPU 与内存两问都没数：整球只剩"读不到"
}

/// 网速箭头的满档：20 MB/s。日常在这 below 十分之一，取 20 是让箭头平时看得见、
/// 拉满时不顶格。写死一个数并在这里说明，比让视图按"上一秒多长"自己缩放要诚实。
let ballNetFull: Double = 20 * 1_000_000

func ballRead(_ r: Read<StatsSnapshot>) -> BallRead {
    func clamp(_ v: Double) -> Double { min(1, max(0, v)) }
    var b = BallRead(cpuFrac: nil, memFrac: nil, downFrac: nil, upFrac: nil,
                     center: "读不到", why: nil, dead: false)
    guard case .value(let s) = r else {
        b.why = r.reason ?? "还没取到实采"
        b.dead = true
        return b
    }
    if (s.cpu.error ?? "").isEmpty { b.cpuFrac = clamp(s.cpu.busyPct / 100) }
    if (s.mem.error ?? "").isEmpty, s.mem.total > 0 {
        b.memFrac = clamp(Double(s.mem.used) / Double(s.mem.total))
    }
    if (s.net.error ?? "").isEmpty {
        b.downFrac = clamp(s.net.rxPerSec / ballNetFull)
        b.upFrac = clamp(s.net.txPerSec / ballNetFull)
    }
    // 球心只回答一问：现在有多忙。忙到几档由 CPU 说；CPU 塌了才退到内存，
    // 两问都塌了就一句"读不到"——不许拿上一轮的数接着显示。
    if let c = b.cpuFrac { b.center = String(format: "CPU %.1f%%", c * 100) }
    else if let m = b.memFrac { b.center = String(format: "内存 %.0f%%", m * 100) }
    else { b.why = "CPU 与内存都读不到"; b.dead = true }
    return b
}

/// 探针：三档落成键值行。`hidden` 与 `0.0/360.0` 是两句话，必须分得开。
func ballProbe(_ r: Read<StatsSnapshot>) -> String {
    let b = ballRead(r)
    func arc(_ f: Double?) -> String { f.map { String(format: "%.1f/360.0", $0 * 360) } ?? "hidden" }
    var lines = [
        "cpu_arc=\(arc(b.cpuFrac))",
        "mem_arc=\(arc(b.memFrac))",
        "down_arc=\(arc(b.downFrac))",
        "up_arc=\(arc(b.upFrac))",
        "center=\(b.center)",
    ]
    if b.downFrac == nil || b.upFrac == nil { lines.append("net_arrow_hidden=1") }
    lines.append("why=\(b.why ?? "")")
    return lines.joined(separator: "\n")
}

// === 壳：一颗不抢焦点的浮球 ===
//
// 为什么是 NSPanel(.nonactivatingPanel) 且 canBecomeKey=false：
// 球是给人瞟读数的，点它一下不许把键盘焦点从人正在干活的那个 App 里拽走
// （能力矩阵 G 组那条）。做不齐这两条的"悬浮球"会在每一次点击时打断别人。
final class BallPanel: NSPanel {
    override var canBecomeKey: Bool { false }
    override var canBecomeMain: Bool { false }
}

/// 球面自己的尺子（比例都按直径算，改直径不用改一堆数字）。
/// 这三档弧**不带好坏色**：弧只表"量出来多少"，判好坏在台面上那四格的字里。
/// 拿 ok/warn/alarm 给占比上色＝在球上另立一套判定，而曦金那一支本来就不是状态色。
private extension Array where Element == Int {
    /// 通道容差 10：字符图只用于定位，判据不走这一条。
    func matches(_ raw: UInt32, tol: Int = 10) -> Bool {
        guard count >= 3 else { return false }
        let want: [Int] = [Int((raw >> 16) & 0xFF), Int((raw >> 8) & 0xFF), Int(raw & 0xFF)]
        return zip(self, want).allSatisfy { abs($0.0 - $0.1) <= tol }
    }
}

enum BallGeom {
    static let stroke: CGFloat = 5                 // 环宽
    static let cpuR: CGFloat = 0.44                // 外圈半径 / 直径
    static let memR: CGFloat = 0.30                // 内圈半径 / 直径
    static let netLen: CGFloat = 0.28              // 箭头最长的那一档 / 直径
    static let inset: CGFloat = 0.045              // 盘面向内让开一点，别贴窗口边
}

final class BallView: NSView {
    var read = BallRead(cpuFrac: nil, memFrac: nil, downFrac: nil, upFrac: nil,
                        center: "读不到", why: nil, dead: false) {
        didSet { needsDisplay = true }
    }
    /// 松手那一下才回调（落档 + 持久化）。拖动期间一次都不许叫它。
    var onSettle: (() -> Void)?

    private var grabDX: CGFloat = 0
    private var grabDY: CGFloat = 0
    private(set) var dragged = false

    // 球面上的字按 y 朝下来排，翻转一次比到处写 height - y 可靠。
    override var isFlipped: Bool { true }

    override func draw(_ dirty: NSRect) {
        let d = bounds.width
        let face = bounds.insetBy(dx: d * BallGeom.inset, dy: d * BallGeom.inset)
        let c = CGPoint(x: face.midX, y: face.midY)
        // 只铺这一颗圆：圆外的像素保持全透，那是"一颗球"和"一块方块"的区别，
        // 也是探针要量的那条（四角 alpha 必须为 0）。
        NSColor(hex: Brand.C.shaftRaw, alpha: Brand.M.ballAlpha).setFill()
        NSBezierPath(ovalIn: face).fill()
        guard let ctx = NSGraphicsContext.current?.cgContext else { return }
        ctx.setLineWidth(BallGeom.stroke)
        ctx.setLineCap(.round)

        func ring(_ frac: Double?, radius: CGFloat, _ raw: UInt32) {
            let circle = CGRect(x: c.x - radius, y: c.y - radius, width: radius * 2, height: radius * 2)
            ctx.setStrokeColor(NSColor(hex: Brand.C.lineRaw).cgColor)
            ctx.setLineWidth(BallGeom.stroke)
            ctx.setLineCap(.butt)          // 底环是闭合的，笔端形状不该掺进接缝
            ctx.strokeEllipse(in: circle)
            guard let f = frac, f > 0 else { return }
            // 12 点起、顺时针走：读环的人默认这么读，从 3 点起会看着像"少了四分之一"。
            // 弧按点集画，且与探针共用 BallShell.vector(deg:) 这一套换算 ——
            // 实测：ctx.addArc 在 flipped 视图里画出来的 sweeping 与传进去的角度对不上
            // （喂 0.245 采到近整圈曦金、底环一个像素都不剩）。共用一条公式才可能一致。
            ctx.setStrokeColor(NSColor(hex: raw).cgColor)
            ctx.setLineCap(.round)
            let fracClamped = min(1, max(0, f))
            let steps = max(2, Int((fracClamped * 120).rounded(.up)))   // 每步 ≤3°，80pt 球上看不出台阶
            var first = true
            for i in 0...steps {
                let deg = CGFloat(fracClamped) * 360 * CGFloat(i) / CGFloat(steps)
                let u = BallShell.vector(deg: deg)
                let p = CGPoint(x: c.x + radius * u.x, y: c.y + radius * u.y)
                if first { ctx.move(to: p); first = false } else { ctx.addLine(to: p) }
            }
            ctx.strokePath()
        }
        ring(read.cpuFrac, radius: face.width * BallGeom.cpuR, Brand.C.xiRaw)
        ring(read.memFrac, radius: face.width * BallGeom.memR, Brand.C.paperRaw)
        drawNet(ctx: ctx, c: c, d: d)
        drawCenter(ctx: ctx, face: face)
    }

    /// 网速：两条竖箭，向下＝收、向上＝发。长度按 ballNetFull 满档，读不到那一趟不画。
    private func drawNet(ctx: CGContext, c: CGPoint, d: CGFloat) {
        func arrow(_ frac: Double?, up: Bool, _ raw: UInt32) {
            guard let f = frac else { return }
            let len = max(4, CGFloat(f) * d * BallGeom.netLen)
            let head: CGFloat = 4.5
            let x = c.x + (up ? -d * 0.10 : d * 0.10)
            // y 朝下：向上的箭头尖在上方。留出球心那一行字的位置，箭头摆在它上面/下面。
            let baseY = up ? c.y - d * 0.16 : c.y + d * 0.16
            let tipY = up ? baseY - len : baseY + len
            let p = CGMutablePath()
            p.move(to: CGPoint(x: x, y: tipY))
            p.addLine(to: CGPoint(x: x - head, y: tipY + (up ? head : -head)))
            p.addLine(to: CGPoint(x: x + head, y: tipY + (up ? head : -head)))
            p.closeSubpath()
            p.move(to: CGPoint(x: x, y: baseY))
            p.addLine(to: CGPoint(x: x, y: tipY))
            ctx.addPath(p)
            ctx.setStrokeColor(NSColor(hex: raw).cgColor)
            ctx.setLineWidth(2)
            ctx.strokePath()
        }
        arrow(read.upFrac, up: true, Brand.C.faintRaw)
        arrow(read.downFrac, up: false, Brand.C.paperRaw)
        ctx.setLineWidth(BallGeom.stroke)   // 恢复：环的笔宽不许被箭头带走
    }

    /// 球心那一行 mono 10.5。写不进去就缩字号，不许折成两行 —— 折了就压住环。
    private func drawCenter(ctx: CGContext, face: CGRect) {
        let text = read.center
        var size = Brand.S.micro
        let avail = face.width * 0.72
        while size > 6,
              (text as NSString).size(withAttributes: [.font: monoFont(size)]).width > avail {
            size -= 0.5
        }
        let color = NSColor(hex: read.dead ? Brand.C.alarmLitRaw : Brand.C.paperRaw)
        let attrs: [NSAttributedString.Key: Any] = [.font: monoFont(size), .foregroundColor: color]
        let sz = (text as NSString).size(withAttributes: attrs)
        (text as NSString).draw(at: CGPoint(x: face.midX - sz.width / 2, y: face.midY - sz.height / 2),
                                withAttributes: attrs)
        ctx.setFillColor(NSColor.clear.cgColor)   // 别把当前填充色留给下一趟
    }

    private func monoFont(_ size: CGFloat) -> NSFont {
        NSFont(name: Brand.familyMono, size: size) ?? .monospacedSystemFont(ofSize: size, weight: .regular)
    }

    // === 拖动：跟手，且只有松手那一下才落档 ===
    override func mouseDown(with e: NSEvent) {
        guard let w = window else { return }
        let p = w.convertPoint(toScreen: e.locationInWindow)
        grabDX = p.x - w.frame.origin.x
        grabDY = p.y - w.frame.origin.y
        dragged = false
    }

    override func mouseDragged(with e: NSEvent) {
        guard let w = window else { return }
        let p = w.convertPoint(toScreen: e.locationInWindow)
        w.setFrameOrigin(BallShell.clamp(NSPoint(x: p.x - grabDX, y: p.y - grabDY), to: w.screen))
        dragged = true        // 每一下都直接改 frame：中途一次都不写盘、不落档
    }

    override func mouseUp(with e: NSEvent) {
        guard dragged else { return }
        onSettle?()
    }
}

// === 壳的生死与位置 ===
/// 只管三件事：开出来、摆回上次那个角、关掉。谁在什么时候开它由 G 页那颗开关说（T5）。
final class BallShell {
    private(set) var panel: BallPanel?
    let view = BallView(frame: NSRect(origin: .zero,
                                      size: NSSize(width: Brand.M.ballDiameter,
                                                   height: Brand.M.ballDiameter)))
    /// 位置就存这一条："屏幕号,x,y"（x/y 相对那块屏幕自己左下角，点单位）。
    static let frameKey = "ball.frame"
    /// 贴边留白：走品牌间距的一半（8＝16/2），不另立一把尺子。
    static let edgeMargin: CGFloat = Brand.M.gap / 2

    var isOpen: Bool { panel != nil }

    /// 诊断用（STEWARD_BALL_PROFILE=1）：整张位图的色值直方图（还原预乘后取前 12 档）。
    /// 「底环到底画没画」= 那个色值在不在表里，比逐点扫一圈更直接。
    static func histogram(_ rep: NSBitmapImageRep) -> String {
        var counts: [String: Int] = [:]
        for y in 0..<rep.pixelsHigh {
            for x in 0..<rep.pixelsWide {
                let p = unpremultiply(pixel(rep, x, y))
                guard p[0] >= 0, p[3] > 200 else { continue }
                counts[String(format: "%02X%02X%02X", p[0], p[1], p[2]), default: 0] += 1
            }
        }
        return counts.sorted { $0.value > $1.value }
            .prefix(12)
            .map { "\($0.key)×\($0.value)" }
            .joined(separator: " ")
    }

    /// 诊断用（STEWARD_BALL_PROFILE=1）：沿两档环各扫一圈，逐角度印实测色。
    /// 「弧画到哪儿了」只能靠角度剖面回答，径向剖面看不出来。
    static func profile(_ v: NSView) -> String {
        guard let rep = bitmap(v) else { return "无位图" }
        let bv = v as? BallView
        var out = "喂给弧的 frac：cpu=\(bv?.read.cpuFrac.map { String($0) } ?? "nil")"
            + " mem=\(bv?.read.memFrac.map { String($0) } ?? "nil")\n"
        out += "直方图 \(histogram(rep))\n"
        out += "剖面（角度＝12 点起顺时针，与采样同一套换算）\n"
        for (label, frac) in [("cpu", BallGeom.cpuR), ("mem", BallGeom.memR)] {
            out += "— \(label) —\n"
            for deg in stride(from: 0, to: 360, by: 15) {
                let p = unpremultiply(pixelAt(rep, r: face(BallGeom.inset) * frac, deg: CGFloat(deg)))
                out += String(format: "  %3d° %02X%02X%02X/%d\n", deg, p[0], p[1], p[2], p[3])
            }
        }
        return out
    }

    /// 诊断用（STEWARD_BALL_MAP=1，保留：几何与 alpha 两个缺陷就是靠它定位的）：把球面印成一张字符图，看颜色到底落在哪。
    /// 分类档必须互斥：曦金 E8A33D 与 paper E8EDF4 只看 R、G 会落进同一档，
    /// 上一版就是这么错的（整圈都印成 X，看着像"弧画到外面去了"）。
    static func asciiMap(_ v: NSView) -> String {
        guard let rep = bitmap(v) else { return "无位图" }
        let n = 32
        var out = "flip=\(v.isFlipped) 位图 \(rep.pixelsWide)x\(rep.pixelsHigh) hasAlpha=\(rep.hasAlpha) fmt=\(rep.bitmapFormat.rawValue)\n"
        for j in 0..<n {
            for i in 0..<n {
                let x = i * rep.pixelsWide / n, y = j * rep.pixelsHigh / n
                let px = pixel(rep, x, y)
                let ch: Character
                switch px {
                case let p where p[0] < 0: ch = " "
                case let p where p[3] < 40: ch = "."
                // 位图是预乘的，比色前按 alpha 还原回去。
                case let p where unpremultiply(p).matches(Brand.C.xiRaw): ch = "X"        // 曦金
                case let p where unpremultiply(p).matches(Brand.C.paperRaw): ch = "M"     // paper
                case let p where unpremultiply(p).matches(Brand.C.lineRaw): ch = "-"       // 底环
                case let p where unpremultiply(p).matches(Brand.C.faintRaw): ch = "U"      // 上行箭头
                case let p where unpremultiply(p).matches(Brand.C.shaftRaw): ch = "#"       // 盘面
                default: ch = "?"
                }
                out.append(ch)
            }
            out.append("\n")
        }
        out.append("图例 X=曦金 M=paper -=底环线 U=faint #=盘面深底 .=全透 ?=认不出\n")
        return out
    }

    static func targetScreen() -> NSScreen? { NSScreen.main }

    /// 上次的记录 → 起点。记录里的屏幕号对不上（外接屏被拔了那块屏）就退到主屏默认位 ——
    /// 宁可回到主屏让人找，也不把球摆到一个看不见的位置。
    static func restoreOrigin(in screen: NSScreen?) -> NSPoint {
        let scr = screen ?? NSScreen.main
        guard let s = scr else { return .zero }
        guard let raw = UserDefaults.standard.string(forKey: frameKey) else { return defaultOrigin(s) }
        let kv = raw.split(separator: ",").compactMap { Int($0) }
        guard kv.count == 3, let num = screenNumber(s), UInt32(kv[0]) == num else { return defaultOrigin(s) }
        return clamp(NSPoint(x: s.frame.minX + CGFloat(kv[1]), y: s.frame.minY + CGFloat(kv[2])), to: s)
    }

    /// 开一颗球。返回 false＝没开成（没有可用屏幕之类），调用方要回读，不许自己算成功。
    @discardableResult
    func open(read: BallRead? = nil) -> Bool {
        if let p = panel {
            p.orderFront(nil)
            return p.isVisible
        }
        guard let screen = BallShell.targetScreen() else { return false }
        let p = BallPanel(contentRect: view.frame,
                          styleMask: [.borderless, .nonactivatingPanel],
                          backing: .buffered, defer: false)
        p.isOpaque = false
        p.backgroundColor = .clear
        p.hasShadow = false
        p.level = .floating
        p.isMovable = false                 // 移动只由 mouseDragged 那一条路走
        p.hidesOnDeactivate = false
        p.collectionBehavior = [.canJoinAllSpaces, .stationary, .ignoresCycle]
        p.ignoresMouseEvents = false
        p.isReleasedWhenClosed = false
        p.contentView = view
        view.onSettle = { [weak self] in self?.settle() }
        if let r = read { view.read = r }
        p.setFrameOrigin(BallShell.clamp(BallShell.restoreOrigin(in: screen), to: screen))
        p.orderFront(nil)
        panel = p
        return p.isVisible
    }

    func close() {
        panel?.orderOut(nil)
        panel = nil
    }

    /// 读数：每一条都是"按完之后实测到的那颗窗口/那块面"的状态，不是我以为开出来的样子。
    func probe(spec: [String: UInt32], drag: Bool) -> String {
        guard let p = panel else { return "panel=no-panel\n" }
        let f = p.frame
        var lines = [
            "panel=shown",
            "visible=\(p.isVisible ? 1 : 0)",
            "diameter=\(Int(f.width.rounded()))x\(Int(f.height.rounded()))",
            "nonactivating=\(p.styleMask.contains(.nonactivatingPanel) ? 1 : 0)",
            "becomes_key=\(p.canBecomeKey ? 1 : 0)",
            // 窗口自身不许整块发灰（alpha 必须是 1）：半透明只由盘面的像素承担。
            "window_alpha=\(String(format: "%.2f", p.alphaValue))",
            "opaque=\(p.isOpaque ? 1 : 0)",
            "corner_alpha=\(Self.cornerAlphas(view).map(String.init).joined(separator: ","))",
            "ink_cols=\(Self.inkColumns(view))",
            "disc_alpha=\(Self.discAlpha(view))",
            "colors=\(Self.sampleBall(view, spec: spec))",
            "frame=\(Int(f.origin.x.rounded())),\(Int(f.origin.y.rounded()))",
            "on_screen=\(p.screen != nil ? 1 : 0)",
        ]
        if drag { lines.append(contentsOf: Self.dragReadout(self)) }
        return lines.joined(separator: "\n") + "\n"
    }

    /// 代码合成一次拖动：按下 → 拖 12 下 → 松手。全程不发一次"我已经存好了"的口头汇报，
    /// 判据读的是 frame 的变化次数与 UserDefaults 里那条记录什么时候变。
    /// 报四件事：中途跟不跟手、中途有没有写盘、松手有没有贴边、点它有没有把焦点从别人那儿抢走。
    static func dragReadout(_ shell: BallShell) -> [String] {
        guard let p = shell.panel, let screen = p.screen ?? NSScreen.main else { return ["drag=没开起来"] }
        UserDefaults.standard.removeObject(forKey: frameKey)
        func stored() -> String { UserDefaults.standard.string(forKey: frameKey) ?? "" }
        func rid(_ pt: NSPoint) -> String { "\(pt.x.rounded()),\(pt.y.rounded())" }
        // 起点摆到离左右两条边都远一点的地方：贴边才有得判，也不会一拖就被 clamp 吃掉。
        p.setFrameOrigin(NSPoint(x: screen.frame.minX + 200, y: screen.frame.midY))
        let origin0 = p.frame.origin
        let c = NSPoint(x: p.frame.width / 2, y: p.frame.height / 2)   // 窗口坐标，左下原点
        func send(_ type: NSEvent.EventType, _ loc: NSPoint) {
            guard let e = NSEvent.mouseEvent(with: type, location: loc, modifierFlags: [],
                                             timestamp: 0, windowNumber: p.windowNumber, context: nil,
                                             eventNumber: 0, clickCount: 1, pressure: 1) else { return }
            p.sendEvent(e)
        }
        // 焦点：在球上"点一下"（按下+松开，不带位移）。点之前之后，系统认为在前台干活的那个
        // App 必须还是原来那个 —— 抢走焦点的悬浮球等于每一次点击都打断别人。
        // 但这一条必须先有个"别人"：我们自己的进程起球时它就在前台，
        // 前后都读到 steward-ball 是**自证**（什么也没判）。所以先把访达真正推到前台，
        // 回读确认到位了才点；确认不了就报 focus_setup=0，判据那边这一条要印出来而不是算过。
        let mine = NSRunningApplication.current.localizedName ?? "?"
        func front() -> String { NSWorkspace.shared.frontmostApplication?.localizedName ?? "?" }
        // 访达一定在跑（Dock 就是它拉的），找不到就报 focus_setup=0，不硬拉第三方 App。
        let other = NSWorkspace.shared.runningApplications.first {
            $0.bundleIdentifier == "com.apple.finder" && !$0.isTerminated
        }
        var waited = 0.0
        while front() == mine && waited < 2.0 {
            other?.activate(options: [])
            RunLoop.current.run(until: Date().addingTimeInterval(0.05))
            waited += 0.05
        }
        let setupOK = front() != mine
        let front1 = front()
        send(.leftMouseDown, c)
        send(.leftMouseUp, c)
        RunLoop.current.run(until: Date().addingTimeInterval(0.1))
        let front2 = front()
        let clickedKey = p.isKeyWindow ? 1 : 0
        // 拖动：窗口坐标里的指针每走一步，frame 就得已经改过一次（跟手）。
        var frames = Set<String>([rid(origin0)])
        var l = c
        send(.leftMouseDown, c)
        for _ in 0..<12 {
            l.x += 6
            l.y -= 2
            send(.leftMouseDragged, l)
            frames.insert(rid(p.frame.origin))
        }
        let midStored = stored()
        send(.leftMouseUp, l)
        let endStored = stored()
        let fin = p.frame.origin
        let left = abs(fin.x - (screen.frame.minX + edgeMargin)) < 1
        let right = abs(fin.x + p.frame.width - (screen.frame.maxX - edgeMargin)) < 1
        return [
            // 13＝起点 + 12 下每一下都不同；中途一次都不写盘，松手那一下才落。
            "drag_frames=\(frames.count)",
            "drag_store_mid=\(midStored.isEmpty ? 0 : 1)",
            "drag_store_end=\(endStored.isEmpty ? 0 : 1)",
            "drag_stuck=\(left || right ? 1 : 0)",
            "drag_edge=\(left ? "left" : (right ? "right" : "none"))",
            "frontmost_before=\(front1)",
            "frontmost_after=\(front2)",
            "focus_setup=\(setupOK ? 1 : 0)",
            "click_became_key=\(clickedKey)",
        ]
    }

    /// 松手那一下：贴着最近的那条竖边落档，再把位置写盘。
    /// 朝向要跟它贴的那条边（展开卡朝哪边摊开由这一条决定），不许默认横排压一条横幅。
    func settle() {
        guard let p = panel, let screen = p.screen ?? NSScreen.main else { return }
        let f = p.frame
        let mid = screen.frame.midX
        let x = f.midX < mid ? screen.frame.minX + BallShell.edgeMargin
                             : screen.frame.maxX - f.width - BallShell.edgeMargin
        let y = min(max(f.origin.y, screen.frame.minY + BallShell.edgeMargin),
                    screen.frame.maxY - f.height - BallShell.edgeMargin)
        p.setFrameOrigin(NSPoint(x: x.rounded(), y: y.rounded()))
        save()
    }

    func save() {
        guard let p = panel, let screen = p.screen ?? NSScreen.main else { return }
        let num = (screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value ?? 0
        let x = (p.frame.origin.x - screen.frame.minX).rounded()
        let y = (p.frame.origin.y - screen.frame.minY).rounded()
        UserDefaults.standard.set("\(num),\(Int(x)),\(Int(y))", forKey: Self.frameKey)
    }

    static func defaultOrigin(_ s: NSScreen?) -> NSPoint {
        guard let s else { return .zero }
        return NSPoint(x: s.frame.maxX - Brand.M.ballDiameter - edgeMargin,
                       y: s.frame.maxY - Brand.M.ballDiameter - Brand.sp(5))
    }

    static func screenNumber(_ s: NSScreen) -> UInt32? {
        (s.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value
    }

    /// 不许把球拖到摸不着的地方：整颗圆都得留在所在屏幕里。
    static func clamp(_ p: NSPoint, to screen: NSScreen?) -> NSPoint {
        guard let s = screen ?? NSScreen.main else { return p }
        let w = Brand.M.ballDiameter
        return NSPoint(x: min(max(p.x, s.frame.minX + edgeMargin), s.frame.maxX - w - edgeMargin),
                       y: min(max(p.y, s.frame.minY + edgeMargin), s.frame.maxY - w - edgeMargin))
    }

    // === 自绘自采：球面那块视图自己的位图 ===
    private static func bitmap(_ v: NSView) -> NSBitmapImageRep? {
        let r = v.bounds
        guard r.width > 2, r.height > 2,
              let rep = v.bitmapImageRepForCachingDisplay(in: r) else { return nil }
        v.cacheDisplay(in: r, to: rep)
        return rep
    }

    private static func pixel(_ rep: NSBitmapImageRep, _ x: Int, _ y: Int) -> [Int] {
        guard x >= 0, y >= 0, x < rep.pixelsWide, y < rep.pixelsHigh,
              let data = rep.bitmapData, rep.bitsPerPixel == 32 else { return [-1, -1, -1, -1] }
        let i = y * rep.bytesPerRow + x * 4
        return [Int(data[i]), Int(data[i + 1]), Int(data[i + 2]), Int(data[i + 3])]
    }

    /// cacheDisplay 出来的位图是**预乘**的（实测 hasAlpha=true、fmt=0）：
    /// 半透明盘面上量到的 RGB 已经乘过 alpha，不除回去就永远对不上规格
    /// （盘面 14233C × 0.92 读成 152035，差值正好是那 8%）。
    static func unpremultiply(_ p: [Int]) -> [Int] {
        guard p.count == 4, p[0] >= 0, p[3] > 0 else { return p }
        let a = CGFloat(p[3]) / 255
        return p.prefix(3).map { min(255, Int((CGFloat($0) / a).rounded())) } + [p[3]]
    }

    /// 位图上的一个角度 → 视图自己的坐标。**只有这一处**定义"12 点起、顺时针"怎么换算：
    /// 画弧的人和采色的人共用它，两边就不可能各转各的。
    /// 视图是 flipped 的（y 朝下），所以 12 点是 -y 方向、角度增大往 +x 走。
    static func vector(deg: CGFloat) -> CGPoint {
        let r = deg * .pi / 180
        return CGPoint(x: sin(r), y: -cos(r))
    }

    /// 四角（内缩 2px，避开窗口自己的边）：圆外必须全透。
    static func cornerAlphas(_ v: NSView, inset: Int = 2) -> [Int] {
        guard let rep = bitmap(v) else { return [-1, -1, -1, -1] }
        let w = rep.pixelsWide - 1 - inset
        let h = rep.pixelsHigh - 1 - inset
        return [(inset, inset), (w, inset), (inset, h), (w, h)].map { pixel(rep, $0.0, $0.1)[3] }
    }

    /// 真画出来了没有：至少有一不透明像素的列数。透明窗口的空面会读 0。
    static func inkColumns(_ v: NSView) -> Int {
        guard let rep = bitmap(v) else { return -1 }
        var cols = 0
        for x in 0..<rep.pixelsWide {
            var inked = false
            for y in stride(from: 0, to: rep.pixelsHigh, by: 2) where pixel(rep, x, y)[3] > 128 {
                inked = true
                break
            }
            if inked { cols += 1 }
        }
        return cols
    }

    /// 采色点表：名字, 半径（占像素直径的比例）, 角度（12 点＝0，顺时针）。
    /// 位置全由球自己的尺子算出来 —— 球是一整块自绘的 NSView，没有"每档一块面"可按身份找。
    private static let ballSpots: [(name: String, r: CGFloat, deg: CGFloat)] = [
        // 盘面采在两圈之间、7:30 那一格：球心那行字压在正中，采中心量到的是字色不是盘色。
        ("ball_disc", BallShell.face(BallGeom.inset) * (BallGeom.cpuR + BallGeom.memR) / 2, 225),
        ("ball_cpu", BallShell.face(BallGeom.inset) * BallGeom.cpuR, 45),      // 24.5% → 走到 88 度，45 度必在段内
        ("ball_base", BallShell.face(BallGeom.inset) * BallGeom.cpuR, 135),    // 段外：这里量的得是底环
        ("ball_mem", BallShell.face(BallGeom.inset) * BallGeom.memR, 90),      // 50% → 弧走 0..180 度，3 点方向必在段内
    ]

    private static func face(_ inset: CGFloat) -> CGFloat { 1 - 2 * inset }

    private static func pixelAt(_ rep: NSBitmapImageRep, r: CGFloat, deg: CGFloat) -> [Int] {
        let d = CGFloat(rep.pixelsWide)
        let u = vector(deg: deg)          // 与画弧共用：两边不可能各转各的
        let x = Int((d / 2 + d * r * u.x).rounded())
        let y = Int((d / 2 + d * r * u.y).rounded())
        return pixel(rep, x, y)
    }

    /// 盘面的不透明度：半透明这一条由像素说，不由窗口自己的 alpha 说。
    static func discAlpha(_ v: NSView) -> Int {
        guard let rep = bitmap(v), let s = ballSpots.first else { return -1 }
        return pixelAt(rep, r: s.r, deg: s.deg)[3]
    }

    /// 按几何采三档与盘面：期望值仍然从脚本传进来（STEWARD_COLOR_SPEC ← tokens.ts）。
    /// 这里一处都不许拿 Brand.swift 的值当期望 —— 那等于让被验的东西自己出题。
    static func sampleBall(_ v: NSView, spec: [String: UInt32]) -> String {
        guard let rep = bitmap(v) else { return "unavailable" }
        return ballSpots.map { s in
            guard let want = spec[s.name] else { return "\(s.name)=无规格" }
            let p = unpremultiply(pixelAt(rep, r: s.r, deg: s.deg))
            guard p[0] >= 0 else { return "\(s.name)=采不到" }
            let got = String(format: "%02X%02X%02X", p[0], p[1], p[2])
            guard let exp = NSColor(hex: want).usingColorSpace(rep.colorSpace) else {
                return "\(s.name)=\(got)/无换算"
            }
            let e = String(format: "%02X%02X%02X",
                           Int((exp.redComponent * 255).rounded()),
                           Int((exp.greenComponent * 255).rounded()),
                           Int((exp.blueComponent * 255).rounded()))
            return "\(s.name)=\(got)/\(e)"
        }.joined(separator: ",")
    }
}

/// 验收：把球真开出来一次，量它自己。不靠任何人去点，也不吃桌面截图。
/// 走的就是产品路径（NSApplication + 真 NSPanel + 那块自绘视图），只是多活几秒再收。
func runBallProbe(_ read: BallRead, secs: Double, drag: Bool) -> Never {
    let app = NSApplication.shared
    app.setActivationPolicy(.accessory)
    let shell = BallShell()
    let opened = shell.open(read: read)
    DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) {
        if ProcessInfo.processInfo.environment["STEWARD_BALL_MAP"] == "1" {
            print(BallShell.asciiMap(shell.view), terminator: "")
        }
        if ProcessInfo.processInfo.environment["STEWARD_BALL_PROFILE"] == "1" {
            print(BallShell.profile(shell.view), terminator: "")
        }
        let out = opened ? shell.probe(spec: Shell.colorSpec(), drag: drag)
                         : "panel=open-failed\n"
        let file = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"] ?? "/tmp/steward-ball-probe.txt"
        try? out.write(toFile: file, atomically: true, encoding: .utf8)
        print(out, terminator: "")
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + secs) { NSApp.terminate(nil) }
    app.run()
    exit(0)
}
