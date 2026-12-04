import SwiftUI

// 本机十组页面（总览/运行/进程/存储/应用/网络/体检/硬件/桌面/安全）。每页一句副标题说清它回答什么。

struct PageView: View {
    let mod: String
    let tab: Int

    var body: some View {
        switch mod {
        case "overview": OverviewPages(tab: tab)
        case "runtime": RuntimePages(tab: tab)
        case "procs": ProcPages(tab: tab)
        case "storage": StoragePages(tab: tab)
        case "apps": AppPages(tab: tab)
        case "network": NetPages(tab: tab)
        case "checkup": CheckupPages(tab: tab)
        case "hardware": HwPages(tab: tab)
        case "desktop": DeskPages(tab: tab)
        case "security": SecPages(tab: tab)
        case "settings": SettingsView(tab: tab)
        default: EmptyView()
        }
    }
}

private func grid4(_ a: some View, _ b: some View, _ c: some View, _ d: some View) -> some View {
    LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible()),
                        GridItem(.flexible()), GridItem(.flexible())], spacing: 16) {
        a; b; c; d
    }
}

// MARK: - 总览

struct OverviewPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "今日", sub: "这台机器现在怎么样。四格是这一趟实采的读数，下面是今天的走势。")
                grid4(
                    Tile(title: "CPU", value: "18.4", unit: "%", note: "采样 20 秒均值 · 5 分钟走势见下", lv: .ok, frac: 0.18),
                    Tile(title: "内存", value: "21.3", unit: "/ 64 GB", note: "压力低 · 交换 0 B", lv: .ok, frac: 0.33),
                    Tile(title: "磁盘剩余", value: "148.2", unit: "GB", note: "30.0% · 低于 15% 才告警", lv: .ok, frac: 0.30),
                    Tile(title: "网络", value: "3.8", unit: "MB/s ↓", note: "上行 0.6 MB/s · Wi-Fi 已连", lv: .ok)
                )
                Card("今日采样", sub: "CPU 与内存每 10 秒一拍，走到现在 6 小时 12 分。") {
                    Spark(pts: Fix.cpuSeries).frame(height: 120)
                }
                Card("守护状态", sub: "一句话说清现在守住了没有。") {
                    KV(k: "合盖保护", v: "开着 · 还剩 1 小时 46 分", lv: .ok)
                    KV(k: "防自动休眠", v: "开着 · caffeinate 会话", lv: .ok)
                    KV(k: "常驻核心", v: "在跑 · 已 6 天 4 小时", lv: .ok)
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "待处理", sub: "有哪几件事要我做。每条都给「去处理」，点一下就跳到那一页。")
                VStack(spacing: 12) {
                    pendingRow(lv: .alarm, head: "3 个常驻服务的内存 7 天涨了 2.4 倍",
                               note: "PostgresMenuHelper 涨得最快；体检把这条判成「要紧」。",
                               target: "进程 · 全部进程")
                    pendingRow(lv: .warn, head: "ToDesk 的签名「封好之后被动过」",
                               note: "它的监听口 5938 还绑在网卡上，来源那一格是空的。",
                               target: "安全 · 签名")
                    pendingRow(lv: .warn, head: "4 个应用卸载后留了残骸",
                               note: "共 612 MB，多数在应用支持目录；逐个确认后可移入废纸篓。",
                               target: "应用 · 卸载与残留")
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "最近动作", sub: "这软件动过什么。每一笔都能还原，台账是同一份。")
                Card("动作台账 · 最近 20 条", trail: "查看全部 → 运行 · 动作台账") {
                    Tbl(cols: ["时间", "动作", "对象", "结果", "还原"],
                        weights: [1, 1, 1.4, 0.8, 0.8], rows: Fix.ledger)
                }
            }
        default: EmptyView()
        }
    }

    private func pendingRow(lv: Lv, head: String, note: String, target: String) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Dot(lv: lv).padding(.top, 5)
            VStack(alignment: .leading, spacing: 4) {
                Text(head).font(Brand.F.label).fontWeight(.semibold).foregroundColor(Brand.C.ink)
                Text(note).font(Brand.F.note).foregroundColor(Brand.C.muted)
                    .lineSpacing(Brand.L.note).fixedSize(horizontal: false, vertical: true)
            }
            Spacer()
            Btn(text: "去处理", action: {})
        }
        .padding(16)
        .background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

