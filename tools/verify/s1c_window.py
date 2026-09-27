#!/usr/bin/env python3
# 主窗口判据（s1c.sh 第 6 节）：只吃探针从**渲染像素**上读回来的数，不吃代码里写的字。
#
# 每处采色探针印的是 "<实测>/<外部规格换算到同一空间>"：两边同一把尺子，差多少才是真差多少。
# 期望值的出处是 05-网站/packages/brand/src/tokens.ts（由 s1c.sh 经环境变量传进来），
# 不是 ui/macos/Sources/Brand.swift —— 让被验的东西自己出题，改成纯黑也照样绿。
#
# 容差不拍脑袋给：同一输入连跑两遍，量出本机渲染抖动，容差 = 抖动 + 2。
# 打印协议（s1c.sh 按前缀分派）：OK <一句> / BAD <一句> / INFO <一句>。
import os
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


def num(d, key, default=0):
    try:
        return int(float(d.get(key, default)))
    except ValueError:
        return default


def main(p1, p2, spec, b1=None, b2=None, gp1=None, gp2=None):
    if "window" not in p1:
        bad("探针没写出读数（文件里连 window= 都没有）：这一节后面每一条都是空的")
        return
    info("期望值出处（tokens.ts，sRGB）："
         + " ".join("%s=%s" % (k, v) for k, v in sorted(spec.items())))

    if p1.get("window") != "shown":
        bad("窗口没由代码开出来：window=%s" % p1.get("window", "无"))
    else:
        ok("主窗口是由代码开出来的（不需要人点）")

    v = num(p1, "views")
    (ok if v >= 50 else bad)("视图树 %d 个（≥50 才算真铺出来；空树时下面每个数都会「看着对」）" % v)

    w, h = num(p1, "frame_w"), num(p1, "frame_h")
    (ok if (w, h) == (1040, 720) else bad)("窗口 %dx%d（规格 §6 起屏 1040×720）" % (w, h))

    # nav_done 的期望值来自能力矩阵里标了「做完了」的那几组，由 s1c.sh 把它自己那份
    # 「逐页开壳要跑的组」的个数经 STEWARD_NAV_DONE 传过来 —— 既不是从代码里的 done: true 数出来的
    # （让被验的东西自己出题，导航吹成什么样都算对），也不是这里再抄一份数字（两处各抄一遍，
    # 加一组就得改两处：F 组进来的这一轮，§7 已经按八组在跑，这里还按 7 报红）。
    want_done_raw = os.environ.get("STEWARD_NAV_DONE", "")
    try:
        want_done = int(want_done_raw)
    except ValueError:
        bad("nav_done 没有可用的期望值（STEWARD_NAV_DONE=%r）：这一条等于没判" % want_done_raw)
        want_done = -1
    for key, want in (("nav_items", 10), ("nav_done", want_done), ("surface_lines", 4)):
        got = num(p1, key, -1)
        (ok if got == want else bad)("%s=%d（应为 %d）" % (key, got, want))

    if p1.get("error"):
        bad("核心读数报错：%s —— 台面上的数就都不是实测值" % p1["error"])
    else:
        ok("台面四格按核心读数渲染（error= 为空）")

    # 溢出：铺面必须待在宿主里。左栏被推到负 x、台面被切在窗外，都只能量出来。
    # frames 的格式是 "name=x,yxWxH"，逗号在值里也出现，所以整串按正则抠，不走 kv()。
    # 两页各查一遍：G 页那一颗主按钮搬过去之后，它的铺面就只在 G 页量得到。
    pages = [("A 页", p1)]
    if gp1 is not None:
        pages.append(("G 页", gp1))
    for label, pv in pages:
        content = pv.get("content", "")
        cw = int(content.split("x")[0]) if "x" in content else 0
        over = []
        found = re.findall(r"([a-zA-Z][-\w]*)=(-?\d+),(-?\d+)x(\d+)x(\d+)", pv.get("frames", ""))
        if not found:
            bad("%s frames 一个读数都没有（%s）：溢出判据是空的" % (label, pv.get("frames", "无") or "无"))
        for name, xs, ys, ws, hs in found:
            x, fw = int(xs), int(ws)
            if x < 0 or (cw and x + fw > cw + 1):
                over.append("%s x=%d 宽=%d（宿主宽 %d）" % (name, x, fw, cw))
        if over:
            bad("%s 有面铺到窗外（SwiftUI 按内容的理想宽把布局铺走了）：" % label + "；".join(over))
        elif found:
            ok("%s %d 处铺面都在宿主宽度内（content=%s）" % (label, len(found), content or "读不到"))

    spots1, spots2 = kv(p1.get("colors")), kv(p2.get("colors"))
    # 主行动那颗（曦金底）现在住在 G 页，所以四块面分两页采：
    # A 页有台面/左栏/卡片与那两颗状态灯，G 页有 mainAction。
    # 少跑一页就是有一块面没人回读 —— 那一格要红，不许拿另一页的数顶上。
    gspots1 = kv(gp1.get("colors")) if gp1 is not None else {}
    gspots2 = kv(gp2.get("colors")) if gp2 is not None else {}
    jitter = 0
    # 抖动按"这一趟里所有按同一把尺子量的两处"一起测：标志探针量的是自己那两笔，
    # 不并进来的话它的容差就只能靠窗口那边猜。
    merged1 = dict(spots1)
    merged2 = dict(spots2)
    merged1.update(gspots1)
    merged2.update(gspots2)
    if b1 is not None:
        marks1 = {k: v for k, v in b1.items() if k.startswith("mark_")}
        merged1.update(marks1)
        if b2 is not None:
            merged2.update({k: v for k, v in b2.items() if k.startswith("mark_")})
    for name, val in merged1.items():
        other = merged2.get(name, "")
        if "/" not in val or "/" not in other:
            continue
        try:
            c1, c2 = rgb(val.split("/")[0]), rgb(other.split("/")[0])
        except ValueError:
            continue
        jitter = max(jitter, max(abs(a - b) for a, b in zip(c1, c2)))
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
        d = max(abs(a - b) for a, b in zip(g, e))
        if d > tol:
            bad("%s 实测 %s，品牌真源要 %s（最大通道差 %d > 容差 %d）" % (name, got, exp, d, tol))
        else:
            ok("%s 实测 %s ＝ 真源 %s（通道差 %d ≤ %d）" % (name, got, exp, d, tol))
        return got

    faces = (("deck", spots1, "A 页"), ("sidebar", spots1, "A 页"),
             ("card", spots1, "A 页"), ("mainAction", gspots1, "G 页"))
    for name, src, page in faces:
        r = src.get(name)
        if not src:
            bad("%s 住在 %s，那一页的探针一个采色都没出：这块面这一趟没人从像素回读" % (name, page))
        elif r is None:
            bad("探针没报 %s 的采色（%s）：这块面没铺上，或者身份丢了" % (name, page))
        elif r in ("missing", "unavailable"):
            bad("%s 采不到（%s）：按身份找不到这块面" % (name, r))
        elif "无规格" in r or "无换算" in r:
            bad("%s 没有外部规格（%s）：不许拿代码里的值补上" % (name, r))
        else:
            check(name, r)
    if len(spots1) < 3:
        bad("A 页采色点只报了 %d 处，应为 3 处（台面/左栏/卡片；mainAction 在 G 页，另算）"
            % len(spots1))

    # 标志自采：曦那一笔走的是 Brand.C.xi（SwiftUI 那支），主按钮走 xiRaw，两处不同源。
    # 上一批的变异（把 xi 写成绀）第 6 节四条全绿 —— 覆盖洞就在这儿补。
    if b1 is None:
        bad("没跑标志探针：Brand.C.xi 这一支没人从像素回读")
    else:
        for name in ("mark_xi", "mark_gan"):
            r = b1.get(name)
            if r is None:
                bad("标志探针没报 %s（探针自己塌了，不是判据没过）" % name)
            elif r in ("unavailable",) or "无规格" in r or "无换算" in r:
                bad("%s 采不到或没外部规格：%s" % (name, r))
            else:
                check(name, r)
        x = (b1.get("mark_xi") or "").split("/")[0]
        g = (b1.get("mark_gan") or "").split("/")[0]
        if len(x) == 6 and len(g) == 6:
            if x == g:
                bad("标志上曦与绀读出同一个色（%s）：那一笔光没了，或者整张标志只铺了一支色" % x)
            else:
                ok("标志上曦（%s）与绀（%s）是两种颜色" % (x, g))
        else:
            bad("标志两色有一个没采到（曦=%s 绀=%s）：同色判据没跑成，不许算过" % (x or "无", g or "无"))

    dots_raw = p1.get("stateDots")
    dots = kv(dots_raw)
    if not dots_raw or dots_raw == "none":
        bad("一个状态点都没采到：界面把灯撤了，空读数不等于都对了")
    else:
        want = {"state-lid", "state-ledger"}
        if set(dots) != want:
            bad("状态点集合是 %s，应为 %s（替身核心喂「保护中 + 有未还原台账」，两颗都必须在）"
                % (sorted(dots), sorted(want)))
        gold = gspots1.get("mainAction", "").split("/")[0]
        for name in sorted(dots):
            r = dots[name]
            if "无规格" in r or r in ("missing", "unavailable"):
                bad("%s 采不到或没规格：%s" % (name, r))
                continue
            got = check(name, r)
            if got and gold and got == gold:
                bad("%s 与主按钮同色（%s）：手册禁曦金作状态色" % (name, got))

    for key, label in (("fontTitle", "标题字"), ("fontMono", "等宽数据字")):
        r = p1.get(key, "读不到")
        if r.startswith("ok:"):
            ok("%s真源家族已生效：%s" % (label, r))
        else:
            # 裸二进制（不经 open 起包）注册不到随包字体，这一档只打印不判红。
            info("%s走的是回退：%s（打包跑才算带上随包字体）" % (label, r))


if __name__ == "__main__":
    if len(sys.argv) not in (4, 6, 8):
        print("用法：s1c_window.py <A页探针1> <A页探针2> <色规格> "
              "[<标志探针1> <标志探针2> [<G页探针1> <G页探针2>]]")
        sys.exit(2)
    a = sys.argv[1:]
    main(parse(a[0]), parse(a[1]), kv(a[2]),
         parse(a[3]) if len(a) > 3 else None,
         parse(a[4]) if len(a) > 4 else None,
         parse(a[6]) if len(a) > 6 else None,
         parse(a[7]) if len(a) > 7 else None)
