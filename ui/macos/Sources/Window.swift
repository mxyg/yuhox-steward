import SwiftUI
import Foundation

// 主窗口：左栏十组 + 右侧台面/内容区（规格 §6）。
//
// 这里一个字都不判：四格读数来自 surfaceReads，面板文案来自 panelCopy，
// 台账那行"未还原"来自 ledgerLines。视图只摆字、只把点击翻译成一个 Action。
//
// 两条硬约束：
// 1) 没做的那几组**零控件**（机判 buttons=0），不许出现按不动的假开关；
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

// === 侧栏十组：档位吃能力契约（CapsStore），不在这里写死 ===
// done 是从契约档位算出来的：已编进这一版/部分 可进，未做/平台做不到 灰显 +
// mono 角标。契约讲的是编译期就定了的事，所以旧注释里的 STEWARD_NAV_DONE
// 机制不变：判据传"逐页开壳要跑的组"的个数，界面报渲染出来的可进行数。
// code→标题仍是这张表（侧栏那一格的字），但**能不能进、角标写什么**只认契约。
// 契约里没有的组一律按未做对待 —— 界面不许替核心做主。
struct NavGroup: Identifiable {
    let code: String        // A~J。侧栏字母≠能力矩阵小节字母：对应表在 docs/能力矩阵.md「侧栏那一格 ↔ 本文那一节」
    let title: String
    let note: String        // 这一组将来管什么
    let batch: String       // 排第几批
    let canDoNow: String    // 现在这台软件已经能答的那半问
    var id: String { code }

    /// 能不能进这一页：只认能力契约的档位（已编进这一版/部分 可进）。
    var done: Bool { CapsStore.level(of: code).selectable }
}

// 批次口径抄 specs/2026-09-26-steward-s1c §2 的全局批次地图，别在这里另起一套。
let navGroups: [NavGroup] = [
    NavGroup(code: "A", title: "运行与守护", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "B", title: "进程与启动项", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "C", title: "空间与垃圾", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "D", title: "装与卸", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "E", title: "网络", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "F", title: "体检与修复", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "G", title: "界面与悬浮球", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "H", title: "桌面与窗口", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "I", title: "硬件与外设", note: "", batch: "", canDoNow: ""),
    NavGroup(code: "J", title: "安全", note: "", batch: "", canDoNow: ""),
]

final class Nav: ObservableObject {
    @Published var selection: String = "A"
}