// MARK: - 运行

struct RuntimePages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "状态台面", sub: "现在守住了没有。四格 + 谁在烧 Top5。")
                grid4(
                    Tile(title: "合盖保护", value: "开", note: "还剩 1 小时 46 分", lv: .ok),
                    Tile(title: "防自动休眠", value: "开", note: "caffeinate 持有断言", lv: .ok),
                    Tile(title: "常驻核心", value: "在跑", note: "6 天 4 小时 · 心跳 12:58", lv: .ok),
                    Tile(title: "负载", value: "18.4", unit: "%", note: "9 分钟均值", lv: .ok, frac: 0.18)
                )
                Card("谁在烧 · Top 5") {
                    Tbl(cols: ["应用", "进程数", "CPU %", "内存", "状态"],
                        weights: [1.4, 0.8, 0.8, 1, 1], rows: Fix.procs)
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "合盖与休眠", sub: "合盖之后还跑不跑。实测状态在这里，不在设置里猜。")
                Card("实测状态", sub: "上面的判定走 pmset 实读，不是配置项抄写。") {
                    KV(k: "当前判定", v: "合盖保活开启 · 4 小时档", lv: .ok)
                    KV(k: "断电自动休眠", v: "已改写 240 分钟", lv: .ok)
                    KV(k: "回到原值", v: "150 分钟（还原记录在台账）", lv: .info)
                    KV(k: "三重守卫", v: "pmset 改写 + caffeinate 断言 + 核心看门", lv: .ok)
                }
                Card("时长档", sub: "换了档就立刻回读 pmset，结果贴在下面。") {
                    HStack(spacing: 10) {
                        Chip("15 分钟", outline: true)
                        Chip("1 小时", outline: true)
                        Chip("4 小时 · 当前", lv: .info)
                        Chip("不自动休眠", outline: true)
                    }
                    Text("开启这一档需要一次管理员授权；授权在 设置 · 权限。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .padding(.top, 6)
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "常驻核心", sub: "有没有人在守着。LaunchAgent 装载状态与最近心跳。")
                Card("装载状态") {
                    KV(k: "LaunchAgent", v: "已装载（com.yuhox.steward.core）", lv: .ok)
                    KV(k: "版本", v: "0.1.0 · build 20261126")
                    KV(k: "最近心跳", v: "12:58:51", lv: .ok)
                    KV(k: "CPU / 内存", v: "0.3% · 18 MB", lv: .ok)
                }
                Card("日志 · 尾 20 行", trail: "复制") {
                    LogLines(lines: [
                        "12:58:51 core  status 采样完成（0.41 s）",
                        "12:57:41 core  合盖保活心跳 ok",
                        "12:52:03 core  动作台账追加 1 条",
                        "12:31:07 core  体检跑完 · 7 条判据 · 1 要紧",
                    ])
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "动作台账", sub: "改过哪些系统项。只读展示，还原只在未还原的行上可用。")
                Card("台账", trail: "导出 CSV") {
                    Tbl(cols: ["时间", "动作", "对象", "结果", "还原"],
                        weights: [1, 1, 1.4, 0.8, 0.8], rows: Fix.ledger)
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "计划任务", sub: "能不能定时。")
                NoPage(what: "跑完自睡 / 定时唤醒", when: "P2 批次")
            }
        default: EmptyView()
        }
    }
}

struct LogLines: View {
    let lines: [String]
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(lines, id: \.self) { l in
                Text(l).font(Brand.F.monoMicro).foregroundColor(Brand.C.ink2)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Brand.C.sunken)
        .cornerRadius(Brand.M.radiusButton)
    }
}

// MARK: - 进程

