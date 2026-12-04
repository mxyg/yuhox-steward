import AppKit
import Foundation

// B 组（进程与启动项）与 C 组（空间与垃圾）的读入层。
//
// 这里一个字都不判：能不能动手、动手后成没成、释放了多少，全部由核心回读出来带着走
// （`procs`/`boot`/`disk` 三条 --json 命令里就有人读那一句 `line`）。
// 界面只做两件事：把行铺出来、把按钮的可用性照抄核心给的标志位。
// 为什么不给界面写"看着安全就可以点"：上一批的教训是 0 会被读成"没问题"，
// 按钮同理 —— 核心没判过的东西，界面无权替它放行。

// === 契约结构体：键名与 Go 侧的 json tag 一一对死 ===
// 不用 convertFromSnakeCase：那批 tag 是混合风格（cpuPct 是驼峰、lastStatus 也是，
// 而 pids 里没分隔符），自动转换会把"一个都不缺"变成"看运气"。显式 CodingKeys 才对得上。

struct ProcRow: Codable, Identifiable {
    enum K: String, CodingKey {
        case pid, ppid, user, cpuPct, rssKB, started, comm, args
    }
    let pid: Int
    let ppid: Int
    let user: String
    let cpuPct: Double
    let rssKB: UInt64
    let started: String
    let comm: String
    let args: String

    var id: Int { pid }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? -1
        ppid = try c.decodeIfPresent(Int.self, forKey: .ppid) ?? -1
        user = try c.decodeIfPresent(String.self, forKey: .user) ?? ""
        cpuPct = try c.decodeIfPresent(Double.self, forKey: .cpuPct) ?? 0
        rssKB = try c.decodeIfPresent(UInt64.self, forKey: .rssKB) ?? 0
        started = try c.decodeIfPresent(String.self, forKey: .started) ?? ""
        comm = try c.decodeIfPresent(String.self, forKey: .comm) ?? ""
        args = try c.decodeIfPresent(String.self, forKey: .args) ?? ""
    }
}

struct ProcApp: Codable, Identifiable {
    enum K: String, CodingKey {
        case name, pids, count, cpuPct, rssKB, path, critical, guardNote, primaryPid, primaryNote
    }
    let name: String
    let pids: [Int]
    let count: Int
    let cpuPct: Double
    let rssKB: UInt64
    let path: String
    /// 核心的闸门结论：true 表示这颗进程不许我们动手（系统关键进程白名单，代码里那张表）。
    let critical: Bool
    /// 不许动手时给人看的那一句，来自核心，界面不自己编。
    let guardNote: String
    /// 这一组里"退它就等于退这个应用"的那一个；0 = 核心判不出来（多个独立根或互相收养）。
    /// 界面不许拿 pids 的第一个顶上去：那是 ps 的行序，不是主进程。
    let primaryPid: Int
    let primaryNote: String

    var id: String { name }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        pids = try c.decodeIfPresent([Int].self, forKey: .pids) ?? []
        count = try c.decodeIfPresent(Int.self, forKey: .count) ?? 0
        cpuPct = try c.decodeIfPresent(Double.self, forKey: .cpuPct) ?? 0
        rssKB = try c.decodeIfPresent(UInt64.self, forKey: .rssKB) ?? 0
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        critical = try c.decodeIfPresent(Bool.self, forKey: .critical) ?? true
        guardNote = try c.decodeIfPresent(String.self, forKey: .guardNote) ?? ""
        primaryPid = try c.decodeIfPresent(Int.self, forKey: .primaryPid) ?? 0
        primaryNote = try c.decodeIfPresent(String.self, forKey: .primaryNote) ?? ""
    }
}

struct ResidualRow: Codable, Identifiable {
    enum K: String, CodingKey { case pid, state, detail, reclaimable, name }
    let pid: Int
    let state: String
    let detail: String
    let reclaimable: Bool
    let name: String

    var id: Int { pid }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? -1
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        reclaimable = try c.decodeIfPresent(Bool.self, forKey: .reclaimable) ?? false
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
    }
}

struct ProcsReport: Codable {
    enum K: String, CodingKey {
        case apps, procs, residual, errors, pressureFreePct, pressureNote, pressureErr,
             countLine, tookMs
    }
    let apps: [ProcApp]
    let procs: [ProcRow]
    let residual: [ResidualRow]
    let errors: [String]
    /// 内存压力三个读数：freePct 只有在 measured 为真时才是实测值，所以另带一句错误。
    let pressureFreePct: Int
    let pressureNote: String
    let pressureErr: String
    let countLine: String
    let tookMs: Int64

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        apps = try c.decodeIfPresent([ProcApp].self, forKey: .apps) ?? []
        procs = try c.decodeIfPresent([ProcRow].self, forKey: .procs) ?? []
        residual = try c.decodeIfPresent([ResidualRow].self, forKey: .residual) ?? []
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        pressureFreePct = try c.decodeIfPresent(Int.self, forKey: .pressureFreePct) ?? -1
        pressureNote = try c.decodeIfPresent(String.self, forKey: .pressureNote) ?? ""
        pressureErr = try c.decodeIfPresent(String.self, forKey: .pressureErr) ?? ""
        countLine = try c.decodeIfPresent(String.self, forKey: .countLine) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
    }
}

struct BootRow: Codable, Identifiable {
    enum K: String, CodingKey {
        case kind, scope, label, path, program, owner, runAtLoad, keepAlive, loaded,
             pid, lastStatus, writable, schedule, note
    }
    let kind: String
    let scope: String
    let label: String
    let path: String
    let program: String
    let owner: String
    let runAtLoad: Bool
    let keepAlive: Bool
    /// nil＝这一趟判不了它在不在跑；true/false＝launchctl 回读里看见了/没看见。
    let loaded: Bool?
    let pid: Int
    let lastStatus: String
    let writable: Bool
    let schedule: String
    let note: String

    var id: String { scope + "|" + (label.isEmpty ? path : label) }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        scope = try c.decodeIfPresent(String.self, forKey: .scope) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        program = try c.decodeIfPresent(String.self, forKey: .program) ?? ""
        owner = try c.decodeIfPresent(String.self, forKey: .owner) ?? ""
        runAtLoad = try c.decodeIfPresent(Bool.self, forKey: .runAtLoad) ?? false
        keepAlive = try c.decodeIfPresent(Bool.self, forKey: .keepAlive) ?? false
        loaded = try c.decodeIfPresent(Bool.self, forKey: .loaded)
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? 0
        lastStatus = try c.decodeIfPresent(String.self, forKey: .lastStatus) ?? ""
        writable = try c.decodeIfPresent(Bool.self, forKey: .writable) ?? false
        schedule = try c.decodeIfPresent(String.self, forKey: .schedule) ?? ""
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
    }
}

struct BootReport: Codable {
    enum K: String, CodingKey { case items, unread, errors, source, line }
    let items: [BootRow]
    let unread: [String]
    let errors: [String]
    let source: String
    let line: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        items = try c.decodeIfPresent([BootRow].self, forKey: .items) ?? []
        unread = try c.decodeIfPresent([String].self, forKey: .unread) ?? []
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? ""
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
    }
}

struct JunkRow: Codable, Identifiable {
    enum K: String, CodingKey { case key, name, paths, bytes, measured, why, reclaim, note }
    let key: String
    let name: String
    let paths: [String]
    let bytes: UInt64
    let measured: Bool
    let why: String
    /// "trash"＝可以移到废纸篓（进得去、回得来）；"report-only"／"needs-admin"＝只许说，不许动。
    let reclaim: String
    let note: String

