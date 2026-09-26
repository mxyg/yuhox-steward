import Foundation

// 界面上的每一颗按钮都走这里。规矩只有一条：**命令跑完必须再读一次核心**，
// 成没成由回读结果说，不由返回码说（S1-a 起就撞过"失败也退 0"）。
enum Action {
    case lidOn(minutes: Int)
    case lidOff
    case keepAwakeOn(display: Bool)
    case keepAwakeOff
    case installAgent
    case uninstallAgent

    var args: [String] {
        switch self {
        case .lidOn(let m): return ["lid", "on", "--minutes", String(m)]
        case .lidOff: return ["lid", "off"]
        case .keepAwakeOn(let d): return d ? ["keepawake", "on", "--display"] : ["keepawake", "on"]
        case .keepAwakeOff: return ["keepawake", "off"]
        case .installAgent: return ["install-agent"]
        case .uninstallAgent: return ["uninstall-agent"]
        }
    }

    /// 想要的是什么 —— 全部写成"回读出来的字段满足什么条件"，不写"命令退 0"。
    var want: (CoreStatus) -> Bool {
        switch self {
        case .lidOn: return { $0.state == "protecting" && $0.sleepDisabled == 1 }
        case .lidOff: return { $0.sleepDisabled == 0 }
        case .keepAwakeOn, .keepAwakeOff: return { $0.keepAwakeActive == (caseOn(self)) }
        case .installAgent: return { $0.agentLoaded }
        case .uninstallAgent: return { !$0.agentLoaded }
        }
    }

    private func caseOn(_ a: Action) -> Bool {
        if case .keepAwakeOn = a { return true }
        return false
    }

    /// 回读之后该看哪一行给用户：动作属于哪块就看哪块。
    func line(_ c: PanelCopy) -> String {
        switch self {
        case .lidOn, .lidOff: return c.lidLine
        case .keepAwakeOn, .keepAwakeOff: return c.awakeLine
        case .installAgent, .uninstallAgent: return c.agentLine
        }
    }
}

enum ActionOutcome {
    case done(String)
    /// 授权窗口里点了取消／系统拒绝：什么都没改，也不许说成"按下去了"。
    case notGiven(String)
    /// 按下去了，但系统实测没到那个值（守卫收起、核心没起来，都落在这里）。
    case still(String)
    case noLaunch(String)

    var probeKey: String {
        switch self {
        case .done: return "done"
        case .notGiven: return "notGiven"
        case .still: return "still"
        case .noLaunch: return "noLaunch"
        }
    }
    var text: String {
        switch self {
        case .done(let s), .notGiven(let s), .still(let s), .noLaunch(let s): return s
        }
    }
}

/// completion 会在**非主线程**上被调到：谁要改界面谁自己回主线程。
/// （早先写成统一回主线程，结果命令行模式里主线程被信号量堵死，探针自己等自己。）
func runAction(_ a: Action, completion: @escaping (ActionOutcome) -> Void) {
    DispatchQueue.global(qos: .userInitiated).async {
        let said: String
        switch Core.run(a.args) {
        case .no(let e):
            completion(.noLaunch(e))
            return
        case .ok(let out):
            said = out.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        // 到这里为止的返回码、命令输出都不参与判定，只有这一份回读参与。
        guard case .ok(let st) = Core.status() else {
            completion(.noLaunch("命令跑完了，但回读失败：界面与核心版本不匹配，或核心起不来。不猜结果。"))
            return
        }
        let copy = panelCopy(st)
        let current = a.line(copy)
        if a.want(st) {
            completion(.done("已按实测确认：" + current))
        } else if said.contains("授权没给") {
            // 核心自己认出来的那一类（用户取消 / 系统拒绝），照它的口径说，不并入"按下去了"。
            completion(.notGiven("授权没给，什么都没改。系统实测还是：" + current))
        } else {
            let extra = said.isEmpty ? "" : "（核心说：" + said + "）"
            completion(.still("按下去了，但系统实测还是：" + current + extra))
        }
    }
}
