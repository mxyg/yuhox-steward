import SwiftUI

// 远程模块（K）：设备/会话/指令/告警/审计 + 设备工作区九页（KD）。
// 口径照设计文档 §6：仅局域网 + 配对码；被控端横幅不可关；跨网中继只留位置不落地。

struct RemoteView: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        if st.remoteMode == "device" {
            DeviceWorkspace()
        } else {
            ScrollView {
                VStack(spacing: 16) {
                    PageHead(title: "远程", sub: "人在别处，也能看住、管住这台机器。仅局域网 · 配对码 · 不上传不要账号。")
                    switch st.tabs["remote"] ?? 0 {
                    case 0: DeviceListPage()
                    case 1: SessionPage()
                    case 2: CommandPage()
                    case 3: AlertPage()
                    case 4: AuditPage()
                    default: EmptyView()
                    }
                }
                .padding(24)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }
}

// MARK: - K-1 设备

struct DeviceListPage: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        VStack(spacing: 16) {
            LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 16) {
                ForEach(Fix.devices, id: \.id) { d in
                    deviceCard(d)
                }
                addCard
            }
            Card("怎么连上", sub: "四步，全程可退。") {
                KV(k: "1 发现", v: "同网段广播，不扫端口", lv: .ok)
                KV(k: "2 配对", v: "六位配对码 · 90 秒有效 · 三次失败锁 10 分钟")
                KV(k: "3 授权", v: "逐设备 × 逐能力，见工作区 · 权限页")
                KV(k: "4 使用", v: "会话全程双端横幅 + 审计", lv: .ok)
            }
        }
    }

    private func deviceCard(_ d: Fix.Device) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Image(systemName: "desktopcomputer").foregroundColor(Brand.C.gan)
                VStack(alignment: .leading, spacing: 2) {
                    Text(d.name).font(Brand.F.h4).foregroundColor(Brand.C.ink)
                    Text(d.model).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                }
                Spacer()
                HStack(spacing: 5) { Dot(lv: d.lv, size: 8); Text(d.state).font(Brand.F.caption).foregroundColor(d.lv.color) }
            }
            KV(k: "IP", v: d.ip)
            Text(d.note).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            HStack(spacing: 6) {
                ForEach(d.caps, id: \.self) { Chip($0, outline: true) }
            }
            HStack {
                Btn(text: "进入工作区", primary: d.lv == .ok) {
                    withAnimation { st.device = d.id; st.remoteMode = "device"; st.dtab = 0 }
                }
                Spacer()
            }
        }
        .padding(18)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }

    private var addCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "plus.circle").foregroundColor(Brand.C.faint)
                Text("添加设备").font(Brand.F.h4).foregroundColor(Brand.C.muted)
                Spacer()
            }
            Text("在另一台设备上装好管家，回来输入它屏幕上的六位配对码。")
                .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                .lineSpacing(Brand.L.caption)
                .fixedSize(horizontal: false, vertical: true)
            Spacer()
            Btn(text: "开始配对", action: {})
        }
        .padding(18)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Brand.C.canvas)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(style: StrokeStyle(lineWidth: 1, dash: [5]))
            .foregroundColor(Brand.C.line))
    }
}

// MARK: - K-2 会话 / K-3 指令 / K-4 告警 / K-5 审计

struct SessionPage: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "会话", sub: "现在谁连着我、我连着谁。")
            Card("活动会话 · 1 条") {
                Tbl(cols: ["方向", "对端", "能力", "开始", "时长", "状态"],
                    weights: [0.8, 1.2, 0.8, 1, 0.8, 0.8], rows: [
                        [CellV(t: "本机 →", strong: true), CellV(t: "Mac mini", mono: true), CellV(t: "屏幕", dim: true), CellV(t: "12:16", mono: true), CellV(t: "42 分", mono: true), CellV(t: "在连", lv: .ok)],
                    ])
            }
            Card("隐私红线", sub: "这一条写成代码，不做成配置。") {
                KV(k: "被控端横幅", v: "连接全程显示，被控端不可关闭", lv: .ok)
                KV(k: "断开", v: "双端任意一键断，断开即审计落账", lv: .ok)
            }
        }
    }
}

