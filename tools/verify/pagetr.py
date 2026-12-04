#!/usr/bin/env python3
# H 页「菜单栏图标」那一张的判据：同一页的第二路（steward tray --json）换成五种形状时，
# 屏幕上这一张摆的是哪一句、铺了几格、那颗灯点不点。
#
# 为什么单独有一节，而且一档都不许省：§7 吃真核心，这台机器上那一趟永远只给
# "22 格、归属全认得、不能动手"这一种形状；而这一页真正会做错的五件事全在别的形状上：
#   1) 卡片标题那两个数拿错对象 —— 拿 items 的行数当"图标格数"。本机实测两者就不相等
#      （22 行里 1 条是整条覆盖层、1 格是 0×0 占位窗，真图标只有 20 格），
#      拿行数当格数就是把"挤走图标的东西"数进图标里。
#   2) 「能不能动手」那一对字段被界面吃掉 —— manageable 翻了，屏幕上还是那句「只做看清，不做动手」，或能动时没把核心的原话印出来。
#      这是本机会过期、Windows 那一半接上时必然过期的一类谎
#      （见记忆「界面里『后端还没做』是会过期的谎」）。
#   3) 一条格子都没读到却只印一个「0 格」—— 那是把"这一路没接通"说成"这台机器菜单栏是空的"。
#   4) 归属那一整路（/bin/ps）塌了，屏幕上只少了一句原因 —— 图标数照给，
#      人看不出那 21 格其实一家都不认得。
#   5) 核心答回来的不是 JSON —— 不许读成"0 格"，也不许留一颗灯假装判过了。
# 这五档 §7 一趟都不给（真机器上权限给着、ps 跑着、菜单栏满着），只能拿替身核心各喂一份。
#
# 读的通道都是渲染树里的真东西：
#   reads=      tray= 那一条（到了没、几条）＋ traySrc=（界面自己算的那几句话）＋ trayErr=（核心原话）
#   trayCells=  屏幕上真铺了几格（每行那颗 tray-cell- 身份的真 NSView）
#   trayNone=   「一格都没读到」那一句前面那颗点（有它才证明那句话说给人看了）
#   trayErrs=   「少了一处」那几行前面那颗点（核心送来几条原因，屏幕上就该有几行）
#   stateDots=  这一张的灯（期望色由品牌真源 tokens.ts 换算到同一色彩空间，脚本传进来）
#
# 期望的句子是**按夹具自己说的事实算的**：标题里那两个数取自夹具的 icons / owners 两个字段，
# 「不做动手」后面跟的是夹具的 manageNote 原话，「少了一处」跟的是夹具 errors 里的原话 ——
# 没有一个字是从 Swift 里抄的。只有那两句"界面无条件该说的话"（能动时那一句、
# 一格都没有时那一句）是这里立的口径，理由写在常量旁边。
import json
import os
import re
import sys

# 界面在"核心说能动、而这一页没有动手控件"时该说的那句。
# 不许印成「只做看清，不做动手」：那是替平台编的谎；也不许印成「可以动手」：
# 这一页真的没有那颗按钮。两边对不上，只能按读不到处理。
MANAGE_READY = "第三方图标可以隐藏，或关掉对应应用；苹果自带的这一版不动。"
# 一格都没读到时必须说的那句。理由：卡片标题这时候印的就是「0 格」，
# 旁边没有这一句，人只会读成"这台机器菜单栏上没东西"。
EMPTY_LINE = "一格都没读到 —— 这一句不是「这台机器菜单栏上没东西」，是哪一路没接通，看下面那句。"
DEFAULT_ROWS = 8   # 界面那句"默认版面只铺前 8 格"（PageH.swift 的 trayRowsDefault）

RE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*)=(.*)$", re.S)


def fold(s):
    """和 Shell.swift 的 oneLine 同一口径：截 120，把会顶坏 `键=值` 行语法的两个字符折成全角。"""
    return s[:120].replace("=", "＝").replace("|", "｜")