    var id: String { key }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        paths = try c.decodeIfPresent([String].self, forKey: .paths) ?? []
        bytes = try c.decodeIfPresent(UInt64.self, forKey: .bytes) ?? 0
        measured = try c.decodeIfPresent(Bool.self, forKey: .measured) ?? false
        why = try c.decodeIfPresent(String.self, forKey: .why) ?? ""
        reclaim = try c.decodeIfPresent(String.self, forKey: .reclaim) ?? "report-only"
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
    }
}

struct LargeRow: Codable, Identifiable {
    enum K: String, CodingKey { case path, bytes, modTime }
    let path: String
    let bytes: UInt64
    let modTime: String
    var id: String { path }
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        bytes = try c.decodeIfPresent(UInt64.self, forKey: .bytes) ?? 0
        modTime = try c.decodeIfPresent(String.self, forKey: .modTime) ?? ""
    }
}

struct DiskReport: Codable {
    enum K: String, CodingKey {
        case entries, large, dupes, snapshots, snapNote, volumeTotal, volumeFree,
             volumeMeasured, volumeErr, errors, line, tookMs, dupRan,
             hasScan, fromCache, scannedAtText, scanAge, scanNote
    }
    let entries: [JunkRow]
    let large: [LargeRow]
    /// 重复文件只到"候选"这一层：成对的文件里没有"哪个是原件"的证据，替人选就是替人猜。
    let dupes: [[LargeRow]]
    let snapshots: [String]
    let snapNote: String
    let volumeTotal: UInt64
    let volumeFree: UInt64
    let volumeMeasured: Bool
    let volumeErr: String
    let errors: [String]
    let line: String
    let tookMs: Int64
    /// 「这一趟到底查没查重复」。没有这个字段，dupes 空数组会被读成「这台机器没有重复文件」，
    /// 而真实情况多半是根本没跑那一趟 —— 找重复要把整棵树走一遍，只在人按那颗按钮时跑。
    let dupRan: Bool
    /// 这一份整盘实测是什么时候的。完整一趟在本机要 230 秒（比界面等得起的 25 秒长得多），
    /// 所以进页读的是上一趟存下来的读数；不把时间一起印出来，人就会拿三天前的表当现状。
    let hasScan: Bool
    let fromCache: Bool
    let scannedAtText: String
    let scanAge: String
    let scanNote: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        entries = try c.decodeIfPresent([JunkRow].self, forKey: .entries) ?? []
        large = try c.decodeIfPresent([LargeRow].self, forKey: .large) ?? []
        dupes = try c.decodeIfPresent([[LargeRow]].self, forKey: .dupes) ?? []
        snapshots = try c.decodeIfPresent([String].self, forKey: .snapshots) ?? []
        snapNote = try c.decodeIfPresent(String.self, forKey: .snapNote) ?? ""
        volumeTotal = try c.decodeIfPresent(UInt64.self, forKey: .volumeTotal) ?? 0
        volumeFree = try c.decodeIfPresent(UInt64.self, forKey: .volumeFree) ?? 0
        volumeMeasured = try c.decodeIfPresent(Bool.self, forKey: .volumeMeasured) ?? false
        volumeErr = try c.decodeIfPresent(String.self, forKey: .volumeErr) ?? ""
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        // 缺这个字段一律按「没查」处理：默认值要选那句假话最少的一边
        // （说成「查过、没有」= 告诉用户这台机器没有重复文件，而它多半有一堆）。
        dupRan = try c.decodeIfPresent(Bool.self, forKey: .dupRan) ?? false
        // 同理，缺 hasScan 按「没有可用的实测」处理：反过来就是拿一张空表说"这台机器很干净"。
        hasScan = try c.decodeIfPresent(Bool.self, forKey: .hasScan) ?? false
        fromCache = try c.decodeIfPresent(Bool.self, forKey: .fromCache) ?? false
        scannedAtText = try c.decodeIfPresent(String.self, forKey: .scannedAtText) ?? ""
        scanAge = try c.decodeIfPresent(String.self, forKey: .scanAge) ?? ""
        scanNote = try c.decodeIfPresent(String.self, forKey: .scanNote) ?? ""
    }

    /// 抬头那句「这一页的数是哪来的」：时间、隔多久、当场扫的还是上一趟的，全由核心算好，
    /// 界面只搬。三条都不空的时候它最长，但空的时候必须有一句话，不然人就不知道表为什么是空的。
    var provenance: String {
        if !hasScan {
            return scanNote.isEmpty ? "这台机器上还没扫过（按「扫一趟」才会有数）" : scanNote
        }
        let when = scannedAtText.isEmpty ? "时间读不到" : scannedAtText
        let age = scanAge.isEmpty ? "隔多久读不到" : scanAge
        return fromCache ? "上一趟扫描（\(when)，\(age)）的实测" : "这一趟刚扫完（\(when)）"
    }
}

// === I 组「硬件与外设」 ===

/// 一条硬件事实。measured=false 时核心保证 value 是空的、note 是「读不到（原因）」，
/// 界面就照这个印 —— 这一格最忌讳的是把"没量出来"排在一个数该站的位置上。
struct HWFact: Codable, Identifiable {
    enum K: String, CodingKey { case key, label, value, measured, source, note }
    let key: String
    let label: String
    let value: String
    let measured: Bool
    let source: String
    let note: String
    var id: String { key.isEmpty ? label : key }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        value = try c.decodeIfPresent(String.self, forKey: .value) ?? ""
        // 缺 measured 一律按"没量出来"处理：反过来会把一条没证据的事实印成读数。
        measured = try c.decodeIfPresent(Bool.self, forKey: .measured) ?? false
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? ""
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
    }
}

/// 五块各塌各的：温度读不到不许把电池健康一起带走，所以这里是五个独立数组，
/// 不是一个"哪里塌了整份就没了"的大结构。
struct HWReport: Codable {
    enum K: String, CodingKey {
        case system, power, disks, wakes, periphs, errors, line, tookMs
    }
    let system: [HWFact]
    let power: [HWFact]
    let disks: [HWFact]
    let wakes: [HWFact]
    let periphs: [HWFact]
    let errors: [String]
    let line: String
    let tookMs: Int64

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        func facts(_ k: K) -> [HWFact] { (try? c.decode([HWFact].self, forKey: k)) ?? [] }
        system = facts(.system)
        power = facts(.power)
        disks = facts(.disks)
        wakes = facts(.wakes)
        periphs = facts(.periphs)
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
    }

    /// 认不得的一块（全空）与"这块真的没有条目"是两句话：五块全空就是这一路没读到。
    var empty: Bool { system.isEmpty && power.isEmpty && disks.isEmpty && wakes.isEmpty && periphs.isEmpty }
}

// === F 组「体检与修复」 ===

/// 一条体检结论。status 只认核心那三个词（ok / warn / unread）：
/// 缺这个字段、或者词对不上，一律按「读不到」摆 —— 把一条没判出来的事印成"没事"，
/// 是这一页唯一一种能把人直接骗走的错（反过来把人吓一跳，代价远小于此）。
struct CheckItem: Codable, Identifiable {
    enum K: String, CodingKey { case key, title, status, value, source, fix, group }
    let key: String
    let title: String
    let status: String
    let value: String
    let source: String
    let fix: String
    let group: String
    var id: String { key.isEmpty ? title : key }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        status = try c.decodeIfPresent(String.self, forKey: .status) ?? ""
        value = try c.decodeIfPresent(String.self, forKey: .value) ?? ""
        source = try c.decodeIfPresent(String.self, forKey: .source) ?? ""
        fix = try c.decodeIfPresent(String.self, forKey: .fix) ?? ""
        group = try c.decodeIfPresent(String.self, forKey: .group) ?? ""
    }
}

