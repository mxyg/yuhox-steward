#!/usr/bin/env python3
# 球的产品路径判据（s1c.sh 第 11 节）。
#
# 判的是"人真能用上这颗球"那一条链，不是某一处几何：
#   进程起来球不在（默认关）→ 开关按下去球真在屏上 → 点一下卡的三行是实采那一路喂的
#   → 再点/按收起都回得去 → 开关关掉之后实采子进程跟着收。
# 每一拍读的都是**渲染树与窗口自己**（countIdsExact / panel frame / StatStream.probeLine），
# 不读代码里写的字，也不读"意图"：BallController.wanted 是意图，ball_visible 才是屏上有没有。
#
# 用法：balllive.py boot=… ranks=… young=… noranks=… bottom=… fixture=…
# 五档：开机默认（不开球）、榜隔了一档、榜是刚取的、榜塌了、球被摆到屏底之外。
# fixture 是 ranks/bottom 那两档喂给替身核心的那份流：卡上那几行的名字**从那份夹具现读**，
# 不在这儿抄一份——抄出来的期望名一改，红的原因就说不清是界面坏了还是夹具动了。
# 屏顶那一档原来有，2026-09-29 反证撤掉：把 clamp 的上界改回 screen.frame 跑它，0 条 ✕ ——
# 系统自己把面板按回可视区，我们的上界改坏了也量不出来（屏底那侧系统不管，那一档才有牙）。
# 输出按 OK/BAD/INFO 前缀说话，由 s1c.sh 的 feed() 计数。
import json
import re
import sys

# 夹具那份流里的进程名，main 里现读一次；judge_ranks 拿它当期望。
FIXCOMMS = []

def read_fixture_comms(path):
    out = []
    for line in open(path, encoding="utf-8"):
        line = line.strip()
        if not line:
            continue
        try:
            o = json.loads(line)
        except ValueError:
            continue
        for p in (o.get("procs") or []):
            c = p.get("comm")
            if c and c not in out:
                out.append(c)
    return out

def parse(path):
    """探针那份 key=value。文件不存在或空要单独说，不许和"全绿"混。"""
    try:
        txt = open(path, encoding="utf-8").read()
    except OSError as e:
        return None, "读不到文件（%s）" % e
    kv = {}
    for line in txt.splitlines():
        if "=" in line:
            k, v = line.split("=", 1)
            kv[k] = v
    if not kv:
        return None, "文件是空的（一个读数都没有）"
    return kv, None

BASE = "谁在烧（ps 前 3 名）"
LIVE_KEYS = [
    "ball_on_notice", "ball_wanted", "ball_open", "ball_visible",
    "ball_panel_w", "ball_panel_h", "ball_screen", "ball_park", "ball_origin_before",
    "ball_frame_expanded", "ball_frame_collapsed",
    "ball_click_expanded", "ball_click_shift",
    "ball_panel_opened_w", "ball_became_key", "ball_card_views", "ball_card_buttons",
    "ball_card_colors", "ball_stream_at_card", "ball_proc_rows", "ball_proc_caption",
    "ball_proc_lines", "ball_second_click_collapsed", "ball_back_shift",
    "ball_panel_collapsed_w", "ball_reexpanded", "ball_collapse_clicked",
    "ball_collapse_worked", "ball_collapse_ball_shift", "ball_main_clicked",
    "ball_main_opened_window", "ball_stream", "ball_off_wanted", "ball_off_notice",
    "ball_off_open", "ball_off_visible", "ball_stream_off",
]
# 走完整条产品路径的那几档（young/noranks 只判卡上那一列的三种形状，不开合、不摆位）。
LIVE_PASSES = ("ranks", "bottom")

def eq(outs, kv, key, want, why):
    got = kv.get(key)
    if got is None:
        outs.append(("BAD", "%s 这个探针根本没印（期望 %s；%s）" % (key, want, why)))
        return False
    if got != want:
        outs.append(("BAD", "%s=%s，要的是 %s（%s）" % (key, got, want, why)))
        return False
    outs.append(("OK", "%s=%s" % (key, got)))
    return True

