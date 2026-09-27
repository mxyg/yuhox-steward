import AppKit
import SwiftUI

// F 组「体检与修复」那一页：这台机器现在有哪几处要紧、每一条该去哪儿修。
//
// 一页一个字都不判：status / value / source / fix / group 全是核心带回来的（rules.go 里那条线），
// 视图只做三件事 —— 把行铺全、把「读不到」印在结论该站的位置上、
// 把判过没事的那几条收起来（它们占屏幕但不找人），收着的条数在标题里数着。
//
// 「修复」这一版只做半句：每条要紧的把你带到该修的那一组；动过系统项要还原，走 A 页那份台账。
// 这一页故意没有一颗"一键修好"：那要每条判据都配一条可回滚的动作，现在还没有，
// 摆一颗按下去什么都不改的片子比不做更坏（未做页零控件那条规矩，同一句话的另一半）。

extension CheckItem {
    /// 屏幕上那三个字。核心给的是机器词（ok / warn / unread），词表在界面这一侧；
    /// 认不得的词一律落「读不到」—— 解码层同一个取向：假话少的那一边。
    var word: String {
        switch status {
        case "ok": return "没事"
        case "warn": return "要紧"
        default: return "读不到"
        }
    }
    var chip: Color {
        switch status {
        case "ok": return Brand.C.ok
        case "warn": return Brand.C.warn
        default: return Brand.C.alarm
        }
    }
    /// 每行那颗点的颜色走的同一处判定（Raw 给真 NSView，探针数得到它）：
    /// 屏幕上铺了几行只有这块真 NSView 说得出话，SwiftUI 的 Text 在渲染树里没有身份。
    var chipRaw: UInt32 {
        switch status {
        case "ok": return Brand.C.okRaw
        case "warn": return Brand.C.warnRaw
        default: return Brand.C.alarmRaw
        }
    }
    /// 「没事」的那几条件不占默认版面：它们不需要人动手，只在人想核对口径时才看。
    var quiet: Bool { status == "ok" }
}

/// 灯的颜色只由那一趟报告自己挑出来的判语决定（Groups.swift）：
/// 视图不自己扫一遍 items 再判一次，两处判迟早打架。
/// F 与 H 两页共用这一处 —— 两页的判语都是同一个三词表（ok / warn / unread）。
func verdictTone(_ worst: String?) -> Tone? {
    switch worst {
    case "warn": return .watch
    case "unread": return .bad
    default: return nil
    }
}

/// 一条结论一行：判语 + 标题 + 核心那句读数，下面两行小字是「怎么修」和「出处」。
/// 出处必须跟着：同一句「剩 902 GiB」，statfs 来的和 df 来的两回事，
/// 而读不到的那一条更要紧 —— 人要能看出它是哪一步没跑成。
///
/// 这一行是 F 与 H 两页共用的：两页的条目形状一字不差（CheckItem，字段名跟着核心的
/// CheckItem/Finding 走），各自铺一遍就是同一件事有两处代码可改，改一处漏一处。
/// idPrefix 是那半处差异：两颗片子在不同页上要能被探针分开点名，
/// 所以「去 B 组」这一颗在 F 页叫 f-go-ghost、在 H 页叫 h-go-ghost。
struct CheckRow: View {
    let it: CheckItem
    /// 这一条的「去哪儿修」在这版界面里到底有没有一页可去（没做的组不许跳过去吃占位页）。
    let canJump: Bool
    let idPrefix: String
    let onJump: (String) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            HStack(alignment: .top, spacing: 8) {
                SolidPad(raw: it.chipRaw, id: "chip-\(it.id)")
                    .frame(width: 8, height: 8)
                    .clipShape(Circle())
                    .padding(.top, 4)
                Text(it.word).font(Brand.F.caption).foregroundColor(it.chip)
                    .frame(width: 46, alignment: .leading)
                VStack(alignment: .leading, spacing: 2) {
                    Text(it.title).font(Brand.F.label).foregroundColor(Brand.C.gan)
                    Text(it.value.isEmpty ? "核心没给这一条的话（按读不到处理）" : it.value)
                        .font(Brand.F.note).lineSpacing(Brand.L.note)
                        .foregroundColor(it.status == "ok" ? Brand.C.ink : Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                        .textSelection(.enabled)
                    if !it.fix.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Text("怎么修：" + it.fix)
                                .font(Brand.F.note).lineSpacing(Brand.L.note)
                                .foregroundColor(Brand.C.ink)
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                            if canJump && !it.group.isEmpty {
                                Tap("\(idPrefix)-go-\(it.id)", title: "去 \(it.group) 组") { onJump(it.group) }
                            }
                        }
                    }
                    if !it.source.isEmpty {
                        Text("出处：" + it.source).font(Brand.F.micro).lineSpacing(Brand.L.caption)
                            .foregroundColor(Brand.C.faint)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(.vertical, 4)
            .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
        }
    }
}

