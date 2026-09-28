#!/usr/bin/env python3
# J 页（安全）的判据：核心那一份报告换成六种形状时，屏幕上印的是哪一句、
# 铺了几行结论、那颗「重新读苹果那本账」在不在、那颗灯点不点。
#
# 为什么单独有一节（§7 吃真核心判不到这些）：这一页最要紧的四件事全在"别的形状"上，
# 而这台机器一次验收只能给其中一种（取决于缓存处在第几档）：
#   1) 进页去现问苹果 —— 屏幕上就会摞一层密码框，没人点它就不返回（本机实测五分钟 0 字节）。
#      这一条由 §7i 拿替身核心的 argv 留底钉（界面对外只许叫 `security --json`），这里管不到。
#   2) 常驻账那三档说成同一句话 —— 「读到的是缓存」「这台机器还没活读过」「活读被我们掐掉」
#      在行数上完全可以一样（都是 15 行），只有那一格的原文不一样。人要不要去点那颗按钮、
#      要不要去关那层弹窗，全看这一句。所以屏幕上那句必须逐字等于核心那句。
#   3) 签名那一路的两个数（查了几家 / 预算外用掉几家）没上屏 —— 屏幕上那句「10 条登记」
#      就会被读成"这台机器的常驻项全查完了"，而预算外用掉的那几家根本没人知道。
#   4) 空表与"压根不是 JSON"两档读成 0 格 —— 那是把"这一路没接通"说成"这台机器一切安全"。
#      这一档还必须有出路（一颗再试），否则人进来就困在一张没数的卡上。
#
# 六份考卷的出处（照实记在这儿，免得下一个人以为全是真机采的）：
#   cached/nocache  tools/verify/security_fixture_refresh.sh 现采（真核心真命令，脱身后进仓库）
#   cut             本机真跑过的那一趟活读：弹了框、没人点、120 秒被核心掐掉（脚本造不出来）
#                   这一份没跟着重抓：里面签名那格的出处句还是**当时**核心的措辞，
#                   2026-09-29 拿 spctl 重测后那句已经改口（批量断批的真实形状见 signature.go）。
#                   §7i 不考这一句（它只数「屏幕上那句等于核心那句」里的常驻账与那两个数），
#                   所以留着不挡判据；哪天人在屏前按住那层弹窗不点，再连这句一起重抓。
#   partial         同脚本从 nocache 派生：只补 errors 两条与 sigSkipped，items 照抄不改一个字
#                   （真机那两趟都没有 errors；没有这一档，删掉总结卡里那两段代码判据不会红）
#   empty/garbage   手写：核心答 0 格、或者答一堆不是 JSON 的东西，现采拿不到
#
# 读的通道都是渲染树里的真东西（Shell.swift 的 probeWindow）：
#   reads=      security= 那一条（到了没、几行）＋ secLine= / secBTM= / secSig=（那几句原话）
#   chips=      屏幕上真铺了几行结论（每行那颗 chip- 身份的真 NSView；判过没事的收起不占版面）
#   secErrs=    「少了一处」那几行前面那颗点 —— secErr 那一条读数只证明核心把原因送到了，
#               这一颗才证明屏幕上真摆了一行（少了它，"吞掉原因只留一个总数"就看不见）
#   secSigOn=   签名那两个数那一行前面那颗点（同上：那一行画没画上屏，只有这颗量得到）
#   ctl_j=      那颗「重新读苹果那本账」在不在（前缀只圈这一颗）
#   ctl_jall=   这一页一共几颗控件（出路那条判据用：任何一档都得至少有一颗按得动的）
#   stateDots=  那一排的灯（期望色由品牌真源 tokens.ts 换算到同一色彩空间，脚本传进来）
#
# 期望值是**按夹具自己说的事实算的**：几行、哪句原话、查了几家、少了几处，全部从夹具 JSON 里数，
# 没有一个字是从 Swift 里抄的。只有两处是这里立的口径（理由写在常量旁边）：
# 常驻账那几档不许出现的字样，和"任何一档都得有出路"。
import json
import os
import re
import sys

SHAPES = ("cached", "nocache", "cut", "partial", "empty", "nojson")
# 屏幕上那句「读的是缓存」/「还没活读」/「活读被我们掐掉」绝不许替换成的几种说法：
# 它们都把"这一路没接通"说成"这台机器上没这种东西"，而后者是这一页最坏的一种错。
# "0 条登记"前面留一个数字边界：真读到 0 格时那句是合法的（这一档不在考卷里，但闸不能反过来撒谎），
# 而缓存档那句「10 条登记」里就含着这三个字符 —— 不加边界会把正常读数判成谎话。
FORBIDDEN = (r"(?<![0-9])0 条登记", "没有常驻项", "这台机器没有自启项")
# 每档那颗「重新读苹果那本账」该不该在：前四档报告到了（不管几格没读到），出路必须在；
# 后两档核心连一份能用的报告都没答，画那颗只会让人以为按下去就有数。
BTM_BTN = {"cached": 1, "nocache": 1, "cut": 1, "partial": 1, "empty": 0, "nojson": 0}
# 每档该点的灯色来自哪一支品牌 token：读不到那一档是 alarm、只有要紧是 warn、没报告不点。
LAMP = {"cached": "warn", "nocache": "alarm", "cut": "alarm", "partial": "alarm",
        "empty": "alarm", "nojson": None}


