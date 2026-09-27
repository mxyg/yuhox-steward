#!/usr/bin/env python3
# 悬浮球壳判据（s1c.sh 第 9 节）：只吃探针从**渲染像素与真实窗口**上读回来的数。
#
# 三条口径：
# 1) 采色期望值的出处是 05-网站/packages/brand/src/tokens.ts（由 s1c.sh 经 STEWARD_COLOR_SPEC
#    传进来），不是 ui/macos/Sources/Brand.swift —— 让被验的东西自己出题，改成纯黑也照样绿。
# 2) 容差不拍脑袋给：同一输入连跑两遍量出本机渲染抖动，容差 = 抖动 + 2。
# 3) 读不到＝红，不＝跳过。缺键、空文件、spec=none 一律 BAD；
#    一条判据"看着过了"但它的实测值其实和期望值同源（比如拿自己画的环当底环），
#    下面用「弧色不许等于底环色」这种不变量把它钉住。
#
# 打印协议（s1c.sh 按前缀分派）：OK <一句> / BAD <一句> / INFO <一句>。
import re
import sys


def parse(path):
    d = {}
    try:
        f = open(path, encoding="utf-8")
    except OSError as e:
        print("BAD 探针文件读不到：%s（%s）" % (path, e))
        sys.exit(0)
    with f:
        for ln in f:
            ln = ln.rstrip("\n")
            if "=" in ln:
                k, v = ln.split("=", 1)
                d.setdefault(k, v)
    return d


def kv(s):
    out = {}
    for pair in (s or "").split(","):
        if "=" in pair:
            k, v = pair.split("=", 1)
            out[k] = v
    return out


def rgb(h):
    if not re.fullmatch(r"[0-9A-Fa-f]{6}", h or ""):
        raise ValueError(h)
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


ok = lambda m: print("OK " + m)
bad = lambda m: print("BAD " + m)
info = lambda m: print("INFO " + m)


def num(d, key, default=None):
    try:
        return int(float(d.get(key, default)))
    except (TypeError, ValueError):
        return default


