#!/usr/bin/env bash
# S1-c2 第二批（品牌真源与主窗口）的反证驱动：一次性产物，不进仓库。
# 每轮把源码故意改坏一处 → 重新编译被测产物 → 跑对应判据 → 期望红 → 从内存里的原文还原。
# 原文只在内存里存一份 dict：不搞 .bak + move，还原失败就当场炸，不留半改坏的树。
# 绝不用 git checkout 还原：工作区领先 HEAD，那条会连本轮要留的改动一起抹掉。
set -uo pipefail
# 2026-12-04 从 输出/ 迁到 tools/verify/fixtures/：目录深了一级，/../.. 改成 /../../..
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
export LC_ALL="${LC_ALL:-zh_CN.UTF-8}"
exec /usr/bin/python3 -u - "$ROOT" <<'PY'
import os
import re
import subprocess
import sys

ROOT = sys.argv[1]
UI = os.path.join(ROOT, "ui/macos")
SRC = os.path.join(UI, "Sources")
TD = os.path.join(UI, "testdata")
GO = os.environ.get("GO", "/opt/homebrew/bin/go")
WIN = "/tmp/steward-falsify-ui"
CORE = "/tmp/steward-falsify-core"
TOKENS = os.path.join(os.path.dirname(ROOT), "05-网站/packages/brand/src/tokens.ts")
W = "/tmp/steward-falsify-work"
os.makedirs(W, exist_ok=True)

BRAND = "ui/macos/Sources/Brand.swift"
WINDOW = "ui/macos/Sources/Window.swift"
STATUS = "ui/macos/Sources/Status.swift"
ACTIONS_GO = "internal/cli/actions.go"
STORE_GO = "internal/stats/store.go"


def sh(args, cwd=ROOT):
    p = subprocess.run(args, cwd=cwd, capture_output=True, text=True)
    return p.returncode, (p.stdout or "") + (p.stderr or "")


def sub(text, old, new):
    if text.count(old) != 1:
        raise SystemExit("改坏点没唯一命中（出现 %d 次）：%r" % (text.count(old), old[:60]))
    return text.replace(old, new, 1)


# ---------------- 判据 ----------------
def spec():
    src = open(TOKENS, encoding="utf-8").read()

    def g(k):
        m = re.search(r"\b" + k + r":\s*'#([0-9A-Fa-f]{6})'", src)
        if not m:
            raise SystemExit("品牌真源里没有 token " + k)
        return m.group(1).upper()
    return "deck=%s,sidebar=%s,card=%s,mainAction=%s,state-lid=%s,state-ledger=%s" % (
        g("shaft"), g("shaft"), g("surface"), g("xi"), g("ok"), g("alarm"))


def build_ui():
    _, sdk = sh(["/usr/bin/xcrun", "--sdk", "macosx", "--show-sdk-path"])
    sources = sorted(os.path.join(SRC, f) for f in os.listdir(SRC) if f.endswith(".swift"))
    return sh(["/usr/bin/xcrun", "swiftc", "-target", "arm64-apple-macos13.0",
               "-sdk", sdk.strip(), "-o", WIN] + sources)


def run_probe(out, page=None):
    env = dict(os.environ, STEWARD_PROBE_OUT=out, STEWARD_COLOR_SPEC=spec(),
               STEWARD_CORE=os.path.join(TD, "fake-core.sh"),
               FAKE_STATE=os.path.join(W, "state"),
               FAKE_STATS=os.path.join(TD, "stats-ok.json"),
               FAKE_HIST=os.path.join(TD, "history-ok.json"),
               FAKE_LEDGER=os.path.join(TD, "ledger-mixed.json"))
    args = [WIN, "--window-probe", "6"] + (["--page", page] if page else [])
    p = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, env=env, timeout=90)
    return p.returncode


def window_probe_pair():
    """每轮都重编译被测产物：拿上一轮的二进制跑判据，得到的绿是假的。"""
    open(os.path.join(W, "state"), "w").write("protecting")
    code, err = build_ui()
    if code != 0:
        return None, "界面没编出来：%s" % err.strip()[-300:]
    outs = []
    for i in (1, 2):
        if run_probe(os.path.join(W, "w%d.txt" % i)) != 0:
            return None, "探针没跑完（w%d）" % i
        outs.append(os.path.join(W, "w%d.txt" % i))
    _, js = sh([sys.executable, os.path.join(ROOT, "tools/verify/s1c_window.py"),
                outs[0], outs[1], spec()])
    bads = [ln[4:] for ln in js.splitlines() if ln.startswith("BAD ")]
    return bads, "；".join(bads[:2]) if bads else "全绿"


