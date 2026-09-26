import SwiftUI
import Foundation

// 主窗口：左栏十组 + 右侧台面/内容区（规格 §6）。
//
// 这里一个字都不判：四格读数来自 surfaceReads，面板文案来自 panelCopy，
// 台账那行"未还原"来自 ledgerLines。视图只摆字、只把点击翻译成一个 Action。
//
// 两条硬约束：
// 1) 未做的八组**零控件**（机判 buttons=0），不许出现按不动的假开关；
// 2) 关窗只是 orderOut，守护与断言一律不动。

// === 铺面：由 AppKit 自己铺的实色 ===
// 为什么不用 `.background(Brand.C.shaft)` 就完事：SwiftUI 那一侧写的
// `.accessibilityIdentifier` **落不到 NSView 上**（本机实测：整棵视图树 199 个视图、
// NSButton 三颗、带身份的零个），于是"按身份找控件、采它自己的像素"这条判据没有立足点 ——
// 读回来一律是 missing，看着像"界面没铺色"，其实是探针瞎。
// 换成一条真 NSView：色值仍然只有 Brand 里那一处，探针采的是这块面自己的像素。
struct SolidPad: NSViewRepresentable {
    let raw: UInt32
    let id: String
    var alpha: CGFloat = 1

    func makeNSView(context: Context) -> NSView {
        let v = NSView()
        v.wantsLayer = true
        paint(v)
        return v
    }

    func updateNSView(_ v: NSView, context: Context) { paint(v) }

    private func paint(_ v: NSView) {
        v.layer?.backgroundColor = NSColor(hex: raw, alpha: alpha).cgColor
        v.setAccessibilityIdentifier(id)
    }
}

// === 十组：A/G 可进，其余灰显 + mono 角标"未做" ===
struct NavGroup: Identifiable {
    let code: String        // A~J，与能力矩阵同号
    let title: String
    let done: Bool
    let note: String        // 这一组将来管什么
    let batch: String       // 排第几批
    let canDoNow: String    // 现在这台软件已经能答的那半问
    var id: String { code }
}

// 批次口径抄 specs/2026-09-26-steward-s1c §2 的全局批次地图，别在这里另起一套。
let navGroups: [NavGroup] = [
    NavGroup(code: "A", title: "运行与守护", done: true, note: "", batch: "", canDoNow: ""),
    NavGroup(code: "B", title: "进程与启动项", done: false,
             note: "进程树与归组、孤儿进程识别与两档处置、登录项与后台常驻审计。",
             batch: "S2", canDoNow: "这一页现在只答得上「谁在阻止休眠」那一条（A 页的实测断言）。"),
    NavGroup(code: "C", title: "空间与垃圾", done: false,
             note: "空间地图、缓存与开发垃圾、本地快照。",
             batch: "S2", canDoNow: "磁盘剩多少读得到（实采那块），但这一批一颗清理按钮都不摆。"),
    NavGroup(code: "D", title: "装与卸", done: false,
             note: "装前/装后快照追残留、批量卸载、多版本、软件中心。",
             batch: "S3", canDoNow: "现在能动的只有本产品自己的常驻核心（A 页那颗）。"),
    NavGroup(code: "E", title: "网络", done: false,
             note: "流量与连接表、端口冲突、DNS 与代理体检。",
             batch: "S4", canDoNow: "网速是实采读数（台面与折线），连接表还没有。"),
    NavGroup(code: "F", title: "体检与修复", done: false,
             note: "按症状的规则引擎，改完能回滚。",
             batch: "S4", canDoNow: "动过哪些系统项、还原了没有 —— A 页下面那份台账就是它的底。"),
    NavGroup(code: "G", title: "界面与悬浮球", done: true, note: "", batch: "", canDoNow: ""),
    NavGroup(code: "H", title: "桌面与窗口", done: false,
             note: "多桌面与窗口布局整理。",
             batch: "S3", canDoNow: "这一批在这里没有可做的；回到菜单栏的入口在标题栏右侧。"),
    NavGroup(code: "I", title: "硬件与外设", done: false,
             note: "SMART、坏点、外设、耗电与唤醒源体检。",
             batch: "S5", canDoNow: "电源与电量走 status 那份实测值（合盖保护的守卫条件之一）。"),
    NavGroup(code: "J", title: "安全", done: false,
             note: "流氓软件特征、主页劫持、签名异常、自启来源审计。",
             batch: "S5", canDoNow: "这一批一条都不做，也不留半颗控件。"),
]