/// 一趟体检。items 塌成空表与"核心一条都没判"是同一句话，所以这里只留一份 empty：
/// 界面上那一格见到空表就印「这一路没读到」，绝不印成"这台机器一切正常"。
struct CheckReport: Codable {
    enum K: String, CodingKey {
        case generatedAt, tookMs, items, total, errors, line, scope
    }
    let items: [CheckItem]
    let total: Int
    let errors: [String]
    let line: String
    let scope: String
    let tookMs: Int64
    let generatedAt: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        items = (try? c.decode([CheckItem].self, forKey: .items)) ?? []
        total = try c.decodeIfPresent(Int.self, forKey: .total) ?? 0
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        scope = try c.decodeIfPresent(String.self, forKey: .scope) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        generatedAt = try c.decodeIfPresent(String.self, forKey: .generatedAt) ?? ""
    }

    var empty: Bool { items.isEmpty }

    /// 这一趟里最该先看的判语：见 worstWord（F 与 J 两页共用同一处挑法）。
    var worst: String? { worstWord(items) }
}

/// 一趟报告里最该先看的判语：读不到排在要紧前面（一条没判出来的事比一条判坏了的事更该先看见）。
/// 判的材料全是核心带回来的 status，这里只挑最坏的那一个，不新起一套判定；
/// 全都判过没事就返 nil —— 界面那一格不点灯，也不许补一颗看着安全的绿。
///
/// 从 CheckReport.worst 抽成独立函数是因为 J 页（安全）的条目形状与 F 页一字不差
/// （同为 healthcheck 那份三词表）：两处各写一遍"谁最该先看"，迟早出一处把
/// 读不到排在要紧前、另一处反过来，两页的灯对着打架。
func worstWord(_ items: [CheckItem]) -> String? {
    if items.contains(where: { $0.status != "ok" && $0.status != "warn" }) { return "unread" }
    if items.contains(where: { $0.status == "warn" }) { return "warn" }
    return nil
}

// === J 组「安全」 ===
//
// 条目沿用 F 页那个 CheckItem：核心这一路返的也是 healthcheck 那份形状
// （key/title/status/value/source/fix/group），界面对同一份形状只该有一套读法。
// 这一页多出来的只有两件事：签名那一路「查了几家 / 预算外用掉几家」，
// 和「苹果那本常驻账是哪儿来的」——后者由核心写进 btm 那一格的原文里，界面只搬字。

struct SecurityReport: Codable {
    enum K: String, CodingKey {
        case generatedAt, tookMs, items, total, errors, line, scope
        case sigChecked, sigSkipped
    }
    let items: [CheckItem]
    let total: Int
    let errors: [String]
    let line: String
    let scope: String
    let tookMs: Int64
    let generatedAt: String
    /// 签名那一路实际查了几家、因为页预算用完而没查几家。这两个数只在采集层知道：
    /// 不搬过来，屏幕上那句「有 N 家没查」就成了界面自己数的，而界面看不见没查的那几家。
    let sigChecked: Int
    let sigSkipped: Int

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        items = (try? c.decode([CheckItem].self, forKey: .items)) ?? []
        total = try c.decodeIfPresent(Int.self, forKey: .total) ?? 0
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        scope = try c.decodeIfPresent(String.self, forKey: .scope) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        generatedAt = try c.decodeIfPresent(String.self, forKey: .generatedAt) ?? ""
        sigChecked = try c.decodeIfPresent(Int.self, forKey: .sigChecked) ?? 0
        sigSkipped = try c.decodeIfPresent(Int.self, forKey: .sigSkipped) ?? 0
    }

    var empty: Bool { items.isEmpty }
    var worst: String? { worstWord(items) }

    /// 常驻账那一格的原文。界面上那颗「重新读苹果那本账」到底该说什么话，
    /// 由这一句决定（缓存来的就说缓存、没活读就说没活读）——它是核心写的，这里只取。
    /// 按 key 取不算判定：这一页别处也在按 key 找同一格，出处与结论都在核心那一侧。
    var btmValue: String { items.first { $0.key == "btm" }?.value ?? "" }
}

// === H 组「桌面与窗口」：一份 windows --json 的七个形状 ===
// 判语那一条（worst）与 F 页走的是两条路，故意的：这一趟的「谁最该先看」由核心算好
// （internal/windows/windows.go 的 worst 函数），界面只把它的字搬过来，不再扫一遍 items。
// 空串＝核心没说，那一格就不点灯（不补一颗看着安全的绿）。

/// 一扇窗。屏幕坐标是全局「点」（原点在主屏左上角，y 向下），与显示器矩形同一套尺子，
/// 所以界面上把两个数并排摆出来是安全的 —— 换算发生在核心那一侧。
struct WinRow: Codable, Identifiable {
    enum K: String, CodingKey {
        case owner, pid, number, layer, appWindow, bounds, alpha, title, titleRedacted
        case onDisplay, displayKnown, offscreen, ghost, zeroArea
    }
    let owner: String
    let pid: Int
    let number: Int
    let layer: Int
    let appWindow: Bool
    let x: Int
    let y: Int
    let w: Int
    let h: Int
    let alpha: Double
    let title: String
    let titleRedacted: Bool
    let offscreen: Bool
    let ghost: Bool
    let zeroArea: Bool

    /// 窗口编号（CGWindowID）在同一台机器上会重号，pid 也一样；两把拼起来才是这一趟里的行身份。
    var id: String { "\(owner)/\(pid)#\(number)" }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        owner = try c.decodeIfPresent(String.self, forKey: .owner) ?? ""
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? 0
        number = try c.decodeIfPresent(Int.self, forKey: .number) ?? 0
        // 层读不到按 -1：那一档在核心里等同「不是 0 层」，界面上也就不拿它下结论。
        layer = try c.decodeIfPresent(Int.self, forKey: .layer) ?? -1
        appWindow = try c.decodeIfPresent(Bool.self, forKey: .appWindow) ?? false
        if let b = try? c.decode(WinBounds.self, forKey: .bounds) {
            x = b.x; y = b.y; w = b.w; h = b.h
        } else {
            x = 0; y = 0; w = 0; h = 0
        }
        alpha = try c.decodeIfPresent(Double.self, forKey: .alpha) ?? 0
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        titleRedacted = try c.decodeIfPresent(Bool.self, forKey: .titleRedacted) ?? false
        offscreen = try c.decodeIfPresent(Bool.self, forKey: .offscreen) ?? false
        ghost = try c.decodeIfPresent(Bool.self, forKey: .ghost) ?? false
        zeroArea = try c.decodeIfPresent(Bool.self, forKey: .zeroArea) ?? false
    }
}

/// 矩形单独一个结构体只为解码用：Swift 这边四个字段摊平了好摆给视图，
/// 两边共用一份 JSON 形状，键名仍是 Go 侧那四个。
private struct WinBounds: Codable {
    enum K: String, CodingKey { case x, y, w, h }
    let x: Int
    let y: Int
    let w: Int
    let h: Int
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        x = try c.decodeIfPresent(Int.self, forKey: .x) ?? 0
        y = try c.decodeIfPresent(Int.self, forKey: .y) ?? 0
        w = try c.decodeIfPresent(Int.self, forKey: .w) ?? 0
        h = try c.decodeIfPresent(Int.self, forKey: .h) ?? 0
    }
}