struct ProcPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "活跃应用", sub: "谁在吃资源。可多选后批量退出，两档并排不合并。")
                Card("应用表", trail: "优雅退出｜强制退出") {
                    Tbl(cols: ["应用", "进程数", "CPU %", "内存", "状态"],
                        weights: [1.4, 0.8, 0.8, 1, 1.1], rows: Fix.procs)
                }
                Text("「优雅退出」先发 AppleEvent 等它收尾，5 秒不走才换强制退出；两颗按钮永远并排，不藏。")
                    .font(Brand.F.note).foregroundColor(Brand.C.muted)
                    .lineSpacing(Brand.L.note)
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "全部进程", sub: "进程树长什么样。按 ppid 缩进，搜索与排序都在。")
                Card("进程树") {
                    Tbl(cols: ["进程", "父进程", "CPU %", "内存", "域"],
                        weights: [1.4, 1, 0.8, 1, 0.8], rows: Fix.allProcs)
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "启动项", sub: "开机谁自己起来。用户域可停用，系统域只读。")
                Card("用户 LaunchAgents / 登录项") {
                    Tbl(cols: ["名称", "域", "是否在跑", "来源", "操作"],
                        weights: [1.4, 0.8, 0.8, 1.2, 0.7], rows: [
                            [CellV(t: "com.yuhox.steward.core", mono: true, strong: true), CellV(t: "用户", dim: true), CellV(t: "在跑", lv: .ok), CellV(t: "本管家", dim: true), CellV(t: "—", dim: true)],
                            [CellV(t: "com.postgres.helper", mono: true, strong: true), CellV(t: "用户", dim: true), CellV(t: "在跑", lv: .warn), CellV(t: "已登记", dim: true), CellV(t: "停用", lv: .info)],
                            [CellV(t: "com.todesk.launch", mono: true, strong: true), CellV(t: "用户", dim: true), CellV(t: "在跑", lv: .alarm), CellV(t: "未登记", lv: .alarm), CellV(t: "停用", lv: .info)],
                            [CellV(t: "com.apple.siriactionsd", mono: true, strong: true), CellV(t: "系统", dim: true), CellV(t: "在跑", lv: .ok), CellV(t: "系统域", lv: .mute), CellV(t: "只读", dim: true)],
                        ])
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "后台常驻", sub: "谁在偷偷常驻。常驻项全摊开，签名与内存走势一并给。")
                Card("常驻项 · 57 条", trail: "按来源分组") {
                    Tbl(cols: ["名称", "来源", "在跑", "签名", "内存"],
                        weights: [1.4, 1, 0.7, 1.1, 0.8], rows: [
                            [CellV(t: "PostgresMenuHelper", mono: true, strong: true), CellV(t: "已登记", dim: true), CellV(t: "是", mono: true), CellV(t: "已公证", lv: .ok), CellV(t: "1.02 GB ↑2.4×", mono: true, lv: .warn)],
                            [CellV(t: "ToDesk", mono: true, strong: true), CellV(t: "已登记", dim: true), CellV(t: "是", mono: true), CellV(t: "被改", lv: .alarm), CellV(t: "220 MB", mono: true)],
                            [CellV(t: "（未登记 3 条）", strong: true), CellV(t: "说不出来源", lv: .warn), CellV(t: "是", mono: true), CellV(t: "空", lv: .warn), CellV(t: "84 MB", mono: true)],
                        ])
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "残留与孤儿", sub: "有没有该收的。只报告；已登记的才给「回收」。")
                Card("候选 · 2 条") {
                    Tbl(cols: ["对象", "位置", "大小", "状态", "操作"],
                        weights: [1.2, 1.6, 0.8, 0.9, 0.7], rows: [
                            [CellV(t: "孤儿进程 ×2", strong: true), CellV(t: "ppid=1 · 非守护", mono: true, dim: true), CellV(t: "18 MB", mono: true), CellV(t: "已登记", lv: .ok), CellV(t: "回收", lv: .alarm)],
                            [CellV(t: "孤立 LaunchAgent", strong: true), CellV(t: "~/Library/LaunchAgents", mono: true, dim: true), CellV(t: "4 KB", mono: true), CellV(t: "未登记", lv: .warn), CellV(t: "只报", dim: true)],
                        ])
                }
                Text("回收需要二次确认；未登记的条目只报告，等你把它登记进台账才解锁。")
                    .font(Brand.F.note).foregroundColor(Brand.C.muted)
            }
        default: EmptyView()
        }
    }
}

