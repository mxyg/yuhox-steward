import Foundation

// 能力契约：steward capabilities --json 的那一份（internal/caps 是核心里那一半）。
//
// 界面摆什么、不摆什么只吃这一份 —— 界面里不许写「我是 macOS 所以有菜单栏」
// 这类平台判断（老板 2026-11-26 定的原则）。壳是哪个平台的由打包决定（这一个壳
// 只在 mac 出包），但"这一版有哪些组、哪组没做"由核心按运行平台如实报告，
// 界面照着摆：未做的不摆动手控件，平台做不到的照实说。
enum CapsLevel: Equatable {
    case built        // 已编进这一版：整页照常
    case partial      // 部分：页面照常，页顶摆一句契约 Note
    case absent       // 未做：零控件，侧栏灰显「未做」
    case unsupported  // 平台做不到：零控件，侧栏灰显「平台做不到」

    /// 能不能进这一页（页里有真内容）。
    var selectable: Bool { self == .built || self == .partial }

    /// 侧栏角标那一格。built 不摆角标。
    var badge: String? {
        switch self {
        case .built: return nil
        case .partial: return "部分"
        case .absent: return "未做"
        case .unsupported: return "平台做不到"
        }
    }
}

struct CapsGroup: Decodable {
    let code: String
    let name: String
    let level: String
    let note: String?

    var parsedLevel: CapsLevel {
        // 档位原文对不上任何一档时按「未做」对待：宁可少摆一颗按钮，
        // 不摆按不动的假开关。契约那一侧加了新档位，界面也只会少摆、不会乱摆。
        switch level {
        case "已编进这一版": return .built
        case "部分": return .partial
        case "未做": return .absent
        case "平台做不到": return .unsupported
        default: return .absent
        }
    }
}

struct CapsReport: Decodable {
    struct PlatformBlock: Decodable {
        let goos: String?
        let osName: String?
        let osVersion: String?
        let arch: String?
        let shell: String?
    }
    let platform: PlatformBlock
    let groups: [CapsGroup]?
    let line: String?

    static func decode(_ d: Data) -> CapsReport? {
        try? JSONDecoder().decode(CapsReport.self, from: d)
    }
}

// 契约只在进程里读一次：它讲的是编译期就定了的事（哪几组编进了这一版），
// 不会这一分钟变下一分钟。**不许写成 static let 懒加载**：SwiftUI 首次渲染
// 触发它时在 dispatch_once 里死锁（2026-11-26 实测 SIGTRAP，栈在 Sidebar.body
// → failureNote → once_wait）。改成启动时显式暖载 + 普通存储属性。
enum CapsStore {
    private static var report: Read<CapsReport>?

    /// 启动时（UI 起来之前）暖一次。此后读数全走内存。
    static func warmup() {
        if report == nil { report = Core.caps() }
    }

    /// 当下的契约读数（还没暖到会顺手暖一次）。
    static var read: Read<CapsReport> {
        warmup()
        return report ?? .broken("能力契约还没暖到")
    }

    static func level(of code: String) -> CapsLevel {
        switch read {
        case .value(let rep):
            guard let g = rep.groups?.first(where: { $0.code == code }) else {
                // 契约里没有这一组 = 这一版没把它当一组能力编进来，按未做对待。
                return .absent
            }
            return g.parsedLevel
        default:
            // 契约读不到：全部按未对待 + 侧栏摆出原因（见 failureNote）。
            // 不许沿用「全是 done:true」的旧表 —— 那正是硬编码平台假设的老路。
            return .absent
        }
    }

    /// 契约自己的那句人话（本机是什么系统、几组编进了这一版）。读不到就没有。
    static var line: String? {
        if case .value(let rep) = read { return rep.line }
        return nil
    }

    /// 契约读不到的原因（给人看的一句话）。读到了就是 nil。
    static var failureNote: String? {
        switch read {
        case .broken(let why): return why
        case .none: return "还没取到能力契约"
        case .value: return nil
        }
    }
}

extension Core {
    static func caps() -> Read<CapsReport> {
        read(["capabilities", "--json"], CapsReport.decode)
    }
}