/// 一块屏。名字（name）是核心起的、带着点与像素两档尺寸；界面不自己拼第二份。
struct WinDisplay: Codable, Identifiable {
    enum K: String, CodingKey { case id, main, bounds, pixelW, pixelH, resolutionKnown, name }
    let id: Int
    let main: Bool
    let x: Int
    let y: Int
    let w: Int
    let h: Int
    let pixelW: Int
    let pixelH: Int
    let resolutionKnown: Bool
    let name: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        id = try c.decodeIfPresent(Int.self, forKey: .id) ?? 0
        main = try c.decodeIfPresent(Bool.self, forKey: .main) ?? false
        if let b = try? c.decode(WinBounds.self, forKey: .bounds) {
            x = b.x; y = b.y; w = b.w; h = b.h
        } else {
            x = 0; y = 0; w = 0; h = 0
        }
        pixelW = try c.decodeIfPresent(Int.self, forKey: .pixelW) ?? 0
        pixelH = try c.decodeIfPresent(Int.self, forKey: .pixelH) ?? 0
        resolutionKnown = try c.decodeIfPresent(Bool.self, forKey: .resolutionKnown) ?? false
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
    }
}

/// 一家应用在这一趟里有几扇窗。核心已按窗数排好序，界面不再重排（重排＝第二个答案）。
struct WinApp: Codable, Identifiable {
    enum K: String, CodingKey { case owner, windows, pids, offscreen, ghost }
    let owner: String
    let windows: Int
    let pids: [Int]
    let offscreen: Int
    let ghost: Int
    var id: String { owner }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        owner = try c.decodeIfPresent(String.self, forKey: .owner) ?? ""
        windows = try c.decodeIfPresent(Int.self, forKey: .windows) ?? 0
        pids = try c.decodeIfPresent([Int].self, forKey: .pids) ?? []
        offscreen = try c.decodeIfPresent(Int.self, forKey: .offscreen) ?? 0
        ghost = try c.decodeIfPresent(Int.self, forKey: .ghost) ?? 0
    }
}

struct WindowsReport: Codable {
    enum K: String, CodingKey {
        case generatedAt, tookMs, items, total, errors, line, scope, worst
        case windows, apps, displays, windowCount, appWindows, systemWindows
        case offscreen, ghost, zeroSized, titled, titlesReadable, displayKnown
    }
    let items: [CheckItem]
    let total: Int
    let errors: [String]
    let line: String
    let scope: String
    let worstRaw: String
    let tookMs: Int64
    let generatedAt: String
    let windows: [WinRow]
    let apps: [WinApp]
    let displays: [WinDisplay]
    let windowCount: Int
    let appWindows: Int
    let systemWindows: Int
    let offscreen: Int
    let ghost: Int
    let zeroSized: Int
    let titled: Int
    let titlesReadable: Bool
    let displayKnown: Bool

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        items = (try? c.decode([CheckItem].self, forKey: .items)) ?? []
        total = try c.decodeIfPresent(Int.self, forKey: .total) ?? 0
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        scope = try c.decodeIfPresent(String.self, forKey: .scope) ?? ""
        worstRaw = try c.decodeIfPresent(String.self, forKey: .worst) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        generatedAt = try c.decodeIfPresent(String.self, forKey: .generatedAt) ?? ""
        windows = (try? c.decode([WinRow].self, forKey: .windows)) ?? []
        apps = (try? c.decode([WinApp].self, forKey: .apps)) ?? []
        displays = (try? c.decode([WinDisplay].self, forKey: .displays)) ?? []
        windowCount = try c.decodeIfPresent(Int.self, forKey: .windowCount) ?? 0
        appWindows = try c.decodeIfPresent(Int.self, forKey: .appWindows) ?? 0
        systemWindows = try c.decodeIfPresent(Int.self, forKey: .systemWindows) ?? 0
        offscreen = try c.decodeIfPresent(Int.self, forKey: .offscreen) ?? 0
        ghost = try c.decodeIfPresent(Int.self, forKey: .ghost) ?? 0
        zeroSized = try c.decodeIfPresent(Int.self, forKey: .zeroSized) ?? 0
        titled = try c.decodeIfPresent(Int.self, forKey: .titled) ?? 0
        titlesReadable = try c.decodeIfPresent(Bool.self, forKey: .titlesReadable) ?? false
        displayKnown = try c.decodeIfPresent(Bool.self, forKey: .displayKnown) ?? false
    }

    var empty: Bool { items.isEmpty }

    /// 被点名的窗：屏外的与画不出来的那两族，核心已经逐扇标好了。
    /// 界面只做一次 filter，不重判、不重排（"哪一扇有毛病"的口径在 derive 那一处）。
    var bad: [WinRow] { windows.filter { $0.offscreen || $0.ghost } }

    var worst: String? { worstRaw.isEmpty ? nil : worstRaw }
}

// === 菜单栏 / 托盘那一格（steward tray --json）===
//
// 契约与 windows 那一包同一个形状：三态、错误数组、line 与 scope 都由核心给，
// 界面只搬字。为什么"能不能动手"是一对字段而不是界面自己判：
// 「能不能动手」仍由采集层说：菜单栏图标可以隐藏（Wi-Fi / 电池走控制中心显隐键，部分第三方小助手可重启后藏；其它应用由界面盖住，不用退出；时钟等系统强制显示的格子不摆隐藏）；
// 第三方还可以关对应应用，苹果自带的不从这里关。Windows 那一半还要等真机验过注册表。
// 界面要是自己数"这页少了颗按钮"，同一件事就有了第二个答案。
struct TrayRow: Codable, Identifiable {
    enum K: String, CodingKey {
        case owner, pid, number, bounds, kind, shape
        case key, canHide, canClose, hideNote, closeNote, hidden
        case label, phantom, route
    }
    let owner: String
    let pid: Int
    let number: Int
    let x: Int
    let y: Int
    let w: Int
    let h: Int
    let kind: String
    let shape: String
    let key: String
    let canHide: Bool
    let canClose: Bool
    let hideNote: String
    let closeNote: String
    let hidden: Bool
    /// 辅助功能里读到的短名（「音频和视频控制」）。控制中心一家的归属全是「控制中心」，
    /// 名字这一格才是分得清哪格是谁的那一个。
    let label: String
    /// 名单里补出来的幽灵格：这一趟清单里没有它的窗口，坐标是记下的旧位置。
    /// 盖板不许照它盖，界面要照实说「现在不在菜单栏上」。
    let phantom: Bool
    /// 这格隐藏走的路线（stash=收纳区 / cover=盖板兜底）。壳按它分工：
    /// 收纳区的归 TrayStash 拖拽，盖板的归 TrayCover。
    let route: String

