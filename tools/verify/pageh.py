#!/usr/bin/env python3
# H 页「桌面与窗口」那六档内容的判据：核心那份窗口报告长成不同形状时，屏幕上到底印的是哪一句。
#
# 为什么单独有一节，而且一档都不能省：这一页的核心只有一条路（windows --json，本机实测几十毫秒），
# §7 拿真核心跑的时候它永远只给"全都判过没事"那一种形状 ——
# 而这一页真正会做错的地方全在另外五种形状上：
#   缺权限当没事、一块屏都没读到还照判"屏外 0 扇"、一条结论都没有印成一切正常、
#   核心答回来的不是 JSON 却读成 0 条、有被点名的窗时那颗灯不跟着换色。
# 这五种真机器上一趟都不给（给的是权限没给、或者压根没接屏），只能靠替身核心喂。
#
# 读的三个数都是渲染树里的真东西，不是字符串匹配：
#   chips=     铺出来几行结论（CheckRow 那颗带 chip- 身份的真 NSView）
#   stateDots= 「要看的那些」那颗灯的实测色/期望色（期望由品牌真源 tokens.ts 换算到同一色彩空间）
#   reads=     核心那份报告到没到、几条
import os
import re
import sys

# 每档要的东西：reads 前缀、屏幕上该有几行结论、至少几颗控件、那颗灯在不在。
# 期望值全部出自这份夹具自己说的事实（几条结论、几条判过没事、哪几条要紧），不是从代码里抄的。
EXPECT = {
    # 五条全 ok：一条都不许铺到屏幕上（"不常用的不占默认版面"），一颗灯都不许点。
    # 这一档是"全绿"那一档的画像，§7 的真核心永远只跑到这里，所以另外五档必须人造。
    "ok":       {"reads": "windows=5行", "chips": 0, "controls": 2, "dot": False,
                 "why": "五条全判过没事：默认一行的原文都不许铺，也不许点灯给人看"},
    "warn":     {"reads": "windows=5行", "chips": 2, "controls": 3, "dot": True,
                 "why": "五条里两条要紧（屏外 + 画不出）：这两条必须铺出来，"
                        "其中「画不出」那条带着去 B 组的片子，控件数要能数到它"},
    # 只有 titles 那一条 unread：这就是"没给屏幕录制权限"的样子，
    # 它不许被读成"这台机器没有窗标题"，也不许因为另外四条 ok 就把灯灭掉。
    "noperm":   {"reads": "windows=5行", "chips": 1, "controls": 2, "dot": True,
                 "why": "五条里四条没事、一条读不到（权限）：读不到那一条必须铺在要紧的位置上，"
                        "灯按「读不到」那一档染色"},
    # 没有显示器范围：这一档要钉的是"判不了"而不是"没事"——
    # 屏外那一条在核心里就是 unread，界面不许把它折成 0 扇。
    "nodisplay": {"reads": "windows=5行", "chips": 2, "controls": 2, "dot": True,
                  "why": "一块屏都没读到：「显示器范围」与「跑到屏外的窗」两条都得铺出来（后者是判不了，不是没事）"},
    "empty":    {"reads": "windows=0行", "chips": 0, "controls": 1, "dot": True,
                 "why": "报告到了但一条结论都没有（核心对空清单自己算出的判语还是 ok）："
                        "这一档必须印「这一路没读到」并点红灯，不许拿那句 ok 当没事"},
    "nojson":   {"reads": "windows=读不到(核心没答 JSON：", "chips": 0, "controls": 1, "dot": False,
                 "why": "核心答回来的不是 JSON：走读不到那条路，还要把核心原话带出来；"
                        "一颗灯都不许点 —— 没判过的事不许染色给人看"},
}

RE = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*)=(.*)$", re.S)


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


def dot_state(dots, name="state-windows"):
    """那颗灯的读数：None（这一页没铺灯 / 采不到规格）/ 'GOT/EXP'。
    'missing' 与 '无规格' 都折成 None：前者是这一档真的没点灯（判据自己会说话），
    后者是期望色没从真源传进来 —— 那是考卷坏了，不是界面坏了，交给外面那条闸。"""
    for part in dots.split(","):
        if part.startswith(name + "="):
            v = part[len(name) + 1:]
            return None if v in ("missing", "无规格") else v
    return None


