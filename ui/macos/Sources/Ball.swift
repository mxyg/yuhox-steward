import AppKit
import CoreGraphics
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
    // CPU 那一档不写"CPU"三个字：外圈曦金环就是它（规格 §7），带上标签会把百分号挤到环上（截图实测）。
    // 退到内存时必须标出来 —— 那个数不是外圈那一环，不标就是骗人。
    if let c = b.cpuFrac { b.center = String(format: "%.1f%%", c * 100) }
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
    /// 没拖动的那一下＝一次"点"：展开/收起卡由这一条说（球要能用，不能只是一块表）。
    var onClick: (() -> Void)?
    /// 开始拖的那一下：先把展开卡收回去，再跟手 —— 拖一整块 380×260 的手感不是拖一颗球。
    var onDragStart: (() -> Void)?
    weak var shell: BallShell?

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
    // 抓的是**球**而不是面板：展开卡开着的时候面板比球大得多，
    // 按面板左下角算偏移会把球甩到指针左边 300 点之外。
    override func mouseDown(with e: NSEvent) {
        guard let w = window else { return }
        let p = w.convertPoint(toScreen: e.locationInWindow)
        let bo = shell?.ballOrigin() ?? w.frame.origin
        grabDX = p.x - bo.x
        grabDY = p.y - bo.y
        dragged = false
    }

    override func mouseDragged(with e: NSEvent) {
        guard let w = window else { return }
        if !dragged { onDragStart?() }        // 只在第一下：收起展开卡，之后每下都跟手
        let p = w.convertPoint(toScreen: e.locationInWindow)
        shell?.moveBall(to: NSPoint(x: p.x - grabDX, y: p.y - grabDY))
        dragged = true                        // 中途一次都不写盘、不落档
    }

    override func mouseUp(with e: NSEvent) {
        if dragged { onSettle?(); return }
        onClick?()
    }
}

// === 壳的生死与位置 ===
/// 只管三件事：开出来、摆回上次那个角、关掉。谁在什么时候开它由 G 页那颗开关说（T5）。
final class BallShell {
    private(set) var panel: BallPanel?
    let view = BallView(frame: NSRect(origin: .zero,
                                      size: NSSize(width: Brand.M.ballDiameter,
                                                   height: Brand.M.ballDiameter)))
    /// 球与展开卡是同一块面板上的两个子视图：卡开合只改这一块的尺寸，
    /// 球自己的屏幕位置由 setExpanded 反过来算给球 —— 绝不让球"为了摆卡"而跳一下。
    let container = NSView()
    var cardHost: NSView?
    private(set) var expanded = false

    init() {
        container.frame = view.frame
        container.addSubview(view)
        view.shell = self
    }

    /// 位置就存这一条："屏幕号,x,y"（x/y 相对那块屏幕自己左下角，点单位）。
    static let frameKey = "ball.frame"
    /// 贴边留白：走品牌间距的一半（8＝16/2），不另立一把尺子。
    static let edgeMargin: CGFloat = Brand.M.gap / 2
    /// 球与卡之间那一条缝：贴边留白的一半，球面与卡面不许粘连。
    static let cardGap: CGFloat = 4

    var isOpen: Bool { panel != nil }

    /// 球此刻在屏幕上的左下角（展开时它不在面板原点上）。
    func ballOrigin() -> NSPoint {
        guard let p = panel else { return .zero }
        return NSPoint(x: p.frame.origin.x + view.frame.minX, y: p.frame.origin.y + view.frame.minY)
    }

    /// 球心在**窗口坐标**里：展开后面板是 384×260、球坐在角上，
    /// 拿"面板中心"当球心点第二下会点到卡上（上一轮 ball_second_click_collapsed=0 就是这么来的）。
    func ballCenter() -> NSPoint { NSPoint(x: view.frame.midX, y: view.frame.midY) }

    /// 把球挪到某个屏幕点：面板跟着走，卡开着也不动球的相对位置。
    func moveBall(to pt: NSPoint) {
        guard let p = panel else { return }
        p.setFrameOrigin(BallShell.clampPanelOrigin(NSPoint(x: pt.x - view.frame.minX,
                                                            y: pt.y - view.frame.minY),
                                                    ballRel: view.frame.origin, to: p.screen))
    }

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
        let size = NSSize(width: Brand.M.ballDiameter, height: Brand.M.ballDiameter)
        let p = BallPanel(contentRect: NSRect(origin: .zero, size: size),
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
        p.contentView = container
        view.onSettle = { [weak self] in self?.settle() }
        view.onClick = { [weak self] in self?.onClick?() }
        view.onDragStart = { [weak self] in self?.setExpanded(false) }
        cardHost?.isHidden = !expanded
        if expanded { installCard() }
        if let r = read { view.read = r }
        let o = BallShell.clamp(BallShell.restoreOrigin(in: screen), to: screen)
        p.setFrameOrigin(o)
        view.setFrameOrigin(.zero)
        container.frame = NSRect(origin: .zero, size: size)
        p.orderFront(nil)
        panel = p
        return p.isVisible
    }

