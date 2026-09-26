#!/usr/bin/env bash
# S1-b 的真机验收。跑不出绿就不许说"界面做到了"。
# 口径：能机判的全机判（渲染、文案、回读），需要人点的那两条只打印说明，不代点。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/macos"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
note() { printf '\n=== %s ===\n' "$1"; }
ok()   { printf '  ✓ %s\n' "$1"; }
bad()  { printf '  ✗ %s\n' "$1"; FAIL=1; }

note "0. 中文 locale 冒烟（本机 bash 3.2 会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
fi
if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${HERE}/s1b.sh"; then ok "本脚本自身在中文 locale 下可解析"; else bad "脚本自身解析失败"; fi

note "1. 编译界面壳"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c "/usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk '${SDK}' '${UI}'/Sources/*.swift -o '${BIN}'" 2>"${WORK}/cc.log"; then
  ok "swiftc 编译过"
else
  bad "编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/cc.log"
  printf '\n退出码 %s（编译都没过，后面不跑）\n' "${FAIL}"; exit "${FAIL}"
fi

note "2. --render-probe：面板由代码弹出并真渲染"
PROBE="${WORK}/frame.txt"
: > "${PROBE}"
# 核心二进制现编一份给壳去 exec：判据要的是"面板按真读数渲染"，不是按 fixture。
# （早先这里写死 /usr/bin/go，这台机器上根本没有 —— 编不出核心时面板会退化成
#   一句"核心读不出"，尺寸判据照样绿。所以现在先验核心真产出了，再跑壳。）
GO="$(command -v go || true)"
if [ -z "${GO}" ]; then
  bad "PATH 里找不到 go，核心编不出来"
elif ! ( cd "${ROOT}" && "${GO}" build -o "${WORK}/steward" ./cmd/steward ) >"${WORK}/go.log" 2>&1; then
  bad "核心编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/go.log"
elif [ ! -x "${WORK}/steward" ]; then
  bad "核心编译报成功但二进制不在"
else
  ok "核心现编出来了：$(${WORK}/steward --version 2>&1 | /usr/bin/head -1)"
fi
STEWARD_CORE="${WORK}/steward" STEWARD_PROBE_OUT="${PROBE}" "${BIN}" --render-probe 6 >"${WORK}/probe.out" 2>&1 &
PROBE_PID=$!
sleep 4.5
FRAME="$(/bin/cat "${PROBE}" 2>/dev/null)"
W="$(/usr/bin/sed -n 's/^frame_w=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}")"
H="$(/usr/bin/sed -n 's/^frame_h=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}")"
if [ -n "${W}" ] && [ -n "${H}" ] && [ "${W}" -ge 300 ] && [ "${H}" -ge 200 ]; then
  ok "面板窗口有实际尺寸：${W}x${H}"
else
  bad "面板没弹出来或尺寸不对：w=${W:-无} h=${H:-无}"
  printf '    探针文件：%s\n    壳的输出：%s\n' "${FRAME:-（空）}" "$(/bin/cat "${WORK}/probe.out")"
fi
if /usr/bin/grep -q '^probe=shown' "${PROBE}"; then ok "面板是由代码弹出来的（不需要人点）"; else bad "探针没报 shown"; fi
# 面板上必须真有三颗可按的按钮（合盖 / 常亮 / 常驻），只有一堆文字的界面不算交付。
N="$(/usr/bin/sed -n 's/^buttons=\([0-9]*\)$/\1/p' "${PROBE}" | /usr/bin/head -1)"
if [ -n "${N}" ] && [ "${N}" -ge 3 ]; then
  ok "面板上有 ${N} 颗可按控件（≥3）"
else
  bad "面板上可按控件数=${N:-读不到}，少于 3 颗"
fi
ERR="$(/usr/bin/sed -n 's/^error=//p' "${PROBE}" | /usr/bin/head -1)"
if [ -n "${ERR}" ]; then
  bad "核心读不出：${ERR}"
else
  ok "面板是按核心的真读数渲染的（没有读数错误）"
fi
wait "${PROBE_PID}" 2>/dev/null
if /usr/bin/pgrep -x steward-ui >/dev/null 2>&1; then
  bad "探针到点没自己退出（留着个壳会挡住后面的判据）"; /usr/bin/pkill -x steward-ui 2>/dev/null
else
  ok "探针到点自己退干净"
fi

printf '\n本脚本目前覆盖到第 2 节（Task 3）；契约、文案、回读、出包几节由 Task 5/6/7 补进来。\n'
printf '退出码 %s\n' "${FAIL}"
exit "${FAIL}"
