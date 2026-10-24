import AppKit
import SwiftUI

// 悬浮球的产品侧：一颗能点开的球 = 读数面（Ball.swift）+ 展开卡（这里）+ 生死与让路（BallController）。
//
// 三条不许破的口径：
// 1) 卡片上的每一个字都来自已有的判定（liveReads / panelCopy / StatsSnapshot），这里一个字都不判；
// 2) 不做退出/强杀按钮（规格 §7：那是 S2 的两档处置，本批一颗都不摆）；
// 3) 开关回读：用户要的那一档与实测那颗窗口在不在，分开印，不许拿"我设过了"当结果。

struct BallCard: View {
    @ObservedObject var model: Model
    let onAction: (Action) -> Void
    let onOpenWindow: () -> Void
    let onCollapse: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 6) {
                MarkColor(height: 13)
                Text("实时").font(Brand.F.h4).foregroundColor(Brand.C.gan)
                Spacer(minLength: 0)
                CardTapView(title: "收起", id: "ballCollapse", style: .plain,
                            color: Brand.ns(Brand.C.mutedRaw), font: Brand.NSF.caption,
                            action: onCollapse).fixedSize()
            }
            // 三个维度各自一行：名字与数并排，扫一眼就是一条。
            ForEach(Array(model.liveTitles.enumerated()), id: \.offset) { _, t in
                HStack(alignment: .top, spacing: 6) {
                    Text(t.label).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        .frame(width: 58, alignment: .leading)
                    Text(t.value).font(Brand.F.mono).foregroundColor(Brand.C.ink)
                        .lineLimit(2).multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                }
            }
            Divider().overlay(Brand.C.lineSoft)
            Text(ballProcCaption(model.statsRead)).font(Brand.F.caption)
                .foregroundColor(Brand.C.muted)
                .fixedSize(horizontal: false, vertical: true)
            // 三名不是五名：卡高按规格写死 260，五名连标题把底下那排按钮挤出卡外（截图实测）。
            // 五名在主窗口那一页给全，这里给"瞟一眼"的三名。
            // 每行前面那颗点是 ball-proc 身份的真 NSView：探针数得出这一列到底铺了几行，
            // 只靠 reads 分不出"榜到了模型"和"人看见了这一列"。
            ForEach(Array(ballProcLines(model.statsRead, limit: 3).enumerated()), id: \.offset) { _, l in
                HStack(alignment: .top, spacing: 5) {
                    SolidPad(raw: Brand.C.lineRaw, id: "ball-proc")
                        .frame(width: 4, height: 4)
                        .clipShape(Circle())
                        .padding(.top, 4)
                    Text(l).font(Brand.F.monoMicro).foregroundColor(Brand.C.ink2).lineLimit(1)
                }
            }
            Spacer(minLength: 0)
            // 守护那一句直接吃 panelCopy 的结果：判定只在 Status.swift 一处。
            Text(model.copy?.lidLine ?? "读不到（核心没答）")
                .font(Brand.F.caption).lineSpacing(Brand.L.caption)
                .foregroundColor(Brand.C.muted).fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 8) {
                // 时长走筛过的第一档（60 分钟）：球上只给"要/不要"，挑时长去主窗口那三档。
                CardTapView(
                    title: model.copy?.lidAction ?? "状态读不到时不动手",
                    id: "ballLid", style: .primary,
                    color: Brand.ns(Brand.C.onXiRaw), font: Brand.NSF.ui,
                    enabled: ballLidActionable(model.copy, busy: model.busy)
                ) {
                    if let c = model.copy { onAction(c.canEnable ? .lidOn(minutes: c.lidSlots.first ?? 60) : .lidOff) }
                }.fixedSize()
                CardTapView(title: "主窗口", id: "ballMain", style: .plain,
                            color: Brand.ns(Brand.C.ink2Raw), font: Brand.NSF.caption,
                            action: onOpenWindow).fixedSize()
            }
        }
        .padding(10)
        .frame(width: Brand.M.ballCardW, height: Brand.M.ballCardH, alignment: .topLeading)
        .background(SolidPad(raw: Brand.C.cardRaw, id: "ballCard"))
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

