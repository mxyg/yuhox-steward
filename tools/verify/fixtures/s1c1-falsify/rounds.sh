#!/usr/bin/env bash
# S1-c 第一批（实采面）的反证驱动：一次性产物，不进仓库。
# 每轮把源码故意改坏一处 → 重新编译被测产物 → 跑对应判据 → 期望红 → 从内存里的原文还原。
# 原文只在内存里存一份 dict：不搞 .bak + move，还原失败就当场炸，不留半改坏的树。
set -uo pipefail
# 2026-12-04 从 输出/ 迁到 tools/verify/fixtures/：目录深了一级，/../.. 改成 /../../..。
ROOT="$(cd "$(dirname "$0")/../../.." && pwd)"
export LC_ALL="${LC_ALL:-zh_CN.UTF-8}"
exec /usr/bin/python3 - "$ROOT" <<'PY'
import json
import os
import re
import subprocess
import sys

ROOT = sys.argv[1]
GO = os.environ.get("GO", "/opt/homebrew/bin/go")
BIN = "/tmp/steward-falsify-bin"


def sh(args):
    # 一律走 argv 列表，不过 shell：判据里带中文与 %s，拼成 shell 字符串只会自己咬自己。
    p = subprocess.run(args, cwd=ROOT, capture_output=True, text=True)
    return p.returncode, (p.stdout or "") + (p.stderr or "")


# ---------------- 判据 ----------------
# 每条判据返回 True = 抓住了改坏（红）。判据自己必须是"没改坏时绿"的，主循环开头先验一遍。
def unit(pkg, run):
    def f():
        code, out = sh([GO, "test", "-count=1", "./" + pkg, "-run", run])
        tail = out.strip().splitlines()[-1] if out.strip() else ""
        # 编译错不算红：那是改坏没写对，不是判据抓住了东西。
        if "[build failed]" in out or "cannot use" in out or "declared and not used" in out:
            return None, "编译没过，这一轮不算：%s" % tail[:200]
        return code != 0, tail
    return f


def build():
    code, out = sh([GO, "build", "-o", BIN, "./cmd/steward"])
    return code == 0, out.strip()[-200:]


def stats_json():
    # 每轮都重新编译被测产物：拿上一轮的二进制跑判据，得到的绿是假的。
    ok, err = build()
    if not ok:
        return None, "核心没编出来：%s" % err
    _, js = sh([BIN, "stats", "--json"])
    return js, ""


# 判据统一返回 (caught, note)：caught=True 表示这条判据当场把改坏判出来了（红）。
def machine_page_size():
    js, err = stats_json()
    if js is None:
        raise SystemExit("被测产物没编出来，改坏写崩了编译：%s" % err)
    m = re.search(r'"pageSize": *([0-9]+)', js)
    got = m.group(1) if m else "空"
    return got != "16384", "pageSize=%s（本机应为 16384）" % got


def machine_mem_sane():
    js, err = stats_json()
    if js is None:
        raise SystemExit("被测产物没编出来，改坏写崩了编译：%s" % err)
    try:
        d = json.loads(js)
    except Exception as e:
        return True, "stats --json 解不出：%s" % e
    mem = d.get("mem", {})
    if mem.get("error") or not mem.get("used"):
        return True, "内存这块坏了：%s" % (mem.get("error") or "used=0")
    over = mem.get("used", 0) + mem.get("reclaimable", 0) > mem.get("total", 1) * 11 // 10
    return over, "used=%.1fGiB reclaimable=%.1fGiB total=%.1fGiB" % (
        mem.get("used", 0) / 2**30, mem.get("reclaimable", 0) / 2**30, mem.get("total", 0) / 2**30)


def machine_lo0():
    js, err = stats_json()
    if js is None:
        raise SystemExit("被测产物没编出来，改坏写崩了编译：%s" % err)
    try:
        d = json.loads(js)
    except Exception:
        return True, "stats --json 解不出"
    iface = d.get("net", {}).get("iface", "")
    return "lo0" in iface.split(","), "iface=%s" % iface


# ---------------- 改坏 ----------------
PARSE = "internal/stats/parse.go"
COLLECTOR = "internal/stats/collector.go"
WATCH = "internal/cli/watch.go"


def sub(text, old, new):
    if text.count(old) != 1:
        raise SystemExit("改坏点没唯一命中（出现 %d 次）：%r" % (text.count(old), old[:60]))
    return text.replace(old, new, 1)


