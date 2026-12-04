import AppKit
import CoreGraphics

/// 菜单栏收纳格：真隐藏第三方与没有官方开关的系统格（2026-11-26 起，替代盖板遮挡）。
///
/// 原理（对标开源 Ice 的量产做法，自己重写不抄代码）：
/// 管家在菜单栏常驻一枚「收纳格」状态项；把要藏的图标拖到收纳格**左边**（收纳区）。
/// 「藏」＝收纳格拉宽到 10000 点，收纳区被推出可视菜单栏——图标真消失，不是盖一块色板；
/// 「显」＝收回来，图标原样在收纳区里现出来。
///
/// 分工与铁律：
/// - 核心只判路线（HideStash）与记名单（route=stash），动不了别人的窗口；
/// - 拖拽用合成 CGEvent（macOS 11 起菜单栏图标原生支持拖拽重排），成不成只认
///   回读坐标（同「辅助功能挪格子」那次的教训：错误码会说谎，坐标不会）；
/// - 一格拖 3 次还不进场就认输：failed 里记下，盖板（TrayCover）接手兜底——
///   老板拍板的兜底顺序：真隐藏为主，盖板只收拖不动的尾巴。
/// - 探针（--*-probe）一律不装不跑：验收不许在老板真的菜单栏上摞东西、拖图标。
final class TrayStash {
    static let shared = TrayStash()

    /// 探针与验收不许动真菜单栏（与 TrayCover.enabled 同一道闸）。
    var enabled = true

    /// 藏＝扩格。10_000 点是 Ice 量产在用的量级：足够把收纳区推出任何一块屏的左缘，
    /// 又不至于大到让系统拒绝建窗。
    static let expandedLength: CGFloat = 10_000

    /// 一格最多拖这么多次：拖不动就换盖板，不许跟图标死磕（每回重试都在动用户的光标）。
    static let maxAttempts = 3

    private var item: NSStatusItem?
    private(set) var expanded = false
    /// 已收进收纳区的格子：key → 记下的原位（显示回来时拖回这里）。
    private var ledger: [String: StashRecord] = [:]
    /// 拖不动的格子（本次会话）：盖板接手，本会话不再试。
    private var failed: Set<String> = []
    private var attempts: [String: Int] = [:]
    /// 同一时间只跑一趟拖拽：两格一起拖会互相把对方的目标位挤走。
    private var working = false

    static let expandedKey = "trayStashExpanded"
    static let ledgerKey = "trayStashLedger"

    struct StashRecord: Codable {
        let key: String
        let owner: String
        let homeX: Int
        let homeY: Int
        let homeW: Int
        let homeH: Int
    }

    private init() {
        expanded = UserDefaults.standard.bool(forKey: Self.expandedKey)
        ledger = Self.loadLedger()
    }

    // MARK: 安装与状态项

    /// 在菜单栏上装收纳格。探针模式下绝不调用。
    func install() {
        guard enabled, item == nil else { return }
        let it = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        it.button?.image = Self.icon()
        it.button?.imageScaling = .scaleProportionallyDown
        it.button?.toolTip = "管家收纳区：藏起来的图标都在这里。点一下临时显示，再点一下收回去。"
        it.button?.target = self
        it.button?.action = #selector(toggleReveal)
        it.button?.sendAction(on: [.leftMouseUp, .rightMouseUp])
        item = it
        applyLength()
    }

    /// 单色剪影 + isTemplate：跟主格同一套规矩，深浅菜单栏由系统染色。
    private static func icon() -> NSImage? {
        let img = NSImage(systemSymbolName: "tray.2", accessibilityDescription: "管家收纳区")
        return img
    }

    @objc func toggleReveal() {
        guard enabled, item != nil, !ledger.isEmpty || expanded else { return }
        setExpanded(!expanded)
        // 展开态点了要显出来；收回去则是接着藏。两种都走同一条路，不另起第二份状态。
    }

    private func setExpanded(_ on: Bool) {
        guard on != expanded else { return }
        expanded = on
        UserDefaults.standard.set(on, forKey: Self.expandedKey)
        applyLength()
    }