// === 卡上那颗"可按的东西"：真 AppKit 视图 ===
// 为什么不用 SwiftUI 的 Button：验收要**按身份找到它、拿它自己那块矩形点一下**，
// 而 SwiftUI 的标识落不到 NSView 上（Window.swift 那条实测），无障碍树在这块面板里也是空的
// —— 实测 elements=0、树里只有 NSHostingView 一层，读不到按钮的位置，也就判不了"用户点它有没有用"。
// 球面那颗已经证明这条面板收得到真点击，所以卡上用同一个机制：按下与抬起都落在自己这一块内＝一次按。
final class CardTap: NSView {
    enum Style { case plain, primary }

    var title: String { didSet { invalidateIntrinsicContentSize(); needsDisplay = true } }
    /// 按不动的那一颗不许接鼠标：点了没反应比不出现更费解（G 页与卡上的禁用同一条口径）。
    var tapEnabled = true { didSet { needsDisplay = true; window?.invalidateCursorRects(for: self) } }
    var action: (() -> Void)?

    private let style: Style
    private let color: NSColor
    private let font: NSFont
    private var pressed = false

    init(title: String, id: String, style: Style, color: NSColor, font: NSFont) {
        self.title = title
        self.style = style
        self.color = color
        self.font = font
        super.init(frame: .zero)
        setAccessibilityIdentifier(id)
    }
    required init?(coder: NSCoder) { fatalError("不走 xib") }

    override var isFlipped: Bool { true }
    override var acceptsFirstResponder: Bool { false }   // 面板不能成 key，别装作能接键盘
    override func hitTest(_ p: NSPoint) -> NSView? { tapEnabled ? super.hitTest(p) : nil }

    private var pad: NSSize {
        style == .primary ? NSSize(width: Brand.M.gap, height: 7) : NSSize(width: 3, height: 3)
    }

    override var intrinsicContentSize: NSSize {
        let t = (title as NSString).size(withAttributes: [.font: font])
        return NSSize(width: (t.width + pad.width * 2).rounded(.up),
                      height: (t.height + pad.height * 2).rounded(.up))
    }

    override func draw(_ dirty: NSRect) {
        if style == .primary {
            Brand.ns(Brand.C.xiRaw, pressed ? 0.75 : 1).setFill()
            NSBezierPath(roundedRect: bounds, xRadius: Brand.M.radiusButton,
                         yRadius: Brand.M.radiusButton).fill()
        }
        let attrs: [NSAttributedString.Key: Any] = [
            .font: font,
            .foregroundColor: color.withAlphaComponent(tapEnabled ? (pressed ? 0.7 : 1) : 0.4),
        ]
        let sz = (title as NSString).size(withAttributes: attrs)
        (title as NSString).draw(at: NSPoint(x: (bounds.width - sz.width) / 2,
                                             y: (bounds.height - sz.height) / 2),
                                 withAttributes: attrs)
    }

    override func resetCursorRects() {
        if tapEnabled { addCursorRect(bounds, cursor: .pointingHand) }
    }

    override func mouseDown(with e: NSEvent) {
        guard tapEnabled else { return }
        pressed = true
        needsDisplay = true
    }

    override func mouseUp(with e: NSEvent) {
        // 抬起在块外＝这一按作废（按下后拖走的人不是要按它）。
        let inside = bounds.contains(convert(e.locationInWindow, from: nil))
        pressed = false
        needsDisplay = true
        guard tapEnabled, inside else { return }
        action?()
    }
}

/// 把 CardTap 接进 SwiftUI 的排版里。动作经 coordinator 转一手：
/// SwiftUI 每次重绘都换新结构，视图上那条闭包必须是**当下**这一份的，不许留着第一份。
struct CardTapView: NSViewRepresentable {
    let title: String
    let id: String
    let style: CardTap.Style
    let color: NSColor
    let font: NSFont
    var enabled: Bool = true
    let action: () -> Void