def fold(s):
    """和 Shell.swift 的 oneLine 同一口径：截 120，把会顶坏 `键=值` 行语法的两个字符折成全角。"""
    return s[:120].replace("=", "＝").replace("|", "｜")


def load(path):
    if not os.path.exists(path) or os.path.getsize(path) == 0:
        return None
    out = {}
    with open(path, encoding="utf-8") as f:
        for line in f.read().splitlines():
            if "=" in line:
                k, v = line.split("=", 1)
                if k and k.replace("_", "").isalnum():
                    out[k] = v
    return out


def num(p, key):
    try:
        return int(p.get(key, "0"))
    except ValueError:
        return -1


def segs(reads):
    """reads 一行拆成 (security 那一条, secLine, secBTM, secSig)。句子自己带空格，
    不能按空格切，只能按这几个标记切；某个标记出现两次以上直接判坏（同一句报两遍就是第二个答案）。
    这三句在 reads 里的先后是固定的（secLine → secBTM → secSig，Shell.swift 的 case "J"），
    所以从最右那个标记开始摘，每摘走一段剩下的就只剩更左的那半 —— security= 那一条是头部。"""
    for mark in (" secLine=", " secBTM=", " secSig="):
        if reads.count(mark) > 1:
            return None, None, None, None, "reads 里 %s 出现了不止一次" % mark.strip()
    rest = reads
    sig = line_ = btm = None
    if " secSig=" in rest:
        rest, sig = rest.split(" secSig=", 1)
    if " secBTM=" in rest:
        rest, btm = rest.split(" secBTM=", 1)
    if " secLine=" in rest:
        rest, line_ = rest.split(" secLine=", 1)
    if not rest.startswith("security="):
        return None, line_, btm, sig, "reads 里没有 security= 那一条（这一路整个没报）"
    # 标记后面的部分已经在上面摘走了，剩下的这半整条就是 security= 那一条的原文。
    return rest[len("security="):].strip(), line_, btm, sig, None


def dot(dots, name="state-security"):
    """那颗灯的读数：None＝这一档没点灯。"""
    for part in (dots or "").split(","):
        if part.startswith(name + "="):
            v = part[len(name) + 1:]
            return None if v in ("missing", "无规格") else v
    return None


def expected(path):
    """由夹具算出屏幕上该出现的那几句话、该铺几行、该摆几行原因、该不该有签名那两个数。"""
    d = json.load(open(path, encoding="utf-8"))
    items = d.get("items", [])
    byk = {i.get("key", ""): i for i in items}
    btm = byk.get("btm", {}).get("value", "")
    sig = int(d.get("sigChecked", 0) or 0)
    skip = int(d.get("sigSkipped", 0) or 0)
    return {
        "rows": len(items),
        # 铺上屏的是"不没事"的那些行（quiet = status=="ok"，PageF.swift 那份，J 页复用同一口径）：
        # 判过没事的收在另一张卡里，不占默认版面 —— 数 chips 必须按这个数，不是按 items 的行数。
        "loud": len([i for i in items if i.get("status") != "ok"]),
        "line": fold(d.get("line", "")),
        "btm": fold(btm),
        "sig": sig,
        "skip": skip,
        "errors": len(d.get("errors", []) or []),
        "sigLine": sig > 0 or skip > 0,
    }


