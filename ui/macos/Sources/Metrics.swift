import Foundation
import CoreGraphics

// 实采与台账的契约解码 + 台面读数判定。
//
// 这里只吃核心的三份 JSON（stats --json / history --json / actions --json），
// 一份都不自己算：核心每一块自带 error 字段，"读不到"的口径由核心说，界面照搬。
// 状态→文案的判定仍然只在 Status.swift 一处，台面那四格读的是 panelCopy 的结果，
// 不在这里把 "protecting" 再判一遍。

// === stats --json（九键，与 internal/stats/collector.go 的 Stats 逐键对齐）===
struct StatsSnapshot: Decodable {
    struct CPU: Decodable { var busyPct: Double; var cores: Int; var error: String? }
    struct Mem: Decodable {
        var total: UInt64
        var used: UInt64
        var reclaimable: UInt64
        var wired: UInt64
        var compressed: UInt64
        var pageSize: UInt64
        var error: String?
    }
    struct Swap: Decodable { var total: UInt64; var used: UInt64; var error: String? }
    struct Net: Decodable {
        var iface: String
        var rxPerSec: Double
        var txPerSec: Double
        var totalIn: UInt64
        var totalOut: UInt64
        var error: String?
    }
    struct Disk: Decodable { var total: UInt64; var free: UInt64; var error: String? }
    struct Proc: Decodable { var pid: Int; var cpuPct: Double; var memPct: Double; var comm: String }
    struct Host: Decodable { var goos: String; var arch: String; var memTotal: UInt64; var pageSize: UInt64 }

    var generatedAt: String
    var windowSec: Double
    var cpu: CPU
    var mem: Mem
    var swap: Swap
    var net: Net
    var disk: Disk
    var procs: [Proc]
    var procsError: String?
    /// 这份榜是几秒前取的（0＝这一轮取的）。核心把榜降了一档（`--procs-every`），
    /// 界面拿它判"这一列是几秒前的"，不许把 5 秒前的榜印成这一秒的。
    /// 可选：旧核心与手写的夹具不带这一格，不带时按"没报年龄"处理，不许当 0。
    var procsAgeSec: Double?
    var host: Host

    enum CodingKeys: String, CodingKey {
        case generatedAt, windowSec, cpu, mem, swap, net, disk
        case procs, procsError, procsAgeSec, host
    }

    // procs 核心会在 ps 那一趟没赶上时给成 null（本机 2026-11-26 实测：watch --every 1 的
    // 快照里 "procs":null）—— null 是"这一趟没取到"，不是坏数据。整份快照跟着塌掉的话，
    // 内存/磁盘这些已经到手的实数也要陪葬。所以 null/缺键都按空数组进场，为什么没有榜由
    // procsError 说（核心那句话自带口径）。
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        generatedAt = try c.decode(String.self, forKey: .generatedAt)
        windowSec = try c.decode(Double.self, forKey: .windowSec)
        cpu = try c.decode(CPU.self, forKey: .cpu)
        mem = try c.decode(Mem.self, forKey: .mem)
        swap = try c.decode(Swap.self, forKey: .swap)
        net = try c.decode(Net.self, forKey: .net)
        disk = try c.decode(Disk.self, forKey: .disk)
        procs = (try? c.decode([Proc].self, forKey: .procs)) ?? []
        procsError = try? c.decode(String.self, forKey: .procsError)
        procsAgeSec = try? c.decode(Double.self, forKey: .procsAgeSec)
        host = try c.decode(Host.self, forKey: .host)
    }

    static func decode(_ data: Data) -> StatsSnapshot? {
        try? JSONDecoder().decode(StatsSnapshot.self, from: data)
    }

    // 每一块唯一的表态方式跟核心那一侧的 block() 同口径：要么给数，要么给"读不到（为什么）"。
    // 空着不印和把 0 印成测量值都不许出现 —— 0 会被读成"这块没问题"。
    // 台面那一格吃 CPU＋内存两问：任何一问塌了，整格就不出数。
    var loadReason: String? {
        if let e = cpu.error, !e.isEmpty { return "CPU：\(e)" }
        if let e = mem.error, !e.isEmpty { return "内存：\(e)" }
        if mem.total == 0 { return "内存：总量读不出（0 不能当分母）" }
        return nil
    }

    var loadText: String {
        String(format: "CPU %.1f%%（%d 核）｜内存 %.0f%%（已用 %@/%@ GiB）",
               cpu.busyPct, cpu.cores,
               Double(mem.used) / Double(mem.total) * 100,
               gib(mem.used), gib(mem.total))
    }
}

func gib(_ n: UInt64) -> String { String(format: "%.1f", Double(n) / Double(1 << 30)) }

// === history --json（主窗口折线唯一数据源）===
struct History: Decodable {
    var generatedAt: String
    var windowMinutes: Int
    var intervalSec: Int
    var points: [StatsSnapshot]
    var note: String

