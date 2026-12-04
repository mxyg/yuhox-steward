import SwiftUI

// 全局框架：侧栏(236) → 工具条 → 子页标签 → 内容 → 检查器(320)，底部状态栏。

struct RootView: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        HStack(spacing: 0) {
            Sidebar().frame(width: 236)
            Rectangle().fill(Brand.C.lineSoft).frame(width: 1)
            VStack(spacing: 0) {
                TopBar()
                TabStrip()
                content
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                StatusBar()
            }
            if st.inspectorOn {
                Rectangle().fill(Brand.C.lineSoft).frame(width: 1)
                Inspector().frame(width: 320)
            }
        }
        .background(Brand.C.canvas)
        .overlay { if st.paletteOn { Palette() } }
        .frame(minWidth: 1080, minHeight: 680)
        .background(shortcuts)
    }

    @ViewBuilder
    private var content: some View {
        if st.mod == "remote" {
            // 远程这一组契约里还没有（未编进这一版）：零控件，只摆契约说明。
            // remoteMode 的设备工作区那几页也一并挡在闸外。
            if CapsStore.level(ofModule: "remote").selectable {
                RemoteView()
            } else {
                ScrollView { CapsPlaceholder(moduleId: "remote").padding(24) }
            }
        } else if CapsStore.level(ofModule: st.mod).selectable {
            ScrollView {
                PageView(mod: st.mod, tab: st.tabs[st.mod] ?? 0)
                    .padding(24)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        } else {
            // 未做/平台做不到的模块：只摆契约说明，夹具页面也不上（没做的不摆假控件）。
            ScrollView { CapsPlaceholder(moduleId: st.mod).padding(24) }
        }
    }

    private var shortcuts: some View {
        Group {
            Button("命令面板") { st.paletteOn = true }
                .keyboardShortcut("k", modifiers: .command)
            Button("检查器") { withAnimation { st.inspectorOn.toggle() } }
                .keyboardShortcut("i", modifiers: [.command, .option])
            Button("关面板") { st.paletteOn = false }
                .keyboardShortcut(.escape, modifiers: [])
            ForEach(0..<Mods.all.count, id: \.self) { i in
                Button("") { st.go(Mods.all[i].id) }
                    .keyboardShortcut(KeyEquivalent(Character("\(i == 9 ? 0 : i + 1)")), modifiers: .command)
            }
        }
        .opacity(0).frame(width: 0, height: 0).disabled(true)
    }
}

// MARK: - 侧栏（深绀）

struct Sidebar: View {
    @EnvironmentObject var st: AppState

    private let groups: [(String, [Module])] = [
        ("本机", Array(Mods.all[0..<10])),
        ("远程", [Mods.all[10]]),
        ("", [Mods.all[11]]),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // 顶部让开红绿灯，再放品牌与设备切换器
            HStack(spacing: 8) {
                Image(systemName: "circle.hexagongrid.fill")
                    .foregroundColor(Brand.C.xiLit).font(.system(size: 15))
                Text(Brand.productName)
                    .font(Brand.F.label).fontWeight(.semibold)
                    .foregroundColor(Brand.C.inkLit)
                Spacer()
            }
            .padding(.top, 38).padding(.horizontal, 16).padding(.bottom, 10)

            Menu {
                ForEach(Fix.devices, id: \.id) { d in
                    Button(d.name + " · " + d.state) { st.go("remote") }
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "desktopcomputer").font(.system(size: 11))
                    Text("本机 · MacBook Pro 16").font(Brand.F.caption)
                    Image(systemName: "chevron.down").font(.system(size: 8))
                    Spacer()
                }
                .foregroundColor(Brand.C.faint)
                .padding(.horizontal, 10).padding(.vertical, 6)
                .background(Brand.C.shaft2)
                .cornerRadius(Brand.M.radiusButton)
            }
            .menuStyle(.borderlessButton)
            .padding(.horizontal, 14).padding(.bottom, 12)

            ScrollView {
                VStack(alignment: .leading, spacing: 2) {
                    ForEach(groups, id: \.0) { g in
                        if !g.0.isEmpty {
                            Text(g.0)
                                .font(Brand.F.micro).foregroundColor(Brand.C.faint.opacity(0.7))
                                .padding(.horizontal, 16).padding(.top, 10).padding(.bottom, 4)
                        }
                        ForEach(g.1, id: \.id) { m in
                            item(m)
                        }
                    }
                }
                .padding(.bottom, 16)
            }