def load(path):
    if not os.path.exists(path) or os.path.getsize(path) == 0:
        return None
    out = {}
    with open(path, encoding="utf-8") as f:
        for line in f.read().splitlines():
            m = RE.match(line)
            if m:
                out[m.group(1)] = m.group(2)
    return out


def num(p, key):
    try:
        return int(p.get(key, "0"))
    except ValueError:
        return -1


def segs(reads):
    """reads 一行拆成 (tray 那一条, traySrc, trayErr)。句子自己带空格，不能按空格切，
    只能按这两个标记切；标记出现两次以上直接判坏（同一个数报两遍就是第二个答案）。
    tray= 那一条也一样：它塌了的时候带的是核心原话，原话里有空格 —— 只能切到下一个标记为止。"""
    if reads.count(" traySrc=") > 1 or reads.count(" trayErr=") > 1:
        return None, None, None, "reads 里 traySrc=/trayErr= 出现了不止一次"
    src = err = None
    rest = reads
    if " trayErr=" in rest:
        rest, err = rest.split(" trayErr=", 1)
    if " traySrc=" in rest:
        rest, src = rest.split(" traySrc=", 1)
    m = re.search(r"(?:^| )tray=(.*)$", rest)
    if not m:
        return None, src, err, "reads 里没有 tray= 那一条（这一路整个没报）"
    return m.group(1).strip(), src, err, None


def dot(dots, name="state-tray"):
    """那颗灯的读数：None＝这一档没点灯（或期望色没传进来，那是考卷坏了，脚本外面那条闸管）。"""
    for part in dots.split(","):
        if part.startswith(name + "="):
            v = part[len(name) + 1:]
            return None if v in ("missing", "无规格") else v
    return None


def expected(path):
    """由夹具算出屏幕上该出现的那几句话与格数。"""
    d = json.load(open(path, encoding="utf-8"))
    title = "菜单栏上的图标（%d 格，来自 %d 家）" % (d["icons"], d["owners"])
    if d["manageable"]:
        manage = d.get("manageNote") or MANAGE_READY
    else:
        manage = "只做看清，不做动手：" + d["manageNote"]
    parts = [title, manage]
    if not d["items"]:
        parts.append(EMPTY_LINE)
    return {
        "rows": len(d["items"]),
        "icons": d["icons"],
        "src": fold(" ‖ ".join(parts)),
        "err": fold(" ‖ ".join(d["errors"])) if d["errors"] else None,
        "errCount": len(d["errors"]),
        "cells": min(len(d["items"]), DEFAULT_ROWS),
    }


SHAPES = ("ok", "none", "can", "psfail", "nojson")