// MARK: - 存储

struct StoragePages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "空间地图", sub: "空间被谁吃了。扫描 62.8 秒，带进度与取消。")
                Card("分区占比") {
                    HStack(spacing: 2) {
                        seg(f: 0.38, c: Brand.C.gan, t: "系统与库 38%")
                        seg(f: 0.24, c: Brand.C.xi, t: "开发 24%")
                        seg(f: 0.18, c: Brand.C.ok, t: "媒体 18%")
                        seg(f: 0.12, c: Brand.C.ink2, t: "文档 12%")
                        seg(f: 0.08, c: Brand.C.faint, t: "其他 8%")
                    }
                    .frame(height: 22)
                    .cornerRadius(6)
                }
                Card("分类表") {
                    Tbl(cols: ["分类", "大小", "可回收", "为什么"],
                        weights: [1.2, 0.8, 0.8, 1.6], rows: [
                            [CellV(t: "开发垃圾", strong: true), CellV(t: "63.8 GB", mono: true), CellV(t: "31.2 GB", mono: true, lv: .ok), CellV(t: "DerivedData 等可再生", dim: true)],
                            [CellV(t: "缓存与日志", strong: true), CellV(t: "28.2 GB", mono: true), CellV(t: "24.1 GB", mono: true, lv: .ok), CellV(t: "系统缓存目录标准路径", dim: true)],
                            [CellV(t: "媒体", strong: true), CellV(t: "120.4 GB", mono: true), CellV(t: "—", dim: true), CellV(t: "你的内容，管家不碰", dim: true)],
                        ])
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "大文件", sub: "哪些文件最占。")
                Card("Top 文件") {
                    Tbl(cols: ["大小", "路径", "修改", "所属"],
                        weights: [0.8, 2.2, 0.7, 0.9], rows: Fix.bigFiles)
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "重复文件", sub: "有没有重复的。按尺寸分组，逐组展开再勾选。")
                Card("候选组 · 3 组") {
                    Tbl(cols: ["组", "文件数", "合计", "示例"],
                        weights: [0.9, 0.7, 0.8, 2], rows: [
                            [CellV(t: "组 1 · 视频", strong: true), CellV(t: "2", mono: true), CellV(t: "3.1 GB", mono: true), CellV(t: "~/Movies/片头.mov 与备份", mono: true, dim: true)],
                            [CellV(t: "组 2 · 安装包", strong: true), CellV(t: "3", mono: true), CellV(t: "5.4 GB", mono: true), CellV(t: "同名 dmg ×3", mono: true, dim: true)],
                        ])
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "缓存与日志", sub: "哪些能清。勾选后合计实时更新。")
                Card("清单") {
                    Tbl(cols: ["类别", "大小", "处置", "说明"],
                        weights: [1.1, 0.8, 0.7, 1.8], rows: Fix.caches)
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "开发垃圾", sub: "开发机专属。能动的给按钮，只报的分色说清。")
                Card("清单") {
                    Tbl(cols: ["类别", "大小", "处置", "说明"],
                        weights: [1.1, 0.8, 0.7, 1.8], rows: Fix.devJunk)
                }
            }
        case 5: VStack(spacing: 16) {
                PageHead(title: "快照", sub: "本地快照占多少。只列不删，删是 Time Machine 的事。")
                Card("tmutil 快照") {
                    Tbl(cols: ["时间", "占用", "保留方"],
                        weights: [1.4, 0.8, 1], rows: [
                            [CellV(t: "2026-11-26 04:11", mono: true, strong: true), CellV(t: "4.2 GB", mono: true), CellV(t: "Time Machine", dim: true)],
                            [CellV(t: "2026-11-25 04:11", mono: true, strong: true), CellV(t: "5.1 GB", mono: true), CellV(t: "Time Machine", dim: true)],
                        ])
                }
            }
        case 6: VStack(spacing: 16) {
                PageHead(title: "废纸篓", sub: "废纸篓多大。")
                Card("占用") {
                    KV(k: "当前占用", v: "12.6 GB")
                    KV(k: "最近移入", v: "11-26 09:15 · 清理动作 3.1 GB")
                }
            }
        default: EmptyView()
        }
    }

    private func seg(f: CGFloat, c: Color, t: String) -> some View {
        Rectangle().fill(c).frame(width: nil)
            .overlay(Text(t).font(.system(size: 9)).foregroundColor(.white).lineLimit(1))
            .frame(minWidth: f * 400, maxWidth: .infinity)
    }
}