def main(p1, p2, spec, hides=None):
    hides = hides or {}
    if "panel" not in p1:
        bad("探针没写出读数（文件里连 panel= 都没有）：这一节后面每一条都是空的")
        return
    if not spec:
        bad("没有外部规格（spec 为空）：采色判据全部作废，不许拿代码里的值补上")
        return
    info("期望值出处（tokens.ts，sRGB）："
         + " ".join("%s=%s" % (k, v) for k, v in sorted(spec.items())))

    # === 壳本身：一颗开出来的窗口，不是一张图 ===
    if p1.get("panel") != "shown":
        bad("球没由代码开出来：panel=%s" % p1.get("panel", "无"))
    else:
        ok("球是由代码开出来的（不需要人点）")
    if num(p1, "visible", -1) != 1:
        bad("回读 isVisible=%s：开了不等于看得见" % p1.get("visible", "无"))
    else:
        ok("回读 isVisible=1（窗口自己说它在）")

    d = p1.get("diameter", "")
    if d != "80x80":
        bad("球面尺寸 %s（规格 §7 那颗球直径 80pt）" % (d or "读不到"))
    else:
        ok("球面 80×80pt")

    if num(p1, "nonactivating", -1) != 1:
        bad("styleMask 里 .nonactivatingPanel 没生效：%s —— 点一下就把别人的活打断了"
            % p1.get("nonactivating", "无"))
    else:
        ok("面板是 nonactivating 的（按下不夺整个 App 的激活态）")
    if num(p1, "becomes_key", -1) != 0:
        bad("球窗 canBecomeKey=%s：一颗悬浮读数球不该抢键盘焦点" % p1.get("becomes_key", "无"))
    else:
        ok("球窗不当 key window（键盘不抢）")

    # 窗口 alpha 与盘面 alpha 是两件事：窗口整块半透明会把字也糊掉，
    # 而"球是半透明的"这一条必须由像素（disc_alpha）来说，不由窗口属性说。
    if p1.get("window_alpha") != "1.00":
        bad("窗口 alpha=%s（规格：窗口不透明，半透明只发生在盘面那一级）"
            % p1.get("window_alpha", "无"))
    else:
        ok("窗口自身不透明（半透明那一档走像素，见 disc_alpha）")
    if num(p1, "opaque", 1) != 0:
        bad("isOpaque=%s：不铺满矩形就得关掉，否则圆外那圈会被填成实色"
            % p1.get("opaque", "无"))
    else:
        ok("isOpaque=0")

    ca = (p1.get("corner_alpha", "")).split(",")
    if len(ca) != 4 or any(c.strip() not in ("0", "0.0") for c in ca):
        bad("四角 alpha=%s（圆外必须全透，否则那是方块不是球）" % (p1.get("corner_alpha", "读不到") or "读不到"))
    else:
        ok("四角实测全透（alpha=0,0,0,0）")

    ink = num(p1, "ink_cols", -1)
    (ok if ink >= 40 else bad)("有墨列 %d（≥40 才算真画出了东西；透明窗上的空面会读 0）" % ink)

    da = num(p1, "disc_alpha", -1)
    if da < 0:
        bad("盘面 alpha 读不到：%s" % p1.get("disc_alpha", "无"))
    elif da == 255:
        bad("盘面 alpha=255：规格要它是半透明（Ball.M.ballAlpha），现在那块面是实的")
    elif da < 215 or da > 250:
        bad("盘面 alpha=%d，不在 0.92 那一档（215…250）" % da)
    else:
        ok("盘面半透明实测 alpha=%d（0.92 那一档，由像素说）" % da)

    if num(p1, "on_screen", -1) != 1:
        bad("球不在任何屏幕范围内：frame=%s" % p1.get("frame", "无"))
    else:
        ok("球落在屏幕内（frame=%s）" % p1.get("frame", "无"))

    # === 采色：预乘还原后的像素 vs tokens.ts ===
    spots1, spots2 = kv(p1.get("colors")), kv(p2.get("colors"))
    jitter = 0
    for name, val in spots1.items():
        other = spots2.get(name, "")
        if "/" not in val or "/" not in other:
            continue
        try:
            g1, g2 = rgb(val.split("/")[0]), rgb(other.split("/")[0])
        except ValueError:
            continue
        jitter = max(jitter, max(abs(a - b) for a, b in zip(g1, g2)))
    tol = jitter + 2
    info("同一输入连跑两遍的最大通道抖动=%d → 容差 %d" % (jitter, tol))

    def check(name, reading):
        """"实测/期望" 两个读数都齐才许判；缺哪个都要红，不许静默跳过。"""
        if "/" not in reading:
            bad("%s 没有两个读数（%s）：只有实测的判据就是自证" % (name, reading))
            return None
        got, exp = reading.split("/", 1)
        try:
            g, e = rgb(got), rgb(exp)
        except ValueError:
            bad("%s 读数不是三位十六进制：%s/%s" % (name, got, exp))
            return None
        dd = max(abs(a - b) for a, b in zip(g, e))
        if dd > tol:
            bad("%s 实测 %s，品牌真源要 %s（最大通道差 %d > 容差 %d）" % (name, got, exp, dd, tol))
        else:
            ok("%s 实测 %s ＝ 真源 %s（通道差 %d ≤ %d）" % (name, got, exp, dd, tol))
        return g

    want_spots = ("ball_disc", "ball_cpu", "ball_base", "ball_mem")
    got_rgb = {}
    for name in want_spots:
        r = spots1.get(name)
        if r is None:
            bad("探针没报 %s 的采色：那个采点丢了" % name)
        elif r in ("missing", "unavailable"):
            bad("%s 采不到（%s）：按几何找不到那块面" % (name, r))
        elif "无规格" in r or "无换算" in r:
            bad("%s 没有外部规格（%s）：不许拿代码里的值补上" % (name, r))
        else:
            got_rgb[name] = check(name, r)
    extra = set(spots1) - set(want_spots)
    if extra:
        bad("探针多报了没规定的采点：%s" % sorted(extra))

    # 不变量：弧不许等于底环。
    # 上一批实测到的就是这个（addArc 在 flipped 视图里把整圈画成曦金、底环一个像素不剩）：
    # 四条"对规格"的采色里有两条会同时等于曦金，只有"弧色 ≠ 底环色"能钉住它。
    def diff(a, b, why):
        ga, gb = got_rgb.get(a), got_rgb.get(b)
        if ga is None or gb is None:
            bad("%s 判不了：%s/%s 有一个没采到" % (why, a, b))
        elif ga == gb:
            bad("%s：%s 与 %s 读出同一个色 %s" % (why, a, b, "".join("%02X" % c for c in ga)))
        else:
            ok("%s（%s≠%s 实测分得开）" % (why, a, b))

    diff("ball_cpu", "ball_base", "CPU 弧必须只是环的一段，不能盖掉底环")
    diff("ball_cpu", "ball_disc", "弧不能铺满整颗盘面")
    diff("ball_mem", "ball_disc", "内存弧不能和盘面同色")

    # 曦金不许当状态色之外的用途？这里管的是另一条：盘面底色不许读成曦金。
    xi = spec.get("ball_cpu")
    if xi and got_rgb.get("ball_disc") == rgb(xi):
        bad("盘面读出来是曦金（%s）：整颗球被强调色糊满了" % xi)

    # === 拖动与焦点 ===
    if num(p1, "drag_frames", -1) != 13:
        bad("拖动期间 frame 只变了 %s 次（应为 13＝起点＋12 下每一下都跟手）"
            % p1.get("drag_frames", "读不到"))
    else:
        ok("拖动 12 下，每一帧窗口 origin 都不一样（像素级跟手，不是松手才跳）")
    if num(p1, "drag_store_mid", -1) != 0:
        bad("拖动中途就写了盘（drag_store_mid=%s）：落档只在松手那一下"
            % p1.get("drag_store_mid", "读不到"))
    else:
        ok("中途一次都不写盘")
    if num(p1, "drag_store_end", -1) != 1:
        bad("松手后没落盘（drag_store_end=%s）：位置留不住，下次开又是别处"
            % p1.get("drag_store_end", "读不到"))
    else:
        ok("松手那一下写了位置")
    if num(p1, "drag_stuck", -1) != 1:
        bad("松手后没贴边（drag_stuck=%s edge=%s）：吸附这一条没生效"
            % (p1.get("drag_stuck", "读不到"), p1.get("drag_edge", "读不到")))
    else:
        ok("松手贴到%s边（drag_edge=%s）" % (p1.get("drag_edge", "?"), p1.get("drag_edge", "?")))

    # 焦点这一条判的是"球不接手前台"，不是"全机器没人换前台"：这台机器上别的 App
    # 随时会把前台拿走（实测：探针跑着跑着前台从访达变成终端 App），那不该算球的账。
    # 钉死的是：起点必须有"别人"在前台（focus_setup）、点完之后前台不许是我们自己
    # （focus_mine 由探针报出，判据不许靠猜我们叫什么）、并且它没成为 key window。
    mine = p1.get("focus_mine", "")
    if num(p1, "focus_setup", -1) != 1:
        bad("没能把别的 App 弄成前台（focus_setup=%s）：这一条现在是自证，不算判过"
            % p1.get("focus_setup", "读不到"))
    elif not mine:
        bad("探针没报 focus_mine：判不了「球抢没抢焦点」这一条，不许靠猜我们叫什么")
    else:
        b, a = p1.get("frontmost_before", "?"), p1.get("frontmost_after", "?")
        if a in ("?", ""):
            bad("点完球前台读成「%s」：焦点去哪了都不知道，这一条不算判过" % (a or "空"))
        elif a == mine or b == mine:
            bad("点球把自己变成了前台（点前 %s、点后 %s，我们叫 %s）："
                "一颗读数球不该每次点击都打断别人" % (b, a, mine))
        else:
            ok("点一下球：前台还是别人的 App（%s），球自己没接手前台也没成为 key window" % a)
            if b != a:
                info("前台在这一跑里从「%s」换成了「%s」：机器上别的 App 动的，不是球接的手" % (b, a))
    if num(p1, "click_became_key", -1) != 0:
        bad("点一下球之后它成了 key window（click_became_key=1）")
    else:
        ok("点一下不会成为 key window")

    # === 让路（第 10 节另判；第 9 节明确传 nohide=1 表示"这一档由下一节判"） ===
    if hides.get("nohide"):
        info("让路（合盖/全屏）这一档由第 10 节判，这里没喂读数——是明确跳过的，不是没判")
    else:
        hide_criteria(hides)


