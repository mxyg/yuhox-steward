import SwiftUI

// 夹具数据：量级按这台机器（M4 Max）的真实读数编，落地时换成核心实采。

enum Fix {
    struct Device {
        let id: String
        let name: String
        let model: String
        let state: String
        let lv: Lv
        let ip: String
        let caps: [String]
        let note: String
    }

    static let devices: [Device] = [
        .init(id: "mini", name: "Mac mini", model: "Mac mini · M4", state: "在线", lv: .ok,
              ip: "192.168.1.23", caps: ["屏幕", "文件", "终端", "指令"],
              note: "同网段 · 上次会话 昨天 18:20"),
        .init(id: "self", name: "MacBook Pro 16（本机）", model: "MBP · M4 Max", state: "本机", lv: .info,
              ip: "192.168.1.11", caps: ["文件", "指令"],
              note: "被控开关关闭 · 仅可被查看状态"),
        .init(id: "air", name: "MacBook Air", model: "MBA · M2", state: "在线", lv: .ok,
              ip: "192.168.1.35", caps: ["文件", "指令"],
              note: "同网段 · 屏幕能力未授权"),
    ]

    static let cpuSeries: [Double] = [9, 12, 8, 15, 22, 18, 11, 14, 25, 19, 13, 10, 16, 21, 17, 12, 9, 14, 18, 15]
    static let netDown: [Double] = [2.1, 3.4, 1.8, 4.2, 2.9, 1.2, 3.8, 5.1, 2.4, 1.9]
    static let netUp: [Double] = [0.4, 0.6, 0.3, 0.8, 0.5, 0.2, 0.7, 1.1, 0.5, 0.3]

    static let procs: [[CellV]] = [
        [CellV(t: "微信", strong: true), CellV(t: "5"), CellV(t: "12.4", mono: true), CellV(t: "1.82 GB", mono: true), CellV(t: "在跑", lv: .ok)],
        [CellV(t: "Google Chrome", strong: true), CellV(t: "23"), CellV(t: "9.8", mono: true), CellV(t: "3.14 GB", mono: true), CellV(t: "在跑", lv: .ok)],
        [CellV(t: "Xcode", strong: true), CellV(t: "6"), CellV(t: "31.2", mono: true), CellV(t: "6.41 GB", mono: true), CellV(t: "在跑", lv: .ok)],
        [CellV(t: "PostgresMenuHelper", strong: true), CellV(t: "1"), CellV(t: "4.6", mono: true), CellV(t: "1.02 GB", mono: true, lv: .warn), CellV(t: "7 天涨 2.4 倍", lv: .warn)],
        [CellV(t: "ToDesk", strong: true), CellV(t: "3"), CellV(t: "2.1", mono: true), CellV(t: "220 MB", mono: true), CellV(t: "签名被改", lv: .alarm)],
    ]

    static let allProcs: [[CellV]] = [
        [CellV(t: "launchd", mono: true), CellV(t: "—"), CellV(t: "0.1"), CellV(t: "12 MB", mono: true), CellV(t: "系统", dim: true)],
        [CellV(t: "WindowServer", mono: true), CellV(t: "—"), CellV(t: "8.4"), CellV(t: "412 MB", mono: true), CellV(t: "系统", dim: true)],
        [CellV(t: "kernel_task", mono: true), CellV(t: "—"), CellV(t: "6.2"), CellV(t: "1.1 GB", mono: true), CellV(t: "系统", dim: true)],
        [CellV(t: "WeChat", mono: true), CellV(t: "launchd"), CellV(t: "12.4"), CellV(t: "1.8 GB", mono: true), CellV(t: "本人", lv: .info)],
        [CellV(t: "steward (核心)", mono: true), CellV(t: "launchd"), CellV(t: "0.3"), CellV(t: "18 MB", mono: true), CellV(t: "本管家", lv: .ok)],
    ]