def window_judged():
    bads, note = window_probe_pair()
    if bads is None:
        raise SystemExit("判据跑不起来：%s" % note)
    return bool(bads), note


def page_buttons(page):
    code, err = build_ui()
    if code != 0:
        raise SystemExit("界面没编出来：%s" % err.strip()[-200:])
    out = os.path.join(W, "page-%s.txt" % page)
    if run_probe(out, page=page) != 0:
        return None, "探针没跑完（%s 页）" % page
    d = {}
    for ln in open(out, encoding="utf-8"):
        if "=" in ln:
            k, v = ln.rstrip("\n").split("=", 1)
            d.setdefault(k, v)
    if int(d.get("views", 0)) < 30:
        return None, "视图树只有 %s 个：判据本身失效（空树时 buttons 会假绿）" % d.get("views", "无")
    return int(d.get("buttons", -1)) != 0, "buttons=%s views=%s" % (d.get("buttons"), d.get("views"))


GREP = ["grep", "-nE",
        r"Color\(red:|0x[0-9A-Fa-f]{6}|\.foregroundColor\(\.(red|green|blue)\)|Font\.system\(size:"]


def brand_single_source():
    files = sorted(os.path.join(SRC, f) for f in os.listdir(SRC) if f.endswith(".swift"))
    code, out = sh(GREP + files)
    hits = [ln for ln in out.splitlines() if ln and "/Brand.swift:" not in ln]
    # 先跑一条已知非空的对照：正则打不动 Brand.swift 时，"零命中"不是干净而是瞎。
    code2, out2 = sh(GREP + [os.path.join(SRC, "Brand.swift")])
    if len([ln for ln in out2.splitlines() if ln]) < 20:
        raise SystemExit("对照没过：正则连 Brand.swift 都打不动（命中 %d 行）"
                         % len([ln for ln in out2.splitlines() if ln]))
    return bool(hits), (hits[0][:120] if hits else "Brand.swift 之外零命中")


def go_test(pkg, run):
    def f():
        code, out = sh([GO, "test", "-count=1", "./" + pkg, "-run", run])
        if "[build failed]" in out or "declared and not used" in out:
            return None, "编译没过，这一轮不算：%s" % out.strip().splitlines()[-1][:160]
        tail = [ln for ln in out.strip().splitlines() if ln.startswith("--- FAIL") or "FAIL" in ln]
        return code != 0, (tail[0][:160] if tail else "跑完没红")
    return f


# ---------------- 七轮 ----------------
ROUNDS = [
    ("1. 台面深底写成纯黑", [(BRAND, lambda t: sub(
        t, "static let shaftRaw: UInt32 = 0x14233C", "static let shaftRaw: UInt32 = 0x000000"))],
     [("第6节 采色 deck/sidebar", window_judged)]),
    ("2. 主按钮底色换成绀", [(BRAND, lambda t: sub(
        t, "static let xiRaw: UInt32 = 0xE8A33D",
        "static let xiRaw: UInt32 = 0x1F3557          // 改坏：主按钮不再是曦金"))],
     [("第6节 采色 mainAction", window_judged)]),
    ("3. 状态「正常」用曦金（破手册禁作状态色）", [(STATUS, lambda t: sub(
        t, "    case .good: return Brand.C.okRaw", "    case .good: return Brand.C.xiRaw"))],
     [("第6节 状态点采色", window_judged)]),
    ("4. 未做页塞一颗按钮", [(WINDOW, lambda t: sub(
        t, "                Text(\"这一页没有可按的东西 —— 没做的功能不摆假控件。\")",
        "                Button(\"清理\") { }\n"
        "                Text(\"这一页没有可按的东西 —— 没做的功能不摆假控件。\")"))],
     [("第7节 C 页 buttons=0", lambda: page_buttons("C"))]),
    ("5. 界面里另抄一份色值", [("ui/macos/Sources/Panel.swift", lambda t: sub(
        t,
        'Text("正在对账…").font(Brand.F.note).foregroundColor(Brand.C.muted)',
        'Text("正在对账…").font(Brand.F.note).foregroundColor(.red)'))],
     [("第5节 grep 单一真源", brand_single_source)]),
    ("6. actions 把 settled 恒写 true", [(ACTIONS_GO, lambda t: sub(
        t, "\t\ts := r.State.Settled()", "\t\ts := true // 改坏：欠的还原全说成已闭合"))],
     [("go test TestActionsJSON", go_test("internal/cli", "TestActionsJSON"))]),
    ("7. Recent 只取 mtime 最大的那一个日文件", [(STORE_GO, lambda t: sub(
        t, "\tfrom := now.Add(-window)",
        "\tfrom := now.Add(-window)\n"
        "\t// 改坏：\"取最新那份\"是这类实现最自然的错法 —— 跨零点时昨天的文件 mtime 旧，\n"
        "\t// 整份被丢掉，界面在凌晨看到的就是半条空线。\n"
        "\tvar newest os.FileInfo\n"
        "\tfor _, e := range ents {\n"
        "\t\tif fi, err := e.Info(); err == nil && (newest == nil || fi.ModTime().After(newest.ModTime())) {\n"
        "\t\t\tnewest = fi\n"
        "\t\t}\n"
        "\t}\n"
        "\tvar keep []os.DirEntry\n"
        "\tfor _, e := range ents {\n"
        "\t\tif fi, err := e.Info(); err == nil && newest != nil && fi.ModTime().Equal(newest.ModTime()) {\n"
        "\t\t\tkeep = append(keep, e)\n"
        "\t\t}\n"
        "\t}\n"
        "\tents = keep"))],
     [("go test TestRecent跨零点续读昨天", go_test("internal/stats", "TestRecent"))]),
]