def close(kv, key, outs, why):
    """位移判据：两轴都在半个点以内。0/1 那种会把"差 4 个点"和"差 144 个点"报成同一个红。"""
    got = kv.get(key)
    if got is None:
        outs.append(("BAD", "%s 没印（%s）" % (key, why)))
        return
    m = re.match(r"^(-?[\d.]+),(-?[\d.]+)$", got)
    if not m:
        outs.append(("BAD", "%s=%s 不是一个 dx,dy 位移读数（%s）" % (key, got, why)))
        return
    dx, dy = float(m.group(1)), float(m.group(2))
    if abs(dx) < 0.5 and abs(dy) < 0.5:
        outs.append(("OK", "%s=%s（球没被碰走）" % (key, got)))
    else:
        outs.append(("BAD", "%s=%s：球被这一下挪走了 %.0f,%.0f 个点（%s）"
                     % (key, got, dx, dy, why)))

def stream(kv, key, outs, want_proc, why):
    """StatStream 那条死活。consumers/proc 各是一个问题：proc=1 而 consumers=0 是漏放，
    consumers>0 而 proc=0 是没起流 —— 只判其中一个都分不开。"""
    got = kv.get(key)
    if got is None:
        outs.append(("BAD", "%s 没印（%s）" % (key, why)))
        return
    proc = re.search(r"proc=(\d)", got)
    cons = re.search(r"consumers=(\d)", got)
    if not proc or not cons:
        outs.append(("BAD", "%s=%s 里认不出 consumers/proc（%s）" % (key, got, why)))
        return
    ok = (proc.group(1) == want_proc)
    cons_ok = (cons.group(1) == "0") if want_proc == "0" else (int(cons.group(1)) >= 1)
    if ok and cons_ok:
        outs.append(("OK", "%s=%s" % (key, got)))
    else:
        outs.append(("BAD", "%s=%s，要的是 proc=%s 且 %s（%s）"
                     % (key, got, want_proc, "没人看" if want_proc == "0" else "至少一个观众", why)))

def place(kv, outs, tag, want_park):
    """摆位与卡的位置：拿**屏幕自己说的可视区**比，不拿脚本算的数比
    （菜单栏多高、Dock 在哪边，每台机器都不一样，脚本里的常数只能判这台机器）。
    探针印的是 `fx,fy,fw,fh|vx,vy,vw,vh` 和 `panel=x,y,WxH view=rx,ry`。"""
    got = kv.get("ball_park")
    if got != want_park:
        outs.append(("BAD", "ball_park=%s，这一档要的是 %s（摆位前提没立起来，下面的位置判据都是空的）"
                     % (got, want_park)))
    scr = kv.get("ball_screen", "")
    m = re.match(r"^(-?[\d.]+),(-?[\d.]+),([\d.]+),([\d.]+)\|(-?[\d.]+),(-?[\d.]+),([\d.]+),([\d.]+)$", scr)
    if not m:
        outs.append(("BAD", "ball_screen=%s：认不出「整屏|可视区」这两个盒子（%s 档判不了位置）" % (scr, tag)))
        return
    vx, vy, vw, vh = [float(x) for x in m.groups()[4:]]
    bad = 0
    for key in ("ball_frame_collapsed", "ball_frame_expanded"):
        box = re.match(r"^panel=(-?[\d.]+),(-?[\d.]+),([\d.]+)x([\d.]+)", kv.get(key, ""))
        if not box:
            outs.append(("BAD", "%s=%s：认不出面板的落位（%s 档）" % (key, kv.get(key, "没印"), tag)))
            bad += 1
            continue
        x, y, w, h = [float(v) for v in box.groups()]
        out_of = (x < vx - 1 or y < vy - 1 or x + w > vx + vw + 1 or y + h > vy + vh + 1)
        if out_of:
            outs.append(("BAD", "%s 摊在可视区外：panel=%.0f,%.0f,%.0fx%.0f，可视区 %.0f,%.0f,%.0fx%.0f"
                         "（%s 档：菜单栏或 Dock 压住的那条带子里，人看不见也点不着）"
                         % (key, x, y, w, h, vx, vy, vw, vh, tag)))
            bad += 1
    if not bad:
        outs.append(("OK", "%s 档：球停的位置与卡摊开的整块都在可视区里（%.0f,%.0f,%.0fx%.0f）"
                     % (tag, vx, vy, vw, vh)))

