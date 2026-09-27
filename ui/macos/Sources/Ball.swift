import Foundation

// 悬浮性能球的读数层。直径 80 的球要回答两问：现在有多忙、刚才有没有人在烧。
//
// 判定只在这一处：视图拿到的已经是"画多少度、印哪句话"，不许在 draw 里再算一遍百分比。
// 为什么"读不到"要单独占一档而不是画成 0：0 会被扫一眼的人读成"这块没问题"，
// 而球是常驻在桌面上给人瞟的，一个假的 0 比那一圈空着更坏。
// 数据来源仍然只有核心那一份 stats --json，界面一颗数都不自己采。

struct BallRead {
    var cpuFrac: Double?      // 0...1；nil＝这一圈不画
    var memFrac: Double?
    var downFrac: Double?     // 箭头长度：满档 ballNetFull
    var upFrac: Double?
    var center: String        // 球心那行字（mono 10.5）
    var why: String?          // 整球塌了的原因，一句话；nil＝没塌
}

/// 网速箭头的满档：20 MB/s。日常在这 below 十分之一，取 20 是让箭头平时看得见、
/// 拉满时不顶格。写死一个数并在这里说明，比让视图按"上一秒多长"自己缩放要诚实。
let ballNetFull: Double = 20 * 1_000_000

func ballRead(_ r: Read<StatsSnapshot>) -> BallRead {
    func clamp(_ v: Double) -> Double { min(1, max(0, v)) }
    var b = BallRead(cpuFrac: nil, memFrac: nil, downFrac: nil, upFrac: nil,
                     center: "读不到", why: nil)
    guard case .value(let s) = r else {
        b.why = r.reason ?? "还没取到实采"
        return b
    }
    if (s.cpu.error ?? "").isEmpty { b.cpuFrac = clamp(s.cpu.busyPct / 100) }
    if (s.mem.error ?? "").isEmpty, s.mem.total > 0 {
        b.memFrac = clamp(Double(s.mem.used) / Double(s.mem.total))
    }
    if (s.net.error ?? "").isEmpty {
        b.downFrac = clamp(s.net.rxPerSec / ballNetFull)
        b.upFrac = clamp(s.net.txPerSec / ballNetFull)
    }
    // 球心只回答一问：现在有多忙。忙到几档由 CPU 说；CPU 塌了才退到内存，
    // 两问都塌了就一句"读不到"——不许拿上一轮的数接着显示。
    if let c = b.cpuFrac { b.center = String(format: "CPU %.1f%%", c * 100) }
    else if let m = b.memFrac { b.center = String(format: "内存 %.0f%%", m * 100) }
    else { b.why = "CPU 与内存都读不到" }
    return b
}

/// 探针：三档落成键值行。`hidden` 与 `0.0/360.0` 是两句话，必须分得开。
func ballProbe(_ r: Read<StatsSnapshot>) -> String {
    let b = ballRead(r)
    func arc(_ f: Double?) -> String { f.map { String(format: "%.1f/360.0", $0 * 360) } ?? "hidden" }
    var lines = [
        "cpu_arc=\(arc(b.cpuFrac))",
        "mem_arc=\(arc(b.memFrac))",
        "down_arc=\(arc(b.downFrac))",
        "up_arc=\(arc(b.upFrac))",
        "center=\(b.center)",
    ]
    if b.downFrac == nil || b.upFrac == nil { lines.append("net_arrow_hidden=1") }
    lines.append("why=\(b.why ?? "")")
    return lines.joined(separator: "\n")
}