            if !CapsStore.loaded, let why = CapsStore.failureNote {
                // 契约读不到（设计壳不带核心时是常态）：照实说，不许装作档位是通过的。
                Text("能力契约读不到（\(why)）——本页按夹具评审，档位闸待核心接入后生效")
                    .font(Brand.F.micro).foregroundColor(Brand.C.faint)
                    .padding(.horizontal, 14).padding(.vertical, 8)
            }
        }
        .background(Brand.C.shaft)
    }

    private func item(_ m: Module) -> some View {
        let on = st.mod == m.id
        // 档位吃能力契约：未做/平台做不到的模块灰显 + 角标，点了进去也只有一句说明。
        let lv = CapsStore.level(ofModule: m.id)
        return HStack(spacing: 9) {
            Image(systemName: m.glyph)
                .font(.system(size: 13))
                .foregroundColor(on ? Brand.C.xiLit : Brand.C.faint)
                .frame(width: 18)
            Text(m.name).font(Brand.F.label)
                .foregroundColor(on ? Brand.C.inkLit : Brand.C.faint)
            Spacer()
            if let badge = lv.badge {
                Text(badge)
                    .font(Brand.F.monoMicro)
                    .padding(.horizontal, 6).padding(.vertical, 1)
                    .background(Brand.C.shaft2)
                    .foregroundColor(Brand.C.faint)
                    .cornerRadius(Brand.M.radiusBadge)
            }
            if m.pending > 0 {
                Text("\(m.pending)")
                    .font(Brand.F.monoMicro)
                    .padding(.horizontal, 6).padding(.vertical, 1)
                    .background(Brand.C.warn.opacity(0.25))
                    .foregroundColor(Brand.C.xiLit)
                    .cornerRadius(Brand.M.radiusBadge)
            }
        }
        .padding(.horizontal, 14).padding(.vertical, 7)
        .background(on ? Brand.C.shaft2 : Color.clear)
        .contentShape(Rectangle())
        .onTapGesture { st.go(m.id) }
    }
}

// MARK: - 工具条 + 子页标签

struct TopBar: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        HStack(spacing: 10) {
            if let m = Mods.find(st.mod) {
                Image(systemName: m.glyph).font(.system(size: 13))
                    .foregroundColor(Brand.C.xiInk)
                Text(m.name).font(Brand.F.h4).foregroundColor(Brand.C.ink)
            }
            Spacer()
            HStack(spacing: 6) {
                Image(systemName: "magnifyingglass").font(.system(size: 11))
                Text("搜索或跳到任意页面").font(Brand.F.caption)
            }
            .foregroundColor(Brand.C.muted)
            .padding(.horizontal, 10).padding(.vertical, 5)
            .background(Brand.C.sunken)
            .cornerRadius(Brand.M.radiusButton)
            .contentShape(Rectangle())
            .onTapGesture { st.paletteOn = true }

            Btn(text: "重读", action: {})
            Btn(text: st.inspectorOn ? "收起检查器" : "展开检查器", action: {
                withAnimation { st.inspectorOn.toggle() }
            })
        }
        .padding(.horizontal, 20).padding(.vertical, 10)
        .background(Brand.C.canvas)
    }
}

struct TabStrip: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        HStack(spacing: 4) {
            if st.mod == "remote" && st.remoteMode == "device" {
                tabRow(KD.pages, bind: Binding(
                    get: { st.dtab }, set: { st.dtab = $0; st.sel = nil }
                ), back: "所有设备")
            } else if let m = Mods.find(st.mod), CapsStore.level(ofModule: m.id).selectable {
                // 未做/平台做不到的模块不摆子页标签：内容区只有一句契约说明。
                tabRow(m.pages, bind: Binding(
                    get: { st.tabs[st.mod] ?? 0 },
                    set: { st.tab(st.mod, $0) }))
            }
            Spacer()
        }
        .padding(.horizontal, 20)
        .frame(height: 40, alignment: .bottom)
        .background(Brand.C.canvas)
    }

    private func tabRow(_ pages: [String], bind: Binding<Int>, back: String? = nil) -> some View {
        HStack(spacing: 4) {
            if let b = back {
                HStack(spacing: 4) {
                    Image(systemName: "chevron.left").font(.system(size: 10))
                    Text(b).font(Brand.F.label)
                }
                .foregroundColor(Brand.C.xiInk)
                .padding(.horizontal, 10).padding(.vertical, 5)
                .background(Brand.C.xi.opacity(0.12))
                .cornerRadius(Brand.M.radiusButton)
                .onTapGesture { withAnimation { st.remoteMode = "list"; st.sel = nil } }
                Rectangle().fill(Brand.C.line).frame(width: 1, height: 16).padding(.horizontal, 6)
            }
            ForEach(0..<pages.count, id: \.self) { i in
                let on = bind.wrappedValue == i
                Text(pages[i])
                    .font(Brand.F.label)
                    .fontWeight(on ? .semibold : .regular)
                    .foregroundColor(on ? Brand.C.ink : Brand.C.muted)
                    .padding(.horizontal, 12).padding(.vertical, 6)
                    .background(on ? Brand.C.card : Color.clear)
                    .cornerRadius(Brand.M.radiusButton)
                    .overlay(RoundedRectangle(cornerRadius: Brand.M.radiusButton)
                        .stroke(on ? Brand.C.lineSoft : Color.clear, lineWidth: Brand.M.cardBorder))
                    .contentShape(Rectangle())
                    .onTapGesture { bind.wrappedValue = i }
            }
        }
    }
}

// MARK: - 状态栏