    var id: Int { number }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        owner = try c.decodeIfPresent(String.self, forKey: .owner) ?? ""
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? 0
        number = try c.decodeIfPresent(Int.self, forKey: .number) ?? 0
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        shape = try c.decodeIfPresent(String.self, forKey: .shape) ?? ""
        key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
        canHide = try c.decodeIfPresent(Bool.self, forKey: .canHide) ?? false
        canClose = try c.decodeIfPresent(Bool.self, forKey: .canClose) ?? false
        hideNote = try c.decodeIfPresent(String.self, forKey: .hideNote) ?? ""
        closeNote = try c.decodeIfPresent(String.self, forKey: .closeNote) ?? ""
        hidden = try c.decodeIfPresent(Bool.self, forKey: .hidden) ?? false
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        phantom = try c.decodeIfPresent(Bool.self, forKey: .phantom) ?? false
        route = try c.decodeIfPresent(String.self, forKey: .route) ?? ""
        // bounds 是嵌套那层，取不到任何一个数就当 0 —— 但 0 在这里不是"读不到"，
        // 而是这一格压根没尺寸（本机真有一族 0×0 的占位窗），所以形状那一列会跟着说清。
        // ?? nil 是把 try? 套 decodeIfPresent 那两层 Optional 摊平（少这一层就是 Optional<Optional>）。
        if let b = (try? c.decodeIfPresent(TrayBounds.self, forKey: .bounds)) ?? nil {
            x = b.x; y = b.y; w = b.w; h = b.h
        } else { x = 0; y = 0; w = 0; h = 0 }
    }
}

struct TrayBounds: Codable {
    enum K: String, CodingKey { case x, y, w, h }
    let x: Int
    let y: Int
    let w: Int
    let h: Int
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        x = try c.decodeIfPresent(Int.self, forKey: .x) ?? 0
        y = try c.decodeIfPresent(Int.self, forKey: .y) ?? 0
        w = try c.decodeIfPresent(Int.self, forKey: .w) ?? 0
        h = try c.decodeIfPresent(Int.self, forKey: .h) ?? 0
    }
}

struct TrayReport: Codable {
    enum K: String, CodingKey {
        case generatedAt, tookMs, items, icons, overlays, placeholders, owners
        case appleCount, thirdPartyCount, unknownOwnerCount
        case manageable, manageNote, rawTotal, errors, line, scope
        case axTrusted, hiddenCount
    }
    let items: [TrayRow]
    let icons: Int
    let overlays: Int
    let placeholders: Int
    let owners: Int
    let appleCount: Int
    let thirdPartyCount: Int
    let unknownOwnerCount: Int
    let manageable: Bool
    let manageNote: String
    let axTrusted: Bool
    let hiddenCount: Int
    let rawTotal: Int
    let errors: [String]
    let line: String
    let scope: String
    let tookMs: Int64
    let generatedAt: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        items = (try? c.decode([TrayRow].self, forKey: .items)) ?? []
        icons = try c.decodeIfPresent(Int.self, forKey: .icons) ?? 0
        overlays = try c.decodeIfPresent(Int.self, forKey: .overlays) ?? 0
        placeholders = try c.decodeIfPresent(Int.self, forKey: .placeholders) ?? 0
        owners = try c.decodeIfPresent(Int.self, forKey: .owners) ?? 0
        appleCount = try c.decodeIfPresent(Int.self, forKey: .appleCount) ?? 0
        thirdPartyCount = try c.decodeIfPresent(Int.self, forKey: .thirdPartyCount) ?? 0
        unknownOwnerCount = try c.decodeIfPresent(Int.self, forKey: .unknownOwnerCount) ?? 0
        manageable = try c.decodeIfPresent(Bool.self, forKey: .manageable) ?? false
        manageNote = try c.decodeIfPresent(String.self, forKey: .manageNote) ?? ""
        axTrusted = try c.decodeIfPresent(Bool.self, forKey: .axTrusted) ?? false
        hiddenCount = try c.decodeIfPresent(Int.self, forKey: .hiddenCount) ?? 0
        rawTotal = try c.decodeIfPresent(Int.self, forKey: .rawTotal) ?? 0
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        scope = try c.decodeIfPresent(String.self, forKey: .scope) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        generatedAt = try c.decodeIfPresent(String.self, forKey: .generatedAt) ?? ""
    }

    /// 挤走图标的那几格：覆盖层与占位窗不进"图标"那个数，但它们是这一页要给人看的嫌疑人，
    /// 所以单独列出来排在图标后面（核心已经按 x 从右往左排好，界面不重排）。
    var squeezed: [TrayRow] { items.filter { $0.shape != "一格图标" } }

    // 下面这三句是**界面自己算的话**，所以它们各自只有一处定义：
    // 卡片标题里那两个数、"能不能动手"那一句的两种说法、一格都没读到那一句。
    // 探针把它们原样报回 reads 通道（traySrc=），验收脚本才判得到界面算的是哪一句 ——
    // 判 JSON 字段不行：字段对而话算错，正是这一页最容易做错的那件事。
    var cardTitle: String { "菜单栏上的图标（\(icons) 格，来自 \(owners) 家）" }

    /// manageable=true 时屏幕上必须是"两边对不上"那一句。
    /// 这句不许省：核心哪天在 Windows 上开放了动手，而界面还印着"只看不动"，
    /// 那就是界面在替平台编一句过期的谎（这一条本机踩过：见记忆「界面里『后端还没做』是会过期的谎」）。
    /// 反过来也不许印成"能动"：这一页真的没有那颗按钮（苹果没给公开手段，见上面那段）。
    var manageLine: String {
        if manageable {
            return manageNote.isEmpty
                ? "菜单栏图标可以隐藏（含苹果自带的）；第三方还可以关掉对应应用。苹果自带的不从这里关。"
                : manageNote
        }
        return "只做看清，不做动手：" + manageNote
    }

    /// 夹具里没有 hideNote 时不算：验收那五档不能因为多出一颗按钮把控件数判翻。
    var wantsAx: Bool {
        !axTrusted && items.contains { $0.hideNote.contains("需要辅助功能") }
    }

    var emptyLine: String {
        "一格都没读到 —— 这一句不是「这台机器菜单栏上没东西」，是哪一路没接通，看下面那句。"
    }

    /// 归属三态加总该等于图标格数。这一条界面不重判，只是当它对不上时照实说：
    /// 那是核心自己算错了，而屏幕上那一行本来就会印出对不上的两个数。
    var kindMismatch: Bool { appleCount + thirdPartyCount + unknownOwnerCount != icons }
}