// MARK: - 应用

struct AppPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "已装应用", sub: "装了什么。搜索与排序都在，签名列不放假话。")
                Card("应用 · 148 款") {
                    Tbl(cols: ["名称", "版本", "大小", "最近使用", "签名"],
                        weights: [1.4, 0.8, 0.8, 1, 1.1], rows: Fix.apps)
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "卸载与残留", sub: "卸干净没有。左边选应用，右边按 bundle id 反推残留位置。")
                Card("残留 · 4 个应用") {
                    Tbl(cols: ["应用", "残留位置", "大小", "操作"],
                        weights: [1.1, 2, 0.8, 0.7], rows: [
                            [CellV(t: "NodeBox（旧）", strong: true), CellV(t: "~/Library/Application Support/NodeBox", mono: true, dim: true), CellV(t: "210 MB", mono: true), CellV(t: "移入废纸篓", lv: .alarm)],
                            [CellV(t: "Draft3", strong: true), CellV(t: "~/Library/Preferences/com.draft3.*", mono: true, dim: true), CellV(t: "18 MB", mono: true), CellV(t: "移入废纸篓", lv: .alarm)],
                        ])
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "多版本", sub: "有没有重复版本。")
                NoPage(what: "多版本识别", when: "P2 批次")
            }
        default: EmptyView()
        }
    }
}

// MARK: - 网络

struct NetPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "实时流量", sub: "现在跑多快。")
                grid4(
                    Tile(title: "下行", value: "3.8", unit: "MB/s", note: "en0 · Wi-Fi", lv: .ok),
                    Tile(title: "上行", value: "0.6", unit: "MB/s", note: "en0", lv: .ok),
                    Tile(title: "本次会话累计 ↓", value: "2.4", unit: "GB", note: "自 09:15 起", lv: .info),
                    Tile(title: "本次会话累计 ↑", value: "0.4", unit: "GB", note: "自 09:15 起", lv: .info)
                )
                Card("实时曲线", sub: "上：下行；下：上行。") {
                    VStack(spacing: 8) {
                        Spark(pts: Fix.netDown, color: Brand.C.gan).frame(height: 60)
                        Spark(pts: Fix.netUp, color: Brand.C.xi).frame(height: 40)
                    }
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "连接表", sub: "谁连到哪。默认只列已建立与 UDP，全量要你点开。")
                Card("连接 · 91 条", trail: "显示全量") {
                    Tbl(cols: ["进程", "远端", "状态", "协议"],
                        weights: [1.2, 1.8, 1.1, 0.6], rows: Fix.conns)
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "端口", sub: "哪个口被占。绑网卡与仅本机分色；冲突高亮。")
                Card("监听口 · 绑网卡 30 + 仅本机 25") {
                    Tbl(cols: ["端口", "进程", "绑定", "暴露", "来源"],
                        weights: [0.7, 1.3, 1, 0.8, 1], rows: Fix.ports)
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "DNS 与 hosts", sub: "有没有被劫持。出厂 3 条之外应为空。")
                Card("hosts 文件") {
                    KV(k: "/etc/hosts", v: "出厂 3 条，无改动", lv: .ok)
                    KV(k: "系统 DNS", v: "192.168.1.1（路由器下发）", lv: .ok)
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "代理与 VPN", sub: "代理配得对不对。")
                Card("当前配置") {
                    KV(k: "系统代理", v: "未开启", lv: .ok)
                    KV(k: "PAC", v: "无")
                    KV(k: "活动 VPN", v: "无", lv: .info)
                }
            }
        default: EmptyView()
        }
    }
}

// MARK: - 体检

