import SwiftUI

// 主屏不是列表，是当前状态（规格 §6）。四块自上而下固定，每块自带操作（Task 4 接按钮）。
// 这里一个字都不判：所有字都来自 panelCopy，视图里不许出现 `if flag == 1`。
struct Panel: View {
    @ObservedObject var model: Model

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("昱弘设备管家").font(.system(size: 14, weight: .semibold))
            if let e = model.error {
                Text("核心读不出：\(e)").font(.system(size: 12)).foregroundColor(.red)
            } else if let c = model.copy {
                section("合盖保护", c.lidLine)
                section("常亮", c.awakeLine)
                assertionsBlock(c)
                section("常驻核心", c.agentLine)
                if let n = model.notice {
                    Text(n).font(.system(size: 11)).foregroundColor(.secondary)
                }
            } else {
                Text("正在对账…").font(.system(size: 12)).foregroundColor(.secondary)
            }
            Spacer(minLength: 0)
        }
        .padding(14)
        .frame(width: 380, alignment: .leading)
    }

    private func section(_ title: String, _ body: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title).font(.system(size: 11)).foregroundColor(.secondary)
            Text(body).font(.system(size: 12))
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
        }
    }

    @ViewBuilder private func assertionsBlock(_ c: PanelCopy) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text("谁在阻止休眠").font(.system(size: 11)).foregroundColor(.secondary)
            Text(c.assertionsHeader).font(.system(size: 12))
            if let rows = model.assertionRows, !rows.isEmpty {
                ForEach(rows, id: \.self) { r in
                    Text(r).font(.system(size: 11)).foregroundColor(.secondary)
                }
            }
        }
    }
}