struct MainWindow: View {
    @ObservedObject var model: Model
    @ObservedObject var nav: Nav
    let onAction: (Action) -> Void
    /// B/C 两组那几颗带参数的按钮走的出口：与 onAction 同一条规矩 —— 跑完必须再读一次核心。
    let onGroup: (GroupAction) -> Void
    let onBackToMenuBar: () -> Void
    let onBall: (Bool) -> Void
    /// 守护那一块默认收起：它是"要动手时才看"的东西，不是一直盯的内容（老板原话）。
    @State private var guardOpen = false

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
                            // 进哪一页先问契约：未做/平台做不到的一律落 placeholderPage
                            // （一行说明零控件）。页面映射只对契约放行的组生效。
                            if let g = navGroups.first(where: { $0.code == nav.selection }), g.done {
                                pageBody(of: nav.selection)
                            } else {
                                placeholderPage
                            }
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
        // 进 B/C/F/H 那一页才取那一趟实采：这些路比守护那几格贵（disk 要走 du/find 扫盘），
        // 挂在 3 秒的 ticker 上等于让软件自己把盘烧了；人停在哪一页，只跑那一页的那一趟。
        // F 只有 2 秒，但它是"问一趟系统"而不是"读一份已有的账"：跟着 ticker 跑
        // 等于每 3 秒向 memory_pressure / launchctl / ps 各要一次答案，而答案两秒内不会变。
        // D/E/I 三页不在这一串里，故意的：它们各自要 15～60 秒，进页就起跑等于人一翻到这页
        // 就把机器按住，所以那三页上是「现在查一次」那颗片子（各自那一页的 .none 那一格）。
        // H 反过来：本机实测 47 毫秒，两趟指针查询，进页取没有等的代价。
        // J 同 H 的待遇（本机实测 37 毫秒）：贵的那一路（常驻账要一次系统授权）进页不现问，
        // 读的是上一次活读落盘的那一份 —— 现问只跟着那颗按钮走，见 PageJ 的 btmCard。
        .onChange(of: nav.selection) { code in
            if code == "B" || code == "C" || code == "F" || code == "H" || code == "J" {
                model.refreshGroups(for: code)
            }
        }
        .background(Brand.C.canvas)
        // NSHostingView 会把内容压在标题栏底下（实测内容高 692 = 720-28），
        // 顶上那一条露的是窗口底色 —— 深底在红绿灯下面断一截。让内容铺满，
        // 让开红绿灯那一条由各视图自己的 titleStrip 负责。
        .ignoresSafeArea()
    }

    // === A 运行与守护 ===
    // 版面按"什么要一直看、什么要动手才看"分：
    // 台面四格 + 实采详情是常看的，占满宽度；守护那四块（说明 + 时长 + 按钮）不是常看的内容，
    // 平时收成一条状态行，展开才占版面（老板原话：不要上面守护一直占着空间）。
    // 展开时把台账挪到右边一列 —— 展开多出来的高度正好填掉台账那一块，两列都不空。
    @ViewBuilder private var runPage: some View {
        VStack(alignment: .leading, spacing: Brand.M.gap) {
            Card(title: "实采详情") { LiveDetail(model: model) }
            if guardOpen {
                HStack(alignment: .top, spacing: Brand.M.gap) {
                    Card(title: "合盖与休眠", tone: model.copy?.lidTone, toneId: "lid") {
                        guardBody
                    }
                    .frame(maxWidth: 420)
                    Card(title: "动作台账", tone: ledgerTone(model.ledgerRead), toneId: "ledger") {
                        LedgerBlock(model: model)
                    }
                    .frame(maxWidth: .infinity)
                }
                .frame(maxWidth: .infinity, alignment: .top)
            } else {
                Card(title: "合盖与休眠", tone: model.copy?.lidTone, toneId: "lid") {
                    guardBody
                }
                Card(title: "动作台账", tone: ledgerTone(model.ledgerRead), toneId: "ledger") {
                    LedgerBlock(model: model)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    /// 收起＝一行状态 + 一颗展开；展开＝完整四块（判定与按钮全在 Panel 那一处，这里不重抄）。
    private var guardBody: some View {
        VStack(alignment: .leading, spacing: Brand.M.gap) {
            HStack(alignment: .top, spacing: 8) {
                Text(guardSummary)
                    .font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                Spacer(minLength: 0)
                Button(guardOpen ? "收起" : "展开") { guardOpen.toggle() }
                    .buttonStyle(.plain)
                    .font(Brand.F.caption).foregroundColor(Brand.C.xiInk)
            }
            if guardOpen {
                Panel(model: model, onAction: onAction, width: nil, showHeader: false)
            }
        }
    }

    /// 一句话的现状：两条已判好的文案拼起来，视图这里一个字都不判。
    private var guardSummary: String {
        guard let c = model.copy else { return "读不到（\(model.error ?? "核心还没答")）" }
        return c.lidLine + "｜" + c.awakeLine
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
        Card(title: "悬浮性能球", tone: ballState(model.ballWanted, model.ballShown,
                                                 yielding: model.ballYielding).tone,
             toneId: "ball") {
            VStack(alignment: .leading, spacing: 6) {
                Toggle("桌面上挂一颗球：CPU 环 + 内存弧 + 网速箭头（默认关）", isOn: Binding(
                    get: { model.ballWanted },
                    set: { onBall($0) }))
                    .toggleStyle(.checkbox).font(Brand.F.note)
                // 两行分开：要的那一档与实测那颗在不在。合成一句就会把"按了没出来"说成"已开"。
                Text(ballState(model.ballWanted, model.ballShown,
                               yielding: model.ballYielding).line)
                    .font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                Text("点一下球：展开「谁在烧」那张卡，卡上可以直接开合盖保护、跳回主窗口；再点一下收回。"
                     + "按住拖动：贴到哪条竖边就朝哪边摊开。球不给键盘焦点，点它不许打断你正在干的活。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption)
                    .foregroundColor(Brand.C.muted)
                if let n = model.notice {
                    Text("上一次操作的结果").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    Text(n).font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.ink)
                }
            }
        }
    }

    // === B 进程与启动项 / C 空间与垃圾 / D 装与卸 / E 网络 / F 体检：判定在核心那一侧，这里只铺行 ===
    // 为什么进页才取：disk 那一路要走扫盘和 150 个 bundle，跟着 3 秒的 ticker 跑会把盘烧在自扫上。
    private var procsPage: some View { ProcsPage(model: model, onAction: onGroup) }
    private var diskPage: some View { DiskPage(model: model, onAction: onGroup) }
    private var appsPage: some View { AppsPage(model: model, onAction: onGroup) }
    private var netPage: some View { NetPage(model: model) }
    private var hwPage: some View { HWPage(model: model) }
    /// F 页那条「去 B 组」的小片子要走导航：别的页没有跳组的需要，只有这一页的每条结论
    /// 都带着"该去哪儿修"，而那一个地方是同一扇窗口的另一页。
    private var checkPage: some View { CheckPage(model: model, onJump: { nav.selection = $0 }) }
    /// H 页：窗口那一半仍只读；菜单栏第三方图标可以藏或关掉对应应用。
    /// 画不出来的窗仍跳到 B 组看它属于哪个进程。
    private var windowsPage: some View { WindowsPage(model: model, onJump: { nav.selection = $0 }, onAction: onGroup) }
    /// J 页：也带 onJump —— 常驻项那几格判出「去哪儿修」时指的是 B 组（那一页有停/卸的控件），
    /// 而安全这一页自己一颗改系统的片子都不摆。
    private var secPage: some View { SecPage(model: model, onJump: { nav.selection = $0 }) }

    /// 契约放行的那一页长什么样：code→页面的映射搬到这里，进页先过契约这道闸（见 body）。
    /// partial 的组页顶上摆一句契约 Note：哪半截做了、哪半截没做，核心说了算。
    @ViewBuilder private func pageBody(of code: String) -> some View {
        if CapsStore.level(of: code) == .partial, let rep = capsNote(of: code) {
            Card(title: "这一组只做了部分") {
                Text(rep)
                    .font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
        }
        switch code {
        case "A": runPage
        case "B": procsPage
        case "C": diskPage
        case "D": appsPage
        case "E": netPage
        case "F": checkPage
        case "H": windowsPage
        case "I": hwPage
        case "J": secPage
        case "G": uiPage
        default: placeholderPage
        }
    }

    /// 契约里这一组的 Note（partial 页顶那句）。没有就没有。
    private func capsNote(of code: String) -> String? {
        switch CapsStore.read {
        case .value(let rep):
            return rep.groups?.first(where: { $0.code == code })?.note
        default: return nil
        }
    }

    // === 契约不放行的那一组：一行说明 + 排第几批 + 现在能做什么，零控件 ===
    // 档位与理由优先抄契约（level 的角标字与 Note），表里那几条只是"还没接契约时"的旧说明。
    @ViewBuilder private var placeholderPage: some View {
        let g = navGroups.first { $0.code == nav.selection }
        let lv = g.map { CapsStore.level(of: $0.code) }
        let note = g.flatMap { capsNote(of: $0.code) }
        Card(title: "\(g?.code ?? "") · \(g?.title ?? "")") {
            VStack(alignment: .leading, spacing: 8) {
                if let lv {
                    Text(lv == .unsupported ? "平台做不到："
                         : lv == .absent ? "这一版没做："
                         : "档位：\(lv.badge ?? "")")
                        .font(Brand.F.body).foregroundColor(Brand.C.ink)
                }
                if let note {
                    Text(note)
                        .font(Brand.F.body).lineSpacing(Brand.L.body).foregroundColor(Brand.C.ink)
                }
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
                        let lv = CapsStore.level(of: g.code)
                        Text(g.code).font(Brand.F.monoMicro)
                            .foregroundColor(g.done ? Brand.C.xiLit : Brand.C.faint)
                            .frame(width: 14, alignment: .leading)
                        Text(g.title).font(Brand.F.ui)
                            .foregroundColor(g.done ? Brand.C.inkLit : Brand.C.faint)
                        Spacer(minLength: 0)
                        // 角标只认契约档位：未做=「未做」、平台做不到=「平台做不到」、
                        // 部分=「部分」（可进，页顶另有契约 Note）。
                        if !g.done, let badge = lv.badge {
                            Text(badge).font(Brand.F.monoMicro)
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
            if let why = CapsStore.failureNote {
                // 契约读不到时侧栏底部照实说：这时十组全灰是「没读到」，不是「都没做」。
                Text("能力契约读不到（\(why)）")
                    .font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                    .padding(Brand.M.padCardH)
            }
            Text("v0.1 · 数据只落本机，不上传")
                .font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                .padding(Brand.M.padCardH)
        }
        .frame(maxHeight: .infinity, alignment: .top)
        .background(SolidPad(raw: Brand.C.shaftRaw, id: "sidebar"))
    }
}

// === 台面：曦金呼吸点 + 一句"活着没有" ===
// 原来这里是 2×2 四格（合盖保护 / 防休眠 / 常驻核心 / 负载），实测把 720 高的窗口吃掉 300：
// 老板原话"上面守护一直占着空间，不是需要一直看的内容"。
// 那三句现在各有一个地方说全，不重复占高度：
//   合盖保护 + 防休眠 → "合盖与休眠"那条状态行（展开是全文与按钮）；
//   负载 → 下面的实采详情；
//   常驻核心 → 留在台面：它是"这台机器上到底有没有人在守着"这一问，只有这一句配占顶上一行。
struct Deck: View {
    @ObservedObject var model: Model

    var body: some View {
        HStack(alignment: .center, spacing: 8) {
            XiBreath()
            Text("守护在看着").font(Brand.F.note).foregroundColor(Brand.C.inkLit)
            if let cells = model.surface {
                Text("·").font(Brand.F.note).foregroundColor(Brand.C.faint)
                // 读不到时那句由数据自己带（surfaceReads 里就是"读不到（为什么）"），这里不另判。
                // 键与值分开排：那一条是 "常驻核心=…"，把等号原样印给人看＝把调试串播到台面上。
                Text("常驻核心").font(Brand.F.caption).foregroundColor(Brand.C.faint)
                Text(surfaceValue(cells, key: "常驻核心"))
                    .font(Brand.F.note).foregroundColor(Brand.C.inkLit)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            } else {
                Text("·").font(Brand.F.note).foregroundColor(Brand.C.faint)
                Text(model.error.map { "读不到（\($0)）" } ?? "正在对账…")
                    .font(Brand.F.note).foregroundColor(Brand.C.alarmLit)
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, Brand.M.padCardH)
        .padding(.vertical, 9)
        // 标题栏是透明的、内容顶到边上：让开红绿灯那一条，不然台面第一行字压在标题栏底下。
        .padding(.top, Brand.M.titleStrip)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(SolidPad(raw: Brand.C.shaftRaw, id: "deck"))
    }

    /// 从台面那几条读数里取某一条的右半边（"键=值"）。取不到就明说取不到，不编一个"0"。
    private func surfaceValue(_ cells: [String], key: String) -> String {
        guard let raw = cells.first(where: { $0.hasPrefix(key + "=") }) else {
            return "读不到（这一趟没给）"
        }
        return String(raw.dropFirst(key.count + 1))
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