    final class Box { var action: () -> Void = {} }

    func makeCoordinator() -> Box { Box() }

    func makeNSView(context: Context) -> CardTap {
        let v = CardTap(title: title, id: id, style: style, color: color, font: font)
        let box = context.coordinator
        box.action = action
        v.tapEnabled = enabled
        v.action = { box.action() }
        return v
    }

    func updateNSView(_ v: CardTap, context: Context) {
        context.coordinator.action = action
        v.title = title
        v.tapEnabled = enabled
    }
}

/// 谁在烧那一列的标题。核心把榜降了一档（`--procs-every`，默认 5 秒），
/// 沿用上一份时年龄必须跟着上屏：不许把 4 秒前的排行印成"这一秒谁在烧"。
/// 年龄没报（旧核心、手写夹具）按不写处理——那是"不知道"，不是"0 秒前"。
func ballProcCaption(_ r: Read<StatsSnapshot>) -> String {
    let base = "谁在烧（ps 前 3 名）"
    guard case .value(let s) = r, !s.procs.isEmpty, let age = s.procsAgeSec, age >= 2 else { return base }
    return base + "，这一列是 \(String(format: "%.0f", age)) 秒前取的"
}

/// 谁在烧：卡片只有 260 高，一行一名，名字截断、数不截断。
/// 读不到那一档照核心口径说"读不到（为什么）"，不许留一行空白看着像"没人在烧"。
func ballProcLines(_ r: Read<StatsSnapshot>, limit: Int) -> [String] {
    switch r {
    case .value(let s):
        guard !s.procs.isEmpty else {
            return [s.procsError.map { "读不到（\($0)）" } ?? "这一轮没取进程榜"]
        }
        return s.procs.prefix(limit).map { p in
            "\(String(p.comm.prefix(18))) \(String(format: "%.1f", p.cpuPct))% \(String(format: "%.0f", p.memPct))%"
        }
    case .broken(let why): return ["读不到（\(why)）"]
    case .none: return ["读不到（还没取到实采）"]
    }
}

/// G 页那一行怎么说、灯是哪一档 —— "要不要球"与"球到底在不在"是两件事，判定只写在这一处。
/// 关着是正常状态（不点灯）；要了却没出来分两种：正在让路（看着办）与没让路还开不出来（缺陷）。
func ballState(_ wanted: Bool, _ shown: Bool, yielding: String?) -> (line: String, tone: Tone?) {
    if !wanted { return ("这一档存在本机：装完软件时球不在，要人自己开。", nil) }
    if shown { return ("实测球在屏上。", .good) }
    if let y = yielding {
        return ("球要开着，正给\(yieldText(y))让路：那件事一结束它自己回来。", .watch)
    }
    return ("要开了，但实测屏上没有这颗球 —— 这是缺陷，不是「没点上」。", .bad)
}

/// 让路理由的机器键翻成人话（键本身仍按机器可读的原样进探针，不许在这里改口径）。
private func yieldText(_ key: String) -> String {
    if key == "lid" { return "合盖" }
    if key.hasPrefix("fullscreen:") { return "别人正在全屏（\(key.dropFirst("fullscreen:".count))）" }
    return key
}

/// 那颗按钮能不能按：判定在 panelCopy 一处（canEnable/canDisable 已经含守卫条件），
/// 这里只把"忙不忙 + 有没有可做的动作"合成一个布尔，视图里不许再判一次。
func ballLidActionable(_ c: PanelCopy?, busy: Bool) -> Bool {
    !busy && (c.map { $0.canEnable || $0.canDisable } ?? false)
}

/// 球的生死：G 页那颗开关说"要不要"，这里负责真开真关 + 每 2 秒问一次要不要让路。
final class BallController {
    let shell = BallShell()
    static let enabledKey = "ball.enabled"