# ---------------- 主循环 ----------------
only = {x.strip() for x in os.environ.get("ROUNDS_ONLY", "").split(",") if x.strip()}
if only:
    ROUNDS = [r for r in ROUNDS if r[0].split(".")[0] in only]
    print("只跑这些轮：%s" % sorted(only))
files = sorted({f for _, muts, _ in ROUNDS for f, _ in muts})
original = {}
for f in files:
    with open(os.path.join(ROOT, f), encoding="utf-8") as fh:
        original[f] = fh.read()


def read(f):
    with open(os.path.join(ROOT, f), encoding="utf-8") as fh:
        return fh.read()


def restore():
    for f, text in original.items():
        if read(f) != text:
            with open(os.path.join(ROOT, f), "w", encoding="utf-8") as fh:
                fh.write(text)


def dirty():
    return [f for f in files if read(f) != original[f]]


try:
    print("=== 先确认干净树上这些判据全是绿的（否则下面谈不上「抓住改坏」）===")
    if brand_single_source()[0]:
        raise SystemExit("干净树上第 5 节就是红的：%s" % brand_single_source()[1])
    print("  ✓ 绿 第5节 grep 单一真源")
    bads, note = window_probe_pair()
    if bads:
        raise SystemExit("干净树上第 6 节就是红的：%s" % note)
    print("  ✓ 绿 第6节 主窗口采色")
    if page_buttons("C")[0]:
        raise SystemExit("干净树上第 7 节就是红的")
    print("  ✓ 绿 第7节 C 页零控件")

    print("\n=== 七轮反证：每轮改坏一处，判据必须红 ===")
    escaped = 0
    for name, muts, checks in ROUNDS:
        for f, fn in muts:
            with open(os.path.join(ROOT, f), "w", encoding="utf-8") as fh:
                fh.write(fn(original[f]))
        if not dirty():
            raise SystemExit("改坏没落地：%s（这是假绿的头号来源）" % name)
        print("\n%s" % name)
        caught = False
        for cname, fn in checks:
            red, note = fn()
            if red is None:
                print("  ! %s 跑不动，这条不算抓住：%s" % (cname, note))
                continue
            if red:
                caught = True
                print("  ✓ 红 %s —— %s" % (cname, note))
            else:
                print("  · 绿 %s —— %s" % (cname, note))
        if not caught:
            escaped = 1
            print("  ✗ 这一轮没人抓住：覆盖洞")
        restore()
        if dirty():
            raise SystemExit("还原没还原干净：%s" % dirty())

    print("\n=== 改坏全部还原后，判据必须回到绿 ===")
    restore()
    if dirty():
        raise SystemExit("树还是脏的：%s" % dirty())
    if window_probe_pair()[0]:
        raise SystemExit("还原后第 6 节还红：说明红不是那处改坏带来的，判据抓错了东西")
    print("  ✓ 源码与开工前逐字节一致，第 6 节回到绿")
    if escaped:
        raise SystemExit("有轮跑完是绿的：那是覆盖洞，回来补判据")
    print("\n七轮跑完：该红的都红了，还原干净。")
finally:
    restore()
    if dirty():
        print("!!! 退出时源码仍与原文不一致：%s —— 立刻手工从 /tmp 副本还原" % dirty())
PY