    static func decode(_ data: Data) -> History? {
        try? JSONDecoder().decode(History.self, from: data)
    }
}

// === actions --json（台账；settled 由核心判，界面不再判 applied/verified 各算什么）===
struct Ledger: Decodable {
    var generatedAt: String
    var path: String
    var records: [LedgerRow]
    var note: String

    static func decode(_ data: Data) -> Ledger? {
        try? JSONDecoder().decode(Ledger.self, from: data)
    }
}

struct LedgerRow: Decodable {
    var id: String
    var capability: String
    var intent: String
    var state: String
    var settled: Bool
    var ts: String
}

// 三份实采各自的读入结果：没给、给了但解不出、解出来了，是三回事，
// 混成"都没有"就等于把版本不匹配说成"核心还没采"。
enum Read<T> {
    case none
    case broken(String)
    case value(T)
}

extension Read {
    var val: T? { if case .value(let v) = self { return v }; return nil }
    var reason: String? { if case .broken(let w) = self { return w }; return nil }
}

// 实采详情那三个标题读数：每格答"现在多少"，走势在下面的折线里（第二个问题）。
// 任何一块塌了就整块写"读不到（为什么）"，不许印 0 —— 0 会被读成"这块没问题"。
func liveReads(_ s: Read<StatsSnapshot>) -> [(label: String, value: String)] {
    guard let m = s.val else {
        let why = s.reason ?? "还没取到实采"
        return [("CPU", "读不到（\(why)）"), ("内存", "读不到（\(why)）"), ("网速", "读不到（\(why)）")]
    }
    let cpu = m.cpu.error.flatMap { $0.isEmpty ? nil : "读不到（\($0)）" }
        ?? String(format: "%.1f%%", m.cpu.busyPct)
    let mem = m.mem.error.flatMap { $0.isEmpty ? nil : "读不到（\($0)）" }
        ?? (m.mem.total > 0
            ? String(format: "%.0f%%", Double(m.mem.used) / Double(m.mem.total) * 100)
            : "读不到（总量是 0，不能当分母）")
    let net = m.net.error.flatMap { $0.isEmpty ? nil : "读不到（\($0)）" }
        ?? (rate(m.net.rxPerSec) + " / " + rate(m.net.txPerSec))
    return [("CPU \(m.cpu.cores) 核", cpu),
            ("内存", mem),
            ("网速 [\(m.net.iface)]", net)]
}

func rate(_ bps: Double) -> String {
    bps < 1e6 ? String(format: "%.0f KB/s", bps / 1e3) : String(format: "%.1f MB/s", bps / 1e6)
}

// === 菜单栏面板总览的档位判定（弹窗那一屏的状态灯/进度条只吃这里的结果） ===
// 阈值只写这一处；视图里不许再写 if 百分比。
// 内存：六成以下算轻松，八成五以上该人看一眼了。
func memLoadTone(used: UInt64, total: UInt64) -> Tone? {
    guard total > 0 else { return nil }
    let pct = Double(used) / Double(total) * 100
    if pct < 60 { return .good }
    if pct < 85 { return .watch }
    return .bad
}

func memLoadPct(used: UInt64, total: UInt64) -> Double? {
    guard total > 0 else { return nil }
    return Double(used) / Double(total) * 100
}

// 磁盘：剩两成以下开始盯，一成以下要动手。
func diskFreeTone(free: UInt64, total: UInt64) -> Tone? {
    guard total > 0 else { return nil }
    let pct = Double(free) / Double(total) * 100
    if pct < 10 { return .bad }
    if pct < 20 { return .watch }
    return .good
}

// === 台面四格 ===
// 一格答两个问题（老板口径：大屏要信息密度，一张格至少两问）：
// 合盖保护=态＋到什么时候；防休眠=断言在不在＋屏幕一起保否；
// 常驻核心=装没装＋pid 看不看得见；负载=CPU＋内存压力。
// 任何一问读不到，整格必须是"读不到（…）"，不许留半个数 —— 半个数最容易被读成"没问题"。
func surfaceReads(_ s: CoreStatus, _ stats: Read<StatsSnapshot>) -> [String] {
    let c = panelCopy(s)

    let lid = "合盖保护=\(c.lidLine)"

    var awake: String
    if let e = s.assertionsError, !e.isEmpty {
        awake = "防休眠=读不到（\(e)）"
    } else if c.awakeActive {
        let screen = s.assertions.contains { $0.type == "PreventUserIdleDisplaySleep" }
        awake = "防休眠=断言 \(s.assertions.count) 条挂着；" + (screen ? "屏幕一起保" : "屏幕不跟着保（只防系统休眠）")
    } else {
        awake = "防休眠=系统实测没有我们的断言；屏幕不保"
    }

    // pid 只有挂在断言上时才在 status 里看得见；看不见不是"没在跑"，是没证据，措辞照实说。
    let pidPart: String
    if let pid = s.assertions.first?.pid {
        pidPart = "pid \(pid)（断言挂在它上面）"
    } else {
        pidPart = "pid 无证据（系统里没有它的断言）"
    }
    let agent = "常驻核心=" + (s.agentLoaded ? "LaunchAgent 已加载" : "未加载（现在这份是临时跑的）") + "；" + pidPart

    var load: String
    switch stats {
    case .none:
        load = "负载=读不到（还没拿到实采）"
    case .broken(let why):
        load = "负载=读不到（\(why)）"
    case .value(let m):
        load = "负载=" + (m.loadReason.map { "读不到（\($0)）" } ?? m.loadText)
    }

    return [lid, awake, agent, load]
}

