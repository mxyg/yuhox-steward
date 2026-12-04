import SwiftUI

// 菜单栏面板（也是主窗口「守护」卡展开的那一块）。
// 这里一个字都不判：状态→文案/按钮在 panelCopy 里判完（见 Status.swift），
// 总览档位在 Metrics.swift 判完（memLoadTone / diskFreeTone），视图只摆字画点。
// 版式对标主流管家的菜单栏弹窗：真数字大字号 + 占用榜 + 主行动点一屏给完。
// 视觉规则：浅底上铺白卡、绀墨标题、状态只用三档色（曦金禁作状态色），曦金只给主行动点。
struct Panel: View {
    @ObservedObject var model: Model
    let onAction: (Action) -> Void
    /// 打开主窗口的路（只有菜单栏弹窗给；主窗口里这一颗是多余的，传 nil 自动藏）。
    var onOpenWindow: (() -> Void)? = nil
    /// 菜单栏面板固定 380；主窗口传 nil：写死宽度会把整窗撑走 ——
    /// 内容区那条滚动条（这台机器是"始终显示"档）占 15 点，752+40+32+15 就超出 1040 了。
    var width: CGFloat? = 380
    /// 产品名与标志：菜单栏那一屏要（它是唯一的门面），主窗口左栏已经有了，不再重复一遍。
    var showHeader: Bool = true
    @State private var minutes: Int = 60
    @State private var tab: PanelTab = .overview

