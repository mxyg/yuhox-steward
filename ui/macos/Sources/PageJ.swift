import AppKit
import SwiftUI

// J 组「安全」那一页：这台机器对外露着哪些口、谁在开机时常驻、主页与搜索被改过没有、
// 常驻那批包签没签名、公没公证。
//
// 一页一个字都不判：status / value / source / fix 全是核心判完带回来的
// （internal/security/report.go 那份 healthcheck 形状），视图只做三件事 ——
// 把行铺全、把「读不到」印在结论该站的位置上、把判过没事的收起来（它们不找人）。
//
// 这一页没有一颗「一键加固」：改防线要 root、要动系统设置，而现在每条判据都还没有
// 配套的、可还原的动作。摆一颗按下去什么都不改的片子，比不做更坏（F 页同一句话的另一半）。
//
// 条目形状与 F 页一字不差，所以 CheckRow / worstWord 都复用：两处各铺一遍
// 「读不到排在哪、出处印在哪儿」，迟早改一处漏一处。

struct SecPage: View {
    @ObservedObject var model: Model
    let onJump: (String) -> Void
    /// 展开态存在这一页的 @State 里：它不随实采回来而重建，收着/铺开不会被人一点就自己跳回去。
    @State private var showQuiet = false

    var body: some View {
        switch model.secRead {
        case .none:
            Card(title: "安全") {
                VStack(alignment: .leading, spacing: 8) {
                    Text(model.secRunning.isEmpty
                             ? "正在读这一页（九路取数，本机实测几十毫秒）。"
                             : model.secRunning)
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("j-scan", title: "现在查一次",
                        enabled: model.secRunning.isEmpty && !model.busy) {
                        model.loadSecurity(refresh: false)
                    }
                }
            }
        case .broken(let why):
            Card(title: "安全") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("j-retry", title: "再试一次") { model.loadSecurity(refresh: false) }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                if !model.secRunning.isEmpty {
                    Text(model.secRunning + " —— 下面这些还是上一轮的数").font(Brand.F.note)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                // 一格都没有 = 这一路没读到。这时候印一排空卡片比印一句「读不到」更坏：
                // 人会读成「这台机器什么都没查出问题」。
                if r.empty {
                    Card(title: "这一路没读到", tone: .bad, toneId: "security") {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("核心答了一份 JSON，但一条结论都没有 —— 按读不到处理，"
                                 + "不是「这台机器一切安全」。具体哪一路没接通，看下面那几句。")
                                .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                                .fixedSize(horizontal: false, vertical: true)
                            ForEach(r.errors, id: \.self) { e in
                                HStack(alignment: .top, spacing: 8) {
                                    // 与 H 页同一口径：每行前面落一颗 sec-err 身份的点，
                                    // 判据数得出「核心送来的原因到底上没上屏」。只有 secErr= 那一条读数的话，
                                    // 数据到了模型、屏幕上一行没摆，就看不见。
                                    SolidPad(raw: Brand.C.warnRaw, id: "sec-err")
                                        .frame(width: 6, height: 6)
                                        .clipShape(Circle())
                                        .padding(.top, 6)
                                    Text("少了一处：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                            }
                            Tap("j-retry2", title: "再试一次") { model.loadSecurity(refresh: false) }
                        }
                    }
                } else {
                    let loud = r.items.filter { !$0.quiet }
                    let quiet = r.items.filter { $0.quiet }
                    summaryCard(r)
                    btmCard()
                    Card(title: "要看的那些（\(loud.count) 条）",
                         tone: verdictTone(r.worst), toneId: "security") {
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
                }
            }
        }
    }

    @ViewBuilder private func row(_ it: CheckItem) -> some View {
        CheckRow(it: it, canJump: navGroups.first { $0.code == it.group }?.done == true,
                 idPrefix: "j", onJump: onJump)
    }

    private func summaryCard(_ r: SecurityReport) -> some View {
        Card(title: "这一趟查到了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("总结", r.line.isEmpty ? "核心这一趟没给总结句（按读不到处理）" : r.line,
                    hint: summaryHint(r))
                ForEach(r.errors, id: \.self) { e in
                    HStack(alignment: .top, spacing: 8) {
                        // 同「这一路没读到」那张卡：每行一颗 sec-err，判据数得出原因上没上屏。
                        SolidPad(raw: Brand.C.warnRaw, id: "sec-err")
                            .frame(width: 6, height: 6)
                            .clipShape(Circle())
                            .padding(.top, 6)
                        Text("少了一处：\(e)").font(Brand.F.caption).lineSpacing(Brand.L.caption)
                            .foregroundColor(Brand.C.warn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                // 签名那一路查了几家、还有几家没查：这两个数只有核心知道。
                // 不印出来，屏幕上那句「N 家已公证」就会被读成「这台机器的常驻项查完了」。
                if r.sigChecked > 0 || r.sigSkipped > 0 {
                    HStack(alignment: .top, spacing: 8) {
                        // 这颗不是装饰：探针按 sec-sig 数它，判据量得到「那两个数到底上没上屏」。
                        // 少了这一句，屏幕上那句「N 家已公证」就会被读成整台机器查完了。
                        SolidPad(raw: Brand.C.lineRaw, id: "sec-sig")
                            .frame(width: 6, height: 6)
                            .clipShape(Circle())
                            .padding(.top, 6)
                        Text("签名那一格：查了 \(r.sigChecked) 家"
                             + (r.sigSkipped > 0 ? "，预算外用掉 \(r.sigSkipped) 家（按没判处理）" : "，没有因为预算放弃的"))
                            .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                Text(r.scope.isEmpty ? "核心这一趟没给口径句 —— 查了哪几路、故意没查哪几路，界面不知道。"
                                      : "口径：" + r.scope)
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("j-rescan", title: "重新查一次", enabled: model.secRunning.isEmpty) {
                    model.loadSecurity(refresh: false)
                }
            }
        }
    }

    /// 时长与时间戳都是可选的：缺哪一半就照实少哪一半，不许拿 0 或空串顶成一个读数。
    private func summaryHint(_ r: SecurityReport) -> String {
        var parts: [String] = []
        parts.append(r.tookMs > 0 ? "用了 \(r.tookMs) ms" : "读不到（没记时长）")
        if !r.generatedAt.isEmpty { parts.append("查于 " + r.generatedAt) }
        parts.append(r.total == r.items.count ? "共 \(r.items.count) 格"
                                              : "格数对不上：核心说 \(r.total) 格，这一页收到 \(r.items.count) 格")
        return parts.joined(separator: " ｜ ")
    }

    /// 这颗按钮要单独说明，因为它按下去会在人的屏幕上弹一层系统密码框：
    /// 不预告就摁下去，人只会看见一个来路不明的框。这一段讲的是"按下会发生什么"，
    /// 不是这一格的结论（结论在常驻账那一格里，由核心写）。
    /// 本机实测：sfltool dumpbtm 停在一次系统授权上，没人点就不返回（五分钟 0 字节），
    /// 而我们掐掉客户端并不会把那层弹窗一起带走 —— 所以最后一句必须给。
    private func btmCard() -> some View {
        Card(title: "苹果那本常驻账") {
            VStack(alignment: .leading, spacing: 6) {
                Text("进这一页读的是上一次活读落下的那一份（所以它不弹框、不等授权）；"
                     + "按下这颗才会现问苹果一次，屏幕上会弹一层系统密码框，只有您能点。"
                     + "没人点的话我们最多等 120 秒就掐掉，掐掉之后那一层框还留在屏幕上，要您自己关掉它。")
                    .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("j-btm-refresh", title: "重新读苹果那本账",
                    enabled: model.secRunning.isEmpty && !model.busy) {
                    model.loadSecurity(refresh: true)
                }
            }
        }
    }

    @ViewBuilder private func quietCard(_ facts: [CheckItem]) -> some View {
        if !facts.isEmpty {
            Card(title: "判过没事（\(facts.count) 格）") {
                VStack(alignment: .leading, spacing: 6) {
                    if showQuiet {
                        ForEach(facts) { row($0) }
                        Tap("j-quiet", title: "收回去") { showQuiet = false }
                    } else {
                        Text("这 \(facts.count) 格这一趟判过没事，先不占屏幕 —— 要核对它们各按哪条线判的，铺开看。")
                            .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                        Tap("j-quiet", title: "把 \(facts.count) 格没事的铺开") { showQuiet = true }
                    }
                }
            }
        }
    }
}
