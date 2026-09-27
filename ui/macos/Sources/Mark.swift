import AppKit
import SwiftUI

// 标志几何唯一的一处代码化。坐标逐条抄自 08-品牌资产/生成标志.py（所有 logo 文件的唯一来源）：
//   120×120 画布，左柱宽 24（内上角切 45°、顶边留平头）、右柱宽 16（顶比左柱低 6）、
//   横梁几何中心 y=60 但只低 7%（BAR_Y=64），曦是一条 45° 斜带：从切缝出发，
//   先撞右柱内壁（留 3.4 的实缝）、再落到横梁上沿（再留 3.4）—— 两端都有依据，不悬空。
// "换色可以，换位置不行"（tokens.ts 头上那段）：位置写死在这儿，别处只许调尺寸。
enum Mark {
    // 绀：三块（左柱含切角、右柱、横梁）。
    static let inkPolys: [[(CGFloat, CGFloat)]] = [
        [(26, 16), (34, 16), (50, 32), (50, 104), (26, 104)],
        [(88, 22), (104, 22), (104, 104), (88, 104)],
        [(50, 64), (88, 64), (88, 75.5), (50, 75.5)],
    ]
    // 曦：被结构截断的那一段光。画在绀**下层**，所以顺序永远在它之前。
    static let accentPoly: [(CGFloat, CGFloat)] = [
        (53.4, 32), (64.4, 32), (84.6, 52.2), (84.6, 60.6), (82.0, 60.6),
    ]
    // 占位框：x 26..104（宽 78）、y 16..104（高 88）。剪影与彩色版按这个框铺。
    static let boxX: CGFloat = 26
    static let boxY: CGFloat = 16
    static let boxW: CGFloat = 78
    static let boxH: CGFloat = 88

    /// 把 120 画布上的一个多边形换算到目标坐标系。flipY=true 给 AppKit（y 朝上）。
    static func points(_ pts: [(CGFloat, CGFloat)], scale s: CGFloat,
                       dx: CGFloat, dy: CGFloat, flipY: Bool) -> [CGPoint] {
        pts.map { p in
            CGPoint(x: dx + (p.0 - boxX) * s,
                    y: flipY ? dy + (boxH - (p.1 - boxY)) * s : dy + (p.1 - boxY) * s)
        }
    }

    /// 菜单栏那颗：单色剪影 + isTemplate，深浅菜单栏由系统染色。
    /// 单色时曦与绀同色，靠 3.4 的实缝分开 —— 缝不能省，省了就读成一整块。
    static func barImage(height: CGFloat = 18) -> NSImage {
        let img = NSImage(size: NSSize(width: height * boxW / boxH, height: height),
                          flipped: false) { rect in
            let s = min(rect.width / boxW, rect.height / boxH)
            let dx = rect.minX + (rect.width - boxW * s) / 2
            let dy = rect.minY + (rect.height - boxH * s) / 2
            NSColor.black.setFill()
            for pts in [accentPoly] + inkPolys {
                let bp = NSBezierPath()
                let ps = points(pts, scale: s, dx: dx, dy: dy, flipY: true)
                bp.move(to: ps[0])
                for p in ps.dropFirst() { bp.line(to: p) }
                bp.close()
                bp.fill()
            }
            return true
        }
        img.isTemplate = true
        return img
    }
}

// 彩色标志：主窗口左栏与"关于"里用。深底上要先铺台面实色，曦才立得住（手册第五节）。
struct MarkColor: View {
    var height: CGFloat = 40
    private var s: CGFloat { height / Mark.boxH }
    private var w: CGFloat { height * Mark.boxW / Mark.boxH }

    func path(_ pts: [(CGFloat, CGFloat)]) -> Path {
        var p = Path()
        let ps = Mark.pathPts(pts, scale: s)
        p.addLines(ps)
        p.closeSubpath()
        return p
    }

    var body: some View {
        Canvas { ctx, _ in
            ctx.fill(path(Mark.accentPoly), with: .color(Brand.C.xi))     // 曦在下层，先画
            for pts in Mark.inkPolys {
                ctx.fill(path(pts), with: .color(Brand.C.gan))            // 绀压上来，光只露一段
            }
        }
        .frame(width: w, height: height)
    }
}

extension Mark {
    /// SwiftUI 侧：y 朝下，直接按画布坐标走。
    static func pathPts(_ pts: [(CGFloat, CGFloat)], scale s: CGFloat) -> [CGPoint] {
        points(pts, scale: s, dx: 0, dy: 0, flipY: false)
    }
}

/// 标志自采：把**产品真正上屏的那段视图代码**铺进离屏宿主视图，再读它自己的像素。
/// 为什么探针不自己照几何画一遍：那等于出题的人和答题的人是同一个 ——
/// `Brand.C.xi` 被写成绀的那一轮，只有走这段真代码才看得见（上一批就是这么漏的）。
/// 期望值仍然由脚本从 tokens.ts 传进来（STEWARD_COLOR_SPEC），这里一个色值都不写。
/// 采样点挑在多边形内部、且不与另一色重叠的地方：压在边上的像素两色都不站。
func markProbe() -> String {
    let h = Mark.boxH, w = Mark.boxW
    let v = NSHostingView(rootView: MarkColor(height: h).frame(width: w, height: h))
    v.frame = NSRect(x: 0, y: 0, width: w, height: h)
    let spec = Shell.colorSpec()
    // (画布坐标 → 视图比例)：top-down 的 y 减掉占位框原点，再换成 spotReading 那把"从下往上"的尺子。
    func spot(_ name: String, cx: CGFloat, cy: CGFloat) -> String {
        guard let raw = spec[name] else { return "\(name)=无规格" }
        return "\(name)=\(Shell.spotReading(v, fx: (cx - Mark.boxX) / w, fy: 1 - (cy - Mark.boxY) / h, spec: raw))"
    }
    // 曦：带内一点（两条 45° 边之间，不在横梁也不在右柱上）。绀：左柱内部。
    return [spot("mark_xi", cx: 70, cy: 43), spot("mark_gan", cx: 38, cy: 76)].joined(separator: "\n")
}