    /// 点了一下球（不是拖动）：开合展开卡由调用方定（BallController）。
    var onClick: (() -> Void)?

    /// 装上展开卡的内容视图（内容是谁、吃什么数据由 BallController 说，壳只管摆）。
    func install(_ host: NSView) {
        cardHost?.removeFromSuperview()
        cardHost = host
        host.isHidden = !expanded
        if expanded { installCard() }
        // 没展开时先不摆位：球自己那一块 80×80 的面板里没有卡的位置可给。
    }

    private func installCard() {
        guard let p = panel, let host = cardHost else { return }
        if host.superview !== container { container.addSubview(host) }
        let b = Brand.M.ballDiameter
        let cw = Brand.M.ballCardW, ch = Brand.M.ballCardH
        // 球在面板左边 → 卡摊在球右边（朝向跟它贴的那条边，别默认横排压一条横幅）。
        let onRight = view.frame.minX < cw
        host.frame = NSRect(x: onRight ? b + Self.cardGap : 0, y: 0, width: cw, height: ch)
        host.isHidden = false
        container.frame = NSRect(origin: .zero, size: p.frame.size)
    }

    /// 展开/收起。球的屏幕位置**一点都不能动**（用户刚把它摆在那儿）：
    /// 面板变大之后往哪边长、球在面板里第几格，全部反过来由"球现在在哪"算。
    func setExpanded(_ on: Bool) {
        guard let p = panel, let screen = p.screen ?? NSScreen.main else { expanded = false; return }
        if on == expanded {
            if on { installCard() }
            return
        }
        let b = Brand.M.ballDiameter
        let cw = Brand.M.ballCardW, ch = Brand.M.ballCardH
        let ballHere = ballOrigin()
        expanded = on
        guard on else {
            cardHost?.isHidden = true
            container.frame = NSRect(x: 0, y: 0, width: b, height: b)
            view.setFrameOrigin(.zero)
            // 收起要把面板**尺寸**一起换回来：只挪原点的话，桌面上会留一块 384×260 的
            // 透明面板压着（实测收起后 ball_panel_collapsed_w=384，球还从原地掉下 144 点）——
            // 那块不吃绘制也不报错，只把底下的点击全截走，落档（settle 拿 p.frame 当球）跟着一起歪。
            let back = BallShell.clamp(ballHere, to: screen)
            p.setFrame(NSRect(x: back.x.rounded(), y: back.y.rounded(), width: b, height: b),
                       display: true)
            return
        }
        guard cardHost != nil else { expanded = false; return }
        // 横向：往屏内那一边长。球贴右沿 → 卡摊在左边；贴左沿 → 摊在右边。
        // 盒子统一取 visibleFrame（菜单栏与 Dock 占掉的地方不摊卡）；球那头的 clamp 用的是同一块。
        let fitsRight = ballHere.x + b + Self.cardGap + cw <= screen.visibleFrame.maxX - Self.edgeMargin
        let fitsLeft = ballHere.x - Self.cardGap - cw >= screen.visibleFrame.minX + Self.edgeMargin
        let onRight = fitsRight || !fitsLeft
        var ox = onRight ? ballHere.x : ballHere.x - Self.cardGap - cw
        ox = min(max(ox, screen.visibleFrame.minX + Self.edgeMargin),
                 max(screen.visibleFrame.minX + Self.edgeMargin,
                     screen.visibleFrame.maxX - Self.edgeMargin - (cw + Self.cardGap + b)))
        let relX = min(max(ballHere.x - ox, 0), cw + Self.cardGap)
        // 竖向：球心尽量对齐卡心；卡出界就挪卡，球留在原地（球在卡里的偏移可给 0..ch-b）。
        // 上下都按 visibleFrame：系统按菜单栏给面板封顶，拿 screen.frame 算出来的位置是"看着合法、
        // 落下来被按住"的（本机实测请求 1061、落在 1025，球被顶着往下滑 36 点）；
        // Dock 那一条同理——面板底边压进 Dock 里，Dock 的窗口层级比我们高，卡的下半截就看不见。
        var oy = ballHere.y + b / 2 - ch / 2
        let lo = screen.visibleFrame.minY + Self.edgeMargin
        let hi = max(lo, screen.visibleFrame.maxY - ch)
        oy = min(max(oy, lo), hi)
        p.setFrame(NSRect(x: ox.rounded(), y: oy.rounded(), width: cw + Self.cardGap + b, height: ch),
                   display: true)
        container.frame = NSRect(x: 0, y: 0, width: cw + Self.cardGap + b, height: ch)
        // 回读定偏移：面板真正落在哪儿只有它自己知道，拿实测原点重算球在面板里的第几格，
        // 才算兑现"球一点都不能动"；算出来的偏移容不下时（球贴得太靠上）把面板往下挪，
        // 而不是把球塞进卡里 —— 挪位置系统不会反对，塞球会当场跳。
        let got = p.frame
        let wantRel = ballHere.y - got.minY
        if wantRel < 0 || wantRel > ch - b {
            p.setFrameOrigin(NSPoint(x: got.origin.x,
                                     y: (ballHere.y - min(max(wantRel, 0), ch - b)).rounded()))
        }
        view.setFrameOrigin(NSPoint(x: relX.rounded(),
                                    y: min(max(ballHere.y - p.frame.minY, 0), ch - b).rounded()))
        installCard()
    }