struct CommandPage: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "指令", sub: "一次对多台下什么命令、结果如何。")
            Card("指令队列") {
                Tbl(cols: ["指令", "目标", "状态", "结果"],
                    weights: [1.1, 1.2, 0.9, 1.6], rows: [
                        [CellV(t: "开合盖保活", strong: true), CellV(t: "Mac mini", dim: true), CellV(t: "成功", lv: .ok), CellV(t: "已回读 pmset", mono: true, dim: true)],
                        [CellV(t: "清理缓存", strong: true), CellV(t: "MacBook Air", dim: true), CellV(t: "排队", lv: .info), CellV(t: "等它回到空闲", mono: true, dim: true)],
                        [CellV(t: "定时唤醒", strong: true), CellV(t: "Mac mini", dim: true), CellV(t: "未做", lv: .mute), CellV(t: "排期 P2", mono: true, dim: true)],
                    ])
            }
            Card("能下的指令", sub: "灰的没做；标「要授权」的到了对方屏幕上要点确认。") {
                HStack(spacing: 8) {
                    Chip("开/撤守护", lv: .info)
                    Chip("合盖保活", lv: .info)
                    Chip("常亮", lv: .info)
                    Chip("跑完自睡", lv: .mute)
                    Chip("清理", lv: .info)
                    Chip("退出应用 · 要授权", lv: .warn)
                    Chip("重启 · 要授权", lv: .warn)
                    Chip("关机 · 要授权", lv: .warn)
                    Chip("定时唤醒 · 未做", lv: .mute)
                }
            }
        }
    }
}

struct AlertPage: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "告警", sub: "什么情况下叫我。")
            Card("规则") {
                Tbl(cols: ["规则", "条件", "渠道", "状态"],
                    weights: [1, 1.6, 1, 0.7], rows: Fix.alertRules)
            }
            Card("最近触发") {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(0..<Fix.audit.count, id: \.self) { i in
                        let a = Fix.audit[i]
                        HStack(alignment: .top, spacing: 10) {
                            Dot(lv: a.2).padding(.top, 5)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(a.0).font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                                Text(a.1).font(Brand.F.note).foregroundColor(Brand.C.ink)
                            }
                            Spacer()
                        }
                    }
                }
            }
        }
    }
}

struct AuditPage: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "审计", sub: "谁在什么时候动过哪台机器。可导出，不可编辑。")
            Card("时间线 · 全部设备", trail: "导出") {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(0..<Fix.audit.count, id: \.self) { i in
                        let a = Fix.audit[i]
                        HStack(alignment: .top, spacing: 10) {
                            Dot(lv: a.2).padding(.top, 5)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(a.0).font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                                Text(a.1).font(Brand.F.note).foregroundColor(Brand.C.ink)
                            }
                            Spacer()
                        }
                    }
                }
            }
        }
    }
}

// MARK: - 设备工作区（KD 九页）

struct DeviceWorkspace: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        HStack(spacing: 0) {
            // 左窄栏：设备列表
            VStack(alignment: .leading, spacing: 0) {
                Text("设备").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    .padding(.horizontal, 14).padding(.top, 14).padding(.bottom, 6)
                ForEach(Fix.devices, id: \.id) { d in
                    let on = st.device == d.id
                    HStack(spacing: 8) {
                        Dot(lv: d.lv, size: 7)
                        Text(d.name).font(Brand.F.label).lineLimit(1)
                        Spacer()
                    }
                    .foregroundColor(on ? Brand.C.ink : Brand.C.muted)
                    .padding(.horizontal, 14).padding(.vertical, 8)
                    .background(on ? Brand.C.sunken : Color.clear)
                    .contentShape(Rectangle())
                    .onTapGesture { st.device = d.id; st.sel = nil }
                }
                Spacer()
            }
            .frame(width: 180)
            .background(Brand.C.canvas)
            Rectangle().fill(Brand.C.lineSoft).frame(width: 1)