def judge_boot(kv, outs):
    eq(outs, kv, "ball_wanted", "0", "装完软件/没人点开关时，本机那一档就是关着的")
    eq(outs, kv, "ball_open", "0", "没要球就不许有面板")
    eq(outs, kv, "ball_visible", "0", "没要球就不许有球在屏上")
    eq(outs, kv, "ball_main_window", "0", "这个探针不该开主窗口")
    stream(kv, "ball_stream", outs, "0", "没人看就不许留一个每秒采一次的子进程")

def judge_live(kv, outs, tag):
    eq(outs, kv, "ball_on_notice", "球已开（实测在屏）", "开这颗球的那句话是回读出来的，不是按下即成功")
    eq(outs, kv, "ball_wanted", "1", "开关按下去了")
    eq(outs, kv, "ball_visible", "1", "回读说球真在屏上")
    eq(outs, kv, "ball_panel_w", "80", "收起态面板就是那颗球")
    eq(outs, kv, "ball_panel_h", "80", "收起态面板就是那颗球")
    eq(outs, kv, "ball_click_expanded", "1", "点球把卡展开了")
    close(kv, "ball_click_shift", outs, "展开只许面板变尺寸")
    eq(outs, kv, "ball_panel_opened_w", "384", "面板宽＝卡 300＋缝 4＋球 80")
    eq(outs, kv, "ball_became_key", "0", "无焦点激活：不许抢走用户正在打字的那个窗口")
    eq(outs, kv, "ball_card_buttons", "0", "卡上的按钮是 CardTap（真 AppKit），SwiftUI 那颗数不到；这行只在树没铺出来时才该是 0")
    views = kv.get("ball_card_views")
    if views is None or not views.isdigit() or int(views) < 20:
        outs.append(("BAD", "ball_card_views=%s：卡面没铺出来（少于 20 个视图），下面每一条都是空的" % views))
        return
    outs.append(("OK", "ball_card_views=%s" % views))
    eq(outs, kv, "ball_card_colors", "FFFFFF/FFFFFF", "卡底按品牌纸色铺在屏上（采的是那块视图自己的像素）")
    stream(kv, "ball_stream_at_card", outs, "1", "展开卡时实采那条流必须活着")
    eq(outs, kv, "ball_second_click_collapsed", "1", "再点一下球把卡收回")
    close(kv, "ball_back_shift", outs, "收回之后球得回到原位")
    eq(outs, kv, "ball_panel_collapsed_w", "80", "收回要把面板尺寸一起换回来（留着 384 会把底下的点击截走）")
    eq(outs, kv, "ball_reexpanded", "1", "第三次点还能再展开")
    eq(outs, kv, "ball_collapse_clicked", "1", "卡上那颗「收起」按到了（按身份找的那块视图）")
    eq(outs, kv, "ball_collapse_worked", "1", "那颗收起真收回了")
    close(kv, "ball_collapse_ball_shift", outs, "走「收起」那颗也不许碰走球")
    eq(outs, kv, "ball_main_clicked", "1", "卡上那颗「主窗口」按到了")
    eq(outs, kv, "ball_main_opened_window", "1", "那颗真开出了主窗口")
    stream(kv, "ball_stream", outs, "1", "窗口与球两个观众都在时流活着")
    eq(outs, kv, "ball_off_wanted", "0", "开关关掉之后要的那一档回到关")
    eq(outs, kv, "ball_off_notice", "球已关（实测不在屏）", "关这颗球的那句话同样是回读出来的")
    eq(outs, kv, "ball_off_open", "0", "关掉之后面板得撤走")
    eq(outs, kv, "ball_off_visible", "0", "关掉之后屏上得没有球")
    stream(kv, "ball_stream_off", outs, "0", "最后一个观众走了就得收实采子进程（不省这点电，用户看不见的是白烧）")

def judge_ranks(kv, outs):
    eq(outs, kv, "ball_proc_rows", "3", "夹具给三名，屏上就得摆三行（每行一颗带身份的圆点）")
    lines = kv.get("ball_proc_lines", "")
    parts = [p.strip() for p in lines.split("|") if p.strip()]
    if len(parts) != 3:
        outs.append(("BAD", "ball_proc_lines=%s：不是三行（%s）" % (lines, "卡上那一列的行数")) )
    else:
        outs.append(("OK", "ball_proc_lines 三行：%s" % lines))
    eq(outs, kv, "ball_proc_caption", BASE + "，这一列是 4 秒前取的",
       "榜降了一档就得自报年龄；沿用 4 秒前的榜还印成刚测的量，等于对人说「这一列刚取过」")
    # 那几名从夹具那份流里现读（FIXCOMMS 在 main 里填）：期望名一抄就成了第二副本，
    # 改夹具不动判据的话，下一轮的红说不清是界面坏了还是夹具动了。
    if not FIXCOMMS:
        outs.append(("BAD", "夹具那份流里一个进程名都没读到：这一判没法问（ball_proc_lines=%s）" % lines))
    else:
        gone = [c for c in FIXCOMMS if c not in lines]
        if gone:
            outs.append(("BAD", "ball_proc_lines 少了夹具里那几名：%s（屏上这三行不是核心那份榜）"
                         % "、".join(gone)))
        else:
            outs.append(("OK", "ball_proc_lines 带着夹具那几名：%s" % "、".join(FIXCOMMS)))

