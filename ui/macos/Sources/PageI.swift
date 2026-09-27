import AppKit
import SwiftUI

// I 组「硬件与外设」那一页：这台机器是什么、电池怎么样、盘是什么盘、
// 半夜为什么自己醒、插了什么东西。
//
// 这一页一个字都不判：每一条读数是核心带着 measured / note / source 回来的，
// 视图只做三件事 —— 把行铺全、把"读不到"印在数该站的位置上、
// 把长到能吃掉半屏的那几条（唤醒明细、外设属性串）折起来并给一颗当场展开的。
//
// 来源那一行不许省：同一个"64 GB"从 sysctl 来和从 system_profiler 来是两件事，
// 升级后没重启那类不一致，只有带着来源才判得清该信谁。

/// 折起来时一屏能读完的宽度：再长就把行高顶成半屏（唤醒明细实测一千多字）。
private let foldAt = 150

private struct FactRow: View {
    let f: HWFact
    /// 展开状态按 key 存在父视图那份集合里，不存 @State：
    /// 3 秒一次的刷新与重新排布会把行重建，@State 会把人刚展开的那条自己收回去。
    let open: Bool
    let onToggle: () -> Void

    var body: some View {
        let v = f.measured ? f.value : (f.note.isEmpty ? "读不到（核心没给原因）" : f.note)
        let long = v.count > foldAt
        VStack(alignment: .leading, spacing: 1) {
            HStack(alignment: .top, spacing: 8) {
                Text(f.label).font(Brand.F.label).foregroundColor(Brand.C.muted)
                    .frame(width: 210, alignment: .leading)
                    .fixedSize(horizontal: false, vertical: true)
                Text(long && !open ? String(Array(v.prefix(foldAt))) + "…" : v)
                    .font(Brand.F.note).lineSpacing(Brand.L.note)
                    .foregroundColor(f.measured ? Brand.C.ink : Brand.C.warn)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                Spacer(minLength: 0)
                if long {
                    Tap("i-open-\(f.id)", title: open ? "收起" : "看全（\(v.count) 字）", run: onToggle)
                }
            }
            .padding(.vertical, 2)
            .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
        }
    }
}

struct HWPage: View {
    @ObservedObject var model: Model
    /// 展开的行按「块/key」记：不同块里可能撞同一个 key，拼上块名才不会一处展开两处跟着动。
    @State private var open: Set<String> = []
    /// 条目多的块（盘、外设）默认只铺前 14 行：这台机器实测盘 40 条、外设 25 条，
    /// 全铺出来一屏找不到东西，但一条都不许少 —— 收起的那几条在标题里数着。
    @State private var showAll: Set<String> = []

    var body: some View {
        switch model.hwRead {
        case .none:
            Card(title: "硬件与外设") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页要把 system_profiler 七个类型问一遍、再翻 pmset 的唤醒日志，"
                         + "本机实测十几秒，所以只在你要看的时候跑。全程只读：不动盘、不改电源设置。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("i-scan", title: "现在查一次",
                        enabled: model.hwRunning.isEmpty && !model.busy, primary: true) {
                        model.loadHW()
                    }
                }
            }
        case .broken(let why):
            Card(title: "硬件与外设") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                Tap("i-retry", title: "再试一次") { model.loadHW() }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                if !model.hwRunning.isEmpty {
                    Text(model.hwRunning + " —— 下面这些还是上一轮的数").font(Brand.F.note)
                        .foregroundColor(Brand.C.warn)
                }
                // 五块全空 = 这一路压根没读到。这时候印五个空卡片比印一句"读不到"更坏：
                // 人会以为这台机器没有盘、没有电池。
                if r.empty {
                    Card(title: "这一路没读到") {
                        Text("核心答了一份 JSON，但五块（机器/电源/盘/唤醒/外设）一条事实都没有 —— "
                             + "按读不到处理。多半是 system_profiler、sysctl、pmset 这几条命令一起没跑成，"
                             + "具体哪一条，看下面那句。")
                            .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.alarm)
                            .fixedSize(horizontal: false, vertical: true)
                        ForEach(r.errors, id: \.self) { e in
                            Text("少了一处：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        Tap("i-retry2", title: "再试一次") { model.loadHW() }
                    }
                } else {
                    summaryCard(r)
                    blockCard("机器身份与规格", "system", r.system)
                    blockCard("电源、电池与温度", "power", r.power)
                    blockCard("盘、接口与 SMART", "disks", r.disks)
                    blockCard("唤醒源与睡眠设置", "wakes", r.wakes)
                    blockCard("外设", "periphs", r.periphs)
                }
            }
        }
    }

    private func summaryCard(_ r: HWReport) -> some View {
        Card(title: "这一趟查到了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("总结", r.line.isEmpty ? "核心这一趟没给总结句（按读不到处理）" : r.line,
                    hint: r.tookMs > 0 ? "用了 \(r.tookMs) ms" : "读不到（没记时长）")
                ForEach(r.errors, id: \.self) { e in
                    Text("少了一处：\(e)").font(Brand.F.caption).lineSpacing(Brand.L.caption)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Text("口径：这一版全部走系统级来源（sysctl / pmset / diskutil / system_profiler），"
                     + "用户级的偏好设置这一趟没查。温度与风扇在这台机器上要 root，"
                     + "苹果不给普通进程读 —— 那两格就照实印读不到，不拿一个估的数顶上去。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func blockCard(_ title: String, _ group: String, _ facts: [HWFact]) -> some View {
        let unreadN = facts.filter { !$0.measured }.count
        let all = showAll.contains(group)
        let shown = all ? facts : Array(facts.prefix(14))
        Card(title: "\(title)（\(facts.count) 条" + (unreadN > 0 ? "，其中 \(unreadN) 条读不到" : "") + "）") {
            VStack(alignment: .leading, spacing: 2) {
                if facts.isEmpty {
                    Text("这一块一条都没读到 —— 按读不到处理，不是「这台机器没有这一类东西」。")
                        .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(shown) { f in
                    FactRow(f: f, open: open.contains("\(group)/\(f.id)")) {
                        let k = "\(group)/\(f.id)"
                        if open.contains(k) { open.remove(k) } else { open.insert(k) }
                    }
                }
                if !all && facts.count > shown.count {
                    Tap("i-all-\(group)", title: "把剩下 \(facts.count - shown.count) 条也铺开") {
                        showAll.insert(group)
                    }
                }
                // 来源去重后印在块尾：每行都带一遍同样的命令，等于把屏幕让给路径。
                let src = Array(Set(facts.map { $0.source })).filter { !$0.isEmpty }.sorted()
                if !src.isEmpty {
                    Text("这一块的来源：" + src.joined(separator: " ｜ "))
                        .font(Brand.F.micro).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }
}