struct CheckupPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "结论", sub: "为什么卡。要紧的排前，每条都带实测、阈值与出处。")
                VStack(spacing: 12) {
                    ForEach(0..<Fix.checkup.count, id: \.self) { i in
                        let c = Fix.checkup[i]
                        HStack(alignment: .top, spacing: 10) {
                            Dot(lv: c.3).padding(.top, 5)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(c.0).font(Brand.F.label).fontWeight(.semibold).foregroundColor(Brand.C.ink)
                                Text(c.1).font(Brand.F.note).foregroundColor(Brand.C.muted)
                                Text(c.2).font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                            }
                            Spacer()
                            Chip(c.3.word, lv: c.3)
                        }
                        .padding(16).background(Brand.C.card)
                        .cornerRadius(Brand.M.radiusCard)
                        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
                    }
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "判据明细", sub: "每条怎么算的。")
                Card("7 条判据 · 全次体检 4.2 s") {
                    Tbl(cols: ["判据", "实测", "阈值", "结论", "用时"],
                        weights: [1.3, 1.3, 1.3, 0.7, 0.7], rows: Fix.checkup.map {
                            [CellV(t: $0.0, strong: true), CellV(t: $0.1, mono: true), CellV(t: $0.2, mono: true, dim: true),
                             CellV(t: $0.3.word, lv: $0.3), CellV(t: "0.6 s", mono: true)]
                        })
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "历史", sub: "以前查过什么。")
                Card("历次体检") {
                    Tbl(cols: ["时间", "结论数", "要紧", "结果"],
                        weights: [1.3, 0.8, 0.8, 1.4], rows: [
                            [CellV(t: "今天 12:31", mono: true, strong: true), CellV(t: "7", mono: true), CellV(t: "1", mono: true, lv: .alarm), CellV(t: "内存走势异常", dim: true)],
                            [CellV(t: "11-25 12:31", mono: true, strong: true), CellV(t: "7", mono: true), CellV(t: "0", mono: true, lv: .ok), CellV(t: "全部正常", dim: true)],
                            [CellV(t: "11-24 12:31", mono: true, strong: true), CellV(t: "7", mono: true), CellV(t: "2", mono: true, lv: .warn), CellV(t: "磁盘 12.4% · 端口 2 条", dim: true)],
                        ])
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "修复引导", sub: "能一键修吗。逐条给「去哪儿改」的入口，没有一键改系统项。")
                Card("去哪儿改") {
                    Tbl(cols: ["问题", "去哪儿", "说明"],
                        weights: [1.4, 1, 1.8], rows: [
                            [CellV(t: "服务内存涨", strong: true), CellV(t: "进程 · 后台常驻", lv: .info), CellV(t: "停用或升级该服务", dim: true)],
                            [CellV(t: "端口说不出来源", strong: true), CellV(t: "安全 · 启动项来源", lv: .info), CellV(t: "先活读 120 s 找到来源再处置", dim: true)],
                        ])
                }
            }
        default: EmptyView()
        }
    }
}

// MARK: - 硬件