def main(paths):
    got = {}
    bad = 0
    for p in paths:
        # 档名取最后一个下划线后面那段：这样同一份判据既能读验收脚本的 h_ok.txt，
        # 也能读反证那一跑的 m1_ok.txt —— 前缀是谁不重要，档位说的是什么才重要。
        name = os.path.basename(p)[:-4].split("_")[-1] if p.endswith(".txt") else ""
        if name not in EXPECT:
            print("BAD 夹具档位 %s 不在这份判据的名单里（加了档忘了加考卷）" % name)
            bad += 1
            continue
        probe = load(p)
        if probe is None:
            print("BAD %s 档探针文件没内容：%s" % (name, p))
            bad += 1
            continue
        got[name] = probe
        exp = EXPECT[name]
        # 先确认这一跑停在 H 页、左栏十行齐、核心没报错：不然下面的数全是别人的。
        if probe.get("page") != "H" or probe.get("page_wanted") != "H":
            print("BAD %s 档没停在 H 页（实测 page=%s，探针要求 page_wanted=%s）"
                  % (name, probe.get("page"), probe.get("page_wanted")))
            bad += 1
            continue
        if probe.get("nav_items") != "10":
            print("BAD %s 档左栏只渲染出 %s 行，应为 10" % (name, probe.get("nav_items")))
            bad += 1
            continue
        # 这一档的"取到没取到"必须只看 reads 一个通道：error= 那一条是全窗口共用的，
        # 它在别的页上会因为别的路报错而亮，拿它判 H 页就是判错了人。
        rd = probe.get("reads", "")
        if not rd.startswith(exp["reads"]):
            print("BAD %s 档的实采状态读成 %s，应为 %s —— %s" % (name, rd, exp["reads"], exp["why"]))
            bad += 1
            continue
        try:
            chips = int(probe.get("chips", "-1"))
        except ValueError:
            chips = -1
        if chips != exp["chips"]:
            print("BAD %s 档屏幕上铺了 %s 行结论，应为 %s —— %s"
                  % (name, probe.get("chips"), exp["chips"], exp["why"]))
            bad += 1
            continue
        try:
            ctl = int(probe.get("controls", "0"))
        except ValueError:
            ctl = 0
        if ctl < exp["controls"]:
            print("BAD %s 档只有 %s 颗控件，少于 %s：这一档该按的地方没配上 —— %s"
                  % (name, probe.get("controls"), exp["controls"], exp["why"]))
            bad += 1
            continue
        d = dot_state(probe.get("stateDots", "none"))
        if exp["dot"] and d is None:
            print("BAD %s 档那颗灯没铺上（stateDots=%s）—— %s" % (name, probe.get("stateDots"), exp["why"]))
            bad += 1
            continue
        if (not exp["dot"]) and d is not None:
            print("BAD %s 档不该点灯却点了（stateDots=%s）—— %s" % (name, probe.get("stateDots"), exp["why"]))
            bad += 1
            continue
        if d is not None and d.startswith("unavailable"):
            # 灯在树里但采不到像素：算判据没跑到，不算过。
            print("BAD %s 档的灯采不到像素：%s" % (name, d))
            bad += 1
            continue
        if d is not None:
            gotc, _, wantc = d.partition("/")
            if gotc != wantc:
                print("BAD %s 档那颗灯铺上的是 %s，真源要的是 %s：%s" % (name, gotc, wantc, exp["why"]))
                bad += 1
                continue
            print("OK %s 档那颗灯按真源铺上了（实测 %s）" % (name, gotc))
        print("OK %s 档：reads=%s 铺 %s 行 控件 %s 颗 灯 %s"
              % (name, rd, chips, ctl, d if d else "没点"))

    # 交叉判一：灯必须真的跟着判语换色。要紧与读不到两档喂同一个色＝颜色是装饰。
    if "warn" in got and "noperm" in got:
        a = dot_state(got["warn"].get("stateDots", "none"))
        b = dot_state(got["noperm"].get("stateDots", "none"))
        if a and b and a == b:
            print("BAD 要紧与读不到两档的灯读出来是同一个色（%s）：颜色没跟着判语走" % a)
            bad += 1
        elif a and b:
            print("OK 灯按判语换了色：要紧那档 %s，读不到那档 %s" % (a, b))
    # 交叉判二：同一份清单，"一条都没有"那一档必须比"全都没事"那一档更响。
    # 这一条抓的是空表守卫：守卫一删，两档在屏幕上就长成同一个样子（都不点灯），
    # 而人会读成"这台机器没什么可挑的"。
    if "ok" in got and "empty" in got:
        lit = dot_state(got["empty"].get("stateDots", "none"))
        dark = dot_state(got["ok"].get("stateDots", "none"))
        if lit is None:
            print("BAD 空表那一档的灯没点：核心对空清单自己算出的判语还是 ok，"
                  "界面这一档不点灯就是把「一条都没读到」印成「一切正常」")
            bad += 1
        elif dark is not None:
            print("BAD 全绿那一档也点了灯（%s）：两档一个响法，红灯就不是「没读到」的意思了" % dark)
            bad += 1
        else:
            print("OK 空表比全绿更响：全绿不点灯，空表 %s" % lit.split("/")[0])

    if len(got) < len(EXPECT):
        print("BAD 六档只跑到 %d 档，缺的档不算过" % len(got))
        bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
