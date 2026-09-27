#!/usr/bin/env bash
# S1-c 的真机验收。第一批：实采面（第 0～4 节）；第二批：品牌真源与主窗口（第 5～7 节）。
# 跑不出绿就不许说"采到了"，也不许说"界面做到了"。
# 口径：能机判的全机判；界面的判据一律读**渲染结果**，不读代码里写的字。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/macos"
WORK="$(/usr/bin/mktemp -d)"
GO="$(command -v go || true)"
BIN="${WORK}/steward"
SW="${WORK}/steward-ui"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path 2>/dev/null || true)"
# 品牌色板真源：采色的期望值只许从这里出，不许从 Brand.swift 取（那等于让被验的东西自己出题）。
TOKENS="$(cd "${ROOT}/.." && pwd)/05-网站/packages/brand/src/tokens.ts"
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

note "5. 品牌真源：色值与字号只许出现在 Brand.swift 一处"
if [ ! -f "${UI}/Sources/Brand.swift" ]; then
  bad "Brand.swift 不在，这一节判不了"
else
  # 同一条正则先在 Brand.swift 上跑一遍：那边必须命中。
  # 整仓命中为零只说明正则写坏了（或品牌文件被搬空），不能当成"别处都干净"。
  SELF="$(/usr/bin/grep -cE "Color\(red:|0x[0-9A-Fa-f]{6}|Font\.system\(size:" "${UI}/Sources/Brand.swift" || true)"
  if [ "${SELF:-0}" -ge 20 ]; then
    ok "Brand.swift 自身命中 ${SELF} 处（正则有效，真源确实住着值）"
  else
    bad "正则打不动 Brand.swift（只命中 ${SELF:-0} 处）：这条 grep 出不了结论"
  fi
  HITS="$(/usr/bin/grep -nE "Color\(red:|0x[0-9A-Fa-f]{6}|\.foregroundColor\(\.(red|green|blue)\)|Font\.system\(size:" "${UI}/Sources/"*.swift 2>/dev/null | /usr/bin/grep -v "/Brand\.swift:" || true)"
  if [ -z "${HITS}" ]; then
    ok "视图里没有第二个色值/字号来源（Brand.swift 之外零命中）"
  else
    bad "品牌值漏到视图里了："
    printf '%s\n' "${HITS}" | /usr/bin/sed 's/^/    /'
  fi
  # 行高也只许走 Brand 那一把尺子：视图里出现裸数字 lineSpacing 就是各算各的。
  BARE="$(/usr/bin/grep -nE "\.lineSpacing\(\[0-9]" "${UI}/Sources/"*.swift 2>/dev/null | /usr/bin/grep -v "/Brand\.swift:" || true)"
  if /usr/bin/grep -q "static func lineSpacing" "${UI}/Sources/Brand.swift" && [ -z "${BARE}" ]; then
    ok "中文行高走 Brand.lineSpacing 一处，视图里没有裸数字"
  else
    bad "行高尺子不唯一：$(printf '%s' "${BARE}" | /usr/bin/head -2)"
  fi
  if [ ! -f "${TOKENS}" ]; then
    bad "品牌真源 tokens.ts 找不到（${TOKENS}）：第 6 节的期望值没有出处"
  else
    ok "期望值出处在 ${TOKENS##*/}"
  fi
fi

note "6. 主窗口：由代码开壳 + 从渲染像素采色（含状态点禁曦金）"
if [ -z "${SDK}" ]; then
  bad "xcrun 找不到 macOS SDK，界面编不了，这一节判不了"
elif ! ( /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" \
        "${UI}"/Sources/*.swift -o "${SW}" ) >"${WORK}/swift.log" 2>&1; then
  bad "界面编译没过"
  /usr/bin/head -20 "${WORK}/swift.log" | /usr/bin/sed 's/^/    /'
elif [ ! -x "${SW}" ]; then
  bad "界面二进制没落盘"
else
  ok "界面编出来了（swiftc，无 Xcode 工程）"
  SPEC="$(/usr/bin/python3 - "${TOKENS}" <<'PY'
import re, sys
src = open(sys.argv[1], encoding="utf-8").read()
def g(k):
    m = re.search(r"\b" + k + r":\s*'#([0-9A-Fa-f]{6})'", src)
    if not m:
        print("真源里找不到 token " + k, file=sys.stderr)
        sys.exit(1)
    return m.group(1).upper()
print("deck=%s,sidebar=%s,card=%s,mainAction=%s,state-lid=%s,state-ledger=%s,"
      "mark_xi=%s,mark_gan=%s"
      % (g("shaft"), g("shaft"), g("surface"), g("xi"), g("ok"), g("alarm"),
         g("xi"), g("gan")))
PY
)"
  if [ -z "${SPEC}" ]; then
    bad "规格没从 tokens.ts 取出来（期望值没有出处，采色判据全部作废）"
  else
    ok "规格取自真源：${SPEC}"
    /bin/chmod +x "${UI}/testdata/fake-core.sh"
    printf 'protecting' > "${WORK}/fake-state"
    # 固定输入跑两遍：第二遍专供量本机渲染抖动（同一处两次的通道差）。
    # 容差不许拍脑袋给，先测噪声再定 —— 不然 0 是"没差"还是"被容掉了"分不清。
    for i in 1 2; do
      STEWARD_COLOR_SPEC="${SPEC}" STEWARD_PROBE_OUT="${WORK}/w${i}.txt" \
      STEWARD_CORE="${UI}/testdata/fake-core.sh" FAKE_STATE="${WORK}/fake-state" \
      FAKE_STATS="${UI}/testdata/stats-ok.json" FAKE_HIST="${UI}/testdata/history-ok.json" \
      FAKE_LEDGER="${UI}/testdata/ledger-mixed.json" \
        "${SW}" --window-probe 6 >"${WORK}/w${i}.log" 2>&1
    done
    # 标志那两笔（曦/绀）走另一条路：把产品自己的视图代码离屏铺一次，再采它自己的像素。
    # 主按钮采的是 xiRaw、状态点采的是 tonePad —— 两处都不碰 Brand.C.xi，
    # 上一批"把 xi 改成绀"的变异四条采色全绿，缺的就是这一条。
    for i in 1 2; do
      STEWARD_COLOR_SPEC="${SPEC}" "${SW}" --brand-probe >"${WORK}/b${i}.txt" 2>&1
    done
    /usr/bin/python3 "${HERE}/s1c_window.py" \
      "${WORK}/w1.txt" "${WORK}/w2.txt" "${SPEC}" \
      "${WORK}/b1.txt" "${WORK}/b2.txt" >"${WORK}/j6.txt" 2>&1
    JR=$?
    if [ ! -s "${WORK}/j6.txt" ]; then
      bad "判据程序没出结论（退出 ${JR}）：空输出不等于全绿"
      [ -f "${WORK}/j6.txt" ] && /usr/bin/head -5 "${WORK}/j6.txt" | /usr/bin/sed 's/^/    /'
    fi
    while IFS= read -r line; do
      case "${line}" in
        'OK '*)   ok "${line#OK }" ;;
        'BAD '*)  bad "${line#BAD }" ;;
        'INFO '*) printf '  · %s\n' "${line#INFO }" ;;
        *)        printf '  %s\n' "${line}" ;;
      esac
    done < "${WORK}/j6.txt"
  fi
fi

note "7. 十组导航：未做的八组零控件（防「导航栏把没做的播成做了」）"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 这条判据是**单向**的：自定义 ButtonStyle 不落 NSButton，所以"做了的页"读 0 也正常，
  # 它只能判"未做的页不许有真控件"。反方向要靠人看截图，别把它读成"有控件=做完了"。
  for p in B C D E F H I J; do
    STEWARD_PROBE_OUT="${WORK}/p${p}.txt" STEWARD_CORE="${BIN}" \
      "${SW}" --window-probe 6 --page "${p}" >"${WORK}/p${p}.log" 2>&1
    V="$(/usr/bin/sed -n 's/^views=\([0-9]*\)$/\1/p' "${WORK}/p${p}.txt" | /usr/bin/head -1)"
    BT="$(/usr/bin/sed -n 's/^buttons=\([0-9]*\)$/\1/p' "${WORK}/p${p}.txt" | /usr/bin/head -1)"
    PG="$(/usr/bin/sed -n 's/^page=\(.*\)$/\1/p' "${WORK}/p${p}.txt" | /usr/bin/head -1)"
    NA="$(/usr/bin/sed -n 's/^nav_items=\([0-9]*\)$/\1/p' "${WORK}/p${p}.txt" | /usr/bin/head -1)"
    if [ "${PG}" != "${p}" ]; then
      bad "${p} 页没停在 ${p}（实测 page=${PG:-无}）：探针数的是别的页"
    elif [ "${V:-0}" -lt 30 ]; then
      bad "${p} 页视图树只有 ${V:-0} 个：树是空的，buttons=0 是假绿"
    elif [ "${BT:-1}" != "0" ]; then
      bad "${p} 页（未做）数出 ${BT} 颗 NSButton：不许有按不动的假控件"
    elif [ "${NA:-0}" != "10" ]; then
      bad "${p} 页左栏只渲染出 ${NA:-读不到} 行，应为 10"
    else
      ok "${p} 页零控件、停在位、左栏十行齐"
    fi
  done
  DONE="$(/usr/bin/sed -n 's/^nav_done=\([0-9]*\)$/\1/p' "${WORK}/w1.txt" | /usr/bin/head -1)"
  if [ "${DONE:-0}" = "2" ]; then
    ok "标「做完了」的组数=2（与能力矩阵一致：A、G）"
  else
    bad "可进的组数读成 ${DONE:-无}，应为 2 —— 多了就是没做的被当成功能在"
  fi
fi

note "8. 悬浮球：三档读数（读不到那一档不许冒充 0）"
FIX="${UI}/testdata"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 期望值是手算的：CPU 24.5% → 88.2 度、内存 32/64 GiB → 半圈、
  # 网速 1.25/4.3 MB/s 按 20 MB/s 满档 → 22.5 与 77.4 度。
  # 手算写在这儿是为了让「界面自己算的数」和「我们认的数」是两回事。
  ball_case() {  # $1=fixture $2=期望那一行
    "${SW}" --ball-probe "$1" > "${WORK}/ball.out" 2>&1 || true
    if /usr/bin/grep -qxF "$2" "${WORK}/ball.out"; then
      ok "$(/usr/bin/basename "$1") → $2"
    else
      bad "$(/usr/bin/basename "$1") 没印出「$2」"
      /usr/bin/head -8 "${WORK}/ball.out" | /usr/bin/sed 's/^/    /'
    fi
  }
  ball_case "${FIX}/stats-ok.json"      "cpu_arc=88.2/360.0"
  ball_case "${FIX}/stats-ok.json"      "mem_arc=180.0/360.0"
  ball_case "${FIX}/stats-ok.json"      "down_arc=22.5/360.0"
  ball_case "${FIX}/stats-ok.json"      "up_arc=77.4/360.0"
  ball_case "${FIX}/stats-ok.json"      "center=CPU 24.5%"
  ball_case "${FIX}/stats-net-err.json" "down_arc=hidden"
  ball_case "${FIX}/stats-net-err.json" "net_arrow_hidden=1"
  ball_case "${FIX}/stats-net-err.json" "cpu_arc=88.2/360.0"
  ball_case "${FIX}/stats-mem-err.json" "mem_arc=hidden"
  # 这一份演的是"核心给了零却没写 error"：分母是 0 时半圈都不许画。
  # 上一行抓不住这种（那块本来就带 error），去掉 total>0 那道守卫只有这条会红。
  ball_case "${FIX}/stats-mem-zero.json" "mem_arc=hidden"
  ball_case "${FIX}/stats-mem-zero.json" "center=CPU 24.5%"
  ball_case "-"                         "cpu_arc=hidden"
  ball_case "-"                         "center=读不到"
  ball_case "-"                         "why=还没取到实采"
fi

note "9. 悬浮球壳：真开一颗球，量窗口属性与渲染像素（不吃桌面截图）"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 期望值仍然只从 tokens.ts 出。第 6 节那份 SPEC 里没有 ball_* 这四支，
  # 单独取一份：拿界面自己的 Brand.swift 当期望值＝让被验的东西自己出题。
  BSPEC="$(/usr/bin/python3 - "${TOKENS}" <<'PY'
import re, sys
src = open(sys.argv[1], encoding="utf-8").read()
def g(k):
    m = re.search(r"\b" + k + r":\s*'#([0-9A-Fa-f]{6})'", src)
    if not m:
        print("真源里找不到 token " + k, file=sys.stderr)
        sys.exit(1)
    return m.group(1).upper()
print("ball_disc=%s,ball_cpu=%s,ball_base=%s,ball_mem=%s"
      % (g("shaft"), g("xi"), g("line"), g("paper")))
PY
)"
  if [ -z "${BSPEC}" ]; then
    bad "球的规格没从 tokens.ts 取出来（采色判据全部作废）"
  else
    ok "球的四支采色规格取自真源：${BSPEC}"
    # 连跑两遍：第二遍专供量本机渲染抖动，容差 = 抖动 + 2（不许拍脑袋给）。
    for i in 1 2; do
      STEWARD_COLOR_SPEC="${BSPEC}" "${SW}" --ball-shell "${FIX}/stats-ok.json" \
        --secs 3 --drag >"${WORK}/ball${i}.txt" 2>&1
    done
    if [ ! -s "${WORK}/ball1.txt" ]; then
      bad "球壳探针第一遍没出读数（空文件）：后面每一条都是空的"
    fi
    /usr/bin/python3 "${HERE}/s1c_ball.py" \
      "${WORK}/ball1.txt" "${WORK}/ball2.txt" "${BSPEC}" >"${WORK}/j9.txt" 2>&1
    JR=$?
    if [ ! -s "${WORK}/j9.txt" ]; then
      bad "判据程序没出结论（退出 ${JR}）：空输出不等于全绿"
      [ -f "${WORK}/j9.txt" ] && /usr/bin/head -5 "${WORK}/j9.txt" | /usr/bin/sed 's/^/    /'
    fi
    while IFS= read -r line; do
      case "${line}" in
        'OK '*)   ok "${line#OK }" ;;
        'BAD '*)  bad "${line#BAD }" ;;
        'INFO '*) printf '  · %s\n' "${line#INFO }" ;;
        *)        printf '  %s\n' "${line}" ;;
      esac
    done < "${WORK}/j9.txt"
  fi
fi

printf '\n本脚本覆盖 S1-c 三批：实采面（0～4）、品牌与主窗口（5～7）、悬浮球（8～9）。\n'
printf '退出码 %s\n' "${FAIL}"
exit "${FAIL}"