            ScrollView {
                VStack(spacing: 16) {
                    PageHead(title: devName, sub: sub)
                    switch st.dtab {
                    case 0: KDOverview()
                    case 1: KDScreen()
                    case 2: KDFiles()
                    case 3: KDTerminal()
                    case 4: KDCamera()
                    case 5: KDCommands()
                    case 6: KDAlerts()
                    case 7: KDAudit()
                    case 8: KDPermissions()
                    default: EmptyView()
                    }
                }
                .padding(24)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
    }

    private var dev: Fix.Device { Fix.devices.first { $0.id == st.device } ?? Fix.devices[0] }
    private var devName: String { dev.name }
    private var sub: String {
        st.device == "air"
            ? "离线时整页只读；未授权的能力有遮罩与「去授权」。"
            : "在线 · 延迟 8 ms · 只显示已授权的能力。"
    }
}

// KD-1 概览
struct KDOverview: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        if st.device == "air" {
            Card("离线", sub: "这台设备现在离线，整页只读。") {
                KV(k: "最后在线", v: "昨天 18:20", lv: .info)
                KV(k: "离线原因", v: "合盖 · 未插电（最后一条心跳附带的电量和盖子状态）")
                Btn(text: "发起唤醒（未做 · 排期 P2）", action: {})
            }
        } else {
            VStack(spacing: 16) {
                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible()),
                                    GridItem(.flexible()), GridItem(.flexible())], spacing: 16) {
                    Tile(title: "CPU", value: "12.1", unit: "%", note: "实采转发", lv: .ok, frac: 0.12)
                    Tile(title: "内存", value: "9.8", unit: "/ 24 GB", note: "压力低", lv: .ok, frac: 0.41)
                    Tile(title: "磁盘剩余", value: "311.5", unit: "GB", note: "61%", lv: .ok, frac: 0.61)
                    Tile(title: "网络", value: "1.2", unit: "MB/s ↓", note: "有线", lv: .ok)
                }
                Card("正在跑的任务") {
                    KV(k: "会话", v: "无")
                    KV(k: "传输", v: "无")
                    KV(k: "指令", v: "清理缓存 · 排队", lv: .info)
                }
                Card("快捷指令") {
                    HStack(spacing: 8) {
                        Btn(text: "开合盖保活", action: {})
                        Btn(text: "清理", action: {})
                        Btn(text: "退出应用（要授权）", action: {})
                        Chip("更多指令见 指令页", outline: true)
                    }
                }
            }
        }
    }
}