ROUNDS = [
    ("1. 页大小写死 4096", [(PARSE, lambda t: sub(
        t, "pageSize := toU(pm[1])", "pageSize := uint64(4096) // 改坏：写死"))],
     [("go test TestParseVMStat", unit("internal/stats", "TestParseVMStat")),
      ("s1c 第2节 页大小=16384", machine_page_size)]),
    ("2. 放 lo0 进候选网卡", [(PARSE, lambda t: sub(
        sub(t, 'if name == "lo0" || isTunnel(name)', "if isTunnel(name)"),
        'return strings.HasPrefix(n, "en") || strings.HasPrefix(n, "bridge") || strings.HasPrefix(n, "bond")',
        'return strings.HasPrefix(n, "en") || strings.HasPrefix(n, "bridge") ||\n\t\tstrings.HasPrefix(n, "bond") || strings.HasPrefix(n, "lo")'))],
     [("go test TestNetIfaces", unit("internal/stats", "TestNetIfaces")),
      ("s1c 第3节 lo0 排除", machine_lo0)]),
    ("3. 计数器回绕改取绝对值", [(PARSE, lambda t: sub(
        t,
        "\tif cur.In < prev.In || cur.Out < prev.Out {\n\t\treturn 0, 0, fmt.Errorf(\"网卡计数器回绕（in %d→%d, out %d→%d），这一轮网速读不出\", prev.In, cur.In, prev.Out, cur.Out)\n\t}\n\treturn float64(cur.In-prev.In) / secs, float64(cur.Out-prev.Out) / secs, nil",
        "\tdIn, dOut := cur.In - prev.In, cur.Out - prev.Out\n\tif cur.In < prev.In {\n\t\tdIn = prev.In - cur.In // 改坏：回绕当正常，取个正数就完事\n\t}\n\tif cur.Out < prev.Out {\n\t\tdOut = prev.Out - cur.Out\n\t}\n\treturn float64(dIn) / secs, float64(dOut) / secs, nil"))],
     [("go test TestNetRate回绕不报负数", unit("internal/stats", "TestNetRate"))]),
    ("4. inactive 算进已用", [(PARSE, lambda t: sub(
        t, 'Used:        (pages["active"] + pages["wired"] + pages["compressor"]) * pageSize',
        'Used:        (pages["active"] + pages["inactive"] + pages["wired"] + pages["compressor"]) * pageSize'))],
     [("go test TestMemView口径", unit("internal/stats", "TestMemView")),
      ("s1c 第3节 内存量级", machine_mem_sane)]),
    ("5. Watch 咽掉播种点（去掉 continue）", [(WATCH, lambda t: sub(
        t, "if errors.Is(err, stats.ErrNoWindow) {",
        "if false && errors.Is(err, stats.ErrNoWindow) { // 改坏：半份数据照样进流"))],
     [("go test TestWatch", unit("internal/cli", "TestWatch"))]),
    ("6. Sample 把内存的 Error 咽掉", [(COLLECTOR, lambda t: sub(
        t, "s.Mem = MemStat{Error: p.memErr.Error()}", "s.Mem = MemStat{} // 改坏：留一串 0 给界面"))],
     [("go test Test读不到的块各自带话出去", unit("internal/stats", "Test读不到的块各自带话出去"))]),
]

# ---------------- 主循环 ----------------
files = sorted({f for _, muts, _ in ROUNDS for f, _ in muts})
original = {}
for f in files:
    with open(os.path.join(ROOT, f), encoding="utf-8") as fh:
        original[f] = fh.read()


def restore():
    for f, text in original.items():
        p = os.path.join(ROOT, f)
        with open(p, encoding="utf-8") as fh:
            if fh.read() == text:
                continue
        with open(p, "w", encoding="utf-8") as fh:
            fh.write(text)


def dirty():
    return [f for f in files if open(os.path.join(ROOT, f), encoding="utf-8").read() != original[f]]


try:
    print("=== 先确认干净树上这些判据全是绿的（否则下面谈不上'抓住改坏'）===")
    clean_fail = 0
    for name, _, checks in ROUNDS:
        for cname, fn in checks:
            red, note = fn()
            if red is None:
                raise SystemExit("干净树上判据跑不起来：%s / %s（%s）" % (name, cname, note))
            if red:
                clean_fail = 1
                print("  ✗ 没改坏就红了，这条判据本身有问题：%s / %s（%s）" % (name, cname, note))
            else:
                print("  ✓ 绿 %s" % cname)
    if clean_fail:
        raise SystemExit("干净树不绿：先修判据，再谈反证")

    print("\n=== 六轮反证：每轮改坏一处，判据必须红 ===")
    escaped = 0
    for name, muts, checks in ROUNDS:
        for f, fn in muts:
            with open(os.path.join(ROOT, f), encoding="utf-8") as fh:
                t = fh.read()
            with open(os.path.join(ROOT, f), "w", encoding="utf-8") as fh:
                fh.write(fn(t))
        if not dirty():
            raise SystemExit("改坏没落地：%s（这是假绿的头号来源）" % name)
        print("\n%s" % name)
        caught = False
        for cname, fn in checks:
            red, note = fn()
            if red is None:
                print("  ! %s 编译没过，这条不算抓住：%s" % (cname, note))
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
    if escaped:
        raise SystemExit("有轮跑完是绿的：那是覆盖洞，回来补用例")
    print("\n六轮全部被抓住，源码已还原（工作区与进来时逐字节一致）。")
finally:
    restore()
    if dirty():
        print("!!! 这些文件还带着改坏：%s —— 手工从 /tmp 副本还原，别用 git checkout" % dirty())
PY