    static let ledger: [[CellV]] = [
        [CellV(t: "11-26 12:02", mono: true), CellV(t: "合盖保活"), CellV(t: "断电休眠延迟"), CellV(t: "成功", lv: .ok), CellV(t: "可还原")],
        [CellV(t: "11-26 09:15", mono: true), CellV(t: "防休眠"), CellV(t: "caffeinate 会话"), CellV(t: "成功", lv: .ok), CellV(t: "—")],
        [CellV(t: "11-25 22:40", mono: true), CellV(t: "清理"), CellV(t: "用户缓存 3.1 GB"), CellV(t: "成功", lv: .ok), CellV(t: "已还原")],
        [CellV(t: "11-25 17:08", mono: true), CellV(t: "退出应用"), CellV(t: "微信（优雅）"), CellV(t: "超时", lv: .warn), CellV(t: "—")],
    ]

    static let bigFiles: [[CellV]] = [
        [CellV(t: "7.2 GB", mono: true), CellV(t: "~/Movies/片头.mov", mono: true, dim: true), CellV(t: "11-20"), CellV(t: "Final Cut")],
        [CellV(t: "4.8 GB", mono: true), CellV(t: "~/Library/Developer/CoreSimulator", mono: true, dim: true), CellV(t: "11-24"), CellV(t: "Xcode")],
        [CellV(t: "3.6 GB", mono: true), CellV(t: "~/Downloads/xcode_15.dmg", mono: true, dim: true), CellV(t: "10-02"), CellV(t: "—")],
        [CellV(t: "2.9 GB", mono: true), CellV(t: "~/Desktop/报价资料.zip", mono: true, dim: true), CellV(t: "11-18"), CellV(t: "—")],
    ]

    static let caches: [[CellV]] = [
        [CellV(t: "用户缓存", strong: true), CellV(t: "24.1 GB", mono: true), CellV(t: "可清", lv: .ok), CellV(t: "系统缓存目录，标准路径")],
        [CellV(t: "系统日志", strong: true), CellV(t: "2.3 GB", mono: true), CellV(t: "可清", lv: .ok), CellV(t: "30 天前的诊断日志")],
        [CellV(t: "浏览器缓存", strong: true), CellV(t: "1.8 GB", mono: true), CellV(t: "可清", lv: .ok), CellV(t: "Chrome · 三个月未清")],
        [CellV(t: "系统数据库", strong: true), CellV(t: "6.2 GB", mono: true), CellV(t: "只报", lv: .mute), CellV(t: "归系统管，不动")],
    ]

    static let devJunk: [[CellV]] = [
        [CellV(t: "DerivedData", strong: true), CellV(t: "31.2 GB", mono: true), CellV(t: "能清", lv: .ok), CellV(t: "Xcode 中间产物")],
        [CellV(t: "Archives", strong: true), CellV(t: "8.4 GB", mono: true), CellV(t: "能清", lv: .ok), CellV(t: "旧版本归档")],
        [CellV(t: "iOS DeviceSupport", strong: true), CellV(t: "6.8 GB", mono: true), CellV(t: "能清", lv: .ok), CellV(t: "旧系统符号")],
        [CellV(t: "pip 缓存", strong: true), CellV(t: "1.2 GB", mono: true), CellV(t: "能清", lv: .ok), CellV(t: "包管理缓存")],
        [CellV(t: "npm 缓存", strong: true), CellV(t: "0.9 GB", mono: true), CellV(t: "能清", lv: .ok), CellV(t: "包管理缓存")],
    ]

    static let apps: [[CellV]] = [
        [CellV(t: "微信", strong: true), CellV(t: "8.6.2", mono: true), CellV(t: "1.1 GB", mono: true), CellV(t: "今天"), CellV(t: "已公证", lv: .ok)],
        [CellV(t: "ToDesk", strong: true), CellV(t: "4.7.3", mono: true), CellV(t: "310 MB", mono: true), CellV(t: "昨天"), CellV(t: "封好后被改", lv: .alarm)],
        [CellV(t: "Final Cut Pro", strong: true), CellV(t: "10.8", mono: true), CellV(t: "4.2 GB", mono: true), CellV(t: "11-20"), CellV(t: "App Store", lv: .ok)],
        [CellV(t: "NodeBox（旧）", strong: true), CellV(t: "1.2", mono: true), CellV(t: "88 MB", mono: true), CellV(t: "半年未用"), CellV(t: "无签名", lv: .warn)],
    ]

