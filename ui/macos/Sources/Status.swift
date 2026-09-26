import Foundation

// 与 `steward status --json` 的契约逐键对齐（S1-b Task 1 定下）。
// 布尔一律非可选：核心那边关着的开关会显式写 false，键缺席只可能是版本不匹配，
// 那种情况必须解不出来（让界面说"核心读不出"），不许悄悄当成 false 继续显示旧状态。
struct CoreStatus: Decodable {
    struct Assertion: Decodable {
        var pid: Int
        var process: String?
        var elapsed: String?
        var type: String?
        var named: String?
    }
    var state: String
    var sleepDisabled: Int
    var resets: Int?
    var until: String?
    var reason: String?
    var lidClosed: Bool
    var lidRecoveryRolledBack: Bool
    var lidRecoveryPending: Bool
    var keepAwake: Bool
    var keepAwakeActive: Bool
    var keepDisplay: Bool
    var assertions: [Assertion]
    var assertionsError: String?
    var agentLoaded: Bool
    var maxMinutes: Int

    static func decode(_ data: Data) -> CoreStatus? {
        try? JSONDecoder().decode(CoreStatus.self, from: data)
    }
}

// 状态点只有三档，全部来自品牌里的状态色。曦金禁作状态色（手册），
// 所以这一张表里出现 xi 系的值就是破口 —— 验收脚本第 4 节按像素判这条。
enum Tone {
    case good      // 系统在按我们要的方式跑
    case watch     // 不该这样但还能走：要人看一眼
    case bad       // 已经不对：欠一次还原 / 实测与开关不一致
}

func tonePad(_ t: Tone) -> UInt32 {
    switch t {
    case .good: return Brand.C.okRaw
    case .watch: return Brand.C.warnRaw
    case .bad: return Brand.C.alarmRaw
    }
}

struct PanelCopy {
    var lidLine: String
    var lidAction: String
    var canEnable: Bool
    var canDisable: Bool
    /// 时长档位已经按守卫上限筛过：视图只管列，不许再判 `分钟 <= 上限`。
    var lidSlots: [Int]
    /// 状态点的档位：跟着上面那段判定一起出，视图里不许再判一次 flag。
    /// nil＝这一屏没有可判的状态（比如"没开启"是正常 resting，不该点一颗黄灯吓人）。
    var lidTone: Tone?
    var awakeLine: String
    var awakeAction: String
    /// 按钮走哪条命令，由**系统实测的断言**定，不由开关意图定。
    var awakeActive: Bool
    var assertionsHeader: String
    var agentLine: String
    var agentAction: String
    var agentInstalled: Bool
    var durationHint: String
}

// 提权前置说明（规格 §6）：点之前先把"要改哪一项、改完怎么还原"写在按钮上方。
let escalateNotice = "要改的是系统项 SleepDisabled（0↔1）。一次授权负责到底：开启 → 盯到期/温度/电量 → 到点自己写回 0；仍合盖会补一次睡眠。"

private func clock(_ iso: String?) -> String? {
    guard let iso, !iso.isEmpty else { return nil }
    let f = ISO8601DateFormatter()
    f.formatOptions = [.withInternetDateTime]
    guard let date = f.date(from: iso) else { return nil }
    let out = DateFormatter()
    out.locale = Locale(identifier: "en_US_POSIX")
    out.dateFormat = "HH:mm"
    return out.string(from: date)
}