def main(argv):
    # 用法：pagetr.py <档位> <探针文件> <夹具 JSON 或 -> ...（"-"＝这一档核心答的根本不是 JSON）
    if len(argv) % 3:
        print("BAD 参数不是三一的组（档位 探针 夹具）")
        return 1
    bad = 0
    seen = {}
    for i in range(0, len(argv), 3):
        name, path, fix = argv[i], argv[i + 1], argv[i + 2]
        if name not in SHAPES:
            print("BAD 档位名 %r 不在这份判据的名单里（加了档忘了配考卷）" % name)
            bad += 1
            continue
        p = load(path)
        if p is None:
            print("BAD %s 档探针文件没内容：%s" % (name, path))
            bad += 1
            continue
        rd = p.get("reads", "")
        tray, src, err, why = segs(rd)
        seen[name] = {"probe": p, "tray": tray, "src": src}
        probs = []
        if p.get("page") != "H" or p.get("page_wanted") != "H":
            probs.append("没停在 H 页（实测 page=%s，要求 page_wanted=%s）"
                         % (p.get("page"), p.get("page_wanted")))
        if p.get("nav_items") != "10":
            probs.append("左栏只渲染出 %s 行，应为 10" % p.get("nav_items"))
        # windows 那一路钉死成同一份夹具：这一节只动 tray 那一路，
        # 别的路跟着塌会去改整页的树与控件，数出来的格数就说不清是谁的锅。
        if not rd.startswith("windows=5行 "):
            probs.append("reads 开头不是 windows=5行（窗口那一路没给同一份夹具，这一档量不到 tray）")
        if why:
            probs.append(why)
        elif fix == "-":
            if not tray.startswith("读不到(核心没答 JSON："):
                probs.append("核心答回来的不是 JSON，tray 却读成 %r —— 不许把读不懂的东西读成 0 格" % tray)
            if src is not None:
                probs.append("这一路塌了屏幕上却还算出一张卡的句子（traySrc=%r）" % src[:40])
            if num(p, "trayNone") != 0:
                probs.append("塌了那一档还摆着「一格都没读到」那一句（trayNone=%s）：那是空表档的话"
                             % p.get("trayNone"))
            if num(p, "trayCells") != 0:
                probs.append("塌了那一档屏幕上还铺着 %s 格：没有数据就不许有行" % p.get("trayCells"))
            if num(p, "trayErrs") != 0:
                probs.append("塌了那一档摆着 %s 行「少了一处」：这一档核心连 JSON 都没答对，"
                             "没有一份可以逐条报原因的读数" % p.get("trayErrs"))
            d = dot(p.get("stateDots", "none"))
            if d is None:
                probs.append("这一路塌了那颗灯却没点：屏幕上看不见「这一档读不到」")
            elif d.startswith("unavailable"):
                probs.append("那颗灯采不到像素：%s" % d)
            elif d.split("/")[0] != d.split("/")[1]:
                probs.append("这一档的灯实测 %s：塌了那一档要的是「读不到」那个色" % d)
        else:
            exp = expected(fix)
            want_rows = "0行（拿到了，但一条都没有）" if exp["rows"] == 0 else "%d行" % exp["rows"]
            if tray != want_rows:
                probs.append("tray 读成 %r，夹具那份是 %d 格，应为 %r" % (tray, exp["rows"], want_rows))
            if src is None:
                probs.append("reads 里没有 traySrc=：界面自己算的那几句话没人报回来")
            else:
                if src != exp["src"]:
                    probs.append("屏幕上那几句是 %r，按夹具算出来该是 %r" % (src[:90], exp["src"][:90]))
                if exp["rows"] != exp["icons"] and ("（%d 格" % exp["rows"]) in src:
                    probs.append("卡片标题把格子行数 %d 当成了图标格数 —— 覆盖层与 0×0 占位窗不是图标格"
                                 "（本机实测 22 行里只有 %d 格是图标）" % (exp["rows"], exp["icons"]))
            if exp["err"] is None:
                if err is not None:
                    probs.append("夹具没说少了一处，屏幕上却报了：%r" % err[:60])
            elif err is None:
                probs.append("归属那一整路塌了（夹具 errors=%r），屏幕上没有「少了一处」那一句"
                             % exp["err"][:40])
            elif exp["err"] not in err:
                probs.append("那一句少了一处写的是 %r，要带核心原话 %r" % (err[:90], exp["err"][:90]))
            # 那一行到底上没上屏：trayErr= 报的是模型里那份原话（核心送来了），
            # trayErrs 数的是渲染树里真摆出来的那一行（人看得见）。两个各管一种错法。
            if num(p, "trayErrs") != exp["errCount"]:
                probs.append("屏幕上摆的「少了一处」是 %s 行，夹具送来 %d 条原因 —— "
                             "核心把原因送到了而屏幕上一个字没摆，和整路塌了没人知道是一回事"
                             % (p.get("trayErrs"), exp["errCount"]))
            cells = num(p, "trayCells")
            if cells != exp["cells"]:
                probs.append("屏幕上铺了 %s 格，应为 %d 格（夹具 %d 格，默认版面只铺前 %d 格）"
                             % (p.get("trayCells"), exp["cells"], exp["rows"], DEFAULT_ROWS))
            nones = num(p, "trayNone")
            want_none = 1 if exp["rows"] == 0 else 0
            if nones != want_none:
                probs.append("「一格都没读到」那一句摆上树的是 %d 颗点，应为 %d 颗" % (nones, want_none))
            d = dot(p.get("stateDots", "none"))
            # 该不该点灯只有两个来源：一格都没读到，或者核心自己报了少一处。
            # 读数齐的那一档不点灯（"没事的时候不许染色吓人"），点灯的这两档必须真按读不到那个色。
            wantLit = exp["rows"] == 0 or exp["errCount"] > 0
            if wantLit and d is None:
                probs.append("这一档该点灯而那颗灯没点：标题正印着「%s」，"
                             "不点灯就是把它印成「这台机器一切正常」"
                             % ("0 格" if exp["rows"] == 0 else "%d 格" % exp["icons"]))
            elif wantLit and not d.startswith("unavailable") and d.split("/")[0] != d.split("/")[1]:
                probs.append("那颗灯实测 %s，真源的「读不到」那一档要 %s" % (d, d.split("/")[1]))
            elif wantLit and d.startswith("unavailable"):
                probs.append("那颗灯采不到像素：%s" % d)
            elif not wantLit and d is not None:
                probs.append("格子与归属都给全了，那颗灯却点了（%s）：灯不是装饰" % d)
        if probs:
            bad += 1
            print("BAD %s 档：%s" % (name, "；".join(probs)))
        else:
            print("OK %s 档：tray=%s 铺 %s 格 空表点 %s 颗 灯 %s"
                  % (name, tray, p.get("trayCells"), p.get("trayNone"),
                     dot(p.get("stateDots", "none")) or "没点"))

    # 交叉判一：能动与不能动两档屏幕上那句「动手」的话必须不同。
    # 界面要是把 manageable / manageNote 那一对字段吃了（永远印「只做看清」），两档读到同一句。
    if "ok" in seen and "can" in seen and seen["ok"]["src"] and seen["can"]["src"]:
        sa = seen["ok"]["src"].split(" ‖ ")[1:2]
        sb = seen["can"]["src"].split(" ‖ ")[1:2]
        if sa and sb and sa == sb:
            print("BAD 能动与不能动两档那句「动手」的话是同一句（%r）：那一对字段没进屏幕" % sa[0][:40])
            bad += 1
        elif sa and sb:
            print("OK 动手那句跟着字段换：不能动「%s…」／能动「%s…」" % (sa[0][:8], sb[0][:8]))
        else:
            print("BAD 能动/不能动两档有一句没报回来")
            bad += 1
    # 交叉判二：空表那一档必须比满表那一档更响（灯）。
    if "ok" in seen and "none" in seen:
        lit = dot(seen["none"]["probe"].get("stateDots", "none"))
        dark = dot(seen["ok"]["probe"].get("stateDots", "none"))
        if lit is None:
            print("BAD 空表那一档的灯没点：标题印着「0 格」，不点灯就是把没读到印成正常")
            bad += 1
        elif dark is not None:
            print("BAD 满表那一档也点了灯（%s）：两档一个响法，红灯就不是「没读到」的意思" % dark)
            bad += 1
        else:
            print("OK 空表比满表更响：满表不点灯，空表 %s" % lit.split("/")[0])
    # 五档齐不齐：这一条是给"考卷自己塌了"准备的。判据少喂一档时屏幕上不会有任何动静，
    # 它只会让 OK 那几行悄悄少一行 —— 认出了几档必须自己报出来（本机踩过识别面坏了不报错那一类）。
    missing = [s for s in SHAPES if s not in seen]
    if missing:
        print("BAD 五档只跑到 %d 档，缺 %s：缺的档不算过" % (len(seen), "、".join(missing)))
        bad += 1
    if bad == 0:
        print("INFO 这一轮认全 %d 档，各钉一句：满表只铺 %d 格 / 空表要说没读到并点灯 / "
              "能动要换一句 / 归属塌了要带核心原话并摆上屏 / 不是 JSON 走读不到"
              % (len(seen), DEFAULT_ROWS))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