extension Core {
    static func procs() -> Read<ProcsReport> {
        read(["procs", "--json"], { (try? JSONDecoder().decode(ProcsReport.self, from: $0)) })
    }
    static func boot() -> Read<BootReport> {
        read(["boot", "--json"], { (try? JSONDecoder().decode(BootReport.self, from: $0)) })
    }
    /// 进页那一路：读上一趟存下来的实测（本机一趟完整扫描 230 秒，界面等不起）。
    /// 这一路不扫盘，所以它跟着每次进页取；没有缓存时核心回"还没扫过"，界面照印。
    static func disk() -> Read<DiskReport> {
        read(["disk", "--json"], { (try? JSONDecoder().decode(DiskReport.self, from: $0)) })
    }
    /// 那颗「扫一趟」/「重新扫」：真走 du 与 find，跑完把实测存下来。
    /// dupes=true 才带上 --dupes：找重复要把整棵树走一遍再哈希，比扫盘更久，
    /// 让它跟着每次刷新跑等于每次都在客户机上开一趟分钟级 IO。
    static func diskScan(dupes: Bool) -> Read<DiskReport> {
        var args = ["disk", "scan", "--json"]
        if dupes { args.append("--dupes") }
        return read(args, { (try? JSONDecoder().decode(DiskReport.self, from: $0)) })
    }
    static func apps() -> Read<AppsReport> {
        read(["apps", "--json"], { (try? JSONDecoder().decode(AppsReport.self, from: $0)) })
    }
    static func net() -> Read<NetReport> {
        read(["net", "--json"], { (try? JSONDecoder().decode(NetReport.self, from: $0)) })
    }
    /// I 组那一趟：system_profiler 一次问七类 + pmset -g log，本机实测 17 秒，
    /// 所以它只在人按「现在查一次」时跑，不跟着每次刷新。
    static func hw() -> Read<HWReport> {
        read(["hw", "--json"], { (try? JSONDecoder().decode(HWReport.self, from: $0)) })
    }
    /// F 组那一趟：七条便宜的判据一趟走完，本机实测 2 秒。
    /// 贵的那两条（磁盘垃圾编目 62 秒、应用重复 15 秒）核心自己不带，这里也不逼它带 ——
    /// 那两路是 C/D 两页的活，体检页只把它们指过去。
    static func check() -> Read<CheckReport> {
        read(["check", "--json"], { (try? JSONDecoder().decode(CheckReport.self, from: $0)) })
    }
    /// H 组那一趟：一屏窗口与几块屏，本机实测 47 毫秒（两次指针查询，不起子进程）。
    /// 因为它这么便宜，它跟着进页取，不需要 I/F 那两页的「正在查」那一句。
    static func windows() -> Read<WindowsReport> {
        read(["windows", "--json"], { (try? JSONDecoder().decode(WindowsReport.self, from: $0)) })
    }
    /// 菜单栏那一格：和上面那一路同源（同一份 CGWindowList，只是层号不同），
    /// 所以它同样便宜 —— 本机实测 82 毫秒（清单那一趟 + 一次 ps）。
    /// 便宜就跟着进页取，不需要 I/F 那两页的「正在查」那一句。
    static func tray() -> Read<TrayReport> {
        read(["tray", "--json"], { (try? JSONDecoder().decode(TrayReport.self, from: $0)) })
    }
    /// J 组那一趟：九路取数收成一趟，本机实测 37 毫秒（常驻账读的是落盘那一份，
    /// 不现问苹果）。便宜就跟着进页取，和 H 页同一个待遇。
    static func security() -> Read<SecurityReport> {
        read(["security", "--json"], { (try? JSONDecoder().decode(SecurityReport.self, from: $0)) })
    }
    /// 那颗「重新读苹果那本账」：显式带 --refresh 才会去要那一次系统授权。
    /// 为什么单独一条路（本机实测逼出来的）：sfltool dumpbtm 停在 AuthorizationCopyRights，
    /// 屏幕上会弹一层密码框，没人点就永不返回；核心给自己 120 秒，到点掐掉客户端并照实报
    /// 「读不到（是我们掐的）」，而那一层弹窗不会被我们一起带走，要人自己关。
    /// 所以这一路绝不跟着进页跑、也不跟着刷新跑。
    static func securityRefresh() -> Read<SecurityReport> {
        read(["security", "--refresh", "--json"],
             { (try? JSONDecoder().decode(SecurityReport.self, from: $0)) })
    }
    /// 残留是按包名**推**出来的位置清单，所以一次只问一个应用：
    /// 一次给全机器推一遍会把别人的支持目录也报成"这个应用的残留"。
    static func residue(bundleID: String) -> Read<ResidueReport> {
        read(["apps", "residue", "--bundle-id", bundleID, "--json"],
             { (try? JSONDecoder().decode(ResidueReport.self, from: $0)) })
    }
}

// === D 组「装与卸」 ===
//
// 和 B/C 同一套契约：核心已经把「读不到」判完了，界面只负责把它原样摆出来。
// 所以每个字段都带缺省值——少一个键就整份解不出来，等于让核心的一个新增字段把客户机上的界面打回空白。

struct AppRow: Codable, Identifiable {
    enum K: String, CodingKey {
        case name, bundleId, path, version, bytes, measured, system, signed, arch, modified, removable, note
    }
    let name: String
    let bundleId: String
    let path: String
    let version: String
    let bytes: UInt64
    let measured: Bool
    let system: Bool
    let signed: String
    let arch: String
    let modified: String
    let removable: Bool
    let note: String
    var id: String { path.isEmpty ? name : path }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        bundleId = try c.decodeIfPresent(String.self, forKey: .bundleId) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        version = try c.decodeIfPresent(String.self, forKey: .version) ?? ""
        bytes = try c.decodeIfPresent(UInt64.self, forKey: .bytes) ?? 0
        measured = try c.decodeIfPresent(Bool.self, forKey: .measured) ?? false
        system = try c.decodeIfPresent(Bool.self, forKey: .system) ?? false
        signed = try c.decodeIfPresent(String.self, forKey: .signed) ?? "读不到（核心没给这一栏）"
        arch = try c.decodeIfPresent(String.self, forKey: .arch) ?? ""
        modified = try c.decodeIfPresent(String.self, forKey: .modified) ?? ""
        removable = try c.decodeIfPresent(Bool.self, forKey: .removable) ?? false
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
    }
}

struct AppsReport: Codable {
    enum K: String, CodingKey {
        case apps, duplicates, errors, line, tookMs, systemCount, userCount
        case sizesFresh, sizesReused, sizesNote
    }
    let apps: [AppRow]
    let duplicates: [[AppRow]]
    let errors: [String]
    let line: String
    let tookMs: Int64
    let systemCount: Int
    let userCount: Int
    /// 体积那一列的来路。du 是这一路唯一按包体积走的命令，也是它慢的原因，
    /// 所以界面必须说清"几个是刚才量的、几个是那个包没动过的上次实测"，
    /// 以及存档出问题时那句原话（不许把一次读不出来显示成"没什么可复用的"）。
    let sizesFresh: Int
    let sizesReused: Int
    let sizesNote: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        apps = try c.decodeIfPresent([AppRow].self, forKey: .apps) ?? []
        duplicates = try c.decodeIfPresent([[AppRow]].self, forKey: .duplicates) ?? []
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
        systemCount = try c.decodeIfPresent(Int.self, forKey: .systemCount) ?? 0
        userCount = try c.decodeIfPresent(Int.self, forKey: .userCount) ?? 0
        sizesFresh = try c.decodeIfPresent(Int.self, forKey: .sizesFresh) ?? 0
        sizesReused = try c.decodeIfPresent(Int.self, forKey: .sizesReused) ?? 0
        sizesNote = try c.decodeIfPresent(String.self, forKey: .sizesNote) ?? ""
    }

    /// 「这一页的体积是哪来的」那一句。数全部由核心算，这儿只把它们排成人话。
    /// 顺序有讲究：存档出问题时先说原话 —— 那时"0 个复用"不是这台机器没什么可省的，
    /// 是我们没能用上存档，两件事混在一句里就会把人引到错的结论上。
    var sizesLine: String {
        if !sizesNote.isEmpty { return sizesNote }
        if sizesFresh + sizesReused == 0 { return "这一趟一个体积都没量到（那些格子按读不到处理，不是 0 字节）" }
        if sizesReused == 0 { return "\(sizesFresh) 个全部当场量（这台机器上还没留下实测）" }
        return "\(sizesReused) 个用的是包没动过的上次实测、\(sizesFresh) 个当场量"
    }
}