    /// 关一颗球（不是销毁：位置与视图都留着，让路之后再开回来）。
    /// 收起态一起清：下次开回来是 80×80 的球，不许留着"上一回是展开的"这个状态。
    func close() {
        expanded = false
        cardHost?.isHidden = true
        view.setFrameOrigin(.zero)
        container.frame = NSRect(x: 0, y: 0, width: Brand.M.ballDiameter, height: Brand.M.ballDiameter)
        panel?.orderOut(nil)
        panel = nil
    }

    // === 让路（规格 §7：合盖与全屏两种） ===
    /// 全屏问到的三种答案分开：`none` 是"问过，没有"，`unknown` 是"没问成"。
    /// 合成一个 Bool 就会把"没问成"当成"没有"——那是个会悄悄放 balls 出来的洞。
    enum FullscreenState: Equatable {
        case none
        case active(String)       // 那个整屏窗口是谁（印进探针读数，好复核误判）
        case unknown(String)      // 问不到的原因，一句话
    }

    /// 有没有别的 App 正整屏干活：在屏窗口里 layer==0（普通窗口层）、
    /// 尺寸铺满某块屏、且不是自家 pid。
    /// 口径先在这台机器上量过再定（把桌面/程序坞误判成全屏会让球永远出不来）。
    static func fullscreenState() -> FullscreenState {
        let mine = ProcessInfo.processInfo.processIdentifier
        let sizes = NSScreen.screens.map { $0.frame.size }
        guard !sizes.isEmpty else { return .unknown("一块屏都数不到") }
        guard let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID)
                as? [[String: Any]] else {
            return .unknown("CGWindowListCopyWindowInfo 没给结果")
        }
        if list.isEmpty { return .unknown("窗口列表空（这时候多半是问不到，不是真没有）") }
        for w in list {
            guard let pid = w[kCGWindowOwnerPID as String] as? Int, Int32(pid) != mine else { continue }
            guard let layer = w[kCGWindowLayer as String] as? Int, layer == 0 else { continue }
            guard let b = w[kCGWindowBounds as String] as? [String: Any],
                  let ww = b["Width"] as? CGFloat, let hh = b["Height"] as? CGFloat else { continue }
            // 铺满才算：差 1pt 以内按整屏（缩放屏上取整会差这么一点）。
            let full = sizes.contains { abs($0.width - ww) <= 1 && abs($0.height - hh) <= 1 }
            guard full else { continue }
            let name = (w[kCGWindowOwnerName as String] as? String) ?? "?"
            // 桌面那层（Wallpaper/Desktop）不是"有人在全屏干活"，程序坞同理。
            if name == "WindowServer" || name == "Dock" || name == "WallpaperEngine" { continue }
            return .active(name)
        }
        return .none
    }

    /// 让路的理由只有这两条，判定只写在这一个地方：视图、ticker、探针都走它。
    /// `unknown` 时选"露出来"：问不到就把球藏起来，用户看到的是一颗凭空白消失的球。
    static func hideReason(lidClosed: Bool, fullscreen: FullscreenState) -> String? {
        if lidClosed { return "lid" }
        if case .active(let who) = fullscreen { return "fullscreen:\(who)" }
        return nil
    }

    /// 按两条理由摆一次状态，返回**回读到的**那两行（hidden 与 isVisible 由窗口自己说）。
    /// 调用方拿着这个印进探针，不许拿"我以为设成了什么"当读数。
    /// `why` 是理由的完整写法（含 unknown 的原因），单独印一行，别让"为什么藏"混进 0/1 里。
    @discardableResult
    func applyVisibility(lidClosed: Bool, fullscreen: FullscreenState) -> String {
        let reason = BallShell.hideReason(lidClosed: lidClosed, fullscreen: fullscreen)
        if reason != nil {
            panel?.orderOut(nil)
        } else if let p = panel {
            p.orderFront(nil)
        }
        let visible = panel?.isVisible ?? false
        return "hidden=\(reason == nil ? 0 : 1)\nhide_reason=\(reason ?? "none")"
            + "\nvisible=\(visible ? 1 : 0)\nfullscreen_asked=\(BallShell.text(fullscreen))"
    }

    /// 把"问到了什么"原样印出来（含是谁、含为什么没问成），判据才复核得了误判。
    static func text(_ s: FullscreenState) -> String {
        switch s {
        case .none: return "none"
        case .active(let who): return "active(\(who))"
        case .unknown(let w): return "unknown(\(w))"
        }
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
        // 焦点：在球上"点一下"（按下+松开，不带位移）。这一条判的是**球不接手前台**：
        // 点完之后系统认为在前干活的 App 不许是我们自己 —— 抢焦点的悬浮球等于每一次点击都打断别人。
        // 两件事得分开：①得先有个"别人"在前台，前后都读到我们自己是**自证**（什么也没判），
        // 所以先把访达真正推上去，回读确认到位才点，确认不了报 focus_setup=0；
        // ②点完之后前台不许变成我们自己 —— 这一台机器上别的进程随时会换前台（实测：探针跑着跑着
        // 前台从访达变成了终端 App，球一个像素没碰它），所以"换成了别的 App"只报读数、不判红。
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
        // 点那一下必须是**有用**的：展开卡开出来了没有、球有没有被挪位（展开不许动球）。
        let expandedAfter = shell.expanded
        let ballKept = abs(shell.ballOrigin().x - origin0.x) < 1 && abs(shell.ballOrigin().y - origin0.y) < 1
        // 再点一下收回：一条道走两个方向，只判"打得开"等于没判收起。
        send(.leftMouseDown, c)
        send(.leftMouseUp, c)
        let collapsedAgain = !shell.expanded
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
        // 「贴到边」量的是产品落档那块盒子（visibleFrame），不是整屏：Dock 在左边时
        // frame.minX 与球能停的那条边差着一整条 Dock，拿 frame 量会把合格的落位读成没贴边。
        let left = abs(fin.x - (screen.visibleFrame.minX + edgeMargin)) < 1
        let right = abs(fin.x + p.frame.width - (screen.visibleFrame.maxX - edgeMargin)) < 1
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
            // 自己的名字也报出去：判据那边不许靠猜"我们叫啥"来认焦点有没有被球抢走。
            // （NSApp.isActive 在这儿没用：accessory + 非激活面板下它前后都读 1，量不到东西。）
            "focus_mine=\(mine)",
            "click_became_key=\(clickedKey)",
            "click_expanded=\(expandedAfter ? 1 : 0)",
            "click_ball_moved=\(ballKept ? 0 : 1)",
            "click_collapsed_again=\(collapsedAgain ? 1 : 0)",
            "card_size=\(Int(Brand.M.ballCardW.rounded()))x\(Int(Brand.M.ballCardH.rounded()))",
        ]
    }

    /// 松手那一下：贴着最近的那条竖边落档，再把位置写盘。
    /// 朝向要跟它贴的那条边（展开卡朝哪边摊开由这一条决定），不许默认横排压一条横幅。
    func settle() {
        setExpanded(false)     // 落档判的是那颗球贴哪条边，不是那一整块 380×260
        guard let p = panel, let screen = p.screen ?? NSScreen.main else { return }
        let f = p.frame        // 收起态下面板就是球
        let mid = screen.frame.midX
        // 落档只挑左右；竖向整个交给 clamp 一处。这一条是拖完松手真正写盘的那一下，
        // 自己再算一遍盒子就是 clamp 的第二副本 —— 两处不一致时 clamp 白修，
        // 球照样停在菜单栏或 Dock 压住的那条带子里（展开卡在那儿摊不开）。
        let x = f.midX < mid ? screen.visibleFrame.minX + BallShell.edgeMargin
                             : screen.visibleFrame.maxX - f.width - BallShell.edgeMargin
        let o = BallShell.clamp(NSPoint(x: x, y: f.origin.y), to: screen)
        p.setFrameOrigin(NSPoint(x: o.x.rounded(), y: o.y.rounded()))
        save()
    }

    /// 存的是**球**在屏幕内的偏移：外接屏被拔掉时这条记录按屏号作废（restoreOrigin 判）。
    func save() {
        guard panel != nil, let screen = panel?.screen ?? NSScreen.main else { return }
        let bo = ballOrigin()
        let num = (screen.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value ?? 0
        let x = (bo.x - screen.frame.minX).rounded()
        let y = (bo.y - screen.frame.minY).rounded()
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

    /// 不许把球拖到摸不着的地方：整颗圆都得留在**看得见、点得着**的那块里。
    /// 用的是 visibleFrame，与展开卡算边界那块**同一个盒子**（见 setExpanded）——
    /// 球要是能停在菜单栏或 Dock 压住的那两条带子里，卡在那儿就摊不开：面板被系统按回可视区，
    /// 球被顶着跳走，"点开不许动球"这句当场失效。两头各用一个盒子，修一个也漏一个。
    static func clamp(_ p: NSPoint, to screen: NSScreen?) -> NSPoint {
        guard let s = screen ?? NSScreen.main else { return p }
        let w = Brand.M.ballDiameter
        return NSPoint(x: min(max(p.x, s.visibleFrame.minX + edgeMargin), s.visibleFrame.maxX - w - edgeMargin),
                       y: min(max(p.y, s.visibleFrame.minY + edgeMargin), s.visibleFrame.maxY - w - edgeMargin))
    }

    /// 同上，但传的是**面板**原点：展开卡开着时面板比球大，clamp 的仍然是那颗球。
    static func clampPanelOrigin(_ o: NSPoint, ballRel: NSPoint, to screen: NSScreen?) -> NSPoint {
        let b = BallShell.clamp(NSPoint(x: o.x + ballRel.x, y: o.y + ballRel.y), to: screen)
        return NSPoint(x: b.x - ballRel.x, y: b.y - ballRel.y)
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
func runBallProbe(_ read: BallRead, secs: Double, drag: Bool, hide: String? = nil) -> Never {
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
        var out = opened ? shell.probe(spec: Shell.colorSpec(), drag: drag)
                         : "panel=open-failed\n"
        if let h = hide, opened { out += "\n" + hideSequence(shell, injected: h) }
        let file = ProcessInfo.processInfo.environment["STEWARD_PROBE_OUT"] ?? "/tmp/steward-ball-probe.txt"
        try? out.write(toFile: file, atomically: true, encoding: .utf8)
        print(out, terminator: "")
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + secs) { NSApp.terminate(nil) }
    app.run()
    exit(0)
}

/// 让路三段量一遍：不藏 → 按注入的那条藏 → 再放回来。
/// 只测"藏"是不够的 —— 一颗藏了就不回来的球，比不藏更坏。
func hideSequence(_ shell: BallShell, injected: String) -> String {
    func one(_ tag: String, _ lid: Bool, _ fs: BallShell.FullscreenState) -> String {
        shell.applyVisibility(lidClosed: lid, fullscreen: fs)
            .split(separator: "\n")
            .map { "hide_\(tag)_\($0)" }
            .joined(separator: "\n") + "\n"
    }
    var out = "fullscreen_real=\(BallShell.text(BallShell.fullscreenState()))\n"
    out += one("none", false, .none)
    switch injected {
    case "lid": out += one("case", true, .none)
    case "fullscreen": out += one("case", false, .active("探针注入"))
    // auto＝不注入，让检测自己答。正例（旁边真有一颗整屏窗口）与负例（日常桌面）
    // 都走这一档：只看日常那趟读到 none，分不清"真的没有"和"永远读不到"。
    case "auto": out += one("case", false, BallShell.fullscreenState())
    default: out += "hide_case_bad=\(injected)\n"
    }
    out += one("back", false, .none)
    return out
}

