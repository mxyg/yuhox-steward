import SwiftUI

// 品牌 token 唯一真源。抄自 05-网站/packages/brand/src/tokens.ts 与 app.css 的字阶 ——
// 那是界面侧的真源；08-品牌资产/色板.py 服务印刷与图形资产，同名字段值不同，别从那儿抄。
//
// 这里只许有值，不许有判据（判据在 Status.swift），也不许有视图。
// 色值十六进制数在本文件之外出现＝破口，验收脚本按这个 grep。
enum Brand {
    enum C {
        // 值只写一遍：带 Raw 的几支，SwiftUI 的 Color 与铺面用的 NSColor 都从同一个 UInt32 派生。
        // 为什么单列 Raw：探针采色走的是**按视图身份找 AppKit 视图、读它自己的像素**，
        // 那一条路要 UInt32。判据读的是渲染结果，不是这里写的字。
        static let gan = Color(hex: 0x1F3557)        // 绀：结构与正文墨色基准
        static let xiRaw: UInt32 = 0xE8A33D          // 曦金：唯一的强调色。禁作状态色
        static let xi = Color(hex: xiRaw)            // 同一支的两个门面：SwiftUI 侧走这条
        static let xiLit = Color(hex: 0xF2B75C)      // 深底上的曦金
        static let xiInk = Color(hex: 0x92610D)      // 浅底上的曦金字
        static let onXiRaw: UInt32 = 0x101B2E        // 曦金底上的字（AppKit 那颗按钮要 Raw）
        static let onXi = Color(hex: onXiRaw)        // 曦金底上的字
        static let ink = Color(hex: 0x101B2E)
        static let ink2Raw: UInt32 = 0x33496B
        static let ink2 = Color(hex: ink2Raw)
        static let mutedRaw: UInt32 = 0x5B6980
        static let muted = Color(hex: mutedRaw)
        static let faint = Color(hex: faintRaw)
        // 悬浮球那几支也要 Raw：球的判据读的是它自己画出来的像素（探针把球面采成位图），
        // 按视图身份采色那一条路要 UInt32。理由同 shaftRaw，别处再写一遍十六进制就算破口。
        static let lineRaw: UInt32 = 0xCBD5E1
        static let line = Color(hex: lineRaw)
        static let paperRaw: UInt32 = 0xE8EDF4
        static let faintRaw: UInt32 = 0x94A3B8
        static let lineSoft = Color(hex: 0xE2E8F0)
        static let lineStrong = Color(hex: 0xA6BBDB)
        static let canvas = Color(hex: 0xF7F9FC)     // 窗口底
        static let cardRaw: UInt32 = 0xFFFFFF        // 卡片面（探针采它）
        static let card = Color(hex: cardRaw)
        static let sunkenRaw: UInt32 = 0xEEF2F8      // 陷进去的面（读数槽；菜单栏面板的小槽同用它）
        static let sunken = Color(hex: sunkenRaw)    // 陷进去的面（读数槽）
        static let vent = Color(hex: 0xF0F2F6)
        static let paper = Color(hex: paperRaw)
        // 深底（台面/左栏）上的正文。品牌里这一档就叫 paper：
        // 05-网站 的 bg-shaft 一律配 text-paper（parts.tsx:33、AuthApp.tsx:112），
        // 次级字配 faint。onXi 是曦金底上的墨，压到深底上读不出来（截图实测）。
        static let inkLit = paper
        static let shaftRaw: UInt32 = 0x14233C       // 台面深底（探针采它）
        static let shaft = Color(hex: shaftRaw)
        static let shaft2Raw: UInt32 = 0x1A2C4A      // 深底上的次级块（左栏选中那一行）
        static let shaft2 = Color(hex: shaft2Raw)
        // 状态三档同样单列 Raw：状态点是真 NSView 铺的面，探针要采它的像素。
        // 曦金不许进这一档（手册：曦金禁作状态色）—— 探针采到 E8A33D 就是红的。
        static let okRaw: UInt32 = 0x1E9E6A
        static let ok = Color(hex: okRaw)
        static let warnRaw: UInt32 = 0xE8730C
        static let warn = Color(hex: warnRaw)
        static let alarmRaw: UInt32 = 0xC0392B
        static let alarm = Color(hex: alarmRaw)
        static let alarmLit = Color(hex: alarmLitRaw)   // 深底上的告警（app.css 的 --color-alarm-lit）
        static let alarmLitRaw: UInt32 = 0xF0A8A0
    }

