// 反证用的替身：另一个进程开一颗**整屏大小**的普通窗口（layer 0），
// 用来证明球的让路检测真会亮 —— 只看日常桌面读到 none 分不清"没有全屏"和"检测坏了"。
// 摆到所有窗口后面（orderBack）并且不吃鼠标，跑完自己退：老板那台机器上不会挡住活。
// 这一份不参与产品编译：tools/verify/s1c.sh 单独用 swiftc 编它。
import AppKit

let secs = CommandLine.arguments.count > 1 ? (Double(CommandLine.arguments[1]) ?? 3) : 3
let app = NSApplication.shared
app.setActivationPolicy(.accessory)
guard let screen = NSScreen.main else { print("fullscreen-window=no-screen"); exit(1) }
let w = NSWindow(contentRect: screen.frame,
                 styleMask: [.borderless],
                 backing: .buffered, defer: false)
w.level = .normal                       // CGWindowList 里的 layer 0
w.backgroundColor = .white
w.isOpaque = true
w.ignoresMouseEvents = true             // 不吃点击，人在前面照常干活
w.collectionBehavior = [.stationary, .ignoresCycle, .fullScreenNone]
w.orderBack(nil)
print("fullscreen-window=on \(Int(screen.frame.width))x\(Int(screen.frame.height))")
DispatchQueue.main.asyncAfter(deadline: .now() + secs) { NSApp.terminate(nil) }
app.run()
exit(0)
