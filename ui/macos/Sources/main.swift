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
case "--version":
    print("steward-ui 0.1")
default:
    if argv.isEmpty { runShell(probeSeconds: nil) }   // 无参数＝常驻菜单栏壳
    print("""
    用法：steward-ui
          steward-ui --probe-copy <status.json>   把状态算成面板文案并打出来（验收脚本用）
    """)
}