    static let conns: [[CellV]] = [
        [CellV(t: "WeChat", strong: true), CellV(t: "10.86.24.38:443", mono: true, dim: true), CellV(t: "ESTABLISHED", mono: true, lv: .ok), CellV(t: "TCP")],
        [CellV(t: "ToDesk", strong: true), CellV(t: "113.65.12.9:5938", mono: true, dim: true), CellV(t: "ESTABLISHED", mono: true, lv: .alarm), CellV(t: "TCP")],
        [CellV(t: "mDNSResponder", strong: true), CellV(t: "224.0.0.251:5353", mono: true, dim: true), CellV(t: "UDP", mono: true), CellV(t: "UDP")],
        [CellV(t: "steward", strong: true), CellV(t: "127.0.0.1:7788", mono: true, dim: true), CellV(t: "LISTEN", mono: true, lv: .info), CellV(t: "TCP")],
    ]

    static let ports: [[CellV]] = [
        [CellV(t: "5938", mono: true, strong: true), CellV(t: "ToDesk"), CellV(t: "0.0.0.0", mono: true, dim: true), CellV(t: "绑网卡", lv: .warn), CellV(t: "来源可查")],
        [CellV(t: "7788", mono: true, strong: true), CellV(t: "steward 核心"), CellV(t: "127.0.0.1", mono: true, dim: true), CellV(t: "仅本机", lv: .ok), CellV(t: "本管家")],
        [CellV(t: "51217", mono: true, strong: true), CellV(t: "（说不出来源）"), CellV(t: "0.0.0.0", mono: true, dim: true), CellV(t: "绑网卡", lv: .alarm), CellV(t: "签名异常")],
        [CellV(t: "3306", mono: true, strong: true), CellV(t: "mysqld"), CellV(t: "127.0.0.1", mono: true, dim: true), CellV(t: "仅本机", lv: .ok), CellV(t: "开发库")],
    ]

    static let checkup: [(String, String, String, Lv)] = [
        ("常驻服务内存走势", "3 个服务 7 天涨 2.4 倍", "阈值：7 天涨幅 > 2 倍", .alarm),
        ("磁盘剩余", "148.2 GB（30.0%）", "阈值：< 15% 告警", .ok),
        ("启动项数量", "12 条（半年新增 3 条）", "阈值：新增未登记即提示", .warn),
        ("内存压力", "低（21.3 / 64 GB）", "阈值：压力 > 70% 提示", .ok),
        ("交换内存", "0 B", "阈值：> 1 GB 提示", .ok),
        ("端口暴露", "2 个说不出来源的绑网卡口", "阈值：0 个", .warn),
        ("退出超时", "1 次（微信优雅退出超时）", "阈值：> 3 次提示", .ok),
    ]

    static let battery: [[CellV]] = [
        [CellV(t: "健康度", strong: true), CellV(t: "94%", mono: true, lv: .ok), CellV(t: "设计容量 7466 mAh")],
        [CellV(t: "循环次数", strong: true), CellV(t: "187 次", mono: true), CellV(t: "计数上限 1000")],
        [CellV(t: "温度", strong: true), CellV(t: "31.4 ℃", mono: true, lv: .ok), CellV(t: "阈值 < 45 ℃")],
        [CellV(t: "充电上限", strong: true), CellV(t: "80%", mono: true), CellV(t: "管家已代设，保护长期插电")],
    ]

