import SwiftUI

// 复用控件：色只走 Brand token，字号只走 Brand.S。页面里不许出现裸色值与裸字号。

struct Dot: View {
    let lv: Lv
    var size: CGFloat = 8
    var body: some View {
        Circle().fill(lv.color).frame(width: size, height: size)
    }
}

struct Chip: View {
    let text: String
    var lv: Lv? = nil
    var outline = false

    init(_ text: String, lv: Lv? = nil, outline: Bool = false) {
        self.text = text
        self.lv = lv
        self.outline = outline
    }
    var body: some View {
        Text(text)
            .font(Brand.F.caption)
            .padding(.horizontal, 8).padding(.vertical, 3)
            .background(outline ? Color.clear : (lv?.color ?? Brand.C.muted).opacity(0.10))
            .foregroundColor(outline ? Brand.C.muted : (lv?.color ?? Brand.C.muted))
            .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusBadge)
                .stroke(outline ? Brand.C.line : Color.clear, lineWidth: Brand.M.cardBorder))
            .cornerRadius(Brand.M.radiusBadge)
    }
}

struct Bar: View {
    let frac: CGFloat
    var lv: Lv = .info
    var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Capsule().fill(Brand.C.lineSoft)
                Capsule().fill(lv.color)
                    .frame(width: max(3, g.size.width * min(max(frac, 0), 1)))
            }
        }.frame(height: 6)
    }
}

struct Spark: View {
    let pts: [Double]
    var color: Color = Brand.C.gan
    var body: some View {
        GeometryReader { g in
            let mx = max(pts.max() ?? 1, 0.001)
            let mn = min(pts.min() ?? 0, 0)
            let span = max(mx - mn, 0.001)
            Path { p in
                for (i, v) in pts.enumerated() {
                    let x = g.size.width * CGFloat(i) / CGFloat(max(pts.count - 1, 1))
                    let y = g.size.height * CGFloat(1 - (v - mn) / span)
                    if i == 0 { p.move(to: CGPoint(x: x, y: y)) }
                    else { p.addLine(to: CGPoint(x: x, y: y)) }
                }
            }
            .stroke(color, style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
        }
    }
}

struct PageHead: View {
    let title: String
    let sub: String
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(Brand.F.h3).foregroundColor(Brand.C.ink)
            Text(sub).font(Brand.F.note).foregroundColor(Brand.C.muted)
        }
    }
}

struct Card<Content: View>: View {
    let title: String
    var sub: String = ""
    var trail: String = ""
    @ViewBuilder var content: Content

    init(_ title: String, sub: String = "", trail: String = "",
         @ViewBuilder content: () -> Content) {
        self.title = title
        self.sub = sub
        self.trail = trail
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(Brand.F.h4).foregroundColor(Brand.C.ink)
                    if !sub.isEmpty {
                        Text(sub).font(Brand.F.note).foregroundColor(Brand.C.muted)
                    }
                }
                Spacer()
                if !trail.isEmpty {
                    Text(trail).font(Brand.F.caption).foregroundColor(Brand.C.xiInk)
                }
            }
            content
        }
        .padding(20)
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

struct Tile: View {
    let title: String
    let value: String
    var unit: String = ""
    var note: String
    var lv: Lv = .info
    var frac: CGFloat? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            HStack(alignment: .firstTextBaseline, spacing: 4) {
                Text(value).font(Brand.F.display).foregroundColor(Brand.C.ink)
                if !unit.isEmpty {
                    Text(unit).font(Brand.F.note).foregroundColor(Brand.C.muted)
                }
                Spacer()
                Dot(lv: lv, size: 9)
            }
            if let f = frac { Bar(frac: f, lv: lv) }
            Text(note).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                .lineSpacing(Brand.L.caption).fixedSize(horizontal: false, vertical: true)
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

// 表格单元格：main 为主列；mono 让读数走等宽字；lv 上色；sub 是第二行小字。
struct CellV {
    var t: String
    var mono = false
    var strong = false
    var lv: Lv? = nil
    var dim = false
}

struct Tbl: View {
    let cols: [String]
    let weights: [CGFloat]
    let rows: [[CellV]]
    var selectable = true