struct StatusBar: View {
    var body: some View {
        HStack(spacing: 14) {
            HStack(spacing: 5) { Dot(lv: .ok, size: 7)
                Text("常驻核心在跑 · 6 天 4 小时").font(Brand.F.monoMicro)
            }
            HStack(spacing: 5) { Dot(lv: .ok, size: 7)
                Text("合盖保护 · 还剩 1 小时 46 分").font(Brand.F.monoMicro)
            }
            HStack(spacing: 5) { Dot(lv: .warn, size: 7)
                Text("3 件事要处理").font(Brand.F.monoMicro)
            }
            Spacer()
            Text("设计壳 v0.1 · 页面数据为夹具").font(Brand.F.monoMicro)
                .foregroundColor(Brand.C.faint)
        }
        .padding(.horizontal, 20).padding(.vertical, 6)
        .background(Brand.C.vent)
    }
}

// MARK: - 检查器

struct Inspector: View {
    @EnvironmentObject var st: AppState

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("检查器").font(Brand.F.caption).foregroundColor(Brand.C.muted)
                Spacer()
                Text("⌥⌘I").font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
            }
            .padding(.horizontal, 16).padding(.vertical, 10)

            ScrollView {
                if let key = st.sel {
                    VStack(alignment: .leading, spacing: 12) {
                        Text(key.components(separatedBy: "·").last ?? key)
                            .font(Brand.F.h4).foregroundColor(Brand.C.ink)
                            .lineLimit(2)
                        Text("选中于 \(st.mod) · 第 \(st.tabs[st.mod] ?? 0) 页")
                            .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                        Card("这一项的来路") {
                            KV(k: "出处", v: "核心实采 status --json")
                            KV(k: "更新于", v: "12:58:51")
                            KV(k: "采样耗时", v: "0.41 s")
                        }
                        Card("能对它做什么") {
                            VStack(alignment: .leading, spacing: 10) {
                                Btn(text: "查看详情", action: {})
                                Btn(text: "复制", action: {})
                                Text("危险动作在这一版只画不接；落地时按设计文档逐项接动作闸。")
                                    .font(Brand.F.caption).foregroundColor(Brand.C.muted)
                                    .lineSpacing(Brand.L.caption)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                } else {
                    VStack(alignment: .leading, spacing: 12) {
                        Text("没有选中项").font(Brand.F.h4).foregroundColor(Brand.C.ink)
                        Card("检查器在等什么") {
                            Text("点任意表格的一行，这里就出现：这一项的实测数字、出处（哪条命令哪次采样）、以及能对它做的动作。")
                                .font(Brand.F.note).foregroundColor(Brand.C.muted)
                                .lineSpacing(Brand.L.note)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        Card("快捷键") {
                            KV(k: "切模块", v: "⌘1 ~ ⌘0")
                            KV(k: "命令面板", v: "⌘K")
                            KV(k: "重读", v: "⌘R")
                            KV(k: "检查器", v: "⌥⌘I")
                        }
                    }
                    .padding(.horizontal, 16)
                }
            }
        }
        .background(Brand.C.canvas)
    }
}

// MARK: - 命令面板（⌘K）

struct Palette: View {
    @EnvironmentObject var st: AppState
    @State private var q = ""

    private struct Hit: Identifiable {
        let id = UUID()
        let mid: String
        let modName: String
        let page: String
        let idx: Int
    }

    private var hits: [Hit] {
        var all: [Hit] = []
        for m in Mods.all {
            for (i, p) in m.pages.enumerated() {
                all.append(Hit(mid: m.id, modName: m.name, page: p, idx: i))
            }
        }
        if q.isEmpty { return all }
        return all.filter { $0.modName.localizedCaseInsensitiveContains(q)
            || $0.page.localizedCaseInsensitiveContains(q) }
    }

    var body: some View {
        ZStack {
            Color.black.opacity(0.25).onTapGesture { st.paletteOn = false }
            VStack(spacing: 0) {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass").foregroundColor(Brand.C.muted)
                    TextField("跳到模块或子页…", text: $q)
                        .textFieldStyle(.plain).font(Brand.F.body)
                }
                .padding(.horizontal, 16).padding(.vertical, 12)
                Rectangle().fill(Brand.C.lineSoft).frame(height: 1)
                ScrollView {
                    ForEach(hits.prefix(12)) { h in
                        HStack {
                            Text(h.modName).font(Brand.F.label).foregroundColor(Brand.C.ink)
                                .frame(width: 56, alignment: .leading)
                            Text(h.page).font(Brand.F.label).foregroundColor(Brand.C.muted)
                            Spacer()
                            Text("⏎").font(Brand.F.monoMicro).foregroundColor(Brand.C.faint)
                        }
                        .padding(.horizontal, 16).padding(.vertical, 7)
                        .contentShape(Rectangle())
                        .onTapGesture {
                            st.paletteOn = false
                            st.remoteMode = "list"
                            st.go(h.mid, h.idx)
                        }
                    }
                }
                .frame(maxHeight: 320)
            }
            .background(Brand.C.card)
            .cornerRadius(Brand.M.radiusCard)
            .shadow(color: Color.black.opacity(0.2), radius: 18, y: 4)
            .frame(width: 520)
            .padding(.top, 80)
        }
    }
}