// 状态→文案的判定只在这里一处：视图里不许再出现 `if flag == 1` 这种判断。
// "保护中"三个字只有实时读数为 1 才许出现，这条是靠分支结构保证的，不是靠约定。
func panelCopy(_ s: CoreStatus) -> PanelCopy {
    var lidLine: String
    var lidAction: String
    var canEnable: Bool
    var canDisable: Bool
    var lidTone: Tone?

    if s.lidRecoveryPending {
        // 启动欠账压过一切运行中状态：这台机器现在合盖不会睡，而且没人负责还原它。
        lidLine = "上次退出有登记没闭合，系统实测 SleepDisabled 仍为 1 —— 机器现在合盖不会睡"
        lidAction = "立刻归零（要授权）"
        canEnable = false
        canDisable = true
        lidTone = .bad
    } else {
        switch s.state {
        case "protecting" where s.sleepDisabled == 1:
            lidLine = "保护中（系统实测 SleepDisabled=\(s.sleepDisabled)）"
            if let n = s.resets, n > 0 { lidLine += "，期间被系统重置 \(n) 次，已重新生效" }
            if let c = clock(s.until) { lidLine += "，本次窗口到 \(c)（到点自动还原）" }
            lidAction = "停止保护"
            canEnable = false
            canDisable = true
            lidTone = .good
        case "protecting":
            // 核心说在保护而实测不是 1：两边给的话不一致时一律以实测为准，
            // 并且不许把"1"这个值写进文案 —— 那是编的。
            lidLine = "状态自相矛盾（核心说要保护，系统实测 SleepDisabled=\(s.sleepDisabled)）—— 按实测算未生效，需要重新开启"
            lidAction = "重新开启（要授权）"
            canEnable = true
            canDisable = false
            lidTone = .bad
        case "needs-action":
            lidLine = "未生效，需要重新开启（开关是开着的，系统实测 SleepDisabled=0）"
            lidAction = "重新开启（要授权）"
            canEnable = true
            canDisable = false
            lidTone = .bad
        case "unknown":
            lidLine = "系统实测 SleepDisabled=\(s.sleepDisabled)，但不是我们开的 —— 可能来自别的工具或上次没还原干净"
            lidAction = "归零（要授权）"
            canEnable = false
            canDisable = true
            lidTone = .watch
        default:
            lidLine = "未开启（系统实测 SleepDisabled=0）"
            lidAction = "开启（要授权）"
            canEnable = true
            canDisable = false
            // "没开"是这台机器的正常 resting 态，点一颗黄灯会把人吓过来。
            lidTone = nil
        }
    }

    // 常亮：开关意图与系统实测分两行说，不一致时以实测为准并直说不一致。
    var awakeLine: String
    if s.keepAwake && s.keepAwakeActive {
        awakeLine = "已开启，系统实测断言在核心进程上"
    } else if s.keepAwake {
        awakeLine = "开关是开的，但系统实测没有我们的断言 —— 核心可能刚起来，也可能没起来"
    } else if s.keepAwakeActive {
        awakeLine = "开关没开，系统里却挂着我们的断言（上次没撤干净）"
    } else {
        awakeLine = "未开启"
    }
    if s.keepAwakeActive {
        let display = s.assertions.contains { $0.type == "PreventUserIdleDisplaySleep" }
        if s.keepDisplay && !display {
            awakeLine += "；勾了连屏幕一起保，但实测只有防系统休眠那一条"
        } else if !s.keepDisplay && display {
            awakeLine += "；实测里多出一条保屏幕的"
        }
    }

    var assertionsHeader: String
    if let e = s.assertionsError, !e.isEmpty {
        assertionsHeader = "读不出（\(e)）—— 这不代表没有断言，是没读到"
    } else {
        assertionsHeader = "系统里属于本产品的断言 \(s.assertions.count) 条"
    }

    let agentLine = s.agentLoaded
        ? "LaunchAgent 已加载（登录即起，不是从终端里起来的进程）"
        : "LaunchAgent 未加载 —— 现在这份是临时跑的，退出就没了"

    let slots: [Int]
    let allowed = [60, 120, 240].filter { $0 <= s.maxMinutes }
    if !allowed.isEmpty {
        slots = allowed
    } else if s.maxMinutes > 0 {
        // 上限比最短一档还小：不藏掉上限，直接按上限给一档（守卫不会放行更长的）。
        slots = [s.maxMinutes]
    } else {
        slots = [60]
    }

    let awakeAction = s.keepAwakeActive ? "撤下常亮" : "开启常亮"
    let agentAction = s.agentLoaded ? "卸载常驻核心" : "装成登录常驻"

    let hint = s.maxMinutes > 0
        ? "单次最长 \(s.maxMinutes) 分钟，超过会被守卫收起"
        : "读不到守卫上限，只给最短的一档"

    return PanelCopy(lidLine: lidLine, lidAction: lidAction, canEnable: canEnable, canDisable: canDisable,
                     lidSlots: slots, lidTone: lidTone,
                     awakeLine: awakeLine, awakeAction: awakeAction, awakeActive: s.keepAwakeActive,
                     assertionsHeader: assertionsHeader,
                     agentLine: agentLine, agentAction: agentAction, agentInstalled: s.agentLoaded,
                     durationHint: hint)
}

// --probe-copy 的出口：验收脚本靠这个逐条 grep，不靠人眼。
func probeOutput(_ c: PanelCopy) -> String {
    """
    lidLine=\(c.lidLine)
    lidAction=\(c.lidAction)
    canEnable=\(c.canEnable ? "true" : "false")
    canDisable=\(c.canDisable ? "true" : "false")
    lidSlots=\(c.lidSlots.map(String.init).joined(separator: ","))
    awakeLine=\(c.awakeLine)
    awakeAction=\(c.awakeAction)
    awakeActive=\(c.awakeActive ? "true" : "false")
    assertionsHeader=\(c.assertionsHeader)
    agentLine=\(c.agentLine)
    agentAction=\(c.agentAction)
    agentInstalled=\(c.agentInstalled ? "true" : "false")
    durationHint=\(c.durationHint)
    notice=\(escalateNotice)
    """
}