def judge_young(kv, outs):
    eq(outs, kv, "ball_proc_rows", "3", "一岁以内也是同一份榜")
    eq(outs, kv, "ball_proc_caption", BASE,
       "1 秒前取的榜不值得多印一句（阈值在 ballProcCaption，改成 >=0 这条会红）")

def judge_noranks(kv, outs):
    eq(outs, kv, "ball_proc_rows", "1", "榜塌了那一档，屏幕上只剩一行读不到")
    lines = kv.get("ball_proc_lines", "")
    if not lines.startswith("读不到（"):
        outs.append(("BAD", "ball_proc_lines=%s：榜读不到时不许留空、也不许印 0" % lines))
    else:
        outs.append(("OK", "ball_proc_lines=%s" % lines))
    if "ps 那一趟没回来" not in lines:
        outs.append(("BAD", "ball_proc_lines=%s：没把核心给的原因带上（那句原因是唯一的出处）" % lines))
    eq(outs, kv, "ball_proc_caption", BASE, "榜是空的，标题里就不许再带一句年龄")

def main():
    files = {}
    for a in sys.argv[1:]:
        if "=" in a:
            k, v = a.split("=", 1)
            files[k] = v
    need = ["boot", "ranks", "young", "noranks", "bottom"]
    missing = [k for k in need if k not in files]
    if missing:
        print("BAD 判据缺档：%s（每档各判一件事，少一档就是那一问没问）" % "、".join(missing))
        return 1
    global FIXCOMMS
    if "fixture" not in files:
        print("BAD 没给 fixture= 那一份流：卡上那几行的名字没有出处，这一判只能空着（不算判过）")
        return 1
    FIXCOMMS = read_fixture_comms(files["fixture"])
    judged = {
        "boot": judge_boot,
        "ranks": lambda kv, o: (judge_live(kv, o, "ranks"), judge_ranks(kv, o), place(kv, o, "ranks", "默认")),
        "young": lambda kv, o: judge_young(kv, o),
        "noranks": lambda kv, o: judge_noranks(kv, o),
        # 摆到底这一档判的是"球能停在哪"与"卡摊在哪"用的是同一个盒子：
        # 记录里存一个越界的位置，恢复那一步钳不回可视区，球就会停在卡摊不开的地方。
        # 原来还有一档摆到屏顶，2026-09-29 反证撤掉（改坏上界跑它，0 条 ✕）——
        # 系统自己会把面板按回可视区，那一档量不出我们的上界坏没坏。
        "bottom": lambda kv, o: (judge_live(kv, o, "bottom"), judge_ranks(kv, o),
                                 place(kv, o, "bottom", "bottom")),
    }
    outs = []
    for k in need:
        kv, err = parse(files[k])
        if kv is None:
            outs.append(("BAD", "%s 档：%s，这一档整条判不了" % (k, err)))
            continue
        if k in LIVE_PASSES:
            missed = [key for key in LIVE_KEYS if key not in kv]
            if missed:
                outs.append(("BAD", "%s 档缺这几个读数：%s（探针半路断了，剩下的判据不作数）"
                             % (k, "、".join(missed))))
        judged[k](kv, outs)
    bad = sum(1 for tag, _ in outs if tag == "BAD")
    ok = sum(1 for tag, _ in outs if tag == "OK")
    print("INFO %d 档探针共认出 %d 个判据（✓%d ✗%d）" % (len(need), len(outs), ok, bad))
    for tag, msg in outs:
        print("%s %s" % (tag, msg))
    return 1 if bad else 0

if __name__ == "__main__":
    sys.exit(main())
