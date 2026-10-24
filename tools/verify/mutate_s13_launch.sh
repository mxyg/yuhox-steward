#!/usr/bin/env bash
# §13「双击 .app 必须有回声」的反证驱动：两支变异各咬一处判据，跑完无条件还原。
#
# 为什么每一支都要重出一次包：§13 判的是 输出/Steward.app 里那一份壳，
# 改完 Sources 不重出包，跑的就是上一版 —— 那轮的绿是假的（这一条亏本项目吃过）。
#
# 用法：bash tools/verify/mutate_s13_launch.sh
# 只许串行跑（两支并发会互相盖备份、把变异烤进源码，这条也吃过）。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
SHELL_SRC="${ROOT}/ui/macos/Sources/Shell.swift"
MUT="/tmp/steward-mutate-s13"
LOCK="/tmp/steward-mutate-s13.lock"

# 单实例锁：上一支还没退干净就开工 = 两支改同一个工作区。
if [ -f "${LOCK}" ]; then
  OLD="$(/bin/cat "${LOCK}" 2>/dev/null || true)"
  if [ -n "${OLD}" ] && /bin/kill -0 "${OLD}" 2>/dev/null; then
    echo "BAD 已经有一支反证在跑（pid ${OLD}），这一支拒绝开工"
    exit 1
  fi
fi
echo "$$" > "${LOCK}"

mkdir -p "${MUT}"
/bin/cp "${SHELL_SRC}" "${MUT}/bk_Shell.swift"
BK_SHA="$(/usr/bin/shasum -a 256 "${MUT}/bk_Shell.swift" | /usr/bin/cut -d' ' -f1)"

restore() {
  /bin/cp "${MUT}/bk_Shell.swift" "${SHELL_SRC}"
}
trap restore EXIT

FAIL=0
RAN=""

# $1=支号 $2=期望红字 $3=perl 替换式（对 Shell.swift 打一处）
round() {
  local id="$1" must="$2" expr="$3"
  /usr/bin/perl -0pi -e "${expr}" "${SHELL_SRC}"
  # 变异得真落到盘上：与备份逐字节相同＝那处替换压根没匹配上，这一支不算抓住。
  if /usr/bin/diff -q "${MUT}/bk_Shell.swift" "${SHELL_SRC}" >/dev/null; then
    echo "BAD ${id} 没打上（源码与备份逐字节相同：替换式没匹配上）"; FAIL=2; return
  fi
  RAN="${RAN} ${id}"
  echo
  echo "=== ${id}：重出包（§13 吃的是包里那一份）==="
  if ! ( cd "${ROOT}" && /bin/bash tools/build/macos-app.sh ) >"${MUT}/pkg-${id}.log" 2>&1; then
    echo "BAD ${id} 出包没过 —— 变异没打上被测产物，这一支不算抓住，看 ${MUT}/pkg-${id}.log"
    FAIL=2; restore; return
  fi
  echo "=== ${id}：跑 §13 ==="
  ( cd "${ROOT}" && /usr/bin/env PATH="/opt/homebrew/bin:${PATH}" \
      /bin/bash tools/verify/slice.sh '^note "13\.' ".slice13-${id}.sh" >/dev/null \
      && /bin/bash "tools/verify/.slice13-${id}.sh" ) >"${MUT}/run-${id}.log" 2>&1
  local rc=$?
  local hits
  hits="$(/usr/bin/grep -c "✗" "${MUT}/run-${id}.log" || true)"
  echo "  退出码 ${rc}、✗ ${hits} 条"
  if [ "${rc}" -eq 0 ] || [ "${hits}" -eq 0 ]; then
    echo "BAD ${id} 跑出来是绿的：这条判据没牙（覆盖洞），看 ${MUT}/run-${id}.log"
    FAIL=1
  elif ! /usr/bin/grep -qF "${must}" "${MUT}/run-${id}.log"; then
    echo "BAD ${id} 红了，但红字里没有「${must}」—— 那是别的判据顺手接住的，不算这一支咬住"
    /usr/bin/grep "✗" "${MUT}/run-${id}.log" | /usr/bin/sed 's/^/    /'
    FAIL=1
  else
    echo "  咬住：红在「${must}」这一行"
    /usr/bin/grep "✗" "${MUT}/run-${id}.log" | /usr/bin/sed 's/^/    /'
  fi
  restore
}

round M1 "启动没开窗" \
  's{菜单栏那一格退成第二个入口。\n        showMainWindow\(\)}{菜单栏那一格退成第二个入口。\n        // showMainWindow()}'

round M2 "重开发不出去" \
  's{func applicationShouldHandleReopen\(_ sender: NSApplication, hasVisibleWindows flag: Bool\)}{func applicationShouldHandleReopenOFF\(_ sender: NSApplication, hasVisibleWindows flag: Bool\)}'

echo
echo "=== 收尾自证：还原 + 重出包 + §13 必须回到全绿 ==="
NOW_SHA="$(/usr/bin/shasum -a 256 "${SHELL_SRC}" | /usr/bin/cut -d' ' -f1)"
if [ "${NOW_SHA}" != "${BK_SHA}" ]; then
  echo "BAD Shell.swift 与备份不一致（sha 对不上），停下人工看"; exit 2
fi
echo "  Shell.swift sha 与备份一致"
if ! ( cd "${ROOT}" && /bin/bash tools/build/macos-app.sh ) >"${MUT}/pkg-final.log" 2>&1; then
  echo "BAD 还原后出包没过"; exit 1
fi
( cd "${ROOT}" && /usr/bin/env PATH="/opt/homebrew/bin:${PATH}" \
    /bin/bash tools/verify/slice.sh '^note "13\.' .slice13-final.sh >/dev/null \
    && /bin/bash "tools/verify/.slice13-final.sh" ) >"${MUT}/run-final.log" 2>&1
RC=$?
if [ "${RC}" -ne 0 ]; then
  echo "BAD 还原后 §13 还是红的：前面那些「咬住」都没落账"; exit 1
fi
/usr/bin/grep -E "✓|✗" "${MUT}/run-final.log" | /usr/bin/sed 's/^/  /'
echo
printf '跑过%s；反证退出码 %s（0＝每一支都红在该红的那一行上，且还原后回到全绿）\n' "${RAN}" "${FAIL}"
exit "${FAIL}"
