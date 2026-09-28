#!/usr/bin/env python3
# C 页「空间与垃圾」那四档形状的判据：核心那份报告长成不同形状时，屏幕上摆的是哪一张卡。
#
# 为什么单独有一节，而且一档都不许省：这一页的真核心只有一条路（disk --json 读上一趟存的实测），
# §7 拿真核心跑的时候它给的是哪一种，取决于**这台机器扫没扫过** —— 同一份考卷在一台扫过的机器上
# 和一台没扫过的机器上过的是两档。而这一页最容易做错的两件事恰好都长在"另一种形状"上：
#   1) 没扫过时把空表摆出来，旁边印一句"敢动手的 0 格" —— 那是"这台机器很干净"的谎；
#   2) 扫完了确实什么都没找到时，又把它当成"还没扫过"，那颗"扫一趟"白占着版面。
# 这两种形状真机器一趟都不给（给的是其中一种），只能靠替身核心喂。
#
# 读数吃的是渲染树里的真东西：
#   reads=   核心那份到没到、几条、以及「这一页的数是哪来的」（diskScan= 那一条）
#   ctl_c=   这一页真带 ctl-c- 身份的自绘控件数：表摆出来时是 重新扫/查重复/移进废纸篓 那一排，
#            「还没数」那张卡上只有"扫一趟"一颗，塌了时只有"再读一次"一颗
#   views=   整棵视图树：没扫过那张卡比四张表薄得多，这一档也要落成一个数
import re
import sys

# 每档要的东西。期望值的出处分两类，分开说清：
#   reads 前缀 —— 抄的是这份夹具自己带的事实（hasScan / fromCache / 有没有 JSON），外加 Shell.swift
#                  那一句 `one("disk") { entries + large }`：行数是那张表加那一大文件清单，
#                  不是只数表（这一条一开始我按"表里 5 行"出题，实测打回来是 7 行）；
#   ctl_c 上下界 —— 抄的是 PageBC.swift 里那两张卡各自摆几颗按钮：表那一档是 重新扫 / 查一次重复 /
#                  移进废纸篓 再加每个大文件一颗"在访达里显示"，单卡那一档只有一颗；
#   views 下界 —— 2026-09-28 那一跑的真读数（cached 209 / noscan 121 / clean 371 / nojson 98），
#                  留的是余量，不是猜的。nojson 的下界给得低是故意的：塌了那张卡本来就比
#                  「什么都没铺」那棵树（实测 102）还薄，那一档靠 reads 与 ctl_c 认，不靠树厚。
EXPECT = {
    # 有上一趟的实测：四张表都在，出处那一行印的是"上一趟扫描（几点，多久以前）"。
    "cached": {"reads": "disk=7行", "scan": "上一趟", "ctl_min": 3, "views_min": 150, "why":
               "读的是缓存那份：表要摆全，控件至少有 重新扫 / 查一次重复 / 移进废纸篓 那一排"},
    # 这台机器还没扫过：不摆空表，只摆"这张表还没数"那张卡 + 一颗"扫一趟"。
    # 这一档的 reads 里 disk= 是 0 行，但它不是事故 —— 区别全在 diskScan= 那一条上。
    "noscan": {"reads": "disk=0行", "scan": "没扫过", "ctl_min": 1, "ctl_max": 1, "views_min": 110, "why":
               "还没扫过：一张卡一颗按钮，不许有勾选框、不许有『敢动手的 0 格』那种空表"},
    # 扫完了、几乎什么都没找到：那是一次实测（30 行里 28 行是 0 字节），不是"还没扫"。
    # 这一档专治把"干净的机器"读成"还没数"的反向错。
    "clean": {"reads": "disk=30行", "scan": "刚扫的", "ctl_min": 3, "views_min": 300, "why":
              "扫完但表里几乎没有东西：仍然摆表、仍然给重新扫那一排，不许退化成『还没数』那张卡"},
    # 核心答回来的不是 JSON：走"读不到"那条路，屏幕上只留一颗"再读一次"。
    "nojson": {"reads": "disk=读不到", "scan": "", "ctl_min": 1, "ctl_max": 1, "views_min": 90, "why":
               "报告塌了：只许印『读不到』加一句再读一次，不许把塌了当『还没扫过』（那是两件事）"},
}

RE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*)=(.*)$", re.S)


def load(path):
    try:
        text = open(path, encoding="utf-8").read()
    except OSError as e:
        return None, "读不到探针文件：%s" % e
    if not text.strip():
        return None, "探针文件是空的（界面没写出任何读数）"
    out = {}
    for line in text.splitlines():
        m = RE.match(line)
        if m:
            out[m.group(1)] = m.group(2)
    return out, None


def main():
    names = sys.argv[1::2]
    paths = sys.argv[2::2]
    if len(names) != len(paths) or not names:
        print("BAD 参数不是成对的 档位名 文件路径")
        return 1
    bad = 0
    for name, path in zip(names, paths):
        want = EXPECT.get(name)
        if want is None:
            print("BAD 这一档（%s）没有考卷：加了夹具忘了加判据" % name)
            bad += 1
            continue
        p, err = load(path)
        if err:
            print("BAD %s 档：%s" % (name, err))
            bad += 1
            continue
        rd = p.get("reads", "")
        cc = p.get("ctl_c", "")
        vw = p.get("views", "")
        probs = []
        if p.get("page") != "C":
            probs.append("停在的页是 page=%s，不是 C（这一档量的是别的页）" % p.get("page", "无"))
        if not rd.startswith(want["reads"]):
            probs.append("reads 前缀不对：要 %r，实测 %r" % (want["reads"], rd))
        if want["scan"]:
            if ("diskScan=" + want["scan"]) not in rd:
                probs.append("reads 里没有 diskScan=%s（实测 reads=%s）—— 这一页说不清数是哪来的" % (want["scan"], rd))
        else:
            if "diskScan=" in rd:
                probs.append("报告塌了却还报 diskScan=：%s" % rd)
        try:
            n = int(cc)
        except (TypeError, ValueError):
            n = None
        if n is None:
            probs.append("ctl_c 读不到（探针里没有这一行）")
        elif n < want["ctl_min"]:
            probs.append("这一档只有 %d 颗控件，下界 %d：%s" % (n, want["ctl_min"], want["why"]))
        elif want.get("ctl_max") is not None and n > want["ctl_max"]:
            probs.append("这一档数出 %d 颗控件，上界 %d：%s" % (n, want["ctl_max"], want["why"]))
        try:
            if int(vw) < want["views_min"]:
                probs.append("视图树只有 %s 个，这一档实测应当 ≥ %d（这张卡没铺出来就会薄成这样）" % (vw, want["views_min"]))
        except (TypeError, ValueError):
            probs.append("views 读不到（探针里没有这一行）")
        if probs:
            bad += 1
            print("BAD %s 档：%s" % (name, "；".join(probs)))
        else:
            print("OK %s 档：reads=%s ctl_c=%s views=%s" % (name, rd, cc, vw))
    if bad == 0:
        print("INFO 四档各钉一张卡：有实测摆表 / 没扫过摆一张卡 / 扫干净了仍摆表 / 塌了只给再读一次")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
