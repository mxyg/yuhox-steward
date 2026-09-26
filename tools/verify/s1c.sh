#!/usr/bin/env bash
# S1-c 的真机验收。第一批：实采面（第 0～4 节）。跑不出绿就不许说"采到了"。
# 口径：能机判的全机判；界面那两批（品牌 token、主窗口、悬浮球）的节以后接在同一份脚本里。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
WORK="$(/usr/bin/mktemp -d)"
GO="$(command -v go || true)"
BIN="${WORK}/steward"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
note() { printf '\n=== %s ===\n' "$1"; }
ok()   { printf '  ✓ %s\n' "$1"; }
bad()  { printf '  ✗ %s\n' "$1"; FAIL=1; }
skip() { printf '  · %s\n' "$1"; }

note "0. 中文 locale 冒烟（本机 bash 3.2 会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
fi
for s in "${HERE}/s1c.sh" "${HERE}/s1b.sh" "${HERE}/s1a.sh" "${HERE}/stats_fixture_refresh.sh" "${ROOT}/tools/build/macos-app.sh"; do
  if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${s}"; then
    ok "$(/usr/bin/basename "${s}") 自身可解析"
  else
    bad "解析不了：${s}"
  fi
done

note "1. 编译与测试（含三个平台）"
if [ -z "${GO}" ]; then
  bad "找不到 go（command -v go 为空），后面全不算"
else
  ok "go 在 ${GO}"
fi
if [ -n "${GO}" ] && ( cd "${ROOT}" && "${GO}" test -count=1 ./... ) >"${WORK}/test.log" 2>&1; then
  ok "go test ./... 全过"
else
  bad "go test 没过"
  /usr/bin/tail -20 "${WORK}/test.log" 2>/dev/null | /usr/bin/sed 's/^/    /'
fi
for pair in "linux/amd64:0" "windows/amd64:0" "darwin/arm64:1"; do
  p="${pair%%:*}"; cg="${pair##*:}"; os="${p%%/*}"; arch="${p##*/}"
  if [ -n "${GO}" ] && ( cd "${ROOT}" && CGO_ENABLED="${cg}" GOOS="${os}" GOARCH="${arch}" "${GO}" build -o /dev/null ./cmd/steward ) 2>"${WORK}/b.log"; then
    ok "跨平台编译 ${p}（CGO_ENABLED=${cg}）过"
  else
    bad "跨平台编译 ${p} 没过："
    /usr/bin/head -5 "${WORK}/b.log" | /usr/bin/sed 's/^/    /'
  fi
done

note "2. stats 契约：九块一块不许少，取不到要带上原因"
if [ -n "${GO}" ]; then
  ( cd "${ROOT}" && "${GO}" build -o "${BIN}" ./cmd/steward ) >"${WORK}/build.log" 2>&1
fi
if [ ! -x "${BIN}" ]; then
  bad "核心没编出来（这一条不绿，下面所有实采判据都是假的）"
