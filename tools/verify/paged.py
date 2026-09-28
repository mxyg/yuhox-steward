#!/usr/bin/env python3
# D 页「体积的来路」那一行的判据：核心那份装机清单的存档处于三种不同状态时，
# 屏幕上那一行写的是哪一句话。
#
# 为什么单独有一节：这一行是这次改动的全部对外可见面（du 那一趟在本机值 14.7 秒，
# 现在它会跨趟复用），而 §7 拿的是真核心 —— 这台机器上跑验收时存档必然已经存在，
# 永远只给「有复用」那一档。另外两档（这台机器第一次量 / 存档塌了）在真机器上凑不出来，
# 只能拿替身核心各喂一份。三档各自钉一句不同的话，少钉一档就等于那一档没人看着。
#
# 期望的句子是**手算**的：由夹具里那三个数（sizesFresh / sizesReused / sizesNote）
# 按下面的口径推出来，不是从 Swift 里抄的。夹具本身是真核心印的三份读数
# （冷趟 / 热趟 / 把存档毁掉再跑一趟），行没裁、身份换成 /Users/example。
#
#   有复用：两个数都非零 —— 先说省下多少（142），再说这次量了几个（7）。
#   第一次量：reused=0 且 note 为空 —— 这句不许写成「0 个复用」，那会被读成
#             "这台机器没什么可省的"，而真相是这台机器上我们还没留过数。
#   存档塌了：note 非空 —— 这一档屏幕上必须是核心那句原话。最不能容忍的是它退化成
#             上面任何一句：那等于把一次读不出来报成一次正常的量。
#
# 两件事分开钉，各用一条真读数：
#   「句子对不对」—— appsSrc= 报的是界面自己算完的那句话（卡片里 `Row("体积的来路", r.sizesLine)`
#       用的同一个算式）。探针没有文字通道（本机实测沿渲染树收 accessibility 文本一个字都收不到，
#       理由写在 Shell.swift 的 writeWindowProbe 注释里），所以句子只能走模型这一路报回来。
#   「那一行铺没铺」—— views 的树厚。同一份夹具下：有那一行实测 476，把那一行整行注释掉
#       实测 471，下界 474 卡在中间。只钉句子会漏掉"算对了却没摆"这一档，光靠树厚又分不清
#       说的是哪句话，两条得一起摆。
import re
import sys

VIEWS_ON, VIEWS_OFF = 476, 471      # 2026-09-28 两个真读数（有那一行 / 整行铺掉）
VIEWS_MIN = 474                     # 卡在两者中间

EXPECT = {
    "reuse":  {"reads": "apps=149行", "want": "142 个用的是包没动过的上次实测、7 个当场量",
               "ban": ["还没留下实测", "读不出来", "不是能认的 JSON"],
               "why": "这台机器进过第二次页：那一行要说清 142 个是复用的、7 个是这次量的"},
    "first":  {"reads": "apps=149行", "want": "149 个全部当场量（这台机器上还没留下实测）",
               "ban": ["个用的是包没动过", "读不出来", "不是能认的 JSON"],
               "why": "第一次量：没有复用时那句要写成「还没留下实测」，"
                      "不许印成「0 个用的是包没动过的上次实测」——那是把一件事没有说成另一件"},
    "broken": {"reads": "apps=149行", "want": "体积存档不是能认的 JSON",
               "ban": ["还没留下实测", "全部当场量（这台机器"],
               "why": "存档塌了：屏幕上要的是核心那句原话，不许退化成「第一次量」或「有复用」那两句"},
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
        probs = []
        if p.get("page") != "D":
            probs.append("停在的页是 page=%s，不是 D（这一档量的是别的页）" % p.get("page", "无"))
        rd = p.get("reads", "")
        if not rd.startswith(want["reads"]):
            probs.append("reads 前缀不对：要 %r，实测 %r" % (want["reads"], rd))
        # 树厚：这一档吃的是固定夹具（149 行、同一种铺法），所以树厚本身就是个可钉的读数。
        # 两个真读数：卡片里有「体积的来路」那一行时实测 views=476（三档一样），
        # 把那一行整行铺掉实测 views=471 —— 下界取 474 卡在两者中间，
        # 那一行没了就塌到 471 判 Bad，别的改动只要还在就放过。
        try:
            if int(p.get("views", "0")) < VIEWS_MIN:
                probs.append("视图树只有 %s 个：这台机器上带「体积的来路」那一行实测 %d 个，"
                             "整行铺掉实测 %d 个（这一页的卡比那棵树薄）"
                             % (p.get("views"), VIEWS_ON, VIEWS_OFF))
        except ValueError:
            probs.append("views 读不到（探针里没有这一行）")
        # 那一行本身：探针把屏幕上那句原话（界面自己算的 sizesLine）报在 reads 的
        # appsSrc= 那一条里。取的是界面算完的那句话，不是核心的三个数 —— 三个数对得上
        # 而界面把话说反（把「没复用过」印成「0 个复用」）正是这一节要抓的东西。
        mark = " appsSrc="
        if rd.count(mark) != 1:
            probs.append("reads 里 appsSrc= 出现 %d 次：这一页的来路要么没说、"
                         "要么说了两遍（实测 %r）" % (rd.count(mark), rd))
        else:
            got = rd.split(mark, 1)[1]
            if want["want"] not in got:
                probs.append("那一行写的是 %r，要含 %r —— %s" % (got, want["want"], want["why"]))
            for b in want["ban"]:
                if b in got and b not in want["want"]:
                    probs.append("那一行串档了：%r 是另一档的话（%s）" % (b, want["why"]))
        if probs:
            bad += 1
            print("BAD %s 档：%s" % (name, "；".join(probs)))
        else:
            print("OK %s 档：%s" % (name, rd.split(mark, 1)[1] if mark in rd else rd))
    if bad == 0:
        print("INFO 三档各钉一句：有复用 / 还没留下实测 / 存档塌了要说原话")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