struct HwPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "系统信息", sub: "这台机器是什么。118 条事实按组折叠。")
                Card("主要事实", trail: "复制全部") {
                    KV(k: "芯片", v: "Apple M4 Max（16 核）")
                    KV(k: "内存", v: "64 GB LPDDR5")
                    KV(k: "序列号", v: "C02×××（已尾号脱敏）")
                    KV(k: "系统", v: "macOS 15.2（Build 24C101）")
                    KV(k: "主板型号", v: "Mac16,5")
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "电池", sub: "电池还行吗。")
                Card("健康") {
                    Tbl(cols: ["项", "读数", "说明"], weights: [0.9, 0.8, 1.8], rows: Fix.battery)
                }
                Card("近 24 小时电量") { Spark(pts: [88, 84, 79, 72, 66, 60, 55, 50, 46, 41, 80, 78, 76, 74, 72]).frame(height: 90) }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "存储健康", sub: "盘快坏了吗。")
                Card("SMART") {
                    KV(k: "SMART 状态", v: "Verified", lv: .ok)
                    KV(k: "剩余寿命", v: "98%", lv: .ok)
                    KV(k: "温度", v: "38 ℃", lv: .ok)
                    KV(k: "累计写入", v: "12.4 TB")
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "显示器", sub: "几块屏、怎么排。")
                Card("排列") {
                    HStack(spacing: 16) {
                        screenBox(label: "屏 1 · 内置 3456×2234", primary: true)
                        screenBox(label: "屏 2 · 外接 2560×1440", primary: false)
                    }
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "外设", sub: "接了什么。")
                Card("清单") {
                    KV(k: "摄像头", v: "FaceTime HD（内置）")
                    KV(k: "麦克风", v: "3 个（内置）")
                    KV(k: "打印机", v: "HP LaserJet（网络）")
                    KV(k: "USB", v: "扩展坞 ×1 · 移动硬盘 ×1")
                }
            }
        case 5: VStack(spacing: 16) {
                PageHead(title: "唤醒诊断", sub: "为什么没睡着。")
                Card("pmset -g log 摘要") {
                    KV(k: "近 24 h 唤醒", v: "6 次", lv: .info)
                    KV(k: "唤醒源 Top1", v: "EC.LidOpen（开盖）×3")
                    KV(k: "唤醒源 Top2", v: "EN0（网络）×2")
                }
            }
        case 6: VStack(spacing: 16) {
                PageHead(title: "耗电排行", sub: "谁在耗电。需授权 powermetrics，授权前零数据。")
                Card("授权前") {
                    VStack(alignment: .leading, spacing: 10) {
                        Chip("需授权 · powermetrics", lv: .warn)
                        Text("不给授权这页就没有数据，管家不会拿「约等于」的数糊弄。去 设置 · 权限 授权。")
                            .font(Brand.F.note).foregroundColor(Brand.C.muted)
                            .lineSpacing(Brand.L.note).fixedSize(horizontal: false, vertical: true)
                        Btn(text: "去授权", action: {})
                    }
                }
            }
        default: EmptyView()
        }
    }

    private func screenBox(label: String, primary: Bool) -> some View {
        VStack(spacing: 8) {
            RoundedRectangle(cornerRadius: 8)
                .fill(Brand.C.sunken)
                .frame(width: primary ? 180 : 140, height: primary ? 110 : 84)
                .overlay(RoundedRectangle(cornerRadius: 8)
                    .stroke(primary ? Brand.C.xi : Brand.C.line, lineWidth: primary ? 2 : 1))
                .overlay(Text(primary ? "1" : "2").font(Brand.F.display).foregroundColor(Brand.C.ink2))
            Text(label).font(Brand.F.caption).foregroundColor(Brand.C.muted)
            if primary { Chip("主屏", lv: .info) }
        }
        .padding(12).background(Brand.C.card)
        .cornerRadius(Brand.M.radiusCard)
        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
    }
}

// MARK: - 桌面

struct DeskPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "窗口", sub: "屏幕上有哪些窗。标题脱敏，屏外与透明窗单列。")
                Card("窗口 · 12 个", trail: "跳到所属进程") {
                    Tbl(cols: ["应用", "标题", "矩形", "状态"],
                        weights: [1, 1.6, 1.3, 0.8], rows: Fix.windows)
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "显示器排列", sub: "屏怎么摆。")
                Card("示意图") {
                    HStack(spacing: 16) {
                        VStack { RoundedRectangle(cornerRadius: 8).fill(Brand.C.sunken)
                                .overlay(Text("屏 1").font(Brand.F.h4).foregroundColor(Brand.C.ink2))
                                .frame(width: 200, height: 120)
                            Text("0,0 · 3456×2234").font(Brand.F.monoMicro).foregroundColor(Brand.C.muted) }
                        VStack { RoundedRectangle(cornerRadius: 8).fill(Brand.C.vent)
                                .overlay(Text("屏 2").font(Brand.F.h4).foregroundColor(Brand.C.muted))
                                .frame(width: 160, height: 96)
                            Text("3456,-140 · 2560×1440").font(Brand.F.monoMicro).foregroundColor(Brand.C.muted) }
                    }
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "菜单栏", sub: "菜单栏挤不挤。第三方可隐藏，苹果自带不动。")
                Card("图标 · 14 个") {
                    Tbl(cols: ["图标", "归属", "可否隐藏", "说明"],
                        weights: [1.2, 0.9, 0.9, 1.4], rows: Fix.menubar)
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "剪贴板", sub: "剪贴板历史。")
                NoPage(what: "剪贴板历史", when: "P3 批次")
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "快捷键", sub: "有没有冲突。")
                NoPage(what: "全局快捷键冲突检测", when: "P3 批次")
            }
        default: EmptyView()
        }
    }
}