def main(argv):
    # 用法：pagesj.py <档位> <探针文件> <夹具 JSON> ...（nojson 档的夹具那一位写 "-"）
    if len(argv) % 3:
        print("BAD 参数不是三一组（档位 探针 夹具）")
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
        sec, line_, btm, sig, why = segs(rd)
        seen[name] = {"probe": p, "btm": btm, "sec": sec, "ctl_j": num(p, "ctl_j")}
        probs = []
        if p.get("page") != "J" or p.get("page_wanted") != "J":
            probs.append("没停在 J 页（实测 page=%s，要求 page_wanted=%s）"
                         % (p.get("page"), p.get("page_wanted")))
        if p.get("nav_items") != "10":
            probs.append("左栏只渲染出 %s 行，应为 10" % p.get("nav_items"))
        if why:
            probs.append(why)
            sec = None

        if name == "nojson":
            # 不是 JSON 这一档：不许读成"0 格"，不许留着灯假装判过了，也不许画依赖报告的控件。
            if sec is None or not sec.startswith("读不到(核心没答 JSON"):
                probs.append("核心答回来的不是 JSON，security 却读成 %r —— 读不懂的东西不许读成 0 格"
                             % (sec if sec is not None else "（没报）"))
            for k, v in (("secLine", line_), ("secBTM", btm), ("secSig", sig)):
                if v is not None:
                    probs.append("这一路整个没答对，屏幕上却还算得出 %s=%r" % (k, v[:30]))
            if num(p, "secErrs") != 0:
                probs.append("连一份报告都没有，屏幕上却摆着 %s 行「少了一处」" % p.get("secErrs"))
            if num(p, "secSigOn") != 0:
                probs.append("连一份报告都没有，屏幕上却画了签名那两个数那一行")
            if num(p, "chips") != 0:
                probs.append("塌了那一档屏幕上还铺着 %s 行结论：没有数据就不许有行" % p.get("chips"))
        elif sec is not None:
            exp = expected(fix)
            want_rows = "0行（拿到了，但一条都没有）" if exp["rows"] == 0 else "%d行" % exp["rows"]
            if sec != want_rows:
                probs.append("security 读成 %r，夹具那份是 %d 格，应为 %r" % (sec, exp["rows"], want_rows))
            if exp["rows"] == 0:
                # 空表那一档屏幕上换的是「这一路没读到」那一张卡：逐格的结论与总结都不该在这张卡上
                #（那张卡没数，画一颗「重新读苹果那本账」等于许诺按下去就有账）。
                # secLine / secBTM 这两通道是"报告到了就报"（Shell.swift 的 groupReads 对任何
                # .value 都带上这两句），而这一档夹具里核心自己给的 line 与 btm 就是空串 ——
                # 所以这里判的是"不许报出有内容的话"，不是"不许有这个键"。判后者会把自己写的
                # 那条通道当成缺陷抓，而真正要防的（界面在没数的卡上画出逐格结论）照样红。
                for k, v in (("secLine", line_), ("secBTM", btm)):
                    if v:
                        probs.append("一条结论都没有的这一档，屏幕上却报出 %s=%r —— 那张卡没有"
                                     "逐格的结论可报" % (k, v[:30]))
                # 签名那两个数：这一档的夹具是 0/0（Shell 只在有数时才带 secSig=），
                # 所以报了就是界面自己造的，不是核心给的。
                if sig is not None:
                    probs.append("一条结论都没有、核心两个数都报 0，屏幕上却出现 secSig=%r" % sig[:30])
                want_chips = 0
            else:
                if line_ is None:
                    probs.append("reads 里没有 secLine=：那一页顶上「判了几格」那句没人报回来")
                elif line_ != exp["line"]:
                    probs.append("屏幕上那句总结是 %r，核心那句是 %r —— 界面不许自己编这一句"
                                 % (line_[:70], exp["line"][:70]))
                if btm is None:
                    probs.append("reads 里没有 secBTM=：常驻账那一格屏幕上到底印的哪句没人报回来")
                else:
                    if btm != exp["btm"]:
                        probs.append("常驻账那一格印的是 %r，核心那句是 %r —— 界面不许自己编这一句"
                                     % (btm[:70], exp["btm"][:70]))
                    for w in FORBIDDEN:
                        if re.search(w, btm):
                            probs.append("常驻账那一格印了 %r：那是把「这一路没接通」说成"
                                         "这台机器上没这种东西" % w)
                swant = "查了 %d 家，预算外用掉 %d 家" % (exp["sig"], exp["skip"])
                if exp["sigLine"]:
                    if sig is None:
                        probs.append("签名那一路查了 %d 家、预算外用掉 %d 家，reads 里却没这两个数"
                                     % (exp["sig"], exp["skip"]))
                    elif swant not in sig:
                        probs.append("报回来那句是 %r，该带着 %r（那两个数只有核心知道，不许含糊）"
                                     % (sig[:70], swant))
                elif sig is not None:
                    probs.append("这一档一个包都没查（核心报的数是 0/0），reads 里却报了 secSig=%r" % sig[:40])
                want_chips = exp["loud"]
            if num(p, "chips") != want_chips:
                probs.append("屏幕上铺了 %s 行结论，应为 %d 行（夹具 %d 格里 %d 格不是「没事」；"
                             "数据到了模型却没画进树，reads 照样报 %d 行）"
                             % (p.get("chips"), want_chips, exp["rows"], exp["loud"], exp["rows"]))
            # 「少了一处」那几行：核心送来几条，屏幕上就该有几行 —— 总结卡与「这一路没读到」那张卡
            # 同一口径（两张卡都逐行画原因），所以这一判对有报告的四种形状与空表那一档都成立。
            if num(p, "secErrs") != exp["errors"]:
                probs.append("屏幕上摆的「少了一处」是 %s 行，核心送来 %d 条原因 —— "
                             "核心把原因送到了而屏幕上一个字没摆，和整路塌了没人知道是一回事"
                             % (p.get("secErrs"), exp["errors"]))
            want_sig = 1 if (exp["sigLine"] and exp["rows"] > 0) else 0
            if num(p, "secSigOn") != want_sig:
                probs.append("签名那两个数那一行屏幕上摆 %s 颗点，应为 %d 颗（夹具查 %d 家、用掉 %d 家）"
                             % (p.get("secSigOn"), want_sig, exp["sig"], exp["skip"]))
        want_btn = BTM_BTN[name]
        if num(p, "ctl_j") != want_btn:
            probs.append("那颗「重新读苹果那本账」数出 %s 颗，这一档应为 %d 颗" % (p.get("ctl_j"), want_btn))
        if num(p, "ctl_jall") < 1:
            probs.append("这一页一颗控件都没有：不管哪一档，人都得有一条能按的出路")
        d = dot(p.get("stateDots", "none"))
        want_lamp = LAMP[name]
        if want_lamp is None:
            if d is not None:
                probs.append("这一档报告整个没到，那颗灯却点了（%s）：灯不是装饰" % d)
        elif d is None:
            probs.append("这一档该点灯而那颗灯没点：不点灯就是把「%s」那一档印成这台机器一切安全"
                         % ("读不到" if want_lamp == "alarm" else "要紧"))
        elif d.startswith("unavailable"):
            probs.append("那颗灯采不到像素：%s" % d)
        elif d.split("/")[0] != d.split("/")[1]:
            probs.append("那颗灯实测 %s：这一档要的是真源 %s 那一支色" % (d, want_lamp))
        if probs:
            bad += 1
            print("BAD %s 档：%s" % (name, "；".join(probs)))
        else:
            print("OK %s 档：security=%s 铺 %s 行 原因 %s 行 签名那行 %s 颗 那颗活读 %s 颗 灯 %s"
                  % (name, sec or "读不到", p.get("chips"), p.get("secErrs"),
                     p.get("secSigOn"), p.get("ctl_j"), d or "没点"))

    # 交叉判一：常驻账那三档（缓存 / 没活读 / 被掐掉）屏幕上那句必须两两不同。
    # 界面要是把这一格写死（或者根本不吃缓存），有几档会读到同一句 —— 而那正是
    # "把没读到的说成读到了 / 反过来"最容易混过去的一种形状。
    trio = [k for k in ("cached", "nocache", "cut") if k in seen]
    if len(trio) == 3:
        said = {k: seen[k]["btm"] for k in trio}
        if any(v is None for v in said.values()):
            print("BAD 常驻账那三档有一句没报回来（secBTM 通道塌了）")
            bad += 1
        else:
            dup = ["%s=%s" % (trio[x], trio[y]) for x in range(3) for y in range(x + 1, 3)
                   if said[trio[x]] == said[trio[y]]]
            if dup:
                print("BAD 常驻账那三档里有两档屏幕上那句一模一样（%s）：这一格的来路没进屏幕"
                      % "、".join(dup))
                bad += 1
            else:
                print("OK 那句跟着来路换：缓存「%s…」／没活读「%s…」／被掐「%s…」"
                      % (said["cached"][:8], said["nocache"][:8], said["cut"][:8]))
    # 交叉判二：有报告的四档都得留着那颗出路。
    for k in ("cached", "nocache", "cut", "partial"):
        if k in seen and seen[k]["ctl_j"] != 1:
            print("BAD %s 档没有那颗「重新读苹果那本账」：那一格读不到却不给出路，这一页是死路" % k)
            bad += 1
    # 档数齐不齐：这一条是给"考卷自己塌了"准备的。判据少喂一档时屏幕上不会有任何动静，
    # 它只会让 OK 那几行悄悄少一行 —— 认出了几档必须自己报出来（本机踩过识别面坏了不报错那一类）。
    missing = [s for s in SHAPES if s not in seen]
    if missing:
        print("BAD 六档只跑到 %d 档，缺 %s：缺的档不算过" % (len(seen), "、".join(missing)))
        bad += 1
    if bad == 0:
        print("INFO 这一轮认全 %d 档，各钉一句：缓存要说清是哪天读的 / 没活读要说还没活读并给那颗按钮 / "
              "被掐要说那层弹窗还在 / 少一路要把原因与签名那两个数画上屏 / "
              "空表与不是 JSON 不许读成 0 格" % len(seen))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
