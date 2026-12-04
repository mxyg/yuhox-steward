import SwiftUI

// 设置（L 七页）：通用 / 权限 / 通知 / 外观与悬浮球 / 远程被控 / 数据与隐私 / 关于。

struct SettingsView: View {
    let tab: Int

    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "通用", sub: "全局开关。")
                Card("启动") {
                    ToggleRow(title: "开机自启", note: "LaunchAgent，装在用户域，可还原", on: true)
                    ToggleRow(title: "菜单栏图标", note: "关了之后悬浮球还在，二者独立", on: true)
                }
                Card("更新") {
                    ToggleRow(title: "检查更新", note: "每周一次，只查不装", on: true)
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "权限", sub: "集中授权中心。每项写清「为什么需要、不给会怎样」。")
                Card("系统权限") {
                    perm("屏幕录制", why: "窗口、桌面、远程屏幕预览", loss: "相关页显示遮罩与说明", granted: true)
                    perm("辅助功能", why: "窗口管理、菜单栏图标整理", loss: "桌面组相关功能停用", granted: true)
                    perm("完全磁盘访问", why: "大文件、残留、重复文件扫描", loss: "只扫标准路径", granted: false)
                    perm("本地网络", why: "局域网设备发现与配对", loss: "远程模块不可用", granted: true)
                    perm("通知", why: "告警送达", loss: "只看菜单栏角标", granted: true)
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "通知", sub: "告警渠道、免打扰时段。")
                Card("渠道") {
                    ToggleRow(title: "系统通知", note: "告警与重大动作结果", on: true)
                    ToggleRow(title: "菜单栏角标", note: "有待处理时显示数字", on: true)
                }
                Card("免打扰", sub: "时段内只记台账，不弹窗。") {
                    KV(k: "时段", v: "22:00 – 08:00")
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "外观与悬浮球", sub: "旧 G 组并入这里：它本来就是配置项，不占一级入口。")
                Card("悬浮球") {
                    ToggleRow(title: "启用悬浮球", note: "桌面常驻 · 显示当前忙闲", on: true)
                    ToggleRow(title: "点开看「谁在烧」", note: "三名进程榜 + 守护状态", on: false)
                }
                Card("深浅色") {
                    KV(k: "当前", v: "只支持浅色", lv: .mute)
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "远程被控", sub: "这台机器允许别人怎么连进来。默认全部关闭。")
                Card("被控") {
                    ToggleRow(title: "允许被控", note: "关：只可主动连出；开：显示配对码入口", on: false)
                    ToggleRow(title: "允许屏幕能力", note: "对方可看这台机器的屏幕（全程横幅）", on: false)
                    ToggleRow(title: "允许文件能力", note: "对方可传文件（队列全程可见）", on: false)
                    ToggleRow(title: "允许终端能力", note: "单独授权，默认关", on: false)
                }
                Card("端口与中继", sub: "中继只留位置，这一版不落地。") {
                    KV(k: "本地端口", v: "7788（仅本机回环）", lv: .ok)
                    KV(k: "跨网中继", v: "未启用 · 预留", lv: .mute)
                    KV(k: "已配对设备", v: "2 台（见 远程 · 设备）")
                }
            }
        case 5: VStack(spacing: 16) {
                PageHead(title: "数据与隐私", sub: "数据在哪、留多久、怎么导出。")
                Card("本地数据") {
                    KV(k: "位置", v: "~/Library/Application Support/Steward/")
                    KV(k: "保留", v: "动作台账 90 天 · 体检历史 30 次")
                    KV(k: "上传", v: "无任何网络上传", lv: .ok)
                }
                Card("导出与清空") {
                    HStack(spacing: 10) {
                        Btn(text: "导出 CSV", action: {})
                        Btn(text: "清空历史（二次确认）", danger: true, action: {})
                    }
                }
            }
        case 6: VStack(spacing: 16) {
                PageHead(title: "关于", sub: "版本、许可、支持。")
                Card("关于") {
                    KV(k: "产品", v: Brand.productName)
                    KV(k: "版本", v: "0.1.0 · build 20261126（设计壳）")
                    KV(k: "许可", v: "客户授权 · 不联网激活")
                    KV(k: "支持", v: "support@yuhox.example")
                }
            }
        default: EmptyView()
        }
    }

    private func perm(_ name: String, why: String, loss: String, granted: Bool) -> some View {
        VStack(spacing: 0) {
            HStack(alignment: .top, spacing: 12) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(name).font(Brand.F.label).fontWeight(.semibold).foregroundColor(Brand.C.ink)
                    Text("为什么：\(why)").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    Text("不给会怎样：\(loss)").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                }
                Spacer()
                Chip(granted ? "已放行" : "未放行", lv: granted ? .ok : .warn)
                Btn(text: granted ? "查看" : "去授权", action: {})
            }
            .padding(.vertical, 8)
            Rectangle().fill(Brand.C.lineSoft.opacity(0.5)).frame(height: 1)
        }
    }
}

struct ToggleRow: View {
    let title: String
    let note: String
    @State var on: Bool

    var body: some View {
        HStack {
            VStack(alignment: .leading, spacing: 3) {
                Text(title).font(Brand.F.label).foregroundColor(Brand.C.ink)
                Text(note).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            }
            Spacer()
            Toggle("", isOn: $on).toggleStyle(.switch).labelsHidden()
        }
        .padding(.vertical, 6)
    }
}
