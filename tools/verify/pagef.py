#!/usr/bin/env python3
# F 页「体检」那五档内容的判据：核心那份报告长成不同形状时，屏幕上到底印的是哪一句。
#
# 为什么要单独有一节：§7 那一节拿的是**真核心**，它一年里只会给这一页喂一次内容形状；
# 而这一页最容易做错的是形状变了之后印哪句话 ——
#   空表印成"没事的"、缺判语印成"没事"、命令没答话印成"0 行"，
#   三种都是把人往"这台机器没问题"那边推，而真机器上一趟都不给这三种形状。
# 所以这里用替身核心（ui/macos/testdata/fake-core.sh + 五份夹具）把五档各喂一遍。
#
# 读的是渲染树里三个数，不是字符串：
#   chips=    每行那颗状态点的个数（带 chip- 身份的真 NSView）—— 这一行是"人看见了几行结论"
#   stateDots= 那一颗灯的实测色与期望色（期望由品牌真源 tokens.ts 换算到同一色彩空间）
#   reads=    核心那份报告到没到、几条
# 走过的一条死路记在这儿，免得下一个人再走：想沿渲染树收 accessibility 文本直接 grep 句子，
# 本机实测宿主视图 vended 的 children 是 0 个、一个字都收不到 —— 这一版 SwiftUI
# 在没有辅助功能客户端时不铺那棵树。所以只能数带身份的真 NSView。
import os
import re
import sys

# 每档要的东西：reads 前缀、屏幕上该有几行、至少几颗控件、那颗灯在不在。
# 期望值全部来自这份夹具自己说的事实（几条、几条判过没事），不是从代码里抄的。
EXPECT = {
    "ok":       {"reads": "check=7行", "chips": 2, "controls": 2, "dot": True,
                 "why": "七条里五条判过没事，默认必须收起：屏幕上只许铺要紧的那一条和读不到的那一条"},
    "warnonly": {"reads": "check=2行", "chips": 1, "controls": 2, "dot": True,
                 "why": "两条里一条没事：要紧的那条铺出来，灯必须读成「要紧」那一档的色"},
    "nostatus": {"reads": "check=2行", "chips": 2, "controls": 1, "dot": True,
                 "why": "整条缺 status：两条都不许当「没事」，全得铺出来并按读不到染色"},
    "empty":    {"reads": "check=0行", "chips": 0, "controls": 1, "dot": True,
                 "why": "报告到了但一条结论都没有：这一档必须印「这一路没读到」，不许印成一切正常"},
    "nojson":   {"reads": "check=读不到(核心没答 JSON：", "chips": 0, "controls": 1, "dot": False,
                 "why": "核心答回来的不是 JSON：这一档走读不到那条路，还要把核心原话带出来，"
                        "一颗灯都不该点 —— 没判过的事不许染色给人看"},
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


def dot_state(dots, name="state-check"):
    """那颗灯的读数：'missing'（这一页没铺灯）/ 'GOT/EXP' / '无规格'。
    实测那半边采不到像素时（点色透明、位图拿不到）印的是 'unavailable/EXP'，
    那也照原样返回，交给下面那条"采不到像素"的判据处理 —— 不许在这里折成 None，
    否则"没铺灯"和"铺了但采不到"就分不开了。"""
    for part in dots.split(","):
        if part.startswith(name + "="):
            v = part[len(name) + 1:]
            return None if v in ("missing", "无规格") else v
    return None


def main(paths):
    got = {}
    bad = 0
    for p in paths:
        name = os.path.basename(p)[2:].replace(".txt", "")  # f_ok.txt -> ok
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
        # 先确认这一跑停在 F 页、左栏十行齐、核心没报错：不然下面的数全是别人的。
        if probe.get("page") != "F" or probe.get("page_wanted") != "F":
            print("BAD %s 档没停在 F 页（实测 page=%s，要求 page_wanted=%s）"
                  % (name, probe.get("page"), probe.get("page_wanted")))
            bad += 1
            continue
        if probe.get("nav_items") != "10":
            print("BAD %s 档左栏只渲染出 %s 行，应为 10" % (name, probe.get("nav_items")))
            bad += 1
            continue
        if probe.get("error", "") != "":
            print("BAD %s 档报着错：error=%s" % (name, probe.get("error")))
            bad += 1
            continue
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
            print("BAD %s 档屏幕上铺了 %s 行结论，应为 %s —— %s" % (name, probe.get("chips"), exp["chips"], exp["why"]))
            bad += 1
            continue
        try:
            ctl = int(probe.get("controls", "0"))
        except ValueError:
            ctl = 0
        if ctl < exp["controls"]:
            print("BAD %s 档只有 %s 颗控件，少于 %s：这一档该按的地方没配上"
                  % (name, probe.get("controls"), exp["controls"]))
            bad += 1
            continue
        d = dot_state(probe.get("stateDots", "none"))
        if exp["dot"] and d is None:
            print("BAD %s 档那颗灯没铺上（stateDots=%s）—— %s" % (name, probe.get("stateDots"), exp["why"]))
            bad += 1
            continue
        if (not exp["dot"]) and d is not None:
            print("BAD %s 档不该点灯却点了（stateDots=%s）：读不到的那一档没有可判的状态" % (name, probe.get("stateDots")))
            bad += 1
            continue
        if d is not None and d.startswith("unavailable"):
            # spotReading 采不到像素时原话是 "unavailable"（位图拿不到、太小、格式不对）：
            # 这时候灯在树里但量不出色，算"判据没跑到"，不算过。
            print("BAD %s 档的灯采不到像素：%s" % (name, d))
            bad += 1
            continue
        if d is not None:
            # 探针那一条印的是「实测/期望」，两边都换算到同一色彩空间了，所以直接比字面。
            # 期望值是脚本从品牌真源 tokens.ts 按这一档该是哪一档取过来喂的，不是代码里的值。
            gotc, _, wantc = d.partition("/")
            if gotc != wantc:
                print("BAD %s 档那颗灯铺上的是 %s，真源要的是 %s：%s" % (name, gotc, wantc, exp["why"]))
                bad += 1
                continue
            print("OK %s 档那颗灯按真源铺上了（实测 %s）" % (name, gotc))
        print("OK %s 档：reads=%s 铺 %s 行 控件 %s 颗 灯 %s"
              % (name, rd, chips, ctl, d if d else "没点"))
    # 两颗灯必须真的跟着数据换色：一档要紧、一档读不到，读出来同一个色就是装饰。
    if "ok" in got and "warnonly" in got:
        a = dot_state(got["ok"].get("stateDots", "none"))
        b = dot_state(got["warnonly"].get("stateDots", "none"))
        if a and b and a == b:
            print("BAD 要紧与读不到两档的灯读出来是同一个色（%s）：颜色没跟着判语走" % a)
            bad += 1
        elif a and b:
            print("OK 灯按判语换了色：读不到那档 %s，要紧那档 %s" % (a, b))
    if len(got) < len(EXPECT):
        print("BAD 五档只跑到 %d 档，缺的档不算过" % len(got))
        bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