final class Nav: ObservableObject {
    @Published var selection: String = "A"
}

struct MainWindow: View {
    @ObservedObject var model: Model
    @ObservedObject var nav: Nav
    let onAction: (Action) -> Void
    let onBackToMenuBar: () -> Void

    var body: some View {
        HStack(spacing: 0) {
            Sidebar(nav: nav)
                .frame(width: Brand.M.navWidth)
            VStack(spacing: 0) {
                Deck(model: model)
                // 不套这一层 GeometryReader，内容区会按"内容的理想宽"铺：
                // 实测宿主 1040 宽，SwiftUI 却铺出 1203（左栏被推到 x=-82，右边整列在窗外）。
                // GeometryReader 只吃给它的尺寸、不自带理想宽，滚动区于是拿到一个确定的宽度，
                // 里面的长句就在格内折行，不再顶穿窗口。
                GeometryReader { geo in
                    ScrollView {
                        VStack(alignment: .leading, spacing: Brand.M.gap) {
                            if nav.selection == "A" { runPage }
                            else if nav.selection == "G" { uiPage }
                            else { placeholderPage }
                        }
                        .padding(Brand.M.gap)
                        .frame(width: geo.size.width, alignment: .leading)
                    }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Brand.C.canvas)
            .overlay(alignment: .topTrailing) {
                // 没有 Dock 图标的代价：关窗之后要有一条回得来的路（规格 §4）。
                Button("回菜单栏", action: onBackToMenuBar)
                    .buttonStyle(.plain)
                    // 这颗压在深底台面上：muted 是给浅底用的，深底上读不出来。
                    .font(Brand.F.caption).foregroundColor(Brand.C.faint)
                    .padding(.trailing, Brand.M.gap)
                    .padding(.top, Brand.M.titleStrip)
            }
        }
        .background(Brand.C.canvas)
        // NSHostingView 会把内容压在标题栏底下（实测内容高 692 = 720-28），
        // 顶上那一条露的是窗口底色 —— 深底在红绿灯下面断一截。让内容铺满，
        // 让开红绿灯那一条由各视图自己的 titleStrip 负责。
        .ignoresSafeArea()
    }

    // === A 运行与守护 ===
    // 两列：左边那颗面板是按 380 的菜单栏 popover 排的，摊到 752 的整宽里右半边全空
    // （截图实测：一张卡占满宽、内容只用到左六成）。左右各一列，卡片才填得住这 824。
    @ViewBuilder private var runPage: some View {
        HStack(alignment: .top, spacing: Brand.M.gap) {
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                Card(title: "合盖与休眠", tone: model.copy?.lidTone, toneId: "lid") {
                    Panel(model: model, onAction: onAction, width: nil, showHeader: false)
                }
                Card(title: "动作台账", tone: ledgerTone(model.ledgerRead), toneId: "ledger") {
                    LedgerBlock(model: model)
                }
            }
            .frame(maxWidth: .infinity, alignment: .topLeading)

            Card(title: "实采详情") { LiveDetail(model: model) }
                .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .frame(maxWidth: .infinity, alignment: .top)
    }

    // === G 界面与悬浮球 ===
    @ViewBuilder private var uiPage: some View {
        Card(title: "开机常驻") {
            VStack(alignment: .leading, spacing: 6) {
                Text(model.copy?.agentLine ?? "读不到（还没取到状态）")
                    .font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(Brand.C.ink)
                    .textSelection(.enabled)
                Button(model.copy?.agentAction ?? "状态读不到时不动手") {
                    onAction((model.copy?.agentInstalled ?? false) ? .uninstallAgent : .installAgent)
                }
                .disabled(model.busy || model.copy == nil)
                .buttonStyle(XiButton())
            }
        }
        Card(title: "深浅色") {
            Text("这一版钉在品牌的浅色一套上（色值只在 Brand.swift 一处）。系统切到深色时界面不跟着变深："
                 + "品牌还没出深色档的 token，跟着系统走只会变半深半浅，控件深、我们铺的面还是浅，"
                 + "看着像坏了一半。深色版排在后面的批次。")
                .font(Brand.F.note).lineSpacing(Brand.L.note)
                .foregroundColor(Brand.C.muted)
                .textSelection(.enabled)
        }
        Card(title: "悬浮性能球") {
            // 第三批才落地：这一屏就一行字，一颗控件都不摆（摆了就是假开关）。
            Text("排在下一批（S1-c 第三批）：直径 80 的球，里面 CPU 环 + 内存弧 + 网速箭头，默认关。"
                 + "这一屏现在不放开关 —— 一颗按了不动的开关不如不放。")
                .font(Brand.F.note).lineSpacing(Brand.L.note)
                .foregroundColor(Brand.C.muted)
        }
    }

    // === 未做的八组：一行说明 + 排第几批 + 现在能做什么，零控件 ===
    @ViewBuilder private var placeholderPage: some View {
        let g = navGroups.first { $0.code == nav.selection }
        Card(title: "\(g?.code ?? "") · \(g?.title ?? "")") {
            VStack(alignment: .leading, spacing: 8) {
                Text(g?.note ?? "")
                    .font(Brand.F.body).lineSpacing(Brand.L.body).foregroundColor(Brand.C.ink)
                Text("排在 \(g?.batch ?? "") 批。")
                    .font(Brand.F.mono).foregroundColor(Brand.C.xiInk)
                Text(g?.canDoNow ?? "")
                    .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                Text("这一页没有可按的东西 —— 没做的功能不摆假控件。")
                    .font(Brand.F.caption).foregroundColor(Brand.C.faint)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

// === 左栏 ===
private struct Sidebar: View {
    @ObservedObject var nav: Nav

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // 深底上必须用反白版标志，并且先铺实色底板（手册第五节）。
            HStack(spacing: 8) {
                MarkColor(height: 22)
                VStack(alignment: .leading, spacing: 1) {
                    Text(Brand.productName).font(Brand.F.ui).fontWeight(.semibold)
                        .foregroundColor(Brand.C.inkLit)
                    Text("昱弘智能").font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, Brand.M.padCardH)
            .padding(.vertical, Brand.M.gap)
            // 红绿灯压在左栏上：标志得让开那一条，不然叠在按钮底下。
            .padding(.top, Brand.M.titleStrip)

            ForEach(navGroups) { g in
                Button { if g.done { nav.selection = g.code } } label: {
                    HStack(spacing: 8) {
                        Text(g.code).font(Brand.F.monoMicro)
                            .foregroundColor(g.done ? Brand.C.xiLit : Brand.C.faint)
                            .frame(width: 14, alignment: .leading)
                        Text(g.title).font(Brand.F.ui)
                            .foregroundColor(g.done ? Brand.C.inkLit : Brand.C.faint)
                        Spacer(minLength: 0)
                        if !g.done {
                            Text("未做").font(Brand.F.monoMicro)
                                .foregroundColor(Brand.C.faint)
                                .padding(.horizontal, 5).padding(.vertical, 1)
                                .background(Brand.C.shaft2)
                                .cornerRadius(Brand.M.radiusBadge)
                        }
                    }
                    .padding(.horizontal, Brand.M.padCardH)
                    .frame(height: Brand.M.rowHeight + 4)
                    // 每一行自己是一块面：探针按 nav-<组号> 数"左栏真渲染出几行"，
                    // 不读 navGroups 自己（那样数组有几条就绿几条，等于没判）。
                    .background(SolidPad(raw: nav.selection == g.code ? Brand.C.shaft2Raw : Brand.C.shaftRaw,
                                         id: "nav-\(g.code)"))
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!g.done)
            }
            Spacer(minLength: 0)
            Text("v0.1 · 数据只落本机，不上传")
                .font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                .padding(Brand.M.padCardH)
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .background(SolidPad(raw: Brand.C.shaftRaw, id: "sidebar"))
    }
}

// === 台面：曦金呼吸点 + 四格实测读数 ===
// 四格走 2×2 网格，不是一排四列：一排四列时每格的**最小宽度**会顶着窗口撑
// （实测整棵内容树 1055 宽、左栏从 x=-8 起、台面右边被切在窗外）。
// 网格的列有下限，文字在格内折行，撑不走窗口。
struct Deck: View {
    @ObservedObject var model: Model

    private let cols = [GridItem(.flexible(minimum: 140), spacing: Brand.M.gap),
                        GridItem(.flexible(minimum: 140), spacing: Brand.M.gap)]

    var body: some View {
        HStack(alignment: .top, spacing: Brand.M.gap) {
            VStack(alignment: .leading, spacing: 4) {
                XiBreath()
                Text("守护在看着").font(Brand.F.caption).foregroundColor(Brand.C.faint)
            }
            .frame(width: 74, alignment: .leading)

            if let cells = model.surface {
                LazyVGrid(columns: cols, alignment: .leading, spacing: Brand.M.gap) {
                    ForEach(Array(cells.enumerated()), id: \.offset) { _, raw in
                        cell(raw)
                    }
                }
            } else {
                Text(model.error.map { "读不到（\($0)）" } ?? "正在对账…")
                    .font(Brand.F.note).foregroundColor(Brand.C.alarmLit)
                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, Brand.M.padCardH)
        .padding(.vertical, Brand.M.gap)
        // 标题栏是透明的、内容顶到边上：让开红绿灯那一条，不然台面第一行字压在标题栏底下。
        .padding(.top, Brand.M.titleStrip)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(SolidPad(raw: Brand.C.shaftRaw, id: "deck"))
    }

    private func cell(_ raw: String) -> some View {
        let kv = raw.split(separator: "=", maxSplits: 1).map(String.init)
        return VStack(alignment: .leading, spacing: 3) {
            Text(kv.first ?? "").font(Brand.F.caption).foregroundColor(Brand.C.faint)
            Text(kv.count > 1 ? kv[1] : raw)
                .font(Brand.F.note).lineSpacing(Brand.L.note)
                .foregroundColor(Brand.C.inkLit)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// 曦金呼吸点：它是"守护在看着"的品牌记号，**不是状态色**（手册：曦金禁作状态色）。
// 好坏由那四格自己的字说，这里只表"活着"。系统开了减弱动态效果就不再呼吸。
private struct XiBreath: View {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        TimelineView(.animation(minimumInterval: 0.2)) { tl in
            let phase = tl.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 2.4) / 2.4
            let k = reduceMotion ? 1.0 : 0.62 + 0.38 * (0.5 + 0.5 * sin(phase * 2 * .pi))
            Circle().fill(Brand.C.xi).opacity(k)
        }
        .frame(width: 12, height: 12)
    }
}

// === 卡片 ===
// 标题右侧那颗点是**判定**给的颜色（Status.swift / Metrics.swift），视图只把它铺上；
// 没有可判的状态就不点灯（有内容才现身），也不许在这里补一个"看着安全"的绿。
struct Card<Content: View>: View {
    let title: String
    var tone: Tone? = nil
    var toneId: String = ""
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: Brand.M.gap) {
            HStack(spacing: 7) {
                Text(title).font(Brand.F.h4).foregroundColor(Brand.C.gan)
                if let t = tone {
                    SolidPad(raw: tonePad(t), id: "state-\(toneId)")
                        .frame(width: 8, height: 8)
                        .clipShape(Circle())
                }
                Spacer(minLength: 0)
            }
            content
        }
        .padding(.horizontal, Brand.M.padCardH)
        .padding(.vertical, Brand.M.padCardV)
        .frame(maxWidth: .infinity, alignment: .leading)
        // 卡面自己是一块真 NSView：探针在这上面采一个像素，品牌卡面铺没铺上白看像素不看代码。
        .background(SolidPad(raw: Brand.C.cardRaw, id: "card"))
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

// 主行动点：品牌里"主要的那一颗"是曦金底 + 深墨字。
// 状态好坏一律不许用这个色（曦金禁作状态色）。
struct XiButton: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(Brand.F.ui).foregroundColor(Brand.C.onXi)
            .padding(.horizontal, Brand.M.gap).padding(.vertical, 7)
            .background(SolidPad(raw: Brand.C.xiRaw, id: "mainAction",
                                 alpha: configuration.isPressed ? 0.75 : 1))
            .cornerRadius(Brand.M.radiusButton)
    }
}

// === 实采详情：三条折线 + 前 5 名进程 ===
struct LiveDetail: View {
    @ObservedObject var model: Model

    private static let metricCols = (0..<3).map { _ in
        GridItem(.flexible(minimum: 110), spacing: Brand.M.gap)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: Brand.M.gap) {
            // 三条折线走网格、槽宽跟着格子走：写死 210 的槽让这一列最小宽 662，
            // 两列布局里它把左边那列挤到 222（实测），右边还溢出窗口外。
            LazyVGrid(columns: Self.metricCols, alignment: .leading, spacing: Brand.M.gap) {
                ForEach(Array(model.liveTitles.enumerated()), id: \.offset) { i, t in
                    // 名字一行、数一行：label 与数并排时，"网速 [en0]"＋"10 KB/s / 11 KB/s"
                    // 在两列的窄格里各自折行，三格高度不齐（截图实测第三格被顶高一行）。
                    VStack(alignment: .leading, spacing: 4) {
                        Text(t.label).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        // 折行不截断：网速那格是"7 KB/s / 91 KB/s"，截成"91 K…"就是把数藏了。
                        // 三格同属一行网格，一起长高，不会错位。
                        Text(t.value).font(Brand.F.monoData).foregroundColor(Brand.C.ink)
                            .fixedSize(horizontal: false, vertical: true)
                        SparkSeries(series: model.spark, index: i)
                            .frame(maxWidth: .infinity)
                            .frame(height: 40)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
            if let n = model.historyNote, !n.isEmpty {
                Text(n).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            }
            if let why = model.loadReason, !why.isEmpty {
                Text("读不到（\(why)）").font(Brand.F.caption).foregroundColor(Brand.C.alarm)
            }
            ProcessTable(stats: model.statsRead)
        }
    }
}

// 折线只画真点：一个点都没有就是一块空槽（不许画一条平线冒充走势）。
private struct SparkSeries: View {
    let series: [[CGPoint]]
    let index: Int

    var body: some View {
        GeometryReader { geo in
            ZStack {
                Rectangle().fill(Brand.C.sunken)
                Path { p in
                    guard index < series.count, series[index].count >= 2 else { return }
                    let pts = series[index]
                    let sx = geo.size.width / 100
                    let sy = geo.size.height / 100
                    p.move(to: CGPoint(x: pts[0].x * sx, y: pts[0].y * sy))
                    for pt in pts.dropFirst() { p.addLine(to: CGPoint(x: pt.x * sx, y: pt.y * sy)) }
                }
                .stroke(Brand.C.lineStrong, style: StrokeStyle(lineWidth: 1.5, lineJoin: .round))
            }
        }
        .cornerRadius(Brand.M.radiusBadge)
    }
}

private struct ProcessTable: View {
    let stats: Read<StatsSnapshot>

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text("谁在烧（ps 前 5 名）").font(Brand.F.caption).foregroundColor(Brand.C.muted)
            switch stats {
            case .value(let s) where !s.procs.isEmpty:
                HStack(spacing: 12) {
                    Text("pid").frame(width: 56, alignment: .trailing)
                    Text("%CPU").frame(width: 52, alignment: .trailing)
                    Text("%MEM").frame(width: 52, alignment: .trailing)
                    Text("名字")
                }
                .font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                ForEach(Array(s.procs.prefix(5).enumerated()), id: \.offset) { _, p in
                    HStack(spacing: 12) {
                        Text(String(p.pid)).frame(width: 56, alignment: .trailing)
                        Text(String(format: "%.1f", p.cpuPct)).frame(width: 52, alignment: .trailing)
                        Text(String(format: "%.1f", p.memPct)).frame(width: 52, alignment: .trailing)
                        Text(p.comm).lineLimit(1)
                    }
                    .font(Brand.F.mono).foregroundColor(Brand.C.ink2)
                }
            case .value(let s):
                Text(s.procsError.map { "读不到（\($0)）" } ?? "这一轮没取进程榜")
                    .font(Brand.F.caption).foregroundColor(Brand.C.muted)
            case .broken(let why):
                Text("读不到（\(why)）").font(Brand.F.caption).foregroundColor(Brand.C.alarm)
            case .none:
                Text("读不到（还没取到实采）").font(Brand.F.caption).foregroundColor(Brand.C.alarm)
            }
        }
    }
}

// === 动作台账 ===
struct LedgerBlock: View {
    @ObservedObject var model: Model

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if !model.ledgerNote.isEmpty {
                Text(model.ledgerNote).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            }
            if model.ledgerRows.isEmpty {
                Text("没有记录 = 这台机器上本产品还没动过手。").font(Brand.F.note)
                    .foregroundColor(Brand.C.faint)
            }
            ForEach(Array(model.ledgerRows.enumerated()), id: \.offset) { _, line in
                Text(line).font(Brand.F.mono)
                    // "未还原"是欠机器一次还原，得比别的行显眼。
                    .foregroundColor(line.contains("未还原") ? Brand.C.alarm : Brand.C.ink2)
                    .textSelection(.enabled)
            }
        }
    }
}
