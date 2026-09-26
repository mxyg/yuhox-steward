import SwiftUI

// 主屏不是列表，是当前状态（规格 §6）。四块自上而下固定，每块自带操作。
// 这里一个字都不判：状态→文案/按钮在 panelCopy 里判完，视图只把字摆出来、
// 把点下去的那颗按钮翻译成一个 Action 交出去。
struct Panel: View {
    @ObservedObject var model: Model
    let onAction: (Action) -> Void
    /// 菜单栏面板固定 380；主窗口传 nil：写死宽度会把整窗撑走 ——
    /// 内容区那条滚动条（这台机器是"始终显示"档）占 15 点，752+40+32+15 就超出 1040 了。
    var width: CGFloat? = 380
    /// 产品名与标志：菜单栏那一屏要（它是唯一的门面），主窗口左栏已经有了，不再重复一遍。
    var showHeader: Bool = true
    @State private var minutes: Int = 60

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if showHeader {
                HStack(spacing: 6) {
                    MarkColor(height: 15)
                    Text(Brand.productName).font(Brand.F.ui).fontWeight(.semibold).foregroundColor(Brand.C.gan)
                }
            }
            if let e = model.error {
                Text("核心读不出：\(e)").font(Brand.F.note).foregroundColor(Brand.C.alarm)
            } else if let c = model.copy {
                lidBlock(c)
                awakeBlock(c)
                assertionsBlock(c)
                agentBlock(c)
                if model.busy {
                    Text("执行中，正在回读系统实测值…").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                } else if let n = model.notice {
                    // 明说这是上一次操作的结果，不是当前状态（当前状态在上面那四块里）。
                    Text("上一次操作的结果").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    Text(n).font(Brand.F.note).lineSpacing(Brand.L.note)
                        .fixedSize(horizontal: false, vertical: true)
                }
            } else {
                Text("正在对账…").font(Brand.F.note).foregroundColor(Brand.C.muted)
            }
            Spacer(minLength: 0)
        }
        .padding(14)
        .frame(width: width, alignment: .leading)
    }

    private func sectionTitle(_ title: String) -> some View {
        Text(title).font(Brand.F.caption).foregroundColor(Brand.C.muted)
    }

    private func stateLine(_ body: String) -> some View {
        Text(body).font(Brand.F.note).lineSpacing(Brand.L.note)
            .foregroundColor(Brand.C.ink)
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
    }

    // 上限筛过的档位；用户没选或选的那档被上限挤掉了，就落在第一档。
    private func chosen(_ c: PanelCopy) -> Int {
        c.lidSlots.contains(minutes) ? minutes : (c.lidSlots.first ?? 60)
    }

    private func slotLabel(_ m: Int) -> String {
        m % 60 == 0 ? "\(m / 60) 小时" : "\(m) 分钟"
    }

    @ViewBuilder private func lidBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            sectionTitle("合盖保护")
            stateLine(c.lidLine)
            Text(escalateNotice)
                .font(Brand.F.caption).lineSpacing(Brand.L.caption)
                .foregroundColor(Brand.C.muted)
                .fixedSize(horizontal: false, vertical: true)
            if c.canEnable {
                Picker("时长", selection: Binding(
                    get: { self.chosen(c) },
                    set: { minutes = $0 })) {
                    ForEach(c.lidSlots, id: \.self) { m in
                        Text(slotLabel(m)).tag(m)
                    }
                }
                .pickerStyle(.segmented).labelsHidden().fixedSize()
                Text(c.durationHint).font(Brand.F.caption).foregroundColor(Brand.C.muted)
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
        VStack(alignment: .leading, spacing: 5) {
            sectionTitle("常亮")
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
        }
    }

    @ViewBuilder private func assertionsBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            sectionTitle("谁在阻止休眠")
            stateLine(c.assertionsHeader)
            if let rows = model.assertionRows, !rows.isEmpty {
                ForEach(rows, id: \.self) { r in
                    Text(r).font(Brand.F.monoMicro).foregroundColor(Brand.C.muted)
                }
            }
        }
    }

    @ViewBuilder private func agentBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            sectionTitle("常驻核心")
            stateLine(c.agentLine)
            Button(c.agentAction) {
                onAction(c.agentInstalled ? .uninstallAgent : .installAgent)
            }
            .disabled(model.busy)
        }
    }
}