// KD-2 屏幕
struct KDScreen: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        VStack(spacing: 16) {
            if st.device == "air" {
                Card("屏幕能力未授权", sub: "遮罩会一直在这里，直到对方在它那台机器上给授权。") {
                    VStack(alignment: .leading, spacing: 10) {
                        Chip("未授权", lv: .warn)
                        Text("管家不绕任何授权。对方点「允许」之后这一页才亮。")
                            .font(Brand.F.note).foregroundColor(Brand.C.muted)
                            .lineSpacing(Brand.L.note)
                        Btn(text: "发一条授权提醒", action: {})
                    }
                }
            } else {
                VStack(spacing: 0) {
                    HStack(spacing: 8) {
                        Image(systemName: "display").font(.system(size: 11))
                        Text("Mac mini · 主屏 · 3456×2234").font(Brand.F.monoMicro)
                        Spacer()
                        Chip("工具条：显示器 / 画质 / 缩放 / 键鼠 / 剪贴板 / 录制 / 全屏", outline: true)
                    }
                    .padding(.horizontal, 12).padding(.vertical, 8)
                    .background(Brand.C.ink)
                    .foregroundColor(Brand.C.inkLit)

                    VStack(spacing: 0) {
                        Rectangle().fill(Color(hex: 0x1A2C4A)).frame(height: 22)
                            .overlay(HStack(spacing: 6) {
                                Image(systemName: "applelogo").font(.system(size: 9))
                                Text("Finder  文件  编辑  显示  前往  窗口  帮助").font(.system(size: 8.5))
                                Spacer()
                                Image(systemName: "wifi").font(.system(size: 8.5))
                                Image(systemName: "battery.75percent").font(.system(size: 8.5))
                                Text("11月26日 周四 12:58").font(.system(size: 8.5))
                            }.padding(.horizontal, 10).foregroundColor(Color(hex: 0xE8EDF4)))
                        ZStack {
                            LinearGradient(colors: [Color(hex: 0x33496B), Color(hex: 0x1F3557)],
                                           startPoint: .topLeading, endPoint: .bottomTrailing)
                            VStack(alignment: .leading, spacing: 0) {
                                RoundedRectangle(cornerRadius: 6)
                                    .fill(Color(hex: 0xF7F9FC))
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 110)
                                    .padding(.horizontal, 60).padding(.top, 24)
                                    .overlay(RoundedRectangle(cornerRadius: 6)
                                        .stroke(Color(hex: 0xCBD5E1), lineWidth: 1))
                                Spacer()
                                HStack(spacing: 14) {
                                    ForEach(0..<6, id: \.self) { _ in
                                        Circle().fill(Color(hex: 0xE8EDF4).opacity(0.7)).frame(width: 26, height: 26)
                                    }
                                }
                                .padding(.vertical, 12)
                                .background(RoundedRectangle(cornerRadius: 14).fill(Color(hex: 0x5B6980).opacity(0.4)))
                            }
                            .padding(.bottom, 10)
                            Circle().fill(Color.white).frame(width: 9, height: 9)
                                .shadow(color: .black.opacity(0.4), radius: 1)
                                .offset(x: 46, y: -8)
                        }
                    }
                    .frame(height: 300)

                    HStack(spacing: 16) {
                        Text("延迟 8 ms").font(Brand.F.monoMicro)
                        Text("码率 6.4 Mbps").font(Brand.F.monoMicro)
                        Text("编码 H.264").font(Brand.F.monoMicro)
                        Text("分辨率 3456×2234").font(Brand.F.monoMicro)
                        Text("已连 42 分钟").font(Brand.F.monoMicro)
                        Spacer()
                        HStack(spacing: 5) { Dot(lv: .alarm, size: 6)
                            Text("对方屏幕上有横幅（不可关）").font(Brand.F.monoMicro)
                        }.foregroundColor(Brand.C.xiLit)
                    }
                    .padding(.horizontal, 12).padding(.vertical, 7)
                    .background(Brand.C.ink)
                    .foregroundColor(Brand.C.inkLit)
                }
                .cornerRadius(Brand.M.radiusCard)
                .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                    .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
                Card("这一页的三种坏状态都写清了") {
                    KV(k: "未授权", v: "遮罩 + 去授权", lv: .warn)
                    KV(k: "连接中", v: "骨架 + 取消", lv: .info)
                    KV(k: "被拒绝", v: "原样转述对方的拒绝原因", lv: .alarm)
                }
            }
        }
    }
}

// KD-3 文件
struct KDFiles: View {
    var body: some View {
        VStack(spacing: 16) {
            HStack(spacing: 16) {
                pane(title: "本机", path: "~/Desktop", rows: ["报价资料.zip · 2.9 GB", "会议纪要.md · 4 KB", "片头.mov · 7.2 GB"])
                Image(systemName: "arrow.left.arrow.right").foregroundColor(Brand.C.muted)
                pane(title: "Mac mini", path: "~/Movies", rows: ["片头.mov · 7.2 GB", "发布会剪辑工程.zip · 1.1 GB（权限不足 · 灰）", "素材/ · 24 项"])
            }
            Card("传输队列") {
                Tbl(cols: ["文件", "方向", "进度", "状态"],
                    weights: [1.6, 0.7, 1, 1], rows: [
                        [CellV(t: "片头.mov", strong: true), CellV(t: "→ mini", mono: true, dim: true),
                         CellV(t: "62%", mono: true, lv: .ok), CellV(t: "3.1 MB/s · 剩 2 分", mono: true, dim: true)],
                        [CellV(t: "报价单.pdf", strong: true), CellV(t: "← mini", mono: true, dim: true),
                         CellV(t: "100%", mono: true, lv: .ok), CellV(t: "完成", mono: true, dim: true)],
                        [CellV(t: "发布会剪辑工程.zip", strong: true), CellV(t: "← mini", mono: true, dim: true),
                         CellV(t: "—", mono: true), CellV(t: "权限不足 · 已说明原因", lv: .alarm)],
                    ])
            }
        }
    }

