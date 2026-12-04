import SwiftUI

// 状态档与模块定义（IA 真源与设计文档 §3/§5 一致）。

enum Lv {
    case ok, warn, alarm, mute, info

    var color: Color {
        switch self {
        case .ok: return Brand.C.ok
        case .warn: return Brand.C.warn
        case .alarm: return Brand.C.alarm
        case .mute: return Brand.C.faint
        case .info: return Brand.C.gan
        }
    }

    var word: String {
        switch self {
        case .ok: return "正常"
        case .warn: return "注意"
        case .alarm: return "要紧"
        case .mute: return "读不到"
        case .info: return "—"
        }
    }
}

struct Module {
    let id: String
    let name: String
    let glyph: String
    let pages: [String]
    var pending: Int = 0   // 侧栏角标：这一组有几件事要处理（夹具）
}

enum Mods {
    static let all: [Module] = [
        .init(id: "overview", name: "总览", glyph: "gauge",
              pages: ["今日", "待处理", "最近动作"], pending: 3),
        .init(id: "runtime", name: "运行", glyph: "timer",
              pages: ["状态台面", "合盖与休眠", "常驻核心", "动作台账", "计划任务"]),
        .init(id: "procs", name: "进程", glyph: "list.bullet.rectangle",
              pages: ["活跃应用", "全部进程", "启动项", "后台常驻", "残留与孤儿"], pending: 1),
        .init(id: "storage", name: "存储", glyph: "internaldrive",
              pages: ["空间地图", "大文件", "重复文件", "缓存与日志", "开发垃圾", "快照", "废纸篓"]),
        .init(id: "apps", name: "应用", glyph: "shippingbox",
              pages: ["已装应用", "卸载与残留", "多版本"], pending: 1),
        .init(id: "network", name: "网络", glyph: "wifi",
              pages: ["实时流量", "连接表", "端口", "DNS 与 hosts", "代理与 VPN"]),
        .init(id: "checkup", name: "体检", glyph: "stethoscope",
              pages: ["结论", "判据明细", "历史", "修复引导"]),
        .init(id: "hardware", name: "硬件", glyph: "cpu",
              pages: ["系统信息", "电池", "存储健康", "显示器", "外设", "唤醒诊断", "耗电排行"]),
        .init(id: "desktop", name: "桌面", glyph: "macwindow",
              pages: ["窗口", "显示器排列", "菜单栏", "剪贴板", "快捷键"]),
        .init(id: "security", name: "安全", glyph: "lock.shield",
              pages: ["总览", "系统防线", "启动项来源", "签名", "hosts 与浏览器", "查杀说明"], pending: 1),
        .init(id: "remote", name: "远程", glyph: "antenna.radiowaves.left.and.right",
              pages: ["设备", "会话", "指令", "告警", "审计"]),
        .init(id: "settings", name: "设置", glyph: "gearshape",
              pages: ["通用", "权限", "通知", "外观与悬浮球", "远程被控", "数据与隐私", "关于"]),
    ]
    static let local = Array(all[0..<10])
    static func find(_ id: String) -> Module? { all.first { $0.id == id } }
}

// 设备工作区九页（设计文档 §6.6）
enum KD {
    static let pages = ["概览", "屏幕", "文件", "终端", "摄像头", "指令", "告警", "审计", "权限"]
}

final class AppState: ObservableObject {
    @Published var mod = "overview"
    @Published var tabs: [String: Int] = [:]
    @Published var remoteMode = "list"      // list＝设备总页；device＝设备工作区
    @Published var device = "mini"
    @Published var dtab = 0
    @Published var inspectorOn = true
    @Published var paletteOn = false
    @Published var sel: String? = nil       // 当前选中行（喂检查器）

    func tab(_ m: String, _ n: Int) { tabs[m] = n; sel = nil }

    func go(_ m: String, _ n: Int = 0) {
        withAnimation(.easeOut(duration: 0.12)) {
            mod = m
            tab(m, n)
        }
    }
}