    // 字号只有这一处数字（app.css 的 --text-*，11 档）；Font 与行高都从这里派生。
    enum S {
        static let micro: CGFloat = 10.5     // 版本号、极小标签
        static let caption: CGFloat = 11     // 小节标题、角标
        static let note: CGFloat = 12.5      // 说明小字
        static let label: CGFloat = 13       // 密集列表
        static let ui: CGFloat = 14          // 控件文字
        static let body: CGFloat = 15        // 正文
        static let lead: CGFloat = 16.5      // 导语
        static let h4: CGFloat = 17          // 小节标题
        static let h3: CGFloat = 19          // 卡片标题
        static let display: CGFloat = 28     // 大数字
        static let hero: CGFloat = 44        // 首屏主标（界面里基本用不上）
    }

    // 界面字：正文走 Source Sans 3、标题走 Archivo、数据走 IBM Plex Mono。
    // 随包的 ttf 没注册上时 face() 回系统字 —— 但不许静默：探针会印 fallback:<实际家族>。
    enum F {
        static let micro = Brand.face(Brand.familyText, Brand.S.micro, .regular)
        static let caption = Brand.face(Brand.familyText, Brand.S.caption, .regular)
        static let note = Brand.face(Brand.familyText, Brand.S.note, .regular)
        static let label = Brand.face(Brand.familyText, Brand.S.label, .regular)
        static let ui = Brand.face(Brand.familyText, Brand.S.ui, .regular)
        static let body = Brand.face(Brand.familyText, Brand.S.body, .regular)
        static let lead = Brand.face(Brand.familyText, Brand.S.lead, .regular)
        static let h4 = Brand.face(Brand.familyTitle, Brand.S.h4, .semibold)
        static let h3 = Brand.face(Brand.familyTitle, Brand.S.h3, .semibold)
        static let display = Brand.face(Brand.familyTitle, Brand.S.display, .bold)
        static let hero = Brand.face(Brand.familyTitle, Brand.S.hero, .bold)
        // 数据一律 mono：读数在比例字里会左右跳，量值看着就不像同一把尺子量的。
        static let mono = Brand.face(Brand.familyMono, Brand.S.note, .regular)
        static let monoData = Brand.face(Brand.familyMono, Brand.S.body, .semibold)
        static let monoMicro = Brand.face(Brand.familyMono, Brand.S.micro, .regular)
    }

    static func face(_ family: String, _ size: CGFloat, _ weight: Font.Weight) -> Font {
        guard let n = NSFont(name: family, size: size) else {
            return .system(size: size, weight: weight)
        }
        return Font(n).weight(weight)
    }

    /// AppKit 那一侧的字：同一条"品牌字没注册上就退系统字"的规矩，只写一遍。
    /// 为什么单列：卡上那三颗按钮是真 NSView（SwiftUI 的按钮在这块面板里既采不到身份也点不着，
    /// 实测无障碍树 elements=0），它们要 NSFont，而 NSFont 接不了 SwiftUI 的 weight。
    static func nsFace(_ family: String, _ size: CGFloat, _ weight: NSFont.Weight) -> NSFont {
        NSFont(name: family, size: size) ?? .systemFont(ofSize: size, weight: weight)
    }

    enum NSF {
        static let caption = Brand.nsFace(Brand.familyText, Brand.S.caption, .regular)
        static let ui = Brand.nsFace(Brand.familyText, Brand.S.ui, .regular)
    }

    /// NSColor 也从同一批 Raw 出：色值在 Brand.swift 之外再写一遍就算破口（含 AppKit 侧）。
    static func ns(_ raw: UInt32, _ alpha: CGFloat = 1) -> NSColor { NSColor(hex: raw, alpha: alpha) }

    // 中文行高 ≥1.7 倍：系统字默认约 1.2 倍，SwiftUI 的 lineSpacing 是"额外加的那一段"，
    // 所以按 size*1.7-size 给。多行说明文字挤在一起最费眼，这一档不许各视图自己算。
    enum L {
        static let caption = Brand.lineSpacing(S.caption)
        static let note = Brand.lineSpacing(S.note)
        static let label = Brand.lineSpacing(S.label)
        static let ui = Brand.lineSpacing(S.ui)
        static let body = Brand.lineSpacing(S.body)
    }