def hide_criteria(hides):
    """每一趟都是三段：不藏 → 按这一档的理由藏 → 放回来。
    "藏了还得回来"和"藏得住"是两条判据，只看后者会放过一颗藏了就不见的球。"""
    def seq(tag, want_hidden, want_reason, why):
        """want_reason=None 表示"理由必须以 fullscreen: 开头"（真实检测里名字不固定）。"""
        h = hides.get(tag)
        if h is None:
            bad("%s：这一趟读数没喂进来（缺档不等于跳过）" % why)
            return
        if not any(k.startswith("hide_case_") for k in h):
            bad("%s：这一趟里没有 hide_case_ 读数，探针根本没跑注入那一档" % why)
            return
        want_visible = "0" if want_hidden == "1" else "1"

        def eq(key, want, label):
            got = h.get(key)
            if got is None:
                bad("%s：没有 %s 这一行" % (label, key))
            elif want is not None and got != want:
                bad("%s：%s 读到 %s，应为 %s" % (label, key, got, want))
            elif want is None and not got.startswith("fullscreen:"):
                bad("%s：%s 读到 %s，应为 fullscreen:<谁>" % (label, key, got))
            else:
                ok("%s：%s=%s" % (label, key, got))

        eq("hide_case_hidden", want_hidden, "%s 藏这一档" % why)
        eq("hide_case_visible", want_visible, "%s 窗口在不在" % why)
        eq("hide_case_hide_reason", want_reason, "%s 理由" % why)
        eq("hide_none_hidden", "0", "%s 起点（没理由时不许藏）" % why)
        eq("hide_none_visible", "1", "%s 起点可见" % why)
        eq("hide_back_hidden", "0", "%s 回来" % why)
        eq("hide_back_visible", "1", "%s 回来后窗口真的在" % why)

    if not hides:
        bad("一趟让路读数都没有：合盖/全屏这两条根本没判")
        return
    seq("lid", "1", "lid", "合盖")
    seq("fullscreen", "1", "fullscreen:探针注入", "全屏（注入档）")

    f = hides.get("auto-fs")
    if f is None:
        bad("正例那趟（旁边真有一颗整屏窗口）没喂进来：只有负例的话，"
            "「检测永远不亮」和「确实没有全屏」长成一个样")
    else:
        fr = f.get("fullscreen_real") or ""
        if not fr.startswith("active("):
            bad("正例没让检测亮：fullscreen_real=%s（替身窗口就在旁边整屏铺着）" % (fr or "无"))
        else:
            ok("正例：检测读到 %s" % fr)
        seq("auto-fs", "1", None, "全屏（真实检测）")

    a = hides.get("auto-none")
    if a is None:
        bad("负例那趟（日常桌面 auto）没喂进来")
    else:
        fr = a.get("fullscreen_real")
        if fr is None:
            bad("负例没有 fullscreen_real 读数")
        elif fr != "none":
            bad("日常桌面上检测读成了 %s：桌面/程序坞被误判成全屏了（噪声基线没过）" % fr)
        else:
            ok("日常桌面负例：fullscreen_real=none（没误判）")
        if a.get("hide_case_hidden") != "0":
            bad("负例这一趟球被藏了（hide_case_hidden=%s）：没全屏也该露着"
                % a.get("hide_case_hidden"))
        else:
            ok("负例这一趟球照常露着（hide_case_hidden=0）")


if __name__ == "__main__":
    args = [a for a in sys.argv[1:]]
    only_hide = "--hide-only" in args
    if only_hide:
        args.remove("--hide-only")
    if len(args) < (0 if only_hide else 4):
        print("用法：s1c_ball.py <探针1> <探针2> <色规格> [--hide-only] [档=读数文件 ...]")
        print("      s1c_ball.py --hide-only [档=读数文件 ...]")
        sys.exit(2)
    hides = {}
    rest = args
    if not only_hide:
        rest = args[3:]
    for a in rest:
        if "=" not in a:
            print("BAD 让路档写法不对（应为 档=文件）：%s" % a)
            sys.exit(0)
        tag, path = a.split("=", 1)
        if tag == "nohide":
            # 第 9 节用它明确表态："让路这一档由第 10 节判"，不是忘了喂。
            hides[tag] = {"skipped": path}
            continue
        hides[tag] = parse(path)
    if only_hide:
        hide_criteria(hides)
    else:
        main(parse(args[0]), parse(args[1]), kv(args[2]), hides)