struct ResidueRow: Codable, Identifiable {
    enum K: String, CodingKey { case key, path, exists, bytes, measured, why, reclaim, note }
    let key: String
    let path: String
    let exists: Bool
    let bytes: UInt64
    let measured: Bool
    let why: String
    let reclaim: String
    let note: String
    var id: String { path }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        key = try c.decodeIfPresent(String.self, forKey: .key) ?? ""
        path = try c.decodeIfPresent(String.self, forKey: .path) ?? ""
        exists = try c.decodeIfPresent(Bool.self, forKey: .exists) ?? false
        bytes = try c.decodeIfPresent(UInt64.self, forKey: .bytes) ?? 0
        measured = try c.decodeIfPresent(Bool.self, forKey: .measured) ?? false
        why = try c.decodeIfPresent(String.self, forKey: .why) ?? ""
        reclaim = try c.decodeIfPresent(String.self, forKey: .reclaim) ?? "report-only"
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
    }
}

/// apps residue 那一趟的出口：count 是「按包名推出来的位置数」，present 才是「这台机器上真存在的」。
/// 两个数必须分开摆——只印前者等于把一份猜测清单说成 discoveries。
struct ResidueReport: Codable {
    enum K: String, CodingKey { case bundleId, residue, count, present, line }
    let bundleId: String
    let residue: [ResidueRow]
    let count: Int
    let present: Int
    let line: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        bundleId = try c.decodeIfPresent(String.self, forKey: .bundleId) ?? ""
        residue = try c.decodeIfPresent([ResidueRow].self, forKey: .residue) ?? []
        count = try c.decodeIfPresent(Int.self, forKey: .count) ?? 0
        present = try c.decodeIfPresent(Int.self, forKey: .present) ?? 0
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
    }
}

// === E 组「网络」 ===

struct ConnRow: Codable {
    enum K: String, CodingKey { case proto, user, command, pid, local, remote, state }
    let proto: String
    let user: String
    let command: String
    let pid: Int
    let local: String
    let remote: String
    let state: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        proto = try c.decodeIfPresent(String.self, forKey: .proto) ?? ""
        user = try c.decodeIfPresent(String.self, forKey: .user) ?? ""
        command = try c.decodeIfPresent(String.self, forKey: .command) ?? ""
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? 0
        local = try c.decodeIfPresent(String.self, forKey: .local) ?? ""
        remote = try c.decodeIfPresent(String.self, forKey: .remote) ?? ""
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
    }
}

/// `in` 是 Swift 的关键字，字段名换成 bytesIn/bytesOut，键名靠 CodingKey 对上核心那份 JSON。
struct TalkRow: Codable, Identifiable {
    enum K: String, CodingKey { case name, pid, iface, bytesIn = "in", bytesOut = "out" }
    let name: String
    let pid: Int
    let iface: String
    let bytesIn: UInt64
    let bytesOut: UInt64
    var id: String { "\(pid)" }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        pid = try c.decodeIfPresent(Int.self, forKey: .pid) ?? 0
        iface = try c.decodeIfPresent(String.self, forKey: .iface) ?? ""
        bytesIn = try c.decodeIfPresent(UInt64.self, forKey: .bytesIn) ?? 0
        bytesOut = try c.decodeIfPresent(UInt64.self, forKey: .bytesOut) ?? 0
    }
}

struct ListenRow: Codable, Identifiable {
    enum K: String, CodingKey { case port, proto, pids, commands, family, conflict, note, binds }
    let port: Int
    let proto: String
    let pids: [Int]
    let commands: [String]
    let family: String
    let conflict: Bool
    let note: String
    let binds: [String]
    var id: String { "\(proto):\(port)" }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        port = try c.decodeIfPresent(Int.self, forKey: .port) ?? 0
        proto = try c.decodeIfPresent(String.self, forKey: .proto) ?? ""
        pids = try c.decodeIfPresent([Int].self, forKey: .pids) ?? []
        commands = try c.decodeIfPresent([String].self, forKey: .commands) ?? []
        family = try c.decodeIfPresent(String.self, forKey: .family) ?? ""
        conflict = try c.decodeIfPresent(Bool.self, forKey: .conflict) ?? false
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
        binds = try c.decodeIfPresent([String].self, forKey: .binds) ?? []
    }
}

struct ProxyRow: Codable, Identifiable {
    enum K: String, CodingKey { case kind, enabled, server, port, pac, service }
    let kind: String
    let enabled: Bool
    let server: String
    let port: String
    let pac: String
    let service: String
    var id: String { "\(service)/\(kind)" }

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        kind = try c.decodeIfPresent(String.self, forKey: .kind) ?? ""
        enabled = try c.decodeIfPresent(Bool.self, forKey: .enabled) ?? false
        server = try c.decodeIfPresent(String.self, forKey: .server) ?? ""
        port = try c.decodeIfPresent(String.self, forKey: .port) ?? ""
        pac = try c.decodeIfPresent(String.self, forKey: .pac) ?? ""
        service = try c.decodeIfPresent(String.self, forKey: .service) ?? ""
    }
}

/// 每一路各是一个自己的小报告，句子由核心写好，界面不重拼。
/// 这四个为什么是非可选字段：核心此刻就在往 JSON 里写它们，缺一个字段是形状变了，
/// 让整份报告解不出来（页面于是显示"读不到"）比把缺的那个默成 0 诚实得多。
struct ConnTable: Codable {
    let rows: [ConnRow]
    let skipped: Int
    let source: String
    let errors: [String]
    let line: String
}

struct PortTable: Codable {
    let listeners: [ListenRow]
    let conflicts: Int
    let errors: [String]
    let line: String
}

struct DnsTable: Codable {
    let resolvers: Int
    let nameservers: [String]
    let `interface`: String
    let manualDns: Bool
    let proxies: [ProxyRow]
    let gateway: String
    let sources: [String]
    let errors: [String]
    let line: String
}

struct AggTable: Codable {
    enum K: String, CodingKey { case ifaces, inBytes = "in", outBytes = "out", line }
    let ifaces: [String]
    let inBytes: UInt64
    let outBytes: UInt64
    let line: String

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        ifaces = try c.decode([String].self, forKey: .ifaces)
        inBytes = try c.decode(UInt64.self, forKey: .inBytes)
        outBytes = try c.decode(UInt64.self, forKey: .outBytes)
        line = try c.decode(String.self, forKey: .line)
    }
}

/// 四路各走各的：某一路整个不在 JSON 里、或者里面的形状不认识＝这一路没答话，解成 nil。
/// 页面必须把 nil 印成"这一路没读到"。把 nil 默成空数组就是在替机器宣布"没有"——
/// 而这一路里的每一个数都会被读成事实。
///
/// 松紧的分界就画在这里：整路要么认得、要么 nil（所以路内的字段不许再各自兜默认值），
/// 但一路认不出来不许把别的路一起打回空白。
struct NetReport: Codable {
    enum K: String, CodingKey {
        case conns, ports, dns, talk, talkRan, talkNote, agg, errors, line, tookMs
    }
    let conns: ConnTable?
    let ports: PortTable?
    let dns: DnsTable?
    let talk: [TalkRow]
    /// talkRan 和 C 页那个 dupRan 一个道理：nettop 没跑成时 talk 是空的，
    /// 而空列表会被界面读成「这台机器上没有应用在走流量」。
    let talkRan: Bool
    /// 这一路数字的口径（累计字节、给不出网卡那一列）。它不是故障，所以不并进 errors：
    /// 并进那一栏就会被印成橙色告警，客户以为读不到，而它明明读到了。
    let talkNote: String
    let agg: AggTable?
    let errors: [String]
    let line: String
    let tookMs: Int64

    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        // `(try? ...) ?? nil` 是把"抛异常"折成"这一路 nil"的写法，不是笔误。
        conns = (try? c.decode(ConnTable.self, forKey: .conns)) ?? nil
        ports = (try? c.decode(PortTable.self, forKey: .ports)) ?? nil
        dns = (try? c.decode(DnsTable.self, forKey: .dns)) ?? nil
        agg = (try? c.decode(AggTable.self, forKey: .agg)) ?? nil
        talk = (try? c.decode([TalkRow].self, forKey: .talk)) ?? []
        // 认不出来时一律按「没跑成」处理：宁可少说一句，也不替机器宣布「没有应用在走流量」。
        talkRan = (try? c.decode(Bool.self, forKey: .talkRan)) ?? false
        talkNote = try c.decodeIfPresent(String.self, forKey: .talkNote) ?? ""
        errors = try c.decodeIfPresent([String].self, forKey: .errors) ?? []
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? ""
        tookMs = try c.decodeIfPresent(Int64.self, forKey: .tookMs) ?? 0
    }
}