    enum M {
        static let radiusCard: CGFloat = 12
        static let radiusButton: CGFloat = 8
        static let radiusBadge: CGFloat = 6
        static let padCardH: CGFloat = 20
        static let padCardV: CGFloat = 24
        static let rowHeight: CGFloat = 34
        static let gap: CGFloat = 16
        static let navWidth: CGFloat = 216
        static let cardBorder: CGFloat = 1
        static let ballDiameter: CGFloat = 80
        // 展开卡那一块面的尺寸：球只答"现在有多忙"，点开要答"谁在烧"，
        // 三名进程榜 + 守护那一句 + 卡上那两颗，260 高刚好放得下（五名连标题把底下那排挤出卡外，截图实测）。
        static let ballCardW: CGFloat = 300
        static let ballCardH: CGFloat = 260
        // 悬浮球盘面的不透明度：球要让人看出桌面在它后面，但字得读得清。
        // 0.92 是"扫一眼不打扰"那一档；这条只在球壳用，别处不许再写一遍。
        static let ballAlpha: CGFloat = 0.92
        // 主窗口起屏尺寸（规格 §6：1040×720 起，可放大）。
        static let winW: CGFloat = 1040
        static let winH: CGFloat = 720
        // 标题栏透明 + 内容顶到边上：左上那三条红绿灯占的那一条，
        // 左栏顶上必须让开，不然标志压在红绿灯底下。
        static let titleStrip: CGFloat = 30
    }

    // 间距按 16 的一倍走；视图里出现裸数字间距＝没走尺子。
    static func sp(_ n: Int) -> CGFloat { CGFloat(n) * M.gap }

    // 中文行高 ≥1.7 倍：系统字默认约 1.2 倍，SwiftUI 的 lineSpacing 是"额外加的那段"，
    // 所以按 size*1.7-size 给。行数多的说明文字挤在一起时最费眼，这一档不许各视图自己算。
    static func lineSpacing(_ size: CGFloat) -> CGFloat { size * 1.7 - size }

    // 品牌字样与标志。菜单栏那颗是代码画的剪影（Mark.swift），这里只留名字。
    static let productName = "昱弘设备管家"

    // 字体家族：Task 4 把 ttf 随包之前，这三条认不出来是常态。
    // 认不出返回 nil，由视图回退系统字，并且探针要把"这一版走的是系统回退"说出来 —— 不许静默。
    static let familyTitle = "Archivo"
    static let familyText = "Source Sans 3"
    static let familyMono = "IBM Plex Mono"

    /// 探针用：这一版**真用上了**哪一支家族。
    /// 别用 CTFontCreateWithName + CTFontCopyName 判：这台机器的 SDK 上那条属性回来是 nil，
    /// 判据会不分青红皂白一律印成 fallback:? —— 读数和真话两样都不剩。
    /// NSFont(name:) 认不出就是老老实实的 nil，所以 nil＝走了系统回退，必须说出来，不许静默。
    static func probeFont(_ family: String, size: CGFloat = 15) -> String {
        guard let n = NSFont(name: family, size: size) else { return "fallback:system" }
        let got = n.familyName ?? "?"
        return got == family ? "ok:\(got)" : "fallback:\(got)"
    }
}

// 品牌色从这一条进 SwiftUI 与 AppKit；别处再写一遍十六进制就算破口。
extension Color {
    init(hex: UInt32, alpha: Double = 1) {
        self.init(.sRGB,
                  red: Double((hex >> 16) & 0xFF) / 255,
                  green: Double((hex >> 8) & 0xFF) / 255,
                  blue: Double(hex & 0xFF) / 255,
                  opacity: alpha)
    }
}

extension NSColor {
    convenience init(hex: UInt32, alpha: CGFloat = 1) {
        self.init(srgbRed: CGFloat((hex >> 16) & 0xFF) / 255,
                  green: CGFloat((hex >> 8) & 0xFF) / 255,
                  blue: CGFloat(hex & 0xFF) / 255,
                  alpha: alpha)
    }
}
