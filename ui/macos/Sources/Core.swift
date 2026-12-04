import Foundation

// 界面层不抛异常：一条路要么成，要么带一句给人看的话回来。
// （Swift 的 Result 要求 Failure  conform Error，套一层字符串类型没意义，直接用枚举。）
enum Out<T> {
    case ok(T)
    case no(String)
}

// 界面唯一的对外出口：exec 核心，读它的 stdout。
// 返回码一律不参与判定（S1-a 起就吃过"失败也退 0"的亏），但也不许反过来拿它当依据。
enum Core {
    // 核心必须跟壳住在同一 Contents/MacOS 下、并签成同一个 identifier（com.yuhox.steward）。
    // 放在 Resources/bin 且标识是 a.out 时，辅助功能放行的是管家应用，子进程却读成未放行
    // （本机 2026-11-15 实测：界面一直提示放行，其实设置里已经勾过了）。
    static func binary() -> String? {
        var cands: [String] = []
        if let e = ProcessInfo.processInfo.environment["STEWARD_CORE"], !e.isEmpty {
            cands.append(e)
        }
        if let execDir = Bundle.main.executableURL?.deletingLastPathComponent() {
            cands.append(execDir.appendingPathComponent("steward").path)
        }
        if let r = Bundle.main.resourceURL {
            cands.append(r.appendingPathComponent("bin/steward").path)
        }
        for dir in (ProcessInfo.processInfo.environment["PATH"] ?? "").split(separator: ":") {
            cands.append("\(dir)/steward")
        }
        return cands.first { FileManager.default.isExecutableFile(atPath: $0) }
    }

    /// 跑一次核心，把 stdout 原样带回来；错误信息是给人看的一句话。
    static func run(_ args: [String]) -> Out<String> {
        guard let path = binary() else {
            return .no("找不到核心二进制（打包里应有 Contents/MacOS/steward，开发里设 STEWARD_CORE）")
        }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: path)
        p.arguments = args
        let out = Pipe()
        let err = Pipe()
        p.standardOutput = out
        p.standardError = err
        do {
            try p.run()
        } catch {
            return .no("起不动核心：\(error.localizedDescription)")
        }
        let oData = out.fileHandleForReading.readDataToEndOfFile()
        let eData = err.fileHandleForReading.readDataToEndOfFile()
        p.waitUntilExit()
        let stdout = String(data: oData, encoding: .utf8) ?? ""
        let stderr = String(data: eData, encoding: .utf8) ?? ""
        return .ok(stdout + (stderr.isEmpty ? "" : "\n" + stderr))
    }

    static func status() -> Out<CoreStatus> {
        switch run(["status", "--json"]) {
        case .no(let e):
            return .no(e)
        case .ok(let text):
            // --json 后面可能跟着人读的补充行（例如时长被守卫收起那句），取第一个完整对象。
            guard let data = jsonObject(text) else {
                return .no("核心输出解不出预期的 JSON（界面与核心版本不匹配？）")
            }
            guard let st = CoreStatus.decode(data) else {
                return .no("核心 JSON 缺字段（版本不匹配），拒绝沿用旧状态显示")
            }
            return .ok(st)
        }
    }

    private static func jsonObject(_ text: String) -> Data? {
        guard let start = text.firstIndex(of: "{") else { return nil }
        var depth = 0
        var inString = false
        var escaped = false
        var i = start
        while i < text.endIndex {
            let ch = text[i]
            if inString {
                if escaped { escaped = false } else if ch == "\\" { escaped = true } else if ch == "\"" { inString = false }
            } else if ch == "\"" {
                inString = true
            } else if ch == "{" {
                depth += 1
            } else if ch == "}" {
                depth -= 1
                if depth == 0 {
                    return String(text[start...i]).data(using: .utf8)
                }
            }
            i = text.index(after: i)
        }
        return nil
    }
}

// 三份实采契约的读入口。解不出来一律 .broken 并带一句给人看的话 ——
// 界面那一格就印"读不到（…）"，不许沿用上一轮的数、更不许印 0。
extension Core {
    static func read<T>(_ args: [String], _ into: (Data) -> T?) -> Read<T> {
        switch run(args) {
        case .no(let e):
            return .broken(e)
        case .ok(let text):
            guard let data = jsonObject(text) else {
                // 把核心原本那句带出来：这一路最常见的塌法是"命令还没有这条子命令"
                // 与"参数不对"，压成一句"没答 JSON"就等于把人往错的方向指。
                let first = text.split(separator: "\n").first.map(String.init) ?? ""
                return .broken(first.isEmpty ? "核心没答一个完整的 JSON 对象（一个字都没回）"
                                             : "核心没答 JSON：" + first)
            }
            guard let v = into(data) else { return .broken("核心 JSON 缺字段（界面与核心版本不匹配）") }
            return .value(v)
        }
    }

    static func stats() -> Read<StatsSnapshot> {
        read(["stats", "--json"], StatsSnapshot.decode)
    }

    static func history(minutes: Int) -> Read<History> {
        read(["history", "--json", "--minutes", String(minutes)], History.decode)
    }

    static func actions(limit: Int) -> Read<Ledger> {
        read(["actions", "--json", "--limit", String(limit)], Ledger.decode)
    }
}
