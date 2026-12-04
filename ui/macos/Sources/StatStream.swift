import Foundation

// 实采的唯一连续来源：一条 `steward stats --watch --every 1` 子进程，按行吃 JSONL。
//
// 为什么不是"每 3 秒 exec 一次 stats"：CPU 与网速是差值量，一次命令要采两个点
// （默认间隔 1.5 秒），那种轮询每 3 秒里有 1.5 秒是把人堵住等核心睡完 ——
// 而球是常驻给人瞟的，1.5 秒的口子刚好把网速箭头卡成一跳一跳。核心那一侧的注释
// （cmd/steward/main.go 的 stats）也写死了这条：界面要连续流走 stats --watch，不在界面里自己攒基线。
//
// 生死跟着消费者走：球、主窗口、菜单栏面板都没开 ⇒ 收掉子进程。
// 留一个没人看的常驻采集器 = 在用户机器上白烧电，而本产品卖的是"别浪费"。
//
// 线程：读进程的行在 queue 上，读数一律换成主线程回调；subs/last/consumers 走锁，
// 因为探针那条路会在后台线程等第一个点。
final class StatStream {
    static let shared = StatStream()

    private var subs: [UUID: (Read<StatsSnapshot>) -> Void] = [:]
    private var lastRead: Read<StatsSnapshot> = .none
    private var consumers = 0
    private var proc: Process?
    private var pipe: Pipe?
    private var buf = Data()
    /// 连续几趟"起来就跑掉"就停手：核心不在/一跑就崩的情况下，重启循环只会把 CPU 烧满。
    private var quickExits = 0
    private let lock = NSLock()
    private let queue = DispatchQueue(label: "steward.statstream")

    var latest: Read<StatsSnapshot> {
        lock.lock(); defer { lock.unlock() }
        return lastRead
    }

    /// 探针用：这一条流此刻的死活（几个人在看、子进程在不在、最后一个点是什么档）。
    /// 球上"读不到"有三种可能（没起流 / 起了没出点 / 出了点解不出），不印这一条就分不开。
    var probeLine: String {
        lock.lock(); defer { lock.unlock() }
        let state: String
        switch lastRead {
        case .none: state = "none"
        case .broken(let w): state = "broken(\(w))"
        case .value: state = "value"
        }
        return "consumers=\(consumers) proc=\(proc != nil ? 1 : 0) subs=\(subs.count) last=\(state)"
    }

    /// 订阅每个点。回调在主线程。订阅时若已有读数，先补一次（界面不许自己再猜"要不要拉一把"）。
    @discardableResult
    func subscribe(_ f: @escaping (Read<StatsSnapshot>) -> Void) -> UUID {
        let id = UUID()
        lock.lock()
        subs[id] = f
        let seen = lastRead
        lock.unlock()
        if case .none = seen { } else { DispatchQueue.main.async { f(seen) } }
        return id
    }

    func unsubscribe(_ id: UUID) {
        lock.lock()
        subs[id] = nil
        lock.unlock()
    }

    func retain() {
        lock.lock()
        consumers += 1
        let first = consumers == 1
        lock.unlock()
        if first { start() }
    }

    func release() {
        lock.lock()
        consumers = max(0, consumers - 1)
        let last = consumers
        lock.unlock()
        if last == 0 { stop() }
    }

    /// 一次性路径（命令行探针）等第一个点：等不到照实说"没等到"，不许印 0。
    /// 调用方负责 retain()，并且不许在主线程等 —— 主线程等会把流自己的回调堵死。
    func waitFirst(secs: Double) -> Read<StatsSnapshot> {
        if case .value = latest { return latest }
        let gate = DispatchSemaphore(value: 0)
        var got: Read<StatsSnapshot> = .broken("等了 \(secs)s 没等到实采点")
        let id = subscribe { r in
            switch r {
            case .value, .broken: got = r; gate.signal()
            case .none: break
            }
        }
        _ = gate.wait(timeout: .now() + secs)
        unsubscribe(id)
        return got
    }

    // === 子进程 ===
    private func started() -> Bool {
        lock.lock(); defer { lock.unlock() }
        return proc != nil
    }

