import Foundation

// 入口只做分发：判据在 Status.swift，动作在 Actions.swift，壳在 Shell.swift。
let argv = Array(CommandLine.arguments.dropFirst())

func die(_ msg: String, _ code: Int32) -> Never {
    FileHandle.standardError.write(("steward-ui: " + msg + "\n").data(using: .utf8)!)
    exit(code)
}

func fixtureData(_ path: String) -> Data? {
    try? Data(contentsOf: URL(fileURLWithPath: path))
}

/// 验收 fixture：读不到与解不出是两句话，都得带进格子给人看。
/// "-"＝这一份还没取到（界面刚起来、那一趟还没跑完），跟"给了但解不出"是两档。
func fixture<T>(_ path: String, _ decode: (Data) -> T?) -> Read<T> {
    if path == "-" { return .none }
    guard let data = fixtureData(path) else { return .broken("读不到 \(path)") }
    guard let v = decode(data) else { return .broken("这份 JSON 解不出预期字段（\(path)）") }
    return .value(v)
}

switch argv.first {
case "--probe-copy":
    // 只吃一份 status 时输出与 S1-b 的基线逐字节相同（copy_snapshot.sh 判）；
    // 后面三份是台面/折线/台账的 fixture，多给一份才多印一段。
    guard argv.count >= 2 && argv.count <= 5 else {
        die("--probe-copy <status.json> [stats.json] [history.json] [actions.json]", 2)
    }
    guard let data = fixtureData(argv[1]) else { die("读不到 \(argv[1])", 1) }
    guard let st = CoreStatus.decode(data) else { die("这份 JSON 解不出预期字段（契约不匹配）", 1) }
    print(probeOutput(panelCopy(st)))
    if argv.count > 2 {
        print(metricsProbe(st,
                           stats: fixture(argv[2], StatsSnapshot.decode),
                           history: argv.count > 3 ? fixture(argv[3], History.decode) : .none,
                           ledger: argv.count > 4 ? fixture(argv[4], Ledger.decode) : .none))
    }
case "--probe-live":
    // 走真读路径（exec 核心 → 抽 JSON → 解契约），不读 fixture：
    // 主窗口的每一格将来都是这条路上来的数，这条路今天就得有探针。
    let st: CoreStatus
    switch Core.status() {
    case .no(let e): die("核心读不出：\(e)", 1)
    case .ok(let v): st = v
    }
    print(probeOutput(panelCopy(st)))
    print(metricsProbe(st, stats: Core.stats(),
                       history: Core.history(minutes: 5),
                       ledger: Core.actions(limit: 20)))
case "--ball-probe":
    // 只印三档读数，不开窗口：这一半判据不需要渲染，也不需要任何人去点。
    // "-"＝这一份还没取到（球刚起来），跟"给了但解不出"是两档，fixture() 已经分开说。
    print(ballProbe(fixture(argv.count > 1 ? argv[1] : "-", StatsSnapshot.decode)))
case "--brand-probe":
    // 曦金/绀两色从渲染像素回读：这两支是品牌最要紧的两块面，
    // 而主按钮走的是 xiRaw，采它抓不到 SwiftUI 那一支 xi 被改色。
    print(markProbe())
case "--ball-shell":
    // 把球真开出来量它自己：--drag 那一路还要代码合成一次拖动（按下→拖→松手），
    // --hide lid|fullscreen 再量一段"让路→回来"（注入的是理由，不是界面自己算的数）。
    let path = argv.count > 1 ? argv[1] : "-"
    let secs = argv.contains("--secs") ? (Double(argv[argv.firstIndex(of: "--secs")! + 1]) ?? 4) : 4
    var hide: String? = nil
    if let hi = argv.firstIndex(of: "--hide"), hi + 1 < argv.count { hide = argv[hi + 1] }
    runBallProbe(ballRead(fixture(path, StatsSnapshot.decode)),
                 secs: secs, drag: argv.contains("--drag"), hide: hide)
case "--ball-live":
    // 球的产品路径：开关 → 开出一颗 → 点一下展开卡 → 采卡面 → 收回。
    let secs = argv.count > 1 ? (Double(argv[1]) ?? 6) : 6
    runShell(probeSeconds: nil, ballProbe: secs)
case "--render-probe":
    let secs = argv.count > 1 ? (Double(argv[1]) ?? 6) : 6
    runShell(probeSeconds: secs)
case "--window-probe":
    // 主窗口由代码开出来量自己。--page 指到哪个组就停在哪一页：
    // 未做页"零控件"这条判据只能逐页开关壳去数，同进程里点按钮点不动（无焦点激活下界面不重绘）。
    guard argv.count >= 2, let secs = Double(argv[1]) else {
        die("--window-probe <秒> [--page A|B|C|D|E|F|G|H|I|J]", 2)
    }
    var page: String?
    if let i = argv.firstIndex(of: "--page"), i + 1 < argv.count { page = argv[i + 1] }
    runShell(probeSeconds: nil, windowProbe: (secs: secs, page: page))
case "--act":
    // 命令行跑一颗按钮的动作：验收脚本靠它判"回读才算数"，不靠人眼。
    guard argv.count >= 2 else { die("--act 要接动作名（lid-on / lid-off / keepawake-on / keepawake-off / install-agent / uninstall-agent）", 2) }
    let minutes = argv.contains("--minutes") ? (Int(argv[argv.firstIndex(of: "--minutes")! + 1]) ?? 60) : 60
    let a: Action
    switch argv[1] {
    case "lid-on": a = .lidOn(minutes: minutes)
    case "lid-off": a = .lidOff
    case "keepawake-on": a = .keepAwakeOn(display: argv.contains("--display"))
    case "keepawake-off": a = .keepAwakeOff
    case "install-agent": a = .installAgent
    case "uninstall-agent": a = .uninstallAgent
    default: die("不认的动作：\(argv[1])", 2)
    }
    let gate = DispatchSemaphore(value: 0)
    var result: ActionOutcome?
    runAction(a) { result = $0; gate.signal() }
    gate.wait()
    let r = result ?? .noLaunch("动作没跑完")
    print("outcome=\(r.probeKey)")
    print("line=\(r.text)")
    exit(r.probeKey == "done" ? 0 : 1)
case "--version":
    print("steward-ui 0.1")
default:
    if argv.isEmpty { runShell(probeSeconds: nil) }   // 无参数＝常驻菜单栏壳
    print("""
    用法：steward-ui
          steward-ui --probe-copy <status.json> [stats.json] [history.json] [actions.json]
              把状态算成面板文案并打出来（验收脚本用）；后三份是台面/折线/台账的读数，
              多给一份才多印那一段，只给 status 时输出与基线文件逐字节相同。
          steward-ui --probe-live
              同上，但四份读数都从核心现读（exec → 抽 JSON → 解契约），不碰 fixture。
    """)
}