    private weak var model: Model?
    private var sub: UUID?
    private var ticker: Timer?
    /// 最近一次问到的让路理由（nil＝没在让路）。印进探针，别拿"我以为"当读数。
    private(set) var yielding: String?
    private(set) var lastVisibility: String = "还没问过"
    /// 状态还没回来时按"没合盖"处理：宁可让球露出来，也不凭一个空读数把它藏掉。
    private var lidClosedNow: Bool { model?.status?.lidClosed ?? false }

    /// 用户要的那一档（存盘的意图），与**实测**那颗在不在屏上是两件事。
    static var wanted: Bool {
        get { UserDefaults.standard.bool(forKey: enabledKey) }
        set { UserDefaults.standard.set(newValue, forKey: enabledKey) }
    }

    var isOn: Bool { shell.isOpen }
    var isShown: Bool { shell.panel?.isVisible ?? false }

    func install(model: Model, onAction: @escaping (Action) -> Void,
                 onOpenWindow: @escaping () -> Void, onBallChanged: @escaping () -> Void) {
        self.model = model
        let host = NSHostingView(rootView: BallCard(model: model,
                                                    onAction: onAction,
                                                    onOpenWindow: onOpenWindow,
                                                    onCollapse: { [weak self] in self?.shell.setExpanded(false) }))
        host.frame = NSRect(x: 0, y: 0, width: Brand.M.ballCardW, height: Brand.M.ballCardH)
        shell.install(host)
        shell.onClick = { [weak self] in
            guard let self else { return }
            self.shell.setExpanded(!self.shell.expanded)
            onBallChanged()
        }
        // 球的数只吃这一条流：每个点直接换球面读数，界面不另起一趟采。
        sub = StatStream.shared.subscribe { [weak self] r in
            guard let self, self.shell.isOpen else { return }
            self.shell.view.read = ballRead(r)
        }
    }

    /// 开/关一颗球，返回**回读**的那一句（visible 由窗口自己说）。
    @discardableResult
    func setWanted(_ on: Bool) -> String {
        BallController.wanted = on
        if on {
            StatStream.shared.retain()
            shell.open()
            startTicker()
        } else {
            shell.close()
            stopTicker()
            StatStream.shared.release()
        }
        // 意图与实测不一致时不许静默：这一句要给人看见（球开不出来是产品缺陷，不是"没点着"）。
        return on == isShown
            ? (on ? "球已开（实测在屏）" : "球已关（实测不在屏）")
            : "按下去了，但实测球\(on ? "没出现在屏上" : "还在屏上")"
    }

    /// 让路 + 读数刷新：合盖与全屏两种理由，判定在 BallShell.hideReason 一处。
    func tick() {
        guard shell.isOpen else { return }
        let lid = lidClosedNow
        let fs = BallShell.fullscreenState()
        yielding = BallShell.hideReason(lidClosed: lid, fullscreen: fs)
        lastVisibility = shell.applyVisibility(lidClosed: lid, fullscreen: fs)
            .replacingOccurrences(of: "\n", with: " ")
    }

    private func startTicker() {
        ticker?.invalidate()
        ticker = Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in self?.tick() }
        tick()
    }

    private func stopTicker() {
        ticker?.invalidate()
        ticker = nil
    }

    /// 探针：这一颗到底是开着、让路藏着、还是根本没开。三档分得开才判得了"让路会回来"。
    func probe() -> String {
        """
        ball_wanted=\(BallController.wanted ? 1 : 0)
        ball_open=\(shell.isOpen ? 1 : 0)
        ball_visible=\(shell.panel?.isVisible ?? false ? 1 : 0)
        ball_expanded=\(shell.expanded ? 1 : 0)
        ball_yield=\(yielding ?? "none")
        ball_lid=\(lidClosedNow ? 1 : 0)
        ball_last=\(lastVisibility)
        """
    }
}