    private func start() {
        guard !started() else { return }
        guard let path = Core.binary() else {
            publish(.broken("找不到核心二进制（打包里应有 Contents/MacOS/steward，开发里设 STEWARD_CORE）"))
            return
        }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: path)
        p.arguments = ["stats", "--watch", "--every", "1"]
        let out = Pipe()
        p.standardOutput = out
        p.standardError = Pipe()
        do { try p.run() } catch {
            publish(.broken("起不动实采流：\(error.localizedDescription)"))
            return
        }
        let began = Date()
        lock.lock()
        proc = p
        pipe = out
        buf.removeAll(keepingCapacity: true)
        lock.unlock()
        out.fileHandleForReading.readabilityHandler = { [weak self] h in
            let d = h.availableData
            guard !d.isEmpty else { return }
            self?.ingest(d)
        }
        p.terminationHandler = { [weak self] pr in
            let alive = Date().timeIntervalSince(began)
            let code = pr.terminationStatus
            DispatchQueue.main.async { self?.died(pr, code: code, alive: alive) }
        }
    }

    private func stop() {
        lock.lock()
        let p = proc
        let h = pipe
        proc = nil
        pipe = nil
        lock.unlock()
        h?.fileHandleForReading.readabilityHandler = nil
        p?.terminate()
    }

    /// 只有**当前这条**子进程的死才算数：被 stop() 换掉的那一条晚到的回调不许去关新起来的流。
    private func died(_ dead: Process, code: Int32, alive: TimeInterval) {
        lock.lock()
        guard proc === dead else { lock.unlock(); return }
        let h = pipe
        proc = nil
        pipe = nil
        let wanted = consumers
        lock.unlock()
        h?.fileHandleForReading.readabilityHandler = nil
        guard wanted > 0 else { return }
        if alive < 2 { quickExits += 1 } else { quickExits = 0 }
        guard quickExits < 3 else {
            lock.lock(); consumers = 0; lock.unlock()
            publish(.broken("实采流连续 \(quickExits) 次起来就跑（退出码 \(code)），不再重启"))
            return
        }
        publish(.broken("实采流断了（退出码 \(code)），正在重连"))
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.0) { [weak self] in
            guard let self else { return }
            self.lock.lock()
            let still = self.consumers
            let busy = self.proc != nil
            self.lock.unlock()
            if still > 0 && !busy { self.start() }
        }
    }


    /// 一行一条：hello 握手、error 那一行的口径由核心说、其余整行进 StatsSnapshot 契约。
    /// 解不出契约一律 .broken 并带一句话 —— 球面上那一档就印"读不到"，不许沿用上一轮的点。
    private func ingest(_ data: Data) {
        var lines: [Data] = []
        lock.lock()
        buf.append(data)
        while let nl = buf.firstIndex(of: 0x0A) {
            let line = buf.subdata(in: buf.startIndex..<nl)
            buf.removeSubrange(buf.startIndex...nl)
            if !line.isEmpty { lines.append(line) }
        }
        lock.unlock()
        for line in lines { publish(StatStream.parse(line)) }
    }

    static func parse(_ line: Data) -> Read<StatsSnapshot> {
        if let obj = try? JSONDecoder().decode([String: JSONValue].self, from: line),
           case .string(let kind)? = obj["kind"] {
            if kind == "hello" { return .none }
            if case .string(let msg)? = obj["msg"] { return .broken(msg) }
            return .broken("实采流给了一条 kind=\(kind) 的行，界面不认")
        }
        guard let s = StatsSnapshot.decode(line) else {
            return .broken("这行实采解不出预期字段（界面与核心版本不匹配）")
        }
        return .value(s)
    }

    private func publish(_ r: Read<StatsSnapshot>) {
        DispatchQueue.main.async {
            if case .none = r { return }        // 握手行：还没数，也不许把上一轮的数清掉
            self.lock.lock()
            self.lastRead = r
            let fs = Array(self.subs.values)
            self.lock.unlock()
            for f in fs { f(r) }
        }
    }
}

/// 只为分流出 kind 键；不做全量解码（全量走 StatsSnapshot，契约在那儿一处）。
enum JSONValue: Decodable {
    case string(String)
    case number(Double)
    case bool(Bool)
    case other

    init(from d: Decoder) throws {
        if let v = try? d.singleValueContainer().decode(String.self) { self = .string(v) }
        else if let v = try? d.singleValueContainer().decode(Double.self) { self = .number(v) }
        else if let v = try? d.singleValueContainer().decode(Bool.self) { self = .bool(v) }
        else { self = .other }
    }
}