// MARK: - 安全

struct SecPages: View {
    let tab: Int
    var body: some View {
        switch tab {
        case 0: VStack(spacing: 16) {
                PageHead(title: "总览", sub: "有没有不对劲。15 格，每格一句人话。")
                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible()), GridItem(.flexible())], spacing: 12) {
                    ForEach(0..<Fix.securityCells.count, id: \.self) { i in
                        let c = Fix.securityCells[i]
                        VStack(alignment: .leading, spacing: 6) {
                            HStack { Dot(lv: c.1, size: 8); Spacer(); Chip(c.2, lv: c.1) }
                            Text(c.0).font(Brand.F.label).foregroundColor(Brand.C.ink)
                        }
                        .padding(14)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Brand.C.card)
                        .cornerRadius(Brand.M.radiusCard)
                        .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusCard)
                            .stroke(Brand.C.lineSoft, lineWidth: Brand.M.cardBorder))
                    }
                }
            }
        case 1: VStack(spacing: 16) {
                PageHead(title: "系统防线", sub: "五道门关没关。全部只读。")
                Card("五道门") {
                    KV(k: "SIP", v: "开启", lv: .ok)
                    KV(k: "FileVault", v: "开启", lv: .ok)
                    KV(k: "Gatekeeper", v: "App Store 与已公证开发者", lv: .ok)
                    KV(k: "防火墙", v: "开启", lv: .ok)
                    KV(k: "绑网卡监听口", v: "30 个 · 2 个说不出来源", lv: .warn)
                    Btn(text: "打开系统设置", action: {})
                }
            }
        case 2: VStack(spacing: 16) {
                PageHead(title: "启动项来源", sub: "谁放进来的。BTSS 账：登记数、放行数、说不出来源的条目。")
                Card("活读（120 s 预算）") {
                    KV(k: "已登记", v: "54 条", lv: .ok)
                    KV(k: "放行", v: "48 条", lv: .ok)
                    KV(k: "说不出来源", v: "3 条", lv: .warn)
                    Btn(text: "重新活读", action: {})
                }
            }
        case 3: VStack(spacing: 16) {
                PageHead(title: "签名", sub: "有没有被动过。12 家一次 assess。")
                Card("assess 结果") {
                    Tbl(cols: ["厂商", "判定", "说明"],
                        weights: [1, 1.1, 1.8], rows: [
                            [CellV(t: "腾讯（微信）", strong: true), CellV(t: "已签名已公证", lv: .ok), CellV(t: "上次检查 12:31", dim: true)],
                            [CellV(t: "ToDesk", strong: true), CellV(t: "封好后被改", lv: .alarm), CellV(t: "信封完好、内容对不上", dim: true)],
                            [CellV(t: "（旧）Draft3", strong: true), CellV(t: "盘上已不在", lv: .mute), CellV(t: "登记残留，见 应用", dim: true)],
                        ])
                }
            }
        case 4: VStack(spacing: 16) {
                PageHead(title: "hosts 与浏览器", sub: "主页被改了吗。")
                Card("hosts") { KV(k: "/etc/hosts", v: "出厂 3 条，无改动", lv: .ok) }
                Card("五家浏览器主页 / 搜索") {
                    KV(k: "Safari / Chrome / Edge / Firefox / Arc", v: "均未被改", lv: .ok)
                }
            }
        case 5: VStack(spacing: 16) {
                PageHead(title: "查杀说明", sub: "为什么没有杀毒。")
                Card("明确的边界") {
                    Text("管家不做病毒查杀——做了就必须常驻扫描、全盘吃 IO，和「别打扰」的定位相反。替代动作是把常驻项与签名摊开给你看：不对劲的东西自己会露出来。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .lineSpacing(Brand.L.note).fixedSize(horizontal: false, vertical: true)
                }
            }
        default: EmptyView()
        }
    }
}