    private func applyLength() {
        guard let it = item, let b = it.button else { return }
        it.length = expanded ? Self.expandedLength : NSStatusItem.squareLength
        if expanded {
            // 扩格时那枚图标自己也要退场：一条空白的菜单栏底色，不压别人的图标。
            b.image = nil
            b.isHighlighted = false
        } else {
            b.image = Self.icon()
        }
    }

    // MARK: 名单同步（唯一的对外入口）

    /// 每份核心盘点进来都对一遍：名单要收而没收的拖进去，名单放掉而还在收纳区的拖回原位。
    /// 主线程进、后台干活、主线程收尾；报告没有、没装格、探针模式都直接退。
    func sync(items: [TrayRow], axTrusted: Bool) {
        guard enabled, item != nil, working == false else { return }
        var roster = Set<String>()
        for it in items where it.hidden && it.route == "stash" && !it.key.isEmpty {
            roster.insert(it.key)
        }
        let toRelease = ledger.keys.filter { !roster.contains($0) }
        let toStash = items.filter {
            roster.contains($0.key) && ledger[$0.key] == nil && !failed.contains($0.key)
                && !$0.phantom && $0.w >= 16 && $0.h >= 16 && $0.pid > 0
        }
        guard !toStash.isEmpty || !toRelease.isEmpty else {
            // 没活干时把扩格状态对齐台账：收纳区空了还扩着格，等于白遮半条菜单栏。
            let want = !ledger.isEmpty
            if want != expanded { setExpanded(want) }
            return
        }
        working = true
        DispatchQueue.global(qos: .utility).async { [weak self] in
            guard let self else { return }
            self.work(toStash: toStash, toRelease: toRelease, axTrusted: axTrusted)
            DispatchQueue.main.async {
                self.working = false
                let want = !self.ledger.isEmpty
                if want != self.expanded { self.setExpanded(want) }
            }
        }
    }

    /// 盖板那边的问话：这格归不归收纳区管（归的话盖板不许碰）。
    func wantsStash(_ key: String) -> Bool {
        enabled && !failed.contains(key)
    }

    // MARK: 后台那一趟

    private func work(toStash: [TrayRow], toRelease: [String], axTrusted: Bool) {
        // 没放行辅助功能就没有合成事件：这格留给盖板兜底，不硬来。
        guard axTrusted else {
            for it in toStash { fail(it.key) }
            return
        }
        for row in toStash {
            if ledger[row.key] != nil { continue }
            // 先记原位再动手：拖砸了也要有地方可回。
            let home = StashRecord(
                key: row.key, owner: row.owner,
                homeX: row.x, homeY: row.y, homeW: row.w, homeH: row.h)
            let dst = stashTarget(width: CGFloat(row.w))
            guard let dst else { fail(row.key); continue }
            let src = CGPoint(x: CGFloat(row.x) + CGFloat(row.w) / 2,
                              y: CGFloat(row.y) + CGFloat(row.h) / 2)
            if drag(from: src, to: dst, pid: pid_t(row.pid)),
               verify(key: row.key, nearX: Int(dst.x) - row.w / 2, tolerance: 48) {
                ledger[row.key] = home
                saveLedger()
                attempts[row.key] = 0
            } else {
                fail(row.key)
            }
        }
        for key in toRelease {
            guard let rec = ledger[key] else { continue }
            // 先收格：目标原位多半在屏内，扩着格拖回去坐标全是对不上的。
            if expanded { awaitMain { self.setExpanded(false) } }
            usleep(400_000)
            // 面上的现位要从核心重新读：报告进来那刻它可能还在收纳区里。
            guard let now = liveRow(key: key) else {
                // 这一刻看不见它（应用刚退之类）：名单已经放掉，台账留着下次再拖，
                // 不许就此弄丢 —— 下一趟 sync 还会来领这条。
                break
            }
            let dstX = CGFloat(rec.homeX) + CGFloat(rec.homeW) / 2
            let dstY = CGFloat(rec.homeY) + CGFloat(rec.homeH) / 2
            let src = CGPoint(x: CGFloat(now.x) + CGFloat(now.w) / 2,
                              y: CGFloat(now.y) + CGFloat(now.h) / 2)
            if drag(from: src, to: CGPoint(x: dstX, y: dstY), pid: pid_t(now.pid)),
               verify(key: key, nearX: rec.homeX, tolerance: 48) {
                ledger.removeValue(forKey: key)
                saveLedger()
            } else {
                // 拖不回原位就先把台账记上失败：图标留在收纳区里看得见，比拖丢了强。
                // 名单已放掉，盖板不会接手（盖板只管名单里还有的），这条允许下次再试。
                break
            }
        }
    }