    enum PanelTab { case overview, protect }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if showHeader {
                header
            }
            if tab == .overview && showHeader {
                overviewTab
            } else if let e = model.error {
                Text("核心读不出：\(e)").font(Brand.F.note).foregroundColor(Brand.C.alarm)
            } else if let c = model.copy {
                panelCard { lidBlock(c) }
                panelCard { awakeBlock(c) }
                panelCard { assertionsBlock(c) }
                panelCard { agentBlock(c) }
                noticeArea()
            } else {
                Text("正在对账…").font(Brand.F.note).foregroundColor(Brand.C.muted)
            }
            Spacer(minLength: 0)
        }
        .padding(14)
        .frame(width: width, alignment: .leading)
        .modifier(PanelBackdrop(active: showHeader))
    }

    // 弹窗模式铺一层浅底：白卡才浮得起来。主窗口里嵌在白卡内，不再铺。
    private struct PanelBackdrop: ViewModifier {
        let active: Bool
        func body(content: Content) -> some View {
            if active {
                content.background(Brand.C.canvas.cornerRadius(6).ignoresSafeArea())
            } else {
                content
            }
        }
    }

    // 门面：标志 + 名字 + 两个标签页（总览 / 守护）。弹窗默认落在总览。
    private var header: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                MarkColor(height: 15)
                Text(Brand.productName).font(Brand.F.ui).fontWeight(.semibold).foregroundColor(Brand.C.gan)
                Spacer(minLength: 0)
                tabs
            }
            .padding(.bottom, 8)
            Rectangle().fill(Brand.C.lineSoft).frame(height: Brand.M.cardBorder)
        }
    }

    private var tabs: some View {
        HStack(spacing: 2) {
            tabButton("总览", .overview)
            tabButton("守护", .protect)
        }
        .padding(2)
        .background(SolidPad(raw: Brand.C.paperRaw, id: "panelTabs"))
        .cornerRadius(Brand.M.radiusButton)
    }

    private func tabButton(_ title: String, _ t: PanelTab) -> some View {
        Button {
            tab = t
        } label: {
            Text(title)
                .font(Brand.F.caption).fontWeight(.semibold)
                .foregroundColor(tab == t ? Brand.C.gan : Brand.C.muted)
                .padding(.horizontal, 10).padding(.vertical, 4)
                .background {
                    if tab == t {
                        SolidPad(raw: Brand.C.cardRaw, id: "panelTab-on")
                            .cornerRadius(Brand.M.radiusBadge)
                    }
                }
        }
        .buttonStyle(.plain)
    }

    // === 总览：真数字大字号 + 占内存的榜 + 主行动点（数据全部来自核心 stats --watch） ===
    @ViewBuilder private var overviewTab: some View {
        switch model.statsRead {
        case .value(let s):
            overviewBody(s)
        case .broken(let why):
            panelCard {
                Text("实采读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.alarm)
            }
        case .none:
            panelCard {
                Text("正在采第一轮实采…").font(Brand.F.note).foregroundColor(Brand.C.muted)
            }
        }
    }

    @ViewBuilder private func overviewBody(_ s: StatsSnapshot) -> some View {
        // 大数字：内存占用（Lemon 那一格的对标位；这一格必须是实测，不许拿 0 冒充）。
        panelCard {
            VStack(alignment: .leading, spacing: 8) {
                if let pct = memLoadPct(used: s.mem.used, total: s.mem.total) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(String(format: "%.0f%%", pct))
                            .font(Brand.F.display).foregroundColor(Brand.C.gan)
                        Text("内存占用")
                            .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        Spacer(minLength: 0)
                        Button("打开管家") { onOpenWindow?() }
                            .buttonStyle(XiButton())
                            .opacity(model.busy ? 0.6 : 1)
                    }
                    GeometryReader { geo in
                        ZStack(alignment: .leading) {
                            Rectangle().fill(Brand.C.sunken)
                            SolidBar(raw: tonePad(memLoadTone(used: s.mem.used, total: s.mem.total) ?? .good),
                                     id: "panelMemBar")
                                .frame(width: geo.size.width * CGFloat(min(pct, 100) / 100))
                        }
                    }
                    .frame(height: 6)
                    .cornerRadius(Brand.M.radiusBadge)
                    Text("已用 \(gib(s.mem.used)) / \(gib(s.mem.total)) GiB · CPU \(String(format: "%.0f", s.cpu.busyPct))%（\(s.cpu.cores) 核）")
                        .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                } else {
                    Text("内存读不出（\(s.mem.error ?? "总量是 0，不能当分母")）")
                        .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                }
                if s.disk.total > 0 {
                    HStack(spacing: 8) {
                        Circle().frame(width: 7, height: 7)
                            .background(SolidPad(raw: tonePad(diskFreeTone(free: s.disk.free, total: s.disk.total) ?? .good),
                                                 id: "panelDiskDot"))
                            .clipShape(Circle())
                        Text("磁盘可用 \(gib(s.disk.free)) GB（共 \(gib(s.disk.total)) GB）")
                            .font(Brand.F.note).foregroundColor(Brand.C.ink2)
                    }
                } else if let e = s.disk.error, !e.isEmpty {
                    Text("磁盘读不出（\(e)）").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                }
            }
        }
        // 占内存榜：跟核心要的那份榜是同一路 ps，按内存重排（只动顺序，不造数）。
        panelCard {
            VStack(alignment: .leading, spacing: 6) {
                Text("吃内存前 5 名").font(Brand.F.caption).fontWeight(.semibold)
                    .foregroundColor(Brand.C.ink2)
                let rows = memoryRows(s)
                if rows.isEmpty {
                    Text(s.procsError.map { "读不到（\($0)）" } ?? "这一轮没取进程榜")
                        .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                } else {
                    ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                        HStack(spacing: 8) {
                            Text(row.name).font(Brand.F.label).foregroundColor(Brand.C.ink)
                                .lineLimit(1)
                                .truncationMode(.tail)
                            Spacer(minLength: 0)
                            Text(row.size).font(Brand.F.mono).foregroundColor(Brand.C.ink2)
                        }
                        .padding(.horizontal, 10).padding(.vertical, 7)
                        .background(SolidPad(raw: Brand.C.sunkenRaw, id: "panelProc-\(row.pid)"))
                        .cornerRadius(Brand.M.radiusBadge)
                    }
                }
            }
        }
    }

    private struct MemRow {
        let pid: Int
        let name: String
        let size: String
    }

    private func memoryRows(_ s: StatsSnapshot) -> [MemRow] {
        guard s.mem.total > 0, !s.procs.isEmpty else { return [] }
        let gb = Double(s.mem.total) / Double(1 << 30)
        return s.procs
            .sorted { $0.memPct > $1.memPct }
            .prefix(5)
            .map { p in
                MemRow(pid: p.pid,
                       name: (p.comm as NSString).lastPathComponent,
                       size: String(format: "%.1f GB", p.memPct / 100 * gb))
            }
    }

    // === 守护（原有四块，判定全在 panelCopy） ===
    // 白卡：与主窗口 Card 同一套面（探针采 cardRaw 那颗像素的规矩不变）。
    private func panelCard<Content: View>(@ViewBuilder _ content: () -> Content) -> some View {
        content()
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(SolidPad(raw: Brand.C.cardRaw, id: "panelCard"))
            .cornerRadius(Brand.M.radiusCard)
            .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }

    // 卡头：小节标题 + 右侧状态点（有档位才点灯；档位是 panelCopy 判好的，这里只画）。
    private func cardHead(_ title: String, tone: Tone?) -> some View {
        HStack(spacing: 8) {
            Text(title).font(Brand.F.caption).fontWeight(.semibold)
                .foregroundColor(Brand.C.ink2)
            Spacer(minLength: 0)
            Circle().frame(width: 8, height: 8)
                .background(SolidPad(raw: tone.map(tonePad) ?? Brand.C.lineRaw, id: "panelDot-\(title)"))
                .clipShape(Circle())
        }
    }

    private func stateLine(_ body: String) -> some View {
        Text(body).font(Brand.F.note).lineSpacing(Brand.L.note)
            .foregroundColor(Brand.C.ink)
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
    }

    // 授权前置说明：陷进去的一小块面，跟正文分开。
    private func sunkNote(_ text: String) -> some View {
        Text(text)
            .font(Brand.F.caption).lineSpacing(Brand.L.caption)
            .foregroundColor(Brand.C.muted)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 10).padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(SolidPad(raw: Brand.C.sunkenRaw, id: "panelSunk"))
            .cornerRadius(Brand.M.radiusBadge)
    }

    @ViewBuilder private func noticeArea() -> some View {
        if model.busy {
            Text("执行中，正在回读系统实测值…").font(Brand.F.caption).foregroundColor(Brand.C.muted)
        } else if let n = model.notice {
            // 明说这是上一次操作的结果，不是当前状态（当前状态在上面那四块里）。
            VStack(alignment: .leading, spacing: 4) {
                Text("上一次操作的结果").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                Text(n).font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(Brand.C.ink2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, 10).padding(.vertical, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(SolidPad(raw: Brand.C.sunkenRaw, id: "panelNotice"))
            .cornerRadius(Brand.M.radiusBadge)
        }
    }

    // 上限筛过的档位；用户没选或选的那档被上限挤掉了，就落在第一档。
    private func chosen(_ c: PanelCopy) -> Int {
        c.lidSlots.contains(minutes) ? minutes : (c.lidSlots.first ?? 60)
    }

    private func slotLabel(_ m: Int) -> String {
        m % 60 == 0 ? "\(m / 60) 小时" : "\(m) 分钟"
    }

    @ViewBuilder private func lidBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            cardHead("合盖保护", tone: c.lidTone)
            stateLine(c.lidLine)
            sunkNote(escalateNotice)
            if c.canEnable {
                Picker("时长", selection: Binding(
                    get: { self.chosen(c) },
                    set: { minutes = $0 })) {
                    ForEach(c.lidSlots, id: \.self) { m in
                        Text(slotLabel(m)).tag(m)
                    }
                }
                .pickerStyle(.segmented).labelsHidden().fixedSize()
                Text(c.durationHint).font(Brand.F.caption).foregroundColor(Brand.C.faint)
            }
            Button(c.lidAction) {
                onAction(c.canEnable ? .lidOn(minutes: self.chosen(c)) : .lidOff)
            }
            .disabled(model.busy || !(c.canEnable || c.canDisable))
            // 本产品就一颗主行动点，走品牌的曦金底（手册：曦金只做主按钮，不做状态色）。
            .buttonStyle(XiButton())
            .opacity(model.busy ? 0.6 : 1)
        }
    }

    @ViewBuilder private func awakeBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            cardHead("常亮", tone: nil)
            stateLine(c.awakeLine)
            // 勾选只在"要开"的时候有意义；已经在撤的状态下摆一颗勾不动的框是噪声。
            if !c.awakeActive {
                Toggle("连屏幕一起保", isOn: Binding(
                    get: { model.keepDisplayWanted },
                    set: { model.setKeepDisplay($0) }))
                    .toggleStyle(.checkbox).font(Brand.F.caption)
            }
            Button(c.awakeAction) {
                onAction(c.awakeActive ? .keepAwakeOff : .keepAwakeOn(display: model.keepDisplayWanted))
            }
            .disabled(model.busy)
            .buttonStyle(GhostButton())
        }
    }

    @ViewBuilder private func assertionsBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            cardHead("谁在阻止休眠", tone: nil)
            stateLine(c.assertionsHeader)
            if let rows = model.assertionRows, !rows.isEmpty {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(rows, id: \.self) { r in
                        Text(r).font(Brand.F.monoMicro).foregroundColor(Brand.C.muted)
                    }
                }
                .padding(.horizontal, 10).padding(.vertical, 8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(SolidPad(raw: Brand.C.sunkenRaw, id: "panelAssertions"))
                .cornerRadius(Brand.M.radiusBadge)
            }
        }
    }

    @ViewBuilder private func agentBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            cardHead("常驻核心", tone: nil)
            stateLine(c.agentLine)
            Button(c.agentAction) {
                onAction(c.agentInstalled ? .uninstallAgent : .installAgent)
            }
            .disabled(model.busy)
            .buttonStyle(GhostButton())
        }
    }
}

// 次级行动点：白底描边，跟主行动点（曦金）拉开一档。只用品牌既有 token。
struct GhostButton: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(Brand.F.ui).foregroundColor(Brand.C.ink2)
            .padding(.horizontal, Brand.M.gap).padding(.vertical, 6)
            .background(
                RoundedRectangle(cornerRadius: Brand.M.radiusButton)
                    .fill(Brand.C.card)
                    .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusButton)
                        .stroke(configuration.isPressed ? Brand.C.gan : Brand.C.lineStrong,
                                lineWidth: Brand.M.cardBorder + 0.2)))
    }
}

// 进度条的实色块：跟 SolidPad 同一套"探针采得到像素"的路数。
private struct SolidBar: View {
    let raw: UInt32
    let id: String
    var body: some View {
        SolidPad(raw: raw, id: id)
    }
}
