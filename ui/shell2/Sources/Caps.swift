import Foundation
import SwiftUI

// 能力契约（设计壳）：steward capabilities --json 的那份，接设计原则第 7 条 ——
// 不同系统各是各的界面与功能，模块摆什么只认核心按运行平台报出的档位，
// 界面不写平台判断。正壳的对应层在 ui/macos/Sources/Caps.swift；这一份跟着
// 设计壳走（build.sh 只编本目录 + Brand.swift），评审通过后一起往正壳搬。

// 模块 id → 契约组 code 的映射。模块是界面分组，契约组是能力分组，
// 对应关系写在这一处，不散在视图里。
// remote（远程被控）契约里还没有这一组 → 按「未做」对待，页里零控件；
// settings 是壳自己的能力，不归核心契约管。
enum CapsMap {
    static let moduleToCode: [String: String] = [
        "overview": "S",
        "runtime": "A",
        "procs": "B",
        "storage": "C",
        "apps": "D",
        "network": "E",
        "checkup": "F",
        "hardware": "I",
        "desktop": "H",
        "security": "J",
    ]

    static func code(ofModule id: String) -> String? { moduleToCode[id] }
}

enum CapsLevel: Equatable {
    case built, partial, absent, unsupported

    var selectable: Bool { self == .built || self == .partial }

    var badge: String? {
        switch self {
        case .built: return nil
        case .partial: return "部分"
        case .absent: return "未做"
        case .unsupported: return "平台做不到"
        }
    }
}

struct CapsReport: Decodable {
    struct Group: Decodable {
        let code: String
        let name: String
        let level: String
        let note: String?
    }
    let groups: [Group]?
    let line: String?

    static func decode(_ d: Data) -> CapsReport? {
        try? JSONDecoder().decode(CapsReport.self, from: d)
    }
}

enum CapsStore {
    // **不许写成 static let 懒加载**：SwiftUI 首渲染触发它时在 dispatch_once
    // 里死锁（正壳 2026-11-26 实测 SIGTRAP）。启动时显式暖载 + 普通存储属性。
    private static var report: Read<CapsReport>?

    /// 启动时（UI 起来之前）暖一次。此后读数全走内存。
    static func warmup() {
        if report == nil { report = Core.caps() }
    }

    static var read: Read<CapsReport> {
        warmup()
        return report ?? .broken("能力契约还没暖到")
    }

    static func level(ofModule id: String) -> CapsLevel {
        if id == "settings" { return .built }   // 壳自己的能力，不归核心契约管
        guard let code = CapsMap.code(ofModule: id) else { return .absent }
        guard case .value(let rep) = read,
              let g = rep.groups?.first(where: { $0.code == code }) else { return .absent }
        switch g.level {
        case "已编进这一版": return .built
        case "部分": return .partial
        case "未做": return .absent
        case "平台做不到": return .unsupported
        default: return .absent   // 不认得的档位按未做：宁可少摆控件，不摆假开关
        }
    }

    /// 契约里这一组的 Note（未做页的说明句）。没有就没有。
    static func note(ofModule id: String) -> String? {
        guard let code = CapsMap.code(ofModule: id), case .value(let rep) = read,
              let g = rep.groups?.first(where: { $0.code == code }) else { return nil }
        return g.note
    }

    /// 契约读不到的原因。设计壳不带核心二进制，双击启动多半读不到 ——
    // 这时按夹具模式评审，但侧栏底部要摆出这一句，不许装作契约通过。
    static var failureNote: String? {
        switch read {
        case .broken(let why): return why
        case .none: return "还没取到能力契约"
        case .value: return nil
        }
    }

    static var loaded: Bool {
        if case .value = read { return true } else { return false }
    }
}

// 界面唯一的对外出口（与正壳 Core.swift 同一口径，设计壳独立编译所以各留一份）。
// 返回码不参与判定。
enum Out<T> {
    case ok(T)
    case no(String)
}

enum Core {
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

    static func run(_ args: [String]) -> Out<String> {
        guard let path = binary() else {
            return .no("找不到核心二进制（设 STEWARD_CORE 或把 steward 放进包里）")
        }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: path)
        p.arguments = args
        let out = Pipe()
        let err = Pipe()
        p.standardOutput = out
        p.standardError = err
        do { try p.run() } catch { return .no("起不动核心：\(error.localizedDescription)") }
        let o = out.fileHandleForReading.readDataToEndOfFile()
        let e = err.fileHandleForReading.readDataToEndOfFile()
        p.waitUntilExit()
        let stdout = String(data: o, encoding: .utf8) ?? ""
        let stderr = String(data: e, encoding: .utf8) ?? ""
        return .ok(stdout + (stderr.isEmpty ? "" : "\n" + stderr))
    }

    static func caps() -> Read<CapsReport> {
        switch run(["capabilities", "--json"]) {
        case .no(let e):
            return .broken(e)
        case .ok(let text):
            guard let start = text.firstIndex(of: "{") else { return .broken("核心没答 JSON") }
            guard let d = String(text[start...]).data(using: .utf8),
                  let rep = CapsReport.decode(d) else { return .broken("核心 JSON 缺字段（版本不匹配）") }
            return .value(rep)
        }
    }
}

enum Read<T> {
    case value(T)
    case broken(String)
    case none
}

// 未做/平台做不到的模块页：只有一句契约说明，零控件 —— 夹具页面也不许摆。
struct CapsPlaceholder: View {
    let moduleId: String

    var body: some View {
        let lv = CapsStore.level(ofModule: moduleId)
        VStack(alignment: .leading, spacing: 10) {
            Label(lv == .unsupported ? "平台做不到" : "这一版没做", systemImage: "hand.raised")
                .font(Brand.F.h4).foregroundColor(Brand.C.ink)
            if let note = CapsStore.note(ofModule: moduleId) {
                Text(note)
                    .font(Brand.F.body).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }
            Text("这一页没有可按的东西 —— 没做的功能不摆假控件（界面重构设计原则第 7 条）。")
                .font(Brand.F.caption).foregroundColor(Brand.C.faint)
            if !CapsStore.loaded, let why = CapsStore.failureNote {
                Text("能力契约读不到（\(why)）。给它核心二进制（STEWARD_CORE）后按真实档位显示。")
                    .font(Brand.F.caption).foregroundColor(Brand.C.faint)
            }
        }
        .padding(20)
        .background(Brand.C.sunken)
        .cornerRadius(Brand.M.radiusCard)
    }
}