else
  ok "核心真编出来了"
  "${BIN}" stats --json >"${WORK}/s.json" 2>&1
  if ! /usr/bin/python3 -c 'import json,sys; json.load(open(sys.argv[1]))' "${WORK}/s.json" 2>/dev/null; then
    bad "stats --json 不是合法 JSON，后面不用判了"
    /usr/bin/head -5 "${WORK}/s.json" | /usr/bin/sed 's/^/    /'
  else
    ok "stats --json 解得出（缩进版也是合法 JSON）"
    for k in generatedAt windowSec cpu mem swap net disk procs host; do
      if /usr/bin/grep -q "\"${k}\":" "${WORK}/s.json"; then ok "顶层键 ${k} 在"; else bad "顶层键 ${k} 缺席：界面会把它读成 0"; fi
    done
    # 页大小必须从 vm_stat 自己那行出来。本机是 16384；写死 4096 的实现会在这里红。
    PS="$(/usr/bin/grep -o '"pageSize": *[0-9]*' "${WORK}/s.json" | /usr/bin/head -1 | /usr/bin/tr -dc '0-9')"
    if [ "${PS}" = "16384" ]; then
      ok "页大小 ${PS} 从系统读出来（不是硬编码 4096）"
    else
      bad "页大小读成 ${PS:-空}，本机应为 16384"
    fi
    if /usr/bin/grep -q '"iface": *"en0' "${WORK}/s.json"; then
      ok "网速算的是 en0"
    else
      bad "没认出 en0：$(/usr/bin/grep -o '"iface": *"[^"]*"' "${WORK}/s.json")"
    fi
    if /usr/bin/grep -q '"error": *"[^"]' "${WORK}/s.json"; then
      skip "有块读不到（这台机器上正常应该一条都没有）："
      /usr/bin/grep -o '"error": *"[^"]*"' "${WORK}/s.json" | /usr/bin/sed 's/^/      /'
      bad "本机 vm_stat/netstat/ps 都在，任何一块读不到都是缺陷"
    else
      ok "没有一块读不到"
    fi
  fi
fi

note "3. lo0 排除与量级（本机 loopback 累计 2.1 万亿字节，混进来网速会荒谬）"
if [ -x "${BIN}" ] && [ -s "${WORK}/s.json" ]; then
  "${BIN}" stats --json 2>/dev/null | /usr/bin/python3 -c '
import json, sys
d = json.load(sys.stdin)
net, mem = d["net"], d["mem"]
iface = net.get("iface", "")
assert "lo0" not in iface.split(","), "lo0 混进来了：%s" % iface
assert net.get("totalIn", 0) > 0, "en0 的累计字节应为正，got %s" % net
assert mem.get("total", 0) > 0 and mem["used"] > 0, "内存为空：假读数"
assert mem["used"] + mem["reclaimable"] <= mem["total"] * 11 // 10, "已用+可回收超出总内存 10%%：口径错了"
gib = 1024 ** 3
print("  ✓ 网卡=%s 已用=%.1fGiB 可回收=%.1fGiB 总=%.1fGiB" % (
    iface, mem["used"] / gib, mem["reclaimable"] / gib, mem["total"] / gib))
' || bad "上面这条 python 断言没过（或 stats --json 不是合法 JSON）"
else
  bad "第 2 节没出 JSON，这一节判不了"
fi

note "4. --watch：hello 先行、一行一份、播种点不进流、退出干净"
if [ -x "${BIN}" ]; then
  "${BIN}" stats --watch --every 0.5 >"${WORK}/w.jsonl" 2>&1 &
  WP=$!
  /bin/sleep 3.5
  /bin/kill "${WP}" 2>/dev/null
  /bin/sleep 0.3
  if /usr/bin/pgrep -f "${WORK}/steward stats --watch" >/dev/null 2>&1; then
    bad "--watch 没跟着退（留着就是一个没人看的常驻采集器）"
  else
    ok "--watch 退干净"
  fi
  FIRST="$(/usr/bin/head -1 "${WORK}/w.jsonl")"
  if printf '%s' "${FIRST}" | /usr/bin/grep -q '"kind": *"hello"'; then
    ok "第一行是 hello（界面靠它判断流活了，而不是等第一个数）"
  else
    bad "第一行不是 hello：${FIRST}"
  fi
  NLINES="$(/usr/bin/grep -c . "${WORK}/w.jsonl" || true)"
  if [ "${NLINES:-0}" -ge 4 ]; then ok "3.5 秒出了 ${NLINES} 行（≥4）"; else bad "行数太少：${NLINES:-0}"; fi
  /usr/bin/tail -n +2 "${WORK}/w.jsonl" | /usr/bin/python3 -c '
import json, sys
n = 0
for i, ln in enumerate(sys.stdin):
    ln = ln.strip()
    if not ln:
        continue
    d = json.loads(ln)          # 解不出就直接抛：一行一份是硬要求
    if d.get("kind") == "error":
        continue
    assert d.get("windowSec", 0) > 0, "第 %d 行窗口为 %s：播种点漏进流了" % (i, d.get("windowSec"))
    assert d.get("mem", {}).get("total", 0) > 0, "第 %d 行内存为空：那是假读数" % i
    n += 1
assert n >= 3, "可用读数太少：%d 行" % n
print("  ✓ %d 行都是可用的完整读数" % n)
' || bad "有行解不出 / 窗口为 0（播种点漏进流）"
else
  bad "第 2 节核心没编出来，这一节判不了"
fi

printf '\n本脚本目前覆盖 S1-c 的第 0～4 节（实采面）。品牌 token、主窗口、悬浮球三节随后两批接进来。\n'
printf '退出码 %s\n' "${FAIL}"
exit "${FAIL}"