    private func pane(title: String, path: String, rows: [String]) -> some View {
        Card(title, sub: path) {
            VStack(alignment: .leading, spacing: 6) {
                ForEach(rows, id: \.self) { r in
                    Text(r).font(Brand.F.label).foregroundColor(Brand.C.ink2)
                }
            }
        }
    }
}

// KD-4 终端
struct KDTerminal: View {
    var body: some View {
        VStack(spacing: 16) {
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 8) {
                    Chip("ssh liuman@192.168.1.23 · 当前", lv: .info)
                    Chip("新标签", outline: true)
                    Chip("端口转发", outline: true)
                    Spacer()
                    Chip("历史 ▾", outline: true)
                }
                .padding(.horizontal, 12).padding(.vertical, 8)
                .background(Brand.C.ink)
                VStack(alignment: .leading, spacing: 4) {
                    Text("$ uptime").font(Brand.F.mono).foregroundColor(Color(hex: 0xE8EDF4))
                    Text("12:58  up 6 days, 4:02, 2 users, load avg 1.42 1.38 1.29")
                        .font(Brand.F.mono).foregroundColor(Color(hex: 0x94A3B8))
                    Text("$ pmset -g | grep sleepdisksleep").font(Brand.F.mono).foregroundColor(Color(hex: 0xE8EDF4))
                    Text("sleepdisksleep 240").font(Brand.F.mono).foregroundColor(Color(hex: 0xF2B75C))
                    Text("$ ▊").font(Brand.F.mono).foregroundColor(Color(hex: 0xE8EDF4))
                }
                .padding(14)
                .frame(maxWidth: .infinity, minHeight: 180, alignment: .topLeading)
                .background(Color(hex: 0x101B2E))
            }
            .cornerRadius(Brand.M.radiusCard)
            .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
            Card("前置条件", sub: "三种坏状态各自说清。") {
                KV(k: "远程登录（SSH）", v: "已开启", lv: .ok)
                KV(k: "密钥", v: "已装公钥", lv: .ok)
                KV(k: "未开时的引导", v: "一键去系统设置 / 一键装公钥", lv: .info)
            }
        }
    }
}

// KD-5 摄像头
struct KDCamera: View {
    var body: some View {
        VStack(spacing: 16) {
            HStack(spacing: 16) {
                VStack(spacing: 0) {
                    ZStack {
                        Color(hex: 0x101B2E)
                        VStack(spacing: 8) {
                            Image(systemName: "video").font(.system(size: 30)).foregroundColor(Color(hex: 0x5B6980))
                            Text("预览中 · 1280×720").font(Brand.F.monoMicro).foregroundColor(Color(hex: 0x94A3B8))
                            HStack(spacing: 5) {
                                Dot(lv: .alarm, size: 6)
                                Text("对方屏幕上有横幅（不可关）")
                                    .font(Brand.F.monoMicro).foregroundColor(Color(hex: 0xF0A8A0))
                            }
                        }
                    }
                    .frame(height: 220)
                    HStack(spacing: 8) {
                        Chip("摄像头：FaceTime HD ▾", outline: true)
                        Chip("麦克风：开", lv: .ok)
                        Chip("录制", outline: true)
                        Spacer()
                        Chip("断开", lv: .alarm)
                    }
                    .padding(.horizontal, 12).padding(.vertical, 8)
                    .background(Brand.C.ink)
                }
                .cornerRadius(Brand.M.radiusCard)
                .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                    .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
                Card("三档坏状态", sub: "各自说清，不合并成一个「出错了」。") {
                    KV(k: "无摄像头", v: "只读说明，不摆按钮", lv: .mute)
                    KV(k: "无权限", v: "遮罩 + 去授权", lv: .warn)
                    KV(k: "被占用", v: "写明被谁占用（含归属应用）", lv: .warn)
                }
            }
        }
    }
}

