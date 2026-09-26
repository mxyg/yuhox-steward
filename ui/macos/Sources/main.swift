import Foundation

// 入口只做分发：判据在 Status.swift，动作在 Actions.swift，壳在 Shell.swift。
let argv = Array(CommandLine.arguments.dropFirst())

func die(_ msg: String, _ code: Int32) -> Never {
    FileHandle.standardError.write(("steward-ui: " + msg + "\n").data(using: .utf8)!)
    exit(code)
}

switch argv.first {
case "--probe-copy":
    guard argv.count == 2 else { die("--probe-copy 要接一份 status --json 落下来的文件", 2) }
    let url = URL(fileURLWithPath: argv[1])
    guard let data = try? Data(contentsOf: url) else { die("读不到 \(argv[1])", 1) }
    guard let st = CoreStatus.decode(data) else { die("这份 JSON 解不出预期字段（契约不匹配）", 1) }
    print(probeOutput(panelCopy(st)))
case "--render-probe":
    let secs = argv.count > 1 ? (Double(argv[1]) ?? 6) : 6
    runShell(probeSeconds: secs)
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
          steward-ui --probe-copy <status.json>   把状态算成面板文案并打出来（验收脚本用）
    """)
}