// === 动手：三条命令各一个，成没成一律看核心回读带回来的那句 ===
enum GroupAction {
    /// 优雅退出：发 SIGTERM 等它自己收；当场强杀：SIGKILL 立刻断。两档必须并排给（老板口径）。
    case quit(pid: Int, grace: Bool)
    case bootSet(label: String, path: String, on: Bool)
    case trash(keys: [String])
    /// 卸载走的也是"移到废纸篓"，不是 rm：一次点错要能拖回去。
    /// 路径一条条给，核心那边还有一道位置白名单——界面从来不自作主张凑清单。
    case uninstall(paths: [String])
    case trayHide(key: String)
    case trayShow(key: String)
    case trayClose(key: String)
    case trayAllowAX

    var args: [String] {
        switch self {
        case .quit(let pid, let grace):
            return ["procs", "kill", "--pid", String(pid), "--mode", grace ? "grace" : "force", "--json"]
        case .bootSet(let label, let path, let on):
            var a = ["boot", on ? "enable" : "disable", "--label", label, "--json"]
            if !path.isEmpty { a += ["--path", path] }
            return a
        case .trash(let keys):
            var a = ["disk", "trash", "--json"]
            for k in keys { a += ["--key", k] }
            return a
        case .uninstall(let paths):
            var a = ["apps", "uninstall", "--json"]
            for p in paths { a += ["--path", p] }
            return a
        case .trayHide(let key):
            return ["tray", "hide", "--key", key, "--json"]
        case .trayShow(let key):
            return ["tray", "show", "--key", key, "--json"]
        case .trayClose(let key):
            return ["tray", "close", "--key", key, "--json"]
        case .trayAllowAX:
            return ["tray", "allow-ax", "--json"]
        }
    }

    /// 按下去之前该给人看的那一句：动手的范围与后果由核心的判定决定，这里只复述它给的理由。
    func confirm(_ r: Confirmation) -> String {
        switch self {
        case .quit(let pid, let grace):
            return grace
                ? "要优雅退出 pid \(pid)（发 TERM 等它自己收摊，收不掉会照实说）"
                : "要当场强杀 pid \(pid)（发 KILL 立刻断，没保存的东西会丢）"
        case .bootSet(let label, _, let on):
            return on ? "要启用启动项 \(label)（只动用户域，改完回读 launchctl 确认）"
                      : "要停用启动项 \(label)（只动用户域，plist 文件不删，随时能启回来）"
        case .trash(let keys):
            return "要把这 \(keys.count) 项移到废纸篓（不是直接删，废纸篓里的东西还能拖回去；清空废纸篓得你自己动手）"
        case .uninstall(let paths):
            return "要把这 \(paths.count) 个位置移到废纸篓（不是直接删，还能拖回去；每一条都要过核心那道位置白名单，不让动的会原样把理由退回）"
        case .trayHide:
            return "要把这一家的菜单栏图标藏起来（微信这类会收进管家收纳区，图标真消失；应用继续跑，随时可以再显示）"
        case .trayShow:
            return "要把藏起来的菜单栏图标显示回来"
        case .trayClose:
            return "要让这一家对应的应用退出（优雅退出，不关苹果自带的，也不关管家自己）"
        case .trayAllowAX:
            return "要请系统弹出辅助功能授权，放行后才能把图标藏起来"
        }
    }
}

struct Confirmation {
    var line: String
    var tone: Tone
}

// 核心那三条命令的回读形状：只取一句给人看的话，别的都留在日志里。
struct ActionResult: Codable {
    enum K: String, CodingKey { case line, ok }
    let line: String
    let ok: Bool
    init(from d: Decoder) throws {
        let c = try d.container(keyedBy: K.self)
        line = try c.decodeIfPresent(String.self, forKey: .line) ?? "核心没给结论"
        ok = try c.decodeIfPresent(Bool.self, forKey: .ok) ?? false
    }
}

extension Model {
    /// 组页面的动作为什么走这一条：动作层（Actions.swift）的枚举只服务守护那几颗，
    /// B/C 每一颗都带着 pid／label／key 这类只在这里有意义的参数，
    /// 硬塞进那个枚举只会让守护的动作层长出一堆 nil。规矩不变：跑完必须再读一次核心。
    /// 按隐藏名单再藏一遍。不占忙碌态、不上通知条：这是回到前台时的静默补手，
    /// 失败由下一次进 H 页的盘点照实说。
    func applyTrayHidden() {
        DispatchQueue.global(qos: .utility).async {
            _ = Core.run(["tray", "apply-hidden", "--json"])
        }
    }

    func runGroupAction(_ a: GroupAction) {
        busy = true
        notice = nil
        DispatchQueue.global(qos: .userInitiated).async {
            var text = "核心没答话"
            switch Core.run(a.args) {
            case .no(let e):
                text = "起不动核心：\(e)"
            case .ok(let out):
                text = Model.line(from: out)
            }
            DispatchQueue.main.async {
                self.busy = false
                self.notice = text
                self.refreshGroups(for: a.readPage)
            }
        }
    }

    /// 从核心输出里取那句结论：优先取 JSON 里的 line，取不到就原样带出 stdout 的首行。
    /// 为什么不只取 JSON：命令可能既回一个对象又补一行解释（时长被守卫收起那类），
    /// 只信其中一个会把另一句吞掉。
    static func line(from out: String) -> String {
        if let start = out.firstIndex(of: "{") {
            var depth = 0, inStr = false, esc = false
            var i = start
            while i < out.endIndex {
                let ch = out[i]
                if inStr {
                    if esc { esc = false } else if ch == "\\" { esc = true } else if ch == "\"" { inStr = false }
                } else if ch == "\"" { inStr = true }
                else if ch == "{" { depth += 1 }
                else if ch == "}" {
                    depth -= 1
                    if depth == 0 {
                        let r = String(out[start...i]).data(using: .utf8).flatMap { try? JSONDecoder().decode(ActionResult.self, from: $0) }
                        if let r = r, !r.line.isEmpty { return r.line }
                        break
                    }
                }
                i = out.index(after: i)
            }
        }
        let first = out.split(separator: "\n").first.map(String.init) ?? ""
        return first.isEmpty ? "核心没给结论（一个字都没回）" : first
    }
}

extension GroupAction {
    var readPage: String {
        switch self {
        case .quit: return "B"
        case .bootSet: return "B"
        case .trash: return "C"
        case .uninstall: return "D"
        case .trayHide, .trayShow, .trayClose, .trayAllowAX: return "H"
        }
    }
}
