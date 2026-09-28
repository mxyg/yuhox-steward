import AppKit
import SwiftUI

// B 组「进程与启动项」与 C 组「空间与垃圾」那两页，外加 D/E 共用的三条读数件。
//
// 这一层依旧一个字不判：能不能动手（critical / writable / reclaim）全由核心带回来，
// 按下去成没成由核心的回读那句 line 说。视图只负责三件事：把行铺全、
// 把核心判过"不许动"的那几颗真的置灰（不是藏起来 —— 藏起来人就不知道它存在），
// 以及把读不到的那一格印成"读不到"而不是留空（原因写在名字下面那一行，一格一句）。
//
// 数字进屏幕一律走 `Text(verbatim:)`：SwiftUI 会把插进 LocalizedStringKey 的整数按本地化
// 加千位分隔号 —— 本机实测 pid 6079 印成「6,079」、端口 5432 印成「5,432」。
// 标识符和编号不是数量，多一个逗号就是另一个数。

/// 字节的人读口径。measured=false 时必须走"读不到"那一条：
/// 0 字节和"没量出来"在屏幕上长得一样，客户就会以为那块没占地方。
/// 这一格只说"读不到"、不带原因：宽度只有 84pt，长句会折成一竖条把整行顶高，
/// 而原因那一行本来就贴在名字下面（同一句话印两遍是我自己的错，不是给客户看的）。
func sizeText(_ bytes: UInt64, measured: Bool) -> String {
    if !measured { return "读不到" }
    let gb = Double(bytes) / Double(1 << 30)
    if gb >= 1 { return String(format: "%.2f GiB", gb) }
    let mb = Double(bytes) / Double(1 << 20)
    if mb >= 1 { return String(format: "%.0f MiB", mb) }
    return String(format: "%.0f KiB", Double(bytes) / Double(1 << 10))
}

