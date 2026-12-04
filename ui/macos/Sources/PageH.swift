import AppKit
import SwiftUI

// H 组「桌面与窗口」那一页：这台机器的屏幕上摊着哪些窗、属于哪几家、
// 有没有窗跑到所有显示器范围外、有没有窗有面积却画不出东西、几块屏各多大。
//
// 一页一个字都不判：判语、读数、出处、口径句、最坏那一条，全是 windows --json 带回来的
// （internal/windows/windows.go 那一处）。视图只做四件事 ——
// 把行铺全、把「读不到」印在结论该站的位置上、把判过没事的收起来、把被点名的那几扇窗摆出来。
//
// 这一页故意一颗"整理"的片子都没有：别人的窗口层级苹果没给公开手段，
// 移动缩放也不归我们管 —— 做不到的事不摆控件（未做页零控件那条规矩的另一半）。
// 权限那一档更不许藏：没给屏幕录制权限时 titles 那一条自己带着「读不到（没给屏幕录制权限）」
// 与去哪儿放行那句话，视图原样铺上去，不替它圆成「这台机器没有标题」。

/// 窗最多的那几家默认铺几行：本机实测一家从 1 扇到 30 扇、总共几十家，
/// 全铺会把要找的那两条结论挤出屏幕（"不常用/不紧急的不占默认版面"）。
private let appRowsDefault = 12

/// 菜单栏格子默认铺几行：本机实测 21 格（19 格图标 + 1 条覆盖层 + 1 格占位窗）。
/// 这一张卡挂在窗口那几条结论下面，全铺会把上面挤没 —— 而且人要找的那几格
/// 就在最右边（菜单栏从右边长起来），核心已经按从右往左排好了。
private let trayRowsDefault = 8

/// 一家一行：名字 + 几扇窗 + 进程号；被点名的那两数只在非零时现身。
private struct WinAppRow: View {
    let a: WinApp

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Text(a.owner).font(Brand.F.label).foregroundColor(Brand.C.gan)
                .frame(width: 190, alignment: .leading)
                .fixedSize(horizontal: false, vertical: true)
            Text("\(a.windows) 扇"
                 + (a.pids.isEmpty ? "" : "（进程 \(a.pids.map(String.init).joined(separator: "、"))）")
                 + (a.offscreen > 0 ? "，屏外 \(a.offscreen) 扇" : "")
                 + (a.ghost > 0 ? "，画不出 \(a.ghost) 扇" : ""))
                .font(Brand.F.note).lineSpacing(Brand.L.note)
                .foregroundColor(a.offscreen > 0 || a.ghost > 0 ? Brand.C.warn : Brand.C.ink)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
            Spacer(minLength: 0)
        }
        .padding(.vertical, 2)
        .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
    }
}

/// 被点名的一扇窗：谁家的、哪一个进程、矩形在哪、alpha 多少、标题（多半是空的）。
/// 标题这一格没有就是没有 —— 没给权限时核心报的是「读不到」那条结论，
/// 这一行的标题格不许补一个"(无标题)"当作读过。
private struct BadWindowRow: View {
    let w: WinRow

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            SolidPad(raw: w.offscreen ? Brand.C.warnRaw : Brand.C.alarmRaw, id: "win-\(w.number)-\(w.pid)")
                .frame(width: 8, height: 8)
                .clipShape(Circle())
                .padding(.top, 5)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(w.owner).font(Brand.F.label).foregroundColor(Brand.C.gan)
                    Text(w.offscreen ? "跑到屏外" : "画不出东西")
                        .font(Brand.F.caption).foregroundColor(w.offscreen ? Brand.C.warn : Brand.C.alarm)
                }
                Text("pid \(w.pid) ｜ 层 \(w.layer) ｜ 矩形 \(w.x),\(w.y) \(w.w)×\(w.h) ｜ alpha \(String(format: "%.2f", w.alpha))"
                     + (w.title.isEmpty ? "" : " ｜ 标题 \(w.title)")
                     + (w.titleRedacted ? "（标题里的凭证已在读取层换掉）" : ""))
                    .font(Brand.F.mono).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.ink2)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 3)
        .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
    }
}