    static let windows: [[CellV]] = [
        [CellV(t: "微信", strong: true), CellV(t: "「文件传输助手」"), CellV(t: "320,180 960×640", mono: true, dim: true), CellV(t: "屏 1", lv: .ok)],
        [CellV(t: "Xcode", strong: true), CellV(t: "「steward — Shell.swift」"), CellV(t: "120,80 1720×1080", mono: true, dim: true), CellV(t: "屏 1", lv: .ok)],
        [CellV(t: "Google Chrome", strong: true), CellV(t: "「（标题已脱敏）」"), CellV(t: "-1800,900 1440×900", mono: true, dim: true), CellV(t: "屏外", lv: .warn)],
        [CellV(t: "（匿名窗口）", strong: true), CellV(t: "alpha=0 · 不可见"), CellV(t: "640,520 800×600", mono: true, dim: true), CellV(t: "透明", lv: .mute)],
    ]

    static let menubar: [[CellV]] = [
        [CellV(t: "ToDesk", strong: true), CellV(t: "第三方", mono: true, dim: true), CellV(t: "可隐藏", lv: .ok), CellV(t: "常驻菜单栏")],
        [CellV(t: "微信", strong: true), CellV(t: "第三方", mono: true, dim: true), CellV(t: "可隐藏", lv: .ok), CellV(t: "常驻菜单栏")],
        [CellV(t: "Postgres", strong: true), CellV(t: "第三方", mono: true, dim: true), CellV(t: "可关闭", lv: .ok), CellV(t: "菜单助手")],
        [CellV(t: "WiFi / 控制中心", strong: true), CellV(t: "苹果自带", mono: true, dim: true), CellV(t: "不动", lv: .mute), CellV(t: "系统域")],
    ]

    static let securityCells: [(String, Lv, String)] = [
        ("SIP 系统完整性保护", .ok, "开启"),
        ("FileVault 磁盘加密", .ok, "开启"),
        ("Gatekeeper", .ok, "App Store 与已公证"),
        ("防火墙", .ok, "开启"),
        ("绑网卡监听口", .warn, "30 个 · 2 个说不出来源"),
        ("hosts 文件", .ok, "出厂 3 条，无改动"),
        ("浏览器主页", .ok, "五家均未被改"),
        ("启动项来源", .warn, "3 条说不出来源"),
        ("签名完整", .alarm, "ToDesk 封好后被改"),
        ("已卸载残留", .warn, "4 个应用留了残骸"),
        ("LPE 提权痕迹", .ok, "未见"),
        ("密码/钥匙串", .ok, "读不到（隐私）"),
        ("摄像头占用", .ok, "空闲"),
        ("麦克风占用", .ok, "空闲"),
        ("屏幕共享", .ok, "未开启"),
    ]

    static let audit: [(String, String, Lv)] = [
        ("今天 12:28", "MacBook Air 连入 · 只读查看状态 · 持续 6 分钟", .ok),
        ("昨天 18:20", "Mac mini 连入 · 文件取回 2 项 · 成功", .ok),
        ("昨天 17:55", "Mac mini 连入 · 屏幕查看被对方拒绝（未授权）", .warn),
        ("11-24 10:02", "iPad Pro 连入 · 未配对设备 · 已拒绝", .alarm),
    ]

    static let alertRules: [[CellV]] = [
        [CellV(t: "设备离线", strong: true), CellV(t: "任一在线设备心跳断 5 分钟", dim: true), CellV(t: "通知 + 菜单栏", dim: true), CellV(t: "启用", lv: .ok)],
        [CellV(t: "会话异常拒绝", strong: true), CellV(t: "连续 3 次授权被拒", dim: true), CellV(t: "通知", dim: true), CellV(t: "启用", lv: .ok)],
        [CellV(t: "未配对连接", strong: true), CellV(t: "任何未配对设备尝试连入", dim: true), CellV(t: "通知 + 审计标红", dim: true), CellV(t: "启用", lv: .ok)],
        [CellV(t: "指令失败", strong: true), CellV(t: "批量指令任一失败", dim: true), CellV(t: "通知", dim: true), CellV(t: "停用", lv: .mute)],
    ]
}