    private func fail(_ key: String) {
        let n = (attempts[key] ?? 0) + 1
        attempts[key] = n
        if n >= Self.maxAttempts {
            failed.insert(key)   // 盖板接手兜底（老板拍板的顺序）
        }
    }

    /// 收纳区里的落点：收纳格左缘往左半个图标宽再留 2 点。
    private func stashTarget(width: CGFloat) -> CGPoint? {
        guard let b = item?.button?.window?.frame,
              let main = NSScreen.screens.first(where: { $0.frame.origin == .zero }) else { return nil }
        // AppKit 原点在主屏左下；CG 全局坐标原点在左上 —— 同 TrayCover 那套换算，反向。
        let cgY = main.frame.height - b.maxY - b.height / 2
        return CGPoint(x: b.minX - width / 2 - 2, y: cgY)
    }

    private func liveRow(key: String) -> TrayRow? {
        if case .value(let rep) = Core.tray() {
            return rep.items.first { $0.key == key && !$0.phantom && $0.shape == "一格图标" }
        }
        return nil
    }

    private func verify(key: String, nearX: Int, tolerance: Int) -> Bool {
        for _ in 0..<5 {
            usleep(350_000)
            if let row = liveRow(key: key), abs(row.x - nearX) <= tolerance {
                return true
            }
        }
        return false
    }

    private func awaitMain(_ body: @escaping () -> Void) {
        if Thread.isMainThread { body() } else { DispatchQueue.main.sync(execute: body) }
    }

    // MARK: 合成拖拽

    /// 合成一次按住-拖动-松手（macOS 11 起菜单栏图标不用按 ⌘ 就能这样重排）。
    /// eventTargetUnixProcessID 指到图标主人家：让点击真正落进那一格的窗口，
    /// 而不是被菜单栏自己吞掉（Ice 处理同一处坑的量产结论）。
    private func drag(from src: CGPoint, to dst: CGPoint, pid: pid_t) -> Bool {
        let saved = CGEvent(source: nil)?.location ?? src
        func post(_ type: CGEventType, at p: CGPoint) -> Bool {
            guard let e = CGEvent(mouseEventSource: nil, mouseType: type,
                                  mouseCursorPosition: p, mouseButton: .left) else { return false }
            e.setIntegerValueField(.eventTargetUnixProcessID, value: Int64(pid))
            e.post(tap: .cghidEventTap)
            return true
        }
        guard post(.mouseMoved, at: src) else { return false }
        usleep(80_000)
        guard post(.leftMouseDown, at: src) else { return false }
        usleep(160_000)
        let steps = 14
        for i in 1...steps {
            let t = CGFloat(i) / CGFloat(steps)
            let p = CGPoint(x: src.x + (dst.x - src.x) * t, y: src.y + (dst.y - src.y) * t)
            guard post(.leftMouseDragged, at: p) else { return false }
            usleep(18_000)
        }
        usleep(140_000)
        guard post(.leftMouseUp, at: dst) else { return false }
        // 光标还给用户：拖拽借道真光标，走完必须原路送回（差一个点人都能察觉）。
        CGWarpMouseCursorPosition(saved)
        CGAssociateMouseAndMouseCursorPosition(boolean_t(truncating: true))
        return true
    }

    // MARK: 台账存取

    private static func loadLedger() -> [String: StashRecord] {
        guard let data = UserDefaults.standard.data(forKey: ledgerKey),
              let list = try? JSONDecoder().decode([StashRecord].self, from: data) else { return [:] }
        var out: [String: StashRecord] = [:]
        for r in list where !r.key.isEmpty { out[r.key] = r }
        return out
    }

    private func saveLedger() {
        let list = Array(ledger.values)
        if let data = try? JSONEncoder().encode(list) {
            UserDefaults.standard.set(data, forKey: Self.ledgerKey)
        }
    }
}