/// 菜单栏上的一格：谁家的、归属判成哪一类、矩形在哪。
/// 不是图标的那两族（整条覆盖层、没尺寸的占位窗）用 warn 色点出来 ——
/// 覆盖层是把图标往左挤走的嫌疑人，占位窗是"看得见却没尺寸"的那一族，
/// 两者混在同一行文字里就没人多看一眼。
private struct TrayCellRow: View {
    let t: TrayRow
    let busy: Bool
    let onAction: (GroupAction) -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            SolidPad(raw: t.shape == "一格图标" ? Brand.C.lineRaw : Brand.C.warnRaw,
                     id: "tray-cell-\(t.number)")
                .frame(width: 8, height: 8)
                .clipShape(Circle())
                .padding(.top, 5)
            Text(t.owner).font(Brand.F.label).foregroundColor(Brand.C.gan)
                .frame(width: 170, alignment: .leading)
                .fixedSize(horizontal: false, vertical: true)
            Text(cellMeta)
                .font(Brand.F.mono).lineSpacing(Brand.L.caption)
                .foregroundColor(t.shape == "一格图标" ? Brand.C.ink2 : Brand.C.warn)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
            Spacer(minLength: 0)
            if t.hidden {
                Tap("h-tray-show-\(t.number)", title: "显示", enabled: !busy && !t.key.isEmpty) {
                    onAction(.trayShow(key: t.key))
                }
            } else if t.canHide {
                Tap("h-tray-hide-\(t.number)", title: "隐藏", enabled: !busy && !t.key.isEmpty) {
                    onAction(.trayHide(key: t.key))
                }
            }
            if t.canClose {
                Tap("h-tray-close-\(t.number)", title: "关闭应用", enabled: !busy && !t.key.isEmpty) {
                    onAction(.trayClose(key: t.key))
                }
            }
        }
        .padding(.vertical, 2)
        .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
    }

    private var cellMeta: String {
        var s = "\(t.kind)｜x=\(t.x) \(t.w)×\(t.h)"
        // 归属名对控制中心一族全是「控制中心」；辅助功能里的短名才分得清哪格是谁。
        if !t.label.isEmpty && t.label != t.owner { s += "｜\(t.label)" }
        if t.shape != "一格图标" { s += "｜\(t.shape)" }
        if t.hidden { s += t.phantom ? "｜已隐藏（这一趟菜单栏上没有它的窗口）" : "｜已隐藏" }
        return s
    }
}

struct WindowsPage: View {
    @ObservedObject var model: Model
    let onJump: (String) -> Void
    let onAction: (GroupAction) -> Void
    @State private var showQuiet = false
    @State private var showAllApps = false
    @State private var showAllCells = false