struct CheckPage: View {
    @ObservedObject var model: Model
    let onJump: (String) -> Void
    /// 展开态存在这一页的 @State 里：它不随实采回来而重建，收着/铺开不会被人一点就自己跳回去。
    @State private var showQuiet = false

    var body: some View {
        switch model.checkRead {
        case .none:
            Card(title: "体检") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页问七件便宜的事：内存压力、交换分区、磁盘余量、常驻启动项、"
                         + "退掉后还赖着的进程、系统热告警、常驻服务的内存走势。"
                         + "本机实测一趟约 2 秒，全程只读 —— 不动盘、不改设置。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("f-scan", title: "现在查一次",
                        enabled: model.checkRunning.isEmpty && !model.busy, primary: true) {
                        model.loadCheck()
                    }
                }
            }
        case .broken(let why):
            Card(title: "体检") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("f-retry", title: "再试一次") { model.loadCheck() }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                if !model.checkRunning.isEmpty {
                    Text(model.checkRunning + " —— 下面这些还是上一轮的数").font(Brand.F.note)
                        .foregroundColor(Brand.C.warn)
                }
                // 一条结论都没有 = 这一路没读到。这时候印两张空卡片比印一句"读不到"更坏：
                // 人会读成"这台机器没什么可挑的"。
                if r.empty {
                    Card(title: "这一路没读到", tone: .bad, toneId: "check") {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("核心答了一份 JSON，但一条结论都没有 —— 按读不到处理，"
                                 + "不是「这台机器一切正常」。具体哪一步没跑成，看下面那几句。")
                                .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                                .fixedSize(horizontal: false, vertical: true)
                            ForEach(r.errors, id: \.self) { e in
                                Text("少了一处：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            Tap("f-retry2", title: "再试一次") { model.loadCheck() }
                        }
                    }
                } else {
                    let loud = r.items.filter { !$0.quiet }
                    let quiet = r.items.filter { $0.quiet }
                    summaryCard(r)
                    Card(title: "要看的那些（\(loud.count) 条）",
                         tone: verdictTone(r.worst), toneId: "check") {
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
                 idPrefix: "f", onJump: onJump)
    }

    private func summaryCard(_ r: CheckReport) -> some View {
        Card(title: "这一趟查到了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("总结", r.line.isEmpty ? "核心这一趟没给总结句（按读不到处理）" : r.line,
                    hint: summaryHint(r))
                ForEach(r.errors, id: \.self) { e in
                    Text("少了一处：\(e)").font(Brand.F.caption).lineSpacing(Brand.L.caption)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                // 这一趟跑了什么、没跑什么，是核心自己说的（它才知道哪两条被掐掉了）；
                // 界面在这里另起一套说法，就是给"体检到底查了几件事"这个问题添第二个答案。
                Text(r.scope.isEmpty ? "核心这一趟没给口径句 —— 查了哪几条、故意没查哪几条，界面不知道。"
                                      : "口径：" + r.scope)
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("f-rescan", title: "重新查一次", enabled: model.checkRunning.isEmpty) {
                    model.loadCheck()
                }
            }
        }
    }

    /// 时长与时间戳都是可选的：缺哪一半就照实少哪一半，不许拿 0 或空串顶成一个读数。
    private func summaryHint(_ r: CheckReport) -> String {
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
                        Tap("f-quiet", title: "收回去") { showQuiet = false }
                    } else {
                        Text("这 \(facts.count) 条这一趟判过没事，先不占屏幕 —— 要核对它们各按哪条线判的，铺开看。")
                            .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                        Tap("f-quiet", title: "把 \(facts.count) 条没事的铺开") { showQuiet = true }
                    }
                }
            }
        }
    }
}