    @EnvironmentObject var st: AppState

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 12) {
                ForEach(0..<cols.count, id: \.self) { i in
                    Text(cols[i])
                        .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        .frame(maxWidth: .infinity, alignment: i == 0 ? .leading : .trailing)
                }
            }
            .padding(.horizontal, 12).padding(.vertical, 7)
            Rectangle().fill(Brand.C.lineSoft).frame(height: 1)
            if rows.isEmpty {
                Text("这一页还没有数据。")
                    .font(Brand.F.note).foregroundColor(Brand.C.muted)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.vertical, 24)
            } else {
                ForEach(0..<rows.count, id: \.self) { r in
                    let key = cols.first.map { "\($0)·\(rows[r].first?.t ?? "")" } ?? String(r)
                    HStack(spacing: 12) {
                        ForEach(0..<rows[r].count, id: \.self) { c in
                            let cell = rows[r][c]
                            Text(cell.t)
                                .font(cell.mono ? Brand.F.mono : (cell.strong ? Brand.F.label : Brand.F.label))
                                .fontWeight(cell.strong ? .semibold : .regular)
                                .foregroundColor(cell.lv?.color ?? (cell.dim ? Brand.C.muted : Brand.C.ink))
                                .frame(maxWidth: .infinity, alignment: c == 0 ? .leading : .trailing)
                                .lineLimit(1)
                        }
                    }
                    .padding(.horizontal, 12).padding(.vertical, 7)
                    .background(st.sel == key ? Brand.C.sunken : Color.clear)
                    .contentShape(Rectangle())
                    .onTapGesture { if selectable { st.sel = key } }
                    Rectangle().fill(Brand.C.lineSoft.opacity(0.5)).frame(height: 1)
                }
            }
        }
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

struct Btn: View {
    let text: String
    var primary = false
    var danger = false
    var action: () -> Void = {}
    var body: some View {
        Button(action: action) {
            Text(text)
                .font(Brand.F.ui)
                .padding(.horizontal, 14).padding(.vertical, 6)
                .background(danger ? Brand.C.alarm.opacity(0.1)
                              : (primary ? Brand.C.xi : Brand.C.card))
                .foregroundColor(danger ? Brand.C.alarm
                                  : (primary ? Brand.C.onXi : Brand.C.ink))
                .cornerRadius(Brand.M.radiusButton)
                .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusButton)
                    .stroke(primary || danger ? Color.clear : Brand.C.line, lineWidth: Brand.M.cardBorder))
        }.buttonStyle(.plain)
    }
}

// 未做页：灰说明 + 排期，零控件，不摆假按钮。
struct NoPage: View {
    let what: String
    let when: String
    var body: some View {
        Card(what, sub: "这一页还没做。先把结构留好，不摆假控件。") {
            VStack(alignment: .leading, spacing: 10) {
                Chip("未做 · 排期：" + when, lv: .mute)
                Text("对应能力要等核心出数与系统授权通道落定后再实现。在这里先说清楚，比放一个点了没反应的按钮诚实。")
                    .font(Brand.F.note).foregroundColor(Brand.C.muted)
                    .lineSpacing(Brand.L.note).fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

struct KV: View {
    let k: String
    let v: String
    var mono = true
    var lv: Lv? = nil
    var body: some View {
        HStack(alignment: .firstTextBaseline) {
            Text(k).font(Brand.F.note).foregroundColor(Brand.C.muted)
            Spacer()
            Text(v).font(mono ? Brand.F.mono : Brand.F.note)
                .foregroundColor(lv?.color ?? Brand.C.ink)
                .multilineTextAlignment(.trailing)
        }.padding(.vertical, 4)
    }
}