/// 一行左标签右内容的读数条：这几页的每条读数都长这样，别处不重抄一遍布局（所以是模块内可见，不是 private）。
func Row(_ label: String, _ value: String, hint: String = "", tone: Color = Brand.C.ink) -> some View {
    HStack(alignment: .top, spacing: 8) {
        Text(label).font(Brand.F.label).foregroundColor(Brand.C.muted)
            .frame(width: 148, alignment: .leading)
        VStack(alignment: .leading, spacing: 2) {
            Text(value).font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(tone)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
            if !hint.isEmpty {
                Text(hint).font(Brand.F.caption).lineSpacing(Brand.L.caption)
                    .foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        Spacer(minLength: 0)
    }
    .padding(.vertical, 3)
}

// 一颗会照实说"为什么按不动"的小按钮。禁用态不隐藏、不省略说明：
// 系统关键进程白名单这件事必须让人看见，否则人会以为软件坏了。
/// B/C/D/E 四页每一颗控件都是一块真 NSView（与球上那颗同源）。
/// 为什么不用 SwiftUI 的 Button：本机实测它在 NSHostingView 里不落成 NSButton（探针数到 0），
/// 那等于"未做页零控件"这条判据一直在假绿 —— 它数到的 0 只是它看得见的 0。
/// id 一律带 ctl- 前缀：探针按前缀数控件、按完整 id 点它，两边都不靠位置。
func Tap(_ id: String, title: String, enabled: Bool = true,
                 primary: Bool = false, run: @escaping () -> Void) -> some View {
    CardTapView(title: title, id: "ctl-" + id,
                style: primary ? .primary : .plain,
                color: Brand.ns(primary ? Brand.C.onXiRaw : Brand.C.ink2Raw),
                font: Brand.NSF.caption, enabled: enabled, action: run)
        .fixedSize()
}

// === B 页：进程与启动项 ===
struct ProcsPage: View {
    @ObservedObject var model: Model
    let onAction: (GroupAction) -> Void
    /// 排序由人定：按 CPU 还是按内存找"谁在烧"是两个问题，默认给 CPU。
    @State private var byMem = false
    @State private var showTree = false

    var body: some View {
        // 两路读各自独立铺开：procs 那一趟塌了不许把启动项那一块一起带走 ——
        // 一次 ps 读不到和 launchctl 读不到是两件事，合成一块就只剩一句"读不到"。
        VStack(alignment: .leading, spacing: Brand.M.gap) {
            switch model.procsRead {
            case .none:
                Card(title: "谁在烧 · 按应用归组") {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("还没取这一页的实采 —— 这一趟要过整张进程表，比守护那几格贵，只在你要看的时候跑。")
                            .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                        Tap("b-scan", title: "现在扫一次", enabled: !model.busy, primary: true) {
                            model.refreshGroups(for: "B")
                        }
                    }
                }
            case .broken(let why):
                Card(title: "谁在烧 · 按应用归组") {
                    Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("b-retry", title: "再试一次") { model.refreshGroups(for: "B") }
                }
            case .value(let r):
                appsCard(r)
                residualCard(r)
                pressureCard(r)
            }
            bootCard(model.bootRead)
        }
    }

    private func appsCard(_ r: ProcsReport) -> some View {
        let apps = r.apps.sorted { byMem ? ($0.rssKB != $1.rssKB ? $0.rssKB > $1.rssKB : $0.count > $1.count)
                                        : ($0.cpuPct != $1.cpuPct ? $0.cpuPct > $1.cpuPct : $0.count > $1.count) }
        return Card(title: "谁在烧 · 按应用归组（同名多 pid 已合并）") {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    Picker("", selection: $byMem) {
                        Text("按 CPU 排").tag(false)
                        Text("按内存排").tag(true)
                    }
                    .pickerStyle(.segmented).labelsHidden().frame(width: 190)
                    Tap("b-tree", title: showTree ? "收起进程树" : "看进程树", enabled: !r.procs.isEmpty) {
                        showTree.toggle()
                    }
                    Tap("b-rescan", title: "重新扫") { model.refreshGroups(for: "B") }
                    Spacer(minLength: 0)
                    Text(r.countLine).font(Brand.F.caption).foregroundColor(Brand.C.faint)
                }
                if apps.isEmpty {
                    Text("这一趟一条应用都没归出来 —— 按读不到处理，不是「这台机器没在跑东西」。")
                        .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                }
                ForEach(apps.prefix(showTree ? 0 : 14)) { a in
                    appRow(a)
                }
                if showTree { treeSection(r) }
                ForEach(r.errors, id: \.self) { e in
                    Text("有读数没取全：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func appRow(_ a: ProcApp) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .top, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(a.name).font(Brand.F.note).foregroundColor(Brand.C.ink)
                    .lineLimit(1)
                if !a.path.isEmpty {
                    Text(a.path).font(Brand.F.micro).foregroundColor(Brand.C.faint).lineLimit(1)
                }
            }
            .frame(width: 220, alignment: .leading)
            Text(String(format: "CPU %.1f%%", a.cpuPct))
                .font(Brand.F.mono).foregroundColor(Brand.C.ink2)
                .frame(width: 78, alignment: .leading)
            Text(sizeText(a.rssKB << 10, measured: true))
                .font(Brand.F.caption).foregroundColor(Brand.C.ink2)
                .frame(width: 70, alignment: .leading)
            Text(verbatim: "\(a.count) 个 pid")
                .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                .frame(width: 62, alignment: .leading)
            Spacer(minLength: 0)
            // 两档并排（老板口径）：只给"优雅退出"等于把人留在等不到的那一头。
            // 按的是核心判出来的那个主进程，不是这组里的第一行 —— 行序是 ps 给的，不是"谁是谁的爹"。
            Tap("b-quit-\(a.primaryPid)", title: "优雅退出",
                enabled: !a.critical && a.primaryPid > 0 && !model.busy) {
                onAction(.quit(pid: a.primaryPid, grace: true))
            }
            Tap("b-kill-\(a.primaryPid)", title: "当场强杀",
                enabled: !a.critical && a.primaryPid > 0 && !model.busy) {
                onAction(.quit(pid: a.primaryPid, grace: false))
            }
            }
            .padding(.vertical, 3)
            .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
            if !a.guardNote.isEmpty {
                // 为什么按不动必须写在脸上：白名单是代码里那张表，不是「这个应用没做」。
                Text(a.guardNote).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if a.primaryPid == 0 && a.guardNote.isEmpty && !a.primaryNote.isEmpty {
                // 另一种"按不动"：不是不许动，是我们没证据说该动哪一个。两件事的话术不许混。
                Text(a.primaryNote).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func treeSection(_ r: ProcsReport) -> some View {
        // 进程树按 ppid 缩进排：父进程不在这份表里的（孤儿）标出来，标不出来就别猜。
        let byPid = Dictionary(uniqueKeysWithValues: r.procs.map { ($0.pid, $0) })
        let rows = r.procs.sorted { $0.pid != $1.pid ? $0.pid < $1.pid : false }
        ForEach(rows.prefix(120)) { p in
            let depth = p.ppid <= 0 || byPid[p.ppid] == nil ? 0 : 1
            HStack(spacing: 6) {
                Text(verbatim: "\(p.pid)").font(Brand.F.caption).foregroundColor(Brand.C.faint)
                    .frame(width: 52, alignment: .trailing)
                Text(depth == 0 && p.ppid != 1 ? "（父不在这份表里）" : "")
                    .font(Brand.F.micro).foregroundColor(Brand.C.warn)
                Text(p.comm).font(Brand.F.caption).foregroundColor(Brand.C.ink).lineLimit(1)
                Text(p.user).font(Brand.F.micro).foregroundColor(Brand.C.muted)
                Spacer(minLength: 0)
            }
        }
    }

    private func residualCard(_ r: ProcsReport) -> some View {
        Card(title: "残留与孤儿") {
            VStack(alignment: .leading, spacing: 6) {
                if r.residual.isEmpty {
                    Text("这一趟没认出残留（回读里既没有我们登记过还活着的、也没有父已消失的那几条）。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(r.residual) { x in
                    HStack(alignment: .top, spacing: 8) {
                        Text(x.name).font(Brand.F.note).foregroundColor(Brand.C.ink).frame(width: 180, alignment: .leading)
                        Text(verbatim: "pid \(x.pid) · \(x.state)").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        Text(x.detail).font(Brand.F.caption).foregroundColor(Brand.C.faint)
                            .lineLimit(2).fixedSize(horizontal: false, vertical: true)
                        Spacer(minLength: 0)
                        // 红线：未登记来源只报告，不自动杀。这颗只对 reclaimable=true 亮着。
                        Tap("b-reclaim-\(x.pid)", title: "回收", enabled: x.reclaimable && !model.busy) {
                            onAction(.quit(pid: x.pid, grace: false))
                        }
                    }
                    .padding(.vertical, 2)
                }
                Text("规矩：只回收我们登记过的进程；没登记过的一律只报不动手（误杀一次比留一个残留贵得多）。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func bootCard(_ read: Read<BootReport>) -> some View {
        switch read {
        case .none:
            Card(title: "启动项与后台常驻") {
                Tap("boot-scan", title: "扫一次启动项", enabled: !model.busy, primary: true) {
                    model.refreshGroups(for: "B")
                }
            }
        case .broken(let why):
            Card(title: "启动项与后台常驻") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
            }
        case .value(let b):
            Card(title: "启动项与后台常驻（\(b.items.count) 条）") {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(b.items) { x in
                        HStack(alignment: .top, spacing: 8) {
                            Text(kindName(x.kind)).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                                .frame(width: 72, alignment: .leading)
                            VStack(alignment: .leading, spacing: 1) {
                                Text(x.label.isEmpty ? x.path : x.label)
                                    .font(Brand.F.note).foregroundColor(Brand.C.ink).lineLimit(1)
                                Text(x.program.isEmpty ? x.path : x.program)
                                    .font(Brand.F.micro).foregroundColor(Brand.C.faint).lineLimit(1)
                                if !x.schedule.isEmpty || !x.note.isEmpty || !x.lastStatus.isEmpty {
                                    Text([x.schedule, x.lastStatus.isEmpty ? "" : "上次状态 \(x.lastStatus)", x.note]
                                        .filter { !$0.isEmpty }.joined(separator: " · "))
                                        .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                            }
                            Spacer(minLength: 0)
                            Text(loadedText(x.loaded)).font(Brand.F.caption)
                                .foregroundColor(x.loaded == nil ? Brand.C.faint : Brand.C.muted)
                                .frame(width: 74, alignment: .trailing)
                            Tap("boot-set-\(x.id)", title: x.loaded == true ? "停用" : "启用",
                                enabled: x.writable && !model.busy) {
                                onAction(.bootSet(label: x.label, path: x.path, on: x.loaded != true))
                            }
                        }
                        .padding(.vertical, 2)
                        .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
                    }
                    ForEach(b.unread, id: \.self) { u in
                        Text("读不到的一处：\(u)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Text(b.source).font(Brand.F.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                    Text("系统域（/Library/LaunchDaemons）这一版只读不动：改它要管理员授权，"
                         + "这台机器的 sudo 要密码、我们拿不到。停用只对用户域生效，plist 文件不删，随时启回来。")
                        .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func pressureCard(_ r: ProcsReport) -> some View {
        Card(title: "内存压力实测") {
            VStack(alignment: .leading, spacing: 4) {
                if r.pressureErr.isEmpty {
                    Text(verbatim: "系统口径的剩余可用：\(r.pressureFreePct)%")
                        .font(Brand.F.note).foregroundColor(Brand.C.ink)
                } else {
                    Text("读不到（\(r.pressureErr)）").font(Brand.F.note).foregroundColor(Brand.C.alarm)
                }
                if !r.pressureNote.isEmpty {
                    Text(r.pressureNote).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Text("口径：只报释放前后的实测差值。「可回收」是系统自己说的余量，不等于我们清得动这么多。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                if let n = model.notice {
                    Text("上一次动手的结果：\(n)").font(Brand.F.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func kindName(_ k: String) -> String {
        switch k {
        case "launchAgent": return "用户代理"
        case "launchDaemon": return "系统守护"
        case "loginItem": return "登录项"
        case "cron": return "cron"
        case "calendar": return "定时"
        default: return k.isEmpty ? "读不到类" : k
        }
    }

    private func loadedText(_ v: Bool?) -> String {
        switch v {
        case .none: return "在跑否读不到"
        case .some(true): return "在跑"
        case .some(false): return "没在跑"
        }
    }
}

// === C 页：空间与垃圾 ===
struct DiskPage: View {
    @ObservedObject var model: Model
    let onAction: (GroupAction) -> Void
    @State private var picked: Set<String> = []

    var body: some View {
        switch model.diskRead {
        case .none:
            Card(title: "空间与垃圾") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页读的是上一趟整盘扫描存下来的实测。完整走一遍 du 与 find 在本机要几分钟，"
                         + "所以它不跟着每次进页跑：进页只看已有的数，要新数就按下面那颗按钮。"
                         + "回收走的是「移到废纸篓」：不是直接删，废纸篓里的东西还能拖回原位。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("c-scan", title: "扫一趟（要几分钟）", enabled: !model.busy && model.diskRunning.isEmpty,
                        primary: true) { model.rescanDisk(dupes: false) }
                }
            }
        case .broken(let why):
            Card(title: "空间与垃圾") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                Tap("c-retry", title: "再读一次") { model.loadDisk() }
            }
        case .value(let d):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                // 跑这一趟要几分钟：不盖这句，屏幕上一直是上一轮的数，人会当新的用。
                if !model.diskRunning.isEmpty {
                    Text(model.diskRunning + " —— 下面这些还是上一轮的数").font(Brand.F.note)
                        .foregroundColor(Brand.C.warn)
                }
                volumeCard(d)
                // 没扫过的时候不摆空表：一张空表加一句"敢动手的 0 格"就是这台机器很干净的谎。
                if d.hasScan {
                    entriesCard(d)
                    largeCard(d)
                    dupesCard(d)
                    snapCard(d)
                } else {
                    noScanCard(d)
                }
            }
        }
    }

    /// 「这张表还没有数」那一档：卷上剩多少是当场读的（不要钱），垃圾表要等扫完。
    /// 两件事分开说，合在一起就会变成"还剩 898 G、可回收 0 B"这种看着像结论的谎。
    private func noScanCard(_ d: DiskReport) -> some View {
        Card(title: "这张表还没数") {
            VStack(alignment: .leading, spacing: 6) {
                Text(d.scanNote.isEmpty ? "这台机器上我们还没扫过。" : d.scanNote)
                    .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.ink)
                    .fixedSize(horizontal: false, vertical: true)
                Text("下面这几张表都要等这一趟扫完才有数：谁占了地方、大文件、重复候选、本地快照。"
                     + "扫完会把实测存下来，之后进页读的是那份，并印出它是几点扫的。"
                     + "完整一趟在本机要几分钟（要走过整盘的 du 与 find），期间这台机器的盘会有点忙。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.muted)
                    .fixedSize(horizontal: false, vertical: true)
                HStack(spacing: 8) {
                    Tap("c-scan", title: model.diskRunning.isEmpty ? "扫一趟（要几分钟）" : "正在扫，等这一趟结束",
                        enabled: model.diskRunning.isEmpty && !model.busy, primary: true) {
                        model.rescanDisk(dupes: false)
                    }
                    Spacer(minLength: 0)
                }
            }
        }
    }

    private func volumeCard(_ d: DiskReport) -> some View {
        Card(title: "这台盘上现在有多少") {
            VStack(alignment: .leading, spacing: 4) {
                if d.volumeMeasured {
                    let used = d.volumeTotal > d.volumeFree ? d.volumeTotal - d.volumeFree : 0
                    let pct = d.volumeTotal > 0 ? Double(used) / Double(d.volumeTotal) * 100 : 0
                    Row("可用 / 总量", sizeText(d.volumeFree, measured: true) + " / "
                        + sizeText(d.volumeTotal, measured: true),
                        hint: String(format: "已用 %.0f%%（可用口径，不含留给系统的保留块）", pct))
                } else {
                    Row("可用 / 总量", "读不到（\(d.volumeErr)）")
                }
                Row("这一趟用了", d.tookMs > 0 ? "\(d.tookMs) ms" : "读不到（没记时长）",
                   hint: d.line)
                // 这份数的出处单独一行：这一页的表是上一趟存的实测，不写清楚就是拿旧数当现状。
                Row("这些数的出处", d.provenance)
                ForEach(d.errors, id: \.self) { e in
                    Text("有一处没扫全：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func entriesCard(_ d: DiskReport) -> some View {
        let rows = d.entries.sorted { $0.bytes != $1.bytes ? $0.bytes > $1.bytes : $0.name < $1.name }
        return Card(title: "谁占了 · 按实测大小") {
            VStack(alignment: .leading, spacing: 4) {
                ForEach(rows) { x in
                    HStack(alignment: .top, spacing: 8) {
                        if x.reclaim == "trash" && x.measured && x.bytes > 0 {
                            Toggle("", isOn: Binding(
                                get: { picked.contains(x.key) },
                                set: { on in
                                    if on { picked.insert(x.key) } else { picked.remove(x.key) }
                                }))
                                .toggleStyle(.checkbox).labelsHidden()
                        } else {
                            // 动不了的也占一个位置：省掉它人就不知道那儿有一块地方、以及为什么动不了。
                            Text("·").font(Brand.F.note).foregroundColor(Brand.C.line).frame(width: 16)
                        }
                        VStack(alignment: .leading, spacing: 1) {
                            Text(x.name).font(Brand.F.note).foregroundColor(Brand.C.ink).lineLimit(1)
                            Text(x.why).font(Brand.F.caption).lineSpacing(Brand.L.caption)
                                .foregroundColor(Brand.C.muted)
                                .fixedSize(horizontal: false, vertical: true)
                            if !x.note.isEmpty {
                                Text(x.note).font(Brand.F.micro).foregroundColor(Brand.C.faint)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        Spacer(minLength: 0)
                        Text(sizeText(x.bytes, measured: x.measured))
                            .font(Brand.F.note).foregroundColor(Brand.C.ink)
                            .frame(width: 84, alignment: .trailing)
                        Text(reclaimName(x.reclaim)).font(Brand.F.micro)
                            .foregroundColor(x.reclaim == "trash" ? Brand.C.xiInk : Brand.C.faint)
                            .frame(width: 84, alignment: .trailing)
                    }
                    .padding(.vertical, 2)
                    .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
                }
                HStack(spacing: 8) {
                    Tap("c-trash", title: picked.isEmpty ? "先勾选上面的项" : "移到废纸篓（\(picked.count) 项）",
                        enabled: !picked.isEmpty && !model.busy, primary: true) {
                        onAction(.trash(keys: Array(picked)))
                    }
                    Tap("c-rescan", title: model.diskRunning.isEmpty ? "重新扫（几分钟）" : "正在扫，等这一趟结束",
                        enabled: model.diskRunning.isEmpty && !model.busy) {
                        model.rescanDisk(dupes: false)
                    }
                    Spacer(minLength: 0)
                }
                Text("回收=移到废纸篓（同名会加后缀，位置与最终名字都写进台账，能拖回去）。"
                     + "清空废纸篓这一步我们不做：那是不可逆的动作，得你自己在访达里按。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                if let n = model.notice {
                    Text("上一次动手的结果：\(n)").font(Brand.F.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func largeCard(_ d: DiskReport) -> some View {
        Card(title: "大文件（前 \(d.large.count) 个）") {
            VStack(alignment: .leading, spacing: 2) {
                if d.large.isEmpty {
                    Text("这一趟没列出大文件：可能是真没有，也可能是到时间上限只扫了一半。"
                         + "上面「有一处没扫全」那行说的是哪种，这里不替它猜。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(Array(d.large.enumerated()), id: \.offset) { i, f in
                    HStack(alignment: .top, spacing: 8) {
                        Text(f.path).font(Brand.F.caption).foregroundColor(Brand.C.ink)
                            .lineLimit(2).textSelection(.enabled)
                        Spacer(minLength: 0)
                        Text(sizeText(f.bytes, measured: true))
                            .font(Brand.F.caption).foregroundColor(Brand.C.ink2)
                            .frame(width: 76, alignment: .trailing)
                        Tap("c-reveal-\(i)", title: "在访达里显示") { reveal(f.path) }
                    }
                    .padding(.vertical, 1)
                }
            }
        }
    }

    private func dupesCard(_ d: DiskReport) -> some View {
        Card(title: "重复文件候选（\(d.dupes.count) 组）") {
            VStack(alignment: .leading, spacing: 4) {
                if !d.dupRan {
                    // 这一句是这张卡最重要的一行：没跑过 ≠ 没有重复。
                    // 少了它，标题那个「0 组」就被读成「你这台机器不重复」，而真相是那趟根本没跑。
                    Text("这一趟没查重复 —— 0 组是「没查」，不是「没有」。"
                         + "找重复要把整棵树走一遍再算哈希，比上面那趟 du 还贵，所以它只跟下面那颗按钮走。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                } else if d.dupes.isEmpty {
                    Text("查过了，这一趟没找出成组的重复（同大小再同哈希才算一组）。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                }
                ForEach(Array(d.dupes.prefix(8).enumerated()), id: \.offset) { i, g in
                    VStack(alignment: .leading, spacing: 1) {
                        Text(verbatim: "第 \(i + 1) 组 · 每份 \(g.first.map { sizeText($0.bytes, measured: true) } ?? "读不到")")
                            .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        ForEach(g) { f in
                            Text(f.path).font(Brand.F.micro).foregroundColor(Brand.C.ink)
                                .lineLimit(1).textSelection(.enabled)
                        }
                    }
                }
                HStack(spacing: 8) {
                    Tap("c-dupes",
                        title: model.diskRunning.isEmpty ? "查一次重复" : "正在跑，等这一趟结束",
                        enabled: model.diskRunning.isEmpty && !model.busy) {
                        model.rescanDisk(dupes: true)
                    }
                    Spacer(minLength: 0)
                }
                Text("只到「候选」这一层：成对的文件里没有一份写着「我是原件」，替人选就是替人删错。"
                     + "要清哪一份，请在访达里自己确认后移进废纸篓。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private func snapCard(_ d: DiskReport) -> some View {
        Card(title: "Time Machine 本地快照（\(d.snapshots.count) 个）") {
            VStack(alignment: .leading, spacing: 3) {
                ForEach(d.snapshots.prefix(12), id: \.self) { s in
                    Text(s).font(Brand.F.micro).foregroundColor(Brand.C.ink)
                        .lineLimit(1).textSelection(.enabled)
                }
                if d.snapshots.isEmpty {
                    Text("这一趟一个快照都没列出来 —— 是「没有」还是「读不到」，看上面那句口径。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Text(d.snapNote).font(Brand.F.caption).lineSpacing(Brand.L.caption)
                    .foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private func reclaimName(_ k: String) -> String {
        switch k {
        case "trash": return "可移废纸篓"
        case "needs-admin": return "要管理员授权"
        case "report-only": return "只报告"
        default: return k.isEmpty ? "读不到档" : k
        }
    }

    /// 在访达里选中这个文件：这是给人看位置的一条路，不改机器上任何东西，所以不留台账。
    private func reveal(_ path: String) {
        let url = URL(fileURLWithPath: path)
        guard FileManager.default.fileExists(atPath: path) else {
            model.notice = "这个路径现在不在了（上一趟扫描之后被移走或删掉了）"
            return
        }
        NSWorkspace.shared.activateFileViewerSelecting([url])
    }
}