// KD-6 指令
struct KDCommands: View {
    var body: some View {
        VStack(spacing: 16) {
            Card("动作网格", sub: "灰的没做；标「要授权」的到对方屏幕上要确认。") {
                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible()), GridItem(.flexible())], spacing: 12) {
                    cmd("开/撤守护", lv: .info)
                    cmd("合盖保活", lv: .info)
                    cmd("常亮", lv: .info)
                    cmd("跑完自睡", lv: .mute)
                    cmd("清理", lv: .info)
                    cmd("退出应用 · 要授权", lv: .warn)
                    cmd("重启 · 要授权", lv: .warn)
                    cmd("关机 · 要授权", lv: .warn)
                    cmd("定时唤醒 · 未做", lv: .mute)
                }
            }
            Card("执行队列") {
                Tbl(cols: ["指令", "状态", "结果"],
                    weights: [1.2, 0.9, 2], rows: [
                        [CellV(t: "开合盖保活", strong: true), CellV(t: "成功", lv: .ok), CellV(t: "已回读 pmset（240 分钟）", mono: true, dim: true)],
                        [CellV(t: "清理缓存", strong: true), CellV(t: "排队", lv: .info), CellV(t: "等它回到空闲", mono: true, dim: true)],
                    ])
            }
        }
    }

    private func cmd(_ t: String, lv: Lv) -> some View {
        HStack(spacing: 8) {
            Dot(lv: lv, size: 7)
            Text(t).font(Brand.F.label).foregroundColor(lv == .mute ? Brand.C.muted : Brand.C.ink)
            Spacer()
        }
        .padding(14)
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
        .contentShape(Rectangle())
        .onTapGesture {}
    }
}

// KD-7 告警 / KD-8 审计 / KD-9 权限
struct KDAlerts: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "这台设备的告警", sub: "规则可停用；触发有通知记录。")
            Card("规则") {
                Tbl(cols: ["规则", "条件", "状态"],
                    weights: [1, 1.8, 0.7], rows: [
                        [CellV(t: "离线", strong: true), CellV(t: "心跳断 5 分钟", dim: true), CellV(t: "启用", lv: .ok)],
                        [CellV(t: "磁盘剩余", strong: true), CellV(t: "< 15%", dim: true), CellV(t: "启用", lv: .ok)],
                        [CellV(t: "会话异常拒绝", strong: true), CellV(t: "连续 3 次被拒", dim: true), CellV(t: "启用", lv: .ok)],
                    ])
            }
        }
    }
}

struct KDAudit: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "这台设备的审计", sub: "谁连的、做了什么、结果。可导出，不可编辑。")
            Card("时间线 · Mac mini") {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(0..<3, id: \.self) { i in
                        let a = Fix.audit[i]
                        HStack(alignment: .top, spacing: 10) {
                            Dot(lv: a.2).padding(.top, 5)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(a.0).font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                                Text(a.1).font(Brand.F.note).foregroundColor(Brand.C.ink)
                            }
                            Spacer()
                        }
                    }
                }
            }
        }
    }
}

struct KDPermissions: View {
    var body: some View {
        VStack(spacing: 16) {
            PageHead(title: "这台设备的权限", sub: "能力开关 + 系统权限状态 + 撤销配对。")
            Card("能力开关") {
                KV(k: "屏幕", v: "已授权", lv: .ok)
                KV(k: "文件", v: "已授权", lv: .ok)
                KV(k: "终端", v: "已授权", lv: .ok)
                KV(k: "摄像头", v: "未授权", lv: .warn)
                KV(k: "指令", v: "已授权（危险项仍逐条确认）", lv: .ok)
            }
            Card("系统权限（在那台机器上）") {
                KV(k: "屏幕录制", v: "已放行", lv: .ok)
                KV(k: "完全磁盘访问", v: "未放行 · 文件能力受限", lv: .warn)
            }
            Card("危险区") {
                HStack {
                    Btn(text: "撤销配对（二次确认）", danger: true, action: {})
                    Spacer()
                }
            }
        }
    }
}
