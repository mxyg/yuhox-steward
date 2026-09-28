import AppKit
import SwiftUI

// D 组「装与卸」与 E 组「网络」那两页。
//
// 和 B/C 完全同一套规矩：这一层一个字都不判。
// 能不能卸（removable / system）、能不能动那一格垃圾（reclaim）、
// 某一路网络读没读到（conns 是不是 nil），全是核心带回的结论；
// 界面只做三件事：把行铺全、把核心判过"不许动"的按钮真的置灰（不藏）、
// 把读不到的那一格印成"读不到（为什么）"而不是留空或印 0。

// === D 页：装与卸 ===
struct AppsPage: View {
    @ObservedObject var model: Model
    let onAction: (GroupAction) -> Void
    @State private var picked: Set<String> = []
    @State private var query = ""
    /// 排序由人定：「谁占地方」按大小、「我要找它」按名字，是两个问题，默认给大小。
    @State private var byName = false

    var body: some View {
        switch model.appsRead {
        case .none:
            Card(title: "装与卸") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页要把每个应用各开一次 Info.plist 和签名，本机实测十五秒上下，"
                         + "所以它只在你要看的时候跑。\n卸的口径和清垃圾一致：移到废纸篓，不是直接删，"
                         + "还能拖回去；哪些位置敢动由核心那道白名单判，判不动的原样退回理由。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("d-scan", title: "现在清一次", enabled: model.appsRunning.isEmpty && !model.busy,
                        primary: true) { model.refreshGroups(for: "D") }
                }
            }
        case .broken(let why):
            Card(title: "装与卸") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                Tap("d-retry", title: "再试一次") { model.refreshGroups(for: "D") }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                // 十五秒的一趟：不盖这句，台上一直是上一轮的装机清单，人会当新的用。
                if !model.appsRunning.isEmpty {
                    Text(model.appsRunning + " —— 下面这些还是上一轮的数").font(Brand.F.note)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                summaryCard(r)
                listCard(r)
                residueCard(r)
                dupesCard(r)
            }
        }
    }

    private func summaryCard(_ r: AppsReport) -> some View {
        Card(title: "这台机器装了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("应用总数", "\(r.apps.count) 个",
                    hint: "其中你自己装的 \(r.userCount) 个、系统自带的 \(r.systemCount) 个。"
                        + "系统自带的那些列出来是为了让你看见这台机器有什么，不给删除按钮。")
                Row("这一趟用了", r.tookMs > 0 ? "\(r.tookMs) ms" : "读不到（没记时长）", hint: r.line)
                // 体积那一列单独报来路：这一路的耗时几乎全在 du 上，不写清"几个是刚量的、
                // 几个是那个包没动过的上次实测"，台上这屏就分不清是几点的数。
                Row("体积的来路", r.sizesLine)
                ForEach(r.errors, id: \.self) { e in
                    Text("有一处没读全：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func listCard(_ r: AppsReport) -> some View {
        let rows = filtered(r.apps)
        return Card(title: "谁占了地方 · 按包体大小（\(r.apps.count) 个里筛出 \(rows.count) 个）") {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    TextField("按名字、包名或路径找", text: $query)
                        .textFieldStyle(.roundedBorder).frame(width: 210)
                    Picker("", selection: $byName) {
                        Text("按大小排").tag(false)
                        Text("按名字排").tag(true)
                    }
                    .pickerStyle(.segmented).labelsHidden().frame(width: 170)
                    Tap("d-rescan", title: "重新清点", enabled: model.appsRunning.isEmpty && !model.busy) {
                        model.refreshGroups(for: "D")
                    }
                    Spacer(minLength: 0)
                }
                if rows.isEmpty {
                    // 空列表在这里有两种可能，界面不许替它挑一个：筛没了 与 这台机器真没装东西。
                    Text(r.apps.isEmpty
                            ? "这一趟一个应用都没清出来 —— 按读不到处理，不是「这台机器没装东西」。"
                            : "按「\(query)」没筛到（改改字，或者把关键字清空）。")
                        .font(Brand.F.note).foregroundColor(r.apps.isEmpty ? Brand.C.alarm : Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(Array(rows.prefix(showAll).enumerated()), id: \.element.id) { i, a in
                    appRow(i, a)
                }
                if rows.count > showAll {
                    HStack(spacing: 8) {
                        Tap("d-more", title: "再多列 \(min(20, rows.count - showAll)) 个") { showAll += 20 }
                        Text(verbatim: "已经列出 \(showAll) / \(rows.count) 个：一屏铺 150 行反而找不到东西。")
                            .font(Brand.F.caption).foregroundColor(Brand.C.faint)
                        Spacer(minLength: 0)
                    }
                }
                HStack(spacing: 8) {
                    Tap("d-uninstall",
                        title: picked.isEmpty ? "先在上面勾选" : "移到废纸篓（\(picked.count) 个应用）",
                        enabled: !picked.isEmpty && model.appsRunning.isEmpty && !model.busy, primary: true) {
                        onAction(.uninstall(paths: Array(picked)))
                    }
                    Spacer(minLength: 0)
                }
                Text("只勾「你自己装的」那些：系统自带的、以及核心判为不可移除的，格子会亮着但按钮是灰的，"
                     + "灰的原因写在每一行下面（那是核心的判词，不是我们没做）。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
                if let n = model.notice {
                    Text("上一次动手的结果：\(n)").font(Brand.F.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    /// 一屏先铺 20 行：这台机器实测 150 个应用，全铺会把"找某个应用"变成滚动游戏。
    @State private var showAll = 20

    private func filtered(_ all: [AppRow]) -> [AppRow] {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        let hit = q.isEmpty ? all : all.filter {
            $0.name.lowercased().contains(q) || $0.bundleId.lowercased().contains(q)
                || $0.path.lowercased().contains(q)
        }
        return hit.sorted {
            byName ? ($0.name != $1.name ? $0.name < $1.name : $0.path < $1.path)
                   : ($0.bytes != $1.bytes ? $0.bytes > $1.bytes : $0.name < $1.name)
        }
    }

    private func appRow(_ i: Int, _ a: AppRow) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .top, spacing: 8) {
                if a.removable && !a.system {
                    Toggle("", isOn: Binding(
                        get: { picked.contains(a.path) },
                        set: { on in
                            if on { picked.insert(a.path) } else { picked.remove(a.path) }
                        }))
                        .toggleStyle(.checkbox).labelsHidden()
                } else {
                    // 动不了的也占一格：省掉它人就不知道这台机器上有这个应用、以及为什么动不了。
                    Text("·").font(Brand.F.note).foregroundColor(Brand.C.line).frame(width: 16)
                }
                VStack(alignment: .leading, spacing: 1) {
                    HStack(spacing: 6) {
                        Text(a.name.isEmpty ? "（名字读不到）" : a.name)
                            .font(Brand.F.note).foregroundColor(Brand.C.ink).lineLimit(1)
                        if a.system {
                            Text("系统自带").font(Brand.F.micro).foregroundColor(Brand.C.faint)
                        }
                        if !a.version.isEmpty {
                            Text("v\(a.version)").font(Brand.F.micro).foregroundColor(Brand.C.muted)
                        }
                    }
                    Text(a.path).font(Brand.F.micro).foregroundColor(Brand.C.faint)
                        .lineLimit(1).textSelection(.enabled)
                    if !a.bundleId.isEmpty || !a.arch.isEmpty {
                        Text([a.bundleId, a.arch, a.signed,
                              a.modified.isEmpty ? "" : "改于 \(a.modified)"]
                            .filter { !$0.isEmpty }.joined(separator: " · "))
                            .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                            .lineLimit(2).fixedSize(horizontal: false, vertical: true)
                    }
                    if !a.note.isEmpty {
                        Text(a.note).font(Brand.F.caption).foregroundColor(Brand.C.faint)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                Spacer(minLength: 0)
                // 大小这一栏：没量过的必须印"读不到"，0 B 会被读成"这个应用是空的"。
                Text(sizeText(a.bytes, measured: a.measured))
                    .font(Brand.F.note).foregroundColor(a.measured ? Brand.C.ink : Brand.C.faint)
                    .frame(width: 84, alignment: .trailing)
                Tap("d-residue-\(i)", title: "查残留",
                    enabled: !a.bundleId.isEmpty && model.residueBundle != a.bundleId) {
                    model.loadResidue(bundleID: a.bundleId)
                }
            }
            .padding(.vertical, 3)
            .overlay(alignment: .bottom) { Divider().foregroundColor(Brand.C.lineSoft) }
        }
    }

    /// 残留这张卡一次只讲一个应用：编目是按包名推出来的位置清单，
    /// 全机器一起推会把别人家的支持目录报成"这个应用的残留"。
    @ViewBuilder private func residueCard(_ r: AppsReport) -> some View {
        switch model.residue {
        case .none:
            Card(title: "卸完还在盘上的东西") {
                Text("还没查过。上面每一行那颗「查残留」问的是那一个应用："
                     + "它按包名去推偏好、缓存、支持目录这些位置，再逐个回读这台机器上到底在不在。")
                    .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        case .broken(let why):
            Card(title: "卸完还在盘上的东西 · \(model.residueBundle)") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
            }
        case .value(let x):
            Card(title: "卸完还在盘上的东西 · \(x.bundleId)") {
                VStack(alignment: .leading, spacing: 4) {
                    Row("推出来 / 真存在", "\(x.count) 个位置 / \(x.present) 个在这儿",
                        hint: x.line)
                    Text("两个数为什么要分开：位置清单是按包名**推**出来的，大部分位置本来就不存在"
                         + "（一个从没登录过的应用不会有偏好文件）。只报「找到 \(x.count) 处残留」是吓唬人。")
                        .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                    ForEach(x.residue.filter { $0.exists }) { s in
                        HStack(alignment: .top, spacing: 8) {
                            Text(s.path).font(Brand.F.caption).foregroundColor(Brand.C.ink)
                                .lineLimit(2).textSelection(.enabled)
                                .fixedSize(horizontal: false, vertical: true)
                            Spacer(minLength: 0)
                            Text(s.measured ? sizeText(s.bytes, measured: true) : "读不到")
                                .font(Brand.F.caption).foregroundColor(Brand.C.ink2)
                                .frame(width: 70, alignment: .trailing)
                            Text(s.reclaim == "trash" ? "可移废纸篓" : "只报告")
                                .font(Brand.F.micro).foregroundColor(s.reclaim == "trash" ? Brand.C.xiInk : Brand.C.faint)
                                .frame(width: 76, alignment: .trailing)
                        }
                        .padding(.vertical, 1)
                        if !s.why.isEmpty {
                            Text(s.why).font(Brand.F.micro).foregroundColor(Brand.C.muted)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    if x.present == 0 {
                        Text("这个包名在这台机器上没留下推得出来的那些东西 —— 这一句是「查过、没有」。")
                            .font(Brand.F.note).foregroundColor(Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        }
    }

    private func dupesCard(_ r: AppsReport) -> some View {
        Card(title: "同一个应用装在两处（\(r.duplicates.count) 组）") {
            VStack(alignment: .leading, spacing: 4) {
                if r.duplicates.isEmpty {
                    Text("这一趟没找出装在两处的应用（判据：包名相同而路径不同）。")
                        .font(Brand.F.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                }
                ForEach(Array(r.duplicates.enumerated()), id: \.offset) { i, g in
                    VStack(alignment: .leading, spacing: 1) {
                        Text(verbatim: "第 \(i + 1) 组 · \(g.first?.name ?? "名字读不到")")
                            .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        ForEach(g) { a in
                            HStack(spacing: 6) {
                                Text(a.path).font(Brand.F.micro).foregroundColor(Brand.C.ink)
                                    .lineLimit(1).textSelection(.enabled)
                                Text(sizeText(a.bytes, measured: a.measured))
                                    .font(Brand.F.micro).foregroundColor(Brand.C.faint)
                            }
                        }
                    }
                }
                Text("哪一份是该留的我们不替您选：改日期、签名、大小都只是旁证，不是「原件」二字。"
                     + "确认后把不要的那一份在上面勾掉再移废纸篓。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

// === E 页：网络 ===
struct NetPage: View {
    @ObservedObject var model: Model
    /// 连接表本机实测 232 行：默认只铺已建立的那一层，全铺等于把这条卡变成日志窗口。
    @State private var allConns = false
    @State private var showPorts = false

    var body: some View {
        switch model.netRead {
        case .none:
            Card(title: "网络") {
                VStack(alignment: .leading, spacing: 8) {
                    Text("这一页问四件事：这台机器现在连着谁、哪些端口在听、DNS 与代理是谁定的、"
                         + "谁在真正用带宽。四路各走各的，任何一路读不到只让它自己带一句话出场，"
                         + "不会把别的路已经读到的东西一起抹掉。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.muted)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("e-scan", title: "现在看一次", enabled: !model.busy, primary: true) {
                        model.refreshGroups(for: "E")
                    }
                }
            }
        case .broken(let why):
            Card(title: "网络") {
                Text("读不到（\(why)）").font(Brand.F.note).foregroundColor(Brand.C.ink)
                Tap("e-retry", title: "再试一次") { model.refreshGroups(for: "E") }
            }
        case .value(let r):
            VStack(alignment: .leading, spacing: Brand.M.gap) {
                overviewCard(r)
                connsCard(r)
                portsCard(r)
                dnsCard(r)
                talkCard(r)
            }
        }
    }

    private func overviewCard(_ r: NetReport) -> some View {
        Card(title: "这一趟看到了什么") {
            VStack(alignment: .leading, spacing: 4) {
                Row("总结", r.line.isEmpty ? "核心这一趟没给总结句（按读不到处理）" : r.line,
                    hint: r.tookMs > 0 ? "用了 \(r.tookMs) ms" : "读不到（没记时长）")
                ForEach(r.errors, id: \.self) { e in
                    Text("有一路要说明：\(e)").font(Brand.F.caption).lineSpacing(Brand.L.caption)
                        .foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Text("口径：这一版只按当前用户身份读，root 与其他用户的连接不在这几张表里。"
                     + "这一格为什么不补全：改它要管理员授权，而这台机器的 sudo 要密码、我们拿不到 —— "
                     + "宁可少列，也不拿一句「读到了全部」糊过去。")
                    .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func connsCard(_ r: NetReport) -> some View {
        if let c = r.conns {
            let rows = allConns ? c.rows : c.rows.filter { $0.state == "ESTABLISHED" || $0.proto == "UDP" }
            Card(title: "现在连着谁（\(c.rows.count) 条，此处列 \(rows.count) 条）") {
                VStack(alignment: .leading, spacing: 3) {
                    Text(c.line).font(Brand.F.note).lineSpacing(Brand.L.note)
                        .foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                    HStack(spacing: 8) {
                        Tap("e-conns", title: allConns ? "只看已建立与 UDP" : "全部连接都列出来") {
                            allConns.toggle()
                        }
                        Tap("e-rescan", title: "重新看一次") { model.refreshGroups(for: "E") }
                        Spacer(minLength: 0)
                        Text(c.source).font(Brand.F.micro).foregroundColor(Brand.C.faint).lineLimit(1)
                    }
                    if rows.isEmpty {
                        Text(allConns
                                ? "这一趟一条都没列出来 —— 按读不到处理，不是「这台机器没联网」。"
                                : "这一趟里没有已建立的 TCP、也没有 UDP：多半是此刻真没连着的，"
                                    + "要确认就按上面那颗「全部连接都列出来」。")
                            .font(Brand.F.note).foregroundColor(allConns ? Brand.C.alarm : Brand.C.muted)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    ForEach(Array(rows.prefix(60).enumerated()), id: \.offset) { _, x in
                        HStack(alignment: .top, spacing: 8) {
                            Text(x.proto).font(Brand.F.mono).foregroundColor(Brand.C.ink2)
                                .frame(width: 44, alignment: .leading)
                            Text(x.state.isEmpty ? "—" : x.state).font(Brand.F.caption)
                                .foregroundColor(Brand.C.muted).frame(width: 96, alignment: .leading)
                            Text(x.command).font(Brand.F.caption).foregroundColor(Brand.C.ink)
                                .frame(width: 120, alignment: .leading).lineLimit(1)
                            Text(verbatim: "pid \(x.pid)").font(Brand.F.micro).foregroundColor(Brand.C.faint)
                                .frame(width: 62, alignment: .leading)
                            Text(x.local).font(Brand.F.micro).foregroundColor(Brand.C.ink2)
                                .frame(width: 150, alignment: .leading).lineLimit(1)
                            Text(x.remote).font(Brand.F.micro).foregroundColor(Brand.C.ink2)
                                .lineLimit(1)
                            Spacer(minLength: 0)
                        }
                        .padding(.vertical, 1)
                    }
                    if c.skipped > 0 {
                        Text(verbatim: "另有 \(c.skipped) 行是别人的进程，没权限看，没算进上面那个数。")
                            .font(Brand.F.caption).foregroundColor(Brand.C.warn)
                    }
                    ForEach(c.errors, id: \.self) { e in
                        Text("这一路要说明：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        } else {
            Card(title: "现在连着谁") {
                Text("这一路没读到（核心没带回来的形状不认识）—— "
                     + "这里不印 0 条，因为 0 会被读成「这台机器没有连接」。")
                    .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func portsCard(_ r: NetReport) -> some View {
        if let p = r.ports {
            Card(title: "哪些端口在听（\(p.listeners.count) 个）") {
                VStack(alignment: .leading, spacing: 3) {
                    Text(p.line).font(Brand.F.note).lineSpacing(Brand.L.note)
                        .foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                    Tap("e-ports", title: showPorts ? "收起端口表" : "把每个端口都列出来") { showPorts.toggle() }
                    if p.conflicts > 0 {
                        Text(verbatim: "\(p.conflicts) 个端口上有两个以上不同进程在听 —— 这种一般叫"
                             + "端口占用，谁先起来谁拿到，后起来的会静默失败。")
                            .font(Brand.F.caption).foregroundColor(Brand.C.alarm)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    if showPorts {
                        ForEach(Array(p.listeners.enumerated()), id: \.offset) { _, l in
                            HStack(alignment: .top, spacing: 8) {
                                Text(verbatim: "\(l.port)").font(Brand.F.mono).foregroundColor(Brand.C.ink)
                                    .frame(width: 56, alignment: .leading)
                                Text(l.proto).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                                    .frame(width: 40, alignment: .leading)
                                Text(l.family).font(Brand.F.micro).foregroundColor(Brand.C.faint)
                                    .frame(width: 44, alignment: .leading)
                                Text(l.binds.joined(separator: " ")).font(Brand.F.micro)
                                    .foregroundColor(Brand.C.ink2).frame(width: 120, alignment: .leading).lineLimit(1)
                                Text(l.commands.isEmpty ? "pid \(l.pids.map(String.init).joined(separator: ","))"
                                                        : l.commands.joined(separator: ","))
                                    .font(Brand.F.caption).foregroundColor(Brand.C.ink).lineLimit(1)
                                if l.conflict { Text("争用").font(Brand.F.micro).foregroundColor(Brand.C.alarm) }
                                Spacer(minLength: 0)
                            }
                            .padding(.vertical, 1)
                            if !l.note.isEmpty {
                                Text(l.note).font(Brand.F.micro).foregroundColor(Brand.C.muted)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    ForEach(p.errors, id: \.self) { e in
                        Text("这一路要说明：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        } else {
            Card(title: "哪些端口在听") {
                Text("这一路没读到 —— 不印「0 个端口在听」，那是两台不一样的机器才会有的话。")
                    .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func dnsCard(_ r: NetReport) -> some View {
        if let d = r.dns {
            Card(title: "谁在给这台机器解析名字 · 出口与代理") {
                VStack(alignment: .leading, spacing: 4) {
                    Row("在用的解析器", d.nameservers.isEmpty ? "读不到（一个都没列出来）"
                                     : d.nameservers.joined(separator: "、"),
                        hint: "\(d.resolvers) 个 resolver（含重复与链路本地）· 出口网卡 \(d.interface) · 网关 \(d.gateway.isEmpty ? "读不到" : d.gateway)")
                    Row("网卡上写死了 DNS 吗", d.manualDns ? "写死了（不是 DHCP 给的）" : "没写死（跟着 DHCP 走）",
                        hint: "写死的那一类常常是某个加速器/代理软件留下的，改了网络还不一定生效，所以单独一栏。")
                    if !d.proxies.isEmpty {
                        ForEach(d.proxies) { x in
                            HStack(alignment: .top, spacing: 8) {
                                Text(proxyName(x.kind)).font(Brand.F.caption).foregroundColor(Brand.C.muted)
                                    .frame(width: 76, alignment: .leading)
                                Text(x.enabled ? "开着" : "没开").font(Brand.F.caption)
                                    .foregroundColor(x.enabled ? Brand.C.ink : Brand.C.faint)
                                    .frame(width: 48, alignment: .leading)
                                Text(x.server.isEmpty ? (x.pac.isEmpty ? "地址读不到" : "PAC \(x.pac)")
                                                       : "\(x.server):\(x.port)")
                                    .font(Brand.F.caption).foregroundColor(Brand.C.ink2).lineLimit(2)
                                    .fixedSize(horizontal: false, vertical: true)
                                Text("服务 \(x.service)").font(Brand.F.micro).foregroundColor(Brand.C.faint)
                                Spacer(minLength: 0)
                            }
                            .padding(.vertical, 1)
                        }
                    }
                    Text(d.line).font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                    Text("取数来自：\(d.sources.joined(separator: "、"))")
                        .font(Brand.F.caption).lineSpacing(Brand.L.caption).foregroundColor(Brand.C.faint)
                        .fixedSize(horizontal: false, vertical: true)
                    ForEach(d.errors, id: \.self) { e in
                        Text("这一路要说明：\(e)").font(Brand.F.caption).foregroundColor(Brand.C.warn)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        } else {
            Card(title: "谁在给这台机器解析名字 · 出口与代理") {
                Text("这一路没读到 —— 不印「没有 DNS」，那话在这台机器上几乎必是假的。")
                    .font(Brand.F.note).foregroundColor(Brand.C.alarm)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    @ViewBuilder private func talkCard(_ r: NetReport) -> some View {
        Card(title: "谁在真正用带宽（按进程）") {
            VStack(alignment: .leading, spacing: 4) {
                if let a = r.agg {
                    Text(a.line).font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.ink)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    Text("网卡累计字节这一路没读到 —— 这里不印「收 0 / 发 0」。")
                        .font(Brand.F.caption).foregroundColor(Brand.C.alarm)
                        .fixedSize(horizontal: false, vertical: true)
                }
                if !r.talkRan {
                    // 和 C 页「没查」那一句同一个道理：跑没跑成一趟，界面无权替它宣布结果。
                    Text("这一路没读到的话，「0 个进程」在屏幕上长得和「这台机器没有应用在传数据」一模一样，"
                         + "而真相多半是那趟 nettop 没跑成。")
                        .font(Brand.F.note).lineSpacing(Brand.L.note).foregroundColor(Brand.C.warn)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    let rows = r.talk.sorted { $0.bytesOut + $0.bytesIn > $1.bytesOut + $1.bytesIn }
                    ForEach(rows.prefix(16)) { x in
                        HStack(alignment: .top, spacing: 8) {
                            Text(x.name.isEmpty ? "（名字读不到）" : x.name)
                                .font(Brand.F.caption).foregroundColor(Brand.C.ink)
                                .frame(width: 190, alignment: .leading).lineLimit(1)
                            Text(verbatim: "pid \(x.pid)").font(Brand.F.micro).foregroundColor(Brand.C.faint)
                                .frame(width: 62, alignment: .leading)
                            Text("入 \(byteShort(x.bytesIn))").font(Brand.F.mono)
                                .foregroundColor(Brand.C.ink2).frame(width: 104, alignment: .leading)
                            Text("出 \(byteShort(x.bytesOut))").font(Brand.F.mono)
                                .foregroundColor(Brand.C.ink2).frame(width: 104, alignment: .leading)
                            Spacer(minLength: 0)
                        }
                        .padding(.vertical, 1)
                    }
                    // 口径这一句由核心带回来（含取数那条命令）：这一栏不许我自己编一句"看起来对"的话，
                    // 编出来的那句永远和真正的取法一致不了。
                    if !r.talkNote.isEmpty {
                        Text(r.talkNote).font(Brand.F.caption).lineSpacing(Brand.L.caption)
                            .foregroundColor(Brand.C.faint)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
        }
    }

    private func proxyName(_ k: String) -> String {
        switch k {
        case "autoproxyURL": return "自动配置(PAC)"
        case "socks": return "SOCKS"
        case "https": return "HTTPS"
        case "http": return "HTTP"
        case "ftp": return "FTP"
        default: return k.isEmpty ? "读不到类" : k
        }
    }
}

/// 短口径的字节：这一栏要在一行里放两个数，写成 "1.2 GiB" 这种宽度才不挤走名字。
private func byteShort(_ b: UInt64) -> String {
    let gb = Double(b) / Double(1 << 30)
    if gb >= 1 { return String(format: "%.2fG", gb) }
    let mb = Double(b) / Double(1 << 20)
    if mb >= 1 { return String(format: "%.0fM", mb) }
    let kb = Double(b) / Double(1 << 10)
    if kb >= 1 { return String(format: "%.0fK", kb) }
    return "\(b)B"
}