    var body: some View {
        switch model.windowsRead {
        case .none:
            Card(title: "桌面与窗口") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页只读：屏幕上摊着哪些窗、属于哪几家、有没有窗跑到所有显示器范围外、"
                         + "有没有窗画不出东西、几块屏各多大。全程不动别人的窗口，也不改任何设置。"
                         + "本机实测一趟几十毫秒。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("h-scan", title: "现在看一次", enabled: !model.busy, primary: true) {
                        model.refreshGroups(for: "H")
                    }
                }
            }
        case .broken(let why):
            Card(title: "桌面与窗口") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("h-retry", title: "再试一次") { model.refreshGroups(for: "H") }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                // 一条结论都没有 = 这一路没读到。这时候铺四张空卡片比铺一句"读不到"更坏：
                // 人会读成"这台机器没什么可挑的"。
                if r.empty {
                    Card(title: "这一路没读到", tone: .bad, toneId: "windows") {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("核心答了一份 JSON，但一条结论都没有 —— 按读不到处理，"
                                 + "不是「这台机器一切正常」。具体哪一步没跑成，看下面那几句。")
                                .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                                .fixedSize(horizontal: false, vertical: true)
                            ForEach(r.errors, id: \.self) { e in
                                Text("少了一处：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            Tap("h-retry2", title: "再试一次") { model.refreshGroups(for: "H") }
                        }
                    }
                } else {
                    let loud = r.items.filter { !$0.quiet }
                    let quiet = r.items.filter { $0.quiet }
                    summaryCard(r)
                    Card(title: "要看的那些（\(loud.count) 条）",
                         tone: verdictTone(r.worst), toneId: "windows") {
                        VStack(alignment: .leading, spacing: 2) {
                            if loud.isEmpty {
                                Text("这一趟没判出要紧的，也没有读不到的 —— 下面那些是每条的原文。")
                                    .font(Brand.F.note).foregroundColor(Brand.C.ink)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            ForEach(loud) { row($0) }
                        }
                    }
                    quietCard(quiet)
                    traySection
                    displaysCard(r)
                    appsCard(r)
                    badCard(r)
                }
            }
        }
    }

    /// 菜单栏那一格。它挂在 H 页里而不是另开一栏：这一页本来就是"屏幕上摊着什么东西"，
    /// 而菜单栏那 21 格和窗口那几十扇来自同一份清单（只差层号）。
    ///
    /// 三种形状各算各的，界面上不合并：覆盖层不是一格图标（本机实测昱弘播控那条 1040 点，
    /// 它把图标往左挤走），占位窗也不是一格图标（百度输入法那格 0×0）。
    /// 把两者数进"图标"里，屏幕上那句"菜单栏上 19 格"就成了 21 格的谎。
    @ViewBuilder private var traySection: some View {
        switch model.trayRead {
        case .none:
            EmptyView()
        case .broken(let why):
            Card(title: "菜单栏图标", tone: .bad, toneId: "tray") {
                VStack(alignment: .leading, spacing: 6) {
                    Text("这一路没读到（\(why)）—— 上面那些窗的结论是另一路读来的，没受影响。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("h-tray-retry", title: "再试一次") { model.refreshGroups(for: "H") }
                }
            }
        case .value(let t):
            let shown = showAllCells ? t.items : Array(t.items.prefix(trayRowsDefault))
            // 两种情况按「读不到」那一档点灯：一格都没读到（卡片标题这时印的正是一个「0 格」，
            // 不点灯人只会读成"这台机器菜单栏上没东西"），以及核心自己报了少一处
            // （归属那一整路塌了：图标数照给，但那几格一家都不认得）。
            // 界面在这里不判好坏：判的是"核心带来的 errors 有没有条"这件事本身，
            // 哪一档算要紧由核心在采集那一处说（它不给判语，界面无权替它判）。
            Card(title: t.cardTitle, tone: (t.items.isEmpty || !t.errors.isEmpty) ? .bad : nil,
                 toneId: "tray") {
                VStack(alignment: .leading, spacing: 2) {
                    Row("这一趟", t.line.isEmpty ? "核心没给总结句（按读不到处理）" : t.line)
                    if t.items.isEmpty {
                        HStack(alignment: .top, spacing: 8) {
                            // 这颗点不只是装饰：探针按 tray-none 身份数它，
                            // 判据因此量得到"那一句到底铺上树了没"，而不是只量界面自己算的那句话。
                            SolidPad(raw: Brand.C.alarmRaw, id: "tray-none")
                                .frame(width: 8, height: 8)
                                .clipShape(Circle())
                                .padding(.top, 5)
                            Text(t.emptyLine)
                                .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    ForEach(shown) { TrayCellRow(t: $0, busy: model.busy, onAction: onAction) }
                    if !showAllCells && t.items.count > shown.count {
                        Tap("h-tray-all", title: "把剩下 \(t.items.count - shown.count) 格也铺开") {
                            showAllCells = true
                        }
                    }
                    // 那句"能不能动手"由核心带出来：界面上不摆一颗做不到的片子。
                    Text(t.manageLine)
                        .font(Brand.F.caption).lineSpacing(Brand.L.caption)
                        .foregroundColor(t.manageable ? Brand.C.warn : Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    if t.wantsAx {
                        Tap("h-tray-ax", title: "放行辅助功能", enabled: !model.busy) {
                            onAction(.trayAllowAX)
                        }
                    }
                    Text(t.scope.isEmpty ? "核心没给口径句 —— 查了什么、故意没查什么，界面不知道。"
                                          : "口径：" + t.scope)
                        .font(Brand.F.micro).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                    ForEach(Array(t.errors.enumerated()), id: \.offset) { _, e in
                        HStack(alignment: .top, spacing: 8) {
                            // 每一行前面落一颗 tray-err 身份的点：判据数得出"核心送来的原因到底上没上屏"。
                            // 只有 trayErr= 那一条读数的话，"数据到了模型、屏幕上一行没摆"就看不见。
                            SolidPad(raw: Brand.C.warnRaw, id: "tray-err")
                                .frame(width: 6, height: 6)
                                .clipShape(Circle())
                                .padding(.top, 6)
                            Text("少了一处：\(e)")
                                .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.warn)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder private func row(_ it: CheckItem) -> some View {
        CheckRow(it: it, canJump: navGroups.first { $0.code == it.group }?.done == true,
                 idPrefix: "h", onJump: onJump)
    }

    private func summaryCard(_ r: WindowsReport) -> some View {
        Card(title: "这一趟看到了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("总结", r.line.isEmpty ? "核心这一趟没给总结句（按读不到处理）" : r.line,
                    hint: summaryHint(r))
                ForEach(r.errors, id: \.self) { e in
                    Text("少了一处：\(e)").font(Brand.F.caption).lineSpacing(Brand.L.caption)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                // 这一格管到哪一步为止，是核心自己说的（它才知道哪几路故意没走）。
                // 界面在这里另起一套说法，就是给「桌面与窗口到底管几件事」添第二个答案。
                Text(r.scope.isEmpty ? "核心这一趟没给口径句 —— 查了什么、故意没查什么，界面不知道。"
                                      : "口径：" + r.scope)
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("h-rescan", title: "重新看一次") { model.refreshGroups(for: "H") }
            }
        }
    }

    /// 时长与时间戳都是可选的：缺哪一半就照实少哪一半，不许拿 0 或空串顶成一个读数。
    private func summaryHint(_ r: WindowsReport) -> String {
        var parts: [String] = []
        parts.append(r.tookMs > 0 ? "用了 \(r.tookMs) ms" : "读不到（没记时长）")
        if !r.generatedAt.isEmpty { parts.append("查于 " + r.generatedAt) }
        parts.append(r.total == r.items.count ? "共 \(r.items.count) 条"
                                              : "条数对不上：核心说 \(r.total) 条，这一页收到 \(r.items.count) 条")
        return parts.joined(separator: " ｜ ")
    }

    @ViewBuilder private func quietCard(_ facts: [CheckItem]) -> some View {
        if !facts.isEmpty {
            Card(title: "判过没事（\(facts.count) 条）") {
                VStack(alignment: .leading, spacing: 6) {
                    if showQuiet {
                        ForEach(facts) { row($0) }
                        Tap("h-quiet", title: "收回去") { showQuiet = false }
                    } else {
                        Text("这 \(facts.count) 条这一趟判过没事，先不占屏幕 —— 要核对它们各按哪条线判的，铺开看。")
                            .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                        Tap("h-quiet", title: "把 \(facts.count) 条没事的铺开") { showQuiet = true }
                    }
                }
            }
        }
    }

    /// 屏那一块：一行一块，名字与两档尺寸都是核心给的。
    /// 这一块自己不点灯 —— 「这一页最坏到哪一档」那颗灯已经在上面那张卡上，两排灯各自亮法迟早打架。
    /// 一块屏都没有时也不铺一条空行假装"这台机器没接屏"：那是「显示器范围」那一条结论要说的话。
    private func displaysCard(_ r: WindowsReport) -> some View {
        Card(title: "屏（\(r.displays.count) 块）") {
            VStack(alignment: .leading, spacing: 2) {
                ForEach(r.displays) { d in
                    HStack(alignment: .top, spacing: 8) {
                        Text(d.name).font(Brand.F.note).foregroundColor(Brand.C.ink)
                            .fixedSize(horizontal: false, vertical: true)
                            .textSelection(.enabled)
                        Text("起点 \(d.x),\(d.y)")
                            .font(Brand.F.mono).foregroundColor(Brand.C.faint)
                            .textSelection(.enabled)
                        Spacer(minLength: 0)
                    }
                    .padding(.vertical, 2)
                    .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
                }
                if r.displays.isEmpty {
                    Text("这一趟一块屏的范围都没读到 —— 「窗在不在屏内」这一条因此判不了，"
                         + "它不是「这台机器没接显示器」。哪一步没跑成，看上面那几条结论的出处。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    // 起点那一格为什么要给人看：副屏挂在主屏左边时 x 是负数，
                    // 「屏外」那一条判的就是矩形有没有落进任何一块范围里，看不出排列就会看不懂结果。
                    Text("范围与窗口矩形是同一套全局坐标（原点在主屏左上角，y 向下），所以屏外那一条是直接比出来的，不是估的。")
                        .font(Brand.F.micro).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func appsCard(_ r: WindowsReport) -> some View {
        let shown = showAllApps ? r.apps : Array(r.apps.prefix(appRowsDefault))
        return Card(title: "窗最多的几家（共 \(r.apps.count) 家）") {
            VStack(alignment: .leading, spacing: 2) {
                if r.apps.isEmpty {
                    Text("这一趟没有窗口可归家 —— 连清单都没拿到，不是「这台机器没开应用」。")
                        .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(shown) { WinAppRow(a: $0) }
                if !showAllApps && r.apps.count > shown.count {
                    Tap("h-all-apps", title: "把剩下 \(r.apps.count - shown.count) 家也铺开") {
                        showAllApps = true
                    }
                }
                if !r.apps.isEmpty {
                    Text("这里只按家数归了 \(r.apps.count) 家。逐扇的清单这一页不铺：这一趟一共 \(r.windowCount) 扇，"
                         + "全铺一屏找不到东西，而人要找的那一扇多半就在上面「要看的那些」那几条里。")
                        .font(Brand.F.micro).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    /// 有内容才现身：一扇都没被点名就不铺这一张卡（没事的时候它只会占半屏）。
    /// 这一张也不另点一颗灯，理由同屏那块：一页一颗灯。
    @ViewBuilder private func badCard(_ r: WindowsReport) -> some View {
        if !r.bad.isEmpty {
            Card(title: "被点名的窗（\(r.bad.count) 扇）") {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(r.bad) { BadWindowRow(w: $0) }
                    Text("本软件不动别人的窗口（苹果没给公开手段）：把这扇窗拖回屏内，"
                         + "或在那家应用的「窗口」菜单里选中它；关不掉的再去 B 组看它是哪个进程。")
                        .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }
}