// === 折线 ===
// 三条线：CPU 占用、内存压力、网速。各自归一到自己那条量的 0...1，
// 一个点都没有就是空的 —— 不许把最后一条读数复制成一条"平线"冒充走势。
func sparkPoints(_ h: Read<History>, width: CGFloat, height: CGFloat) -> [[CGPoint]] {
    guard case .value(let hist) = h, hist.points.count >= 2 else { return [] }
    let pts = hist.points
    let n = pts.count
    func x(_ i: Int) -> CGFloat {
        n == 1 ? 0 : CGFloat(i) / CGFloat(n - 1) * width
    }
    func y(_ v: Double) -> CGFloat {
        CGFloat(max(0, min(1, v))) * height
    }
    func series(_ values: [Double]) -> [CGPoint] {
        let mx = values.max() ?? 0
        return values.enumerated().map { i, v in
            CGPoint(x: x(i), y: height - (mx > 0 ? y(v / mx) : 0))
        }
    }
    return [
        series(pts.map { $0.cpu.busyPct / 100 }),
        series(pts.map { $0.mem.total > 0 ? Double($0.mem.used) / Double($0.mem.total) : 0 }),
        series(pts.map { $0.net.rxPerSec + $0.net.txPerSec }),
    ]
}

// === 台账 ===
// "未还原"三个字只能从这里出：settled 是核心算好的，界面不许再看 state 自己判。
func ledgerLines(_ rows: [LedgerRow]) -> [String] {
    let iso = ISO8601DateFormatter()
    iso.formatOptions = [.withInternetDateTime]
    let out = DateFormatter()
    out.locale = Locale(identifier: "en_US_POSIX")
    out.dateFormat = "HH:mm:ss"
    return rows.map { r in
        let when = (iso.date(from: r.ts).map { out.string(from: $0) }) ?? "--:--:--"
        let tail = r.settled ? r.state : "\(r.state) ← 未还原"
        return "\(when)  \(r.capability)  \(r.intent)  \(tail)"
    }
}

// 台账那颗点：只回头看 ledgerLines 判完的行，不在这里二次分支。
// 空台账不点灯（"没动过手"不是好消息也不是坏消息）；读不出必须点红 ——
// 读不出不等于没欠账，绿在这里比不点灯更危险。
func ledgerTone(_ r: Read<Ledger>) -> Tone? {
    switch r {
    case .broken: return .bad
    case .none: return nil
    case .value(let l):
        let lines = ledgerLines(l.records)
        if lines.contains(where: { $0.contains("未还原") }) { return .bad }
        return lines.isEmpty ? nil : .good
    }
}

// 探针出口：验收脚本按行 grep，不靠人眼盯截图。
func metricsProbe(_ s: CoreStatus, stats: Read<StatsSnapshot>,
                  history: Read<History>, ledger: Read<Ledger>) -> String {
    var lines: [String] = []
    let cells = surfaceReads(s, stats)
    lines.append("surface_lines=\(cells.count)")
    for (i, cell) in cells.enumerated() { lines.append("surface_\(i)=\(cell)") }

    let series = sparkPoints(history, width: 100, height: 100)
    lines.append("spark_series=\(series.count)")
    lines.append("spark_points=\(series.first?.count ?? 0)")
    switch history {
    case .value(let h): lines.append("spark_note=\(h.note)")
    case .broken(let why): lines.append("spark_note=读不到（\(why)）")
    case .none: lines.append("spark_note=还没取采样历史")
    }

    switch ledger {
    case .value(let l):
        let rows = ledgerLines(l.records)
        lines.append("ledger_lines=\(rows.count)")
        for (i, row) in rows.enumerated() { lines.append("ledger_\(i)=\(row)") }
        lines.append("ledger_note=\(l.note)")
    case .broken(let why):
        lines.append("ledger_lines=0")
        lines.append("ledger_note=读不到（\(why)）")
    case .none:
        lines.append("ledger_lines=0")
        lines.append("ledger_note=还没取台账")
    }
    return lines.joined(separator: "\n")
}
