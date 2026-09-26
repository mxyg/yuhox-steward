#!/usr/bin/env bash
# 判据：主窗口台面四格、折线、台账的读数判定（Sources/Metrics.swift）。
# 最禁止的三件事：一块读不到的格子留半个数（看着像"没问题"）、0 被印成测量值、
# 台账里 settled=false 的那条没被说成"未还原"。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC_DIR="$(cd "${HERE}/.." && pwd)"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
ok() { printf '  ✓ %s\n' "$1"; }
bad() { printf '  ✗ %s\n' "$1"; FAIL=1; }
TD="${SRC_DIR}/testdata"

expect_has() { if /usr/bin/grep -q -- "$2" "$1"; then ok "$3"; else bad "$3（缺 $2）"; fi; }
expect_hasnt() { if /usr/bin/grep -q -- "$2" "$1"; then bad "$3（不该出现 $2）"; else ok "$3"; fi; }
# 台面那一格单独抠出来判：跨格 grep 会误伤（别的格也有"未开启"三个字）。
cell() { /usr/bin/sed -n "s/^surface_$1=//p" "$2" | /usr/bin/head -1; }

printf '=== 编译 Swift 层 ===\n'
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
if ! /usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk "${SDK}" \
    "${SRC_DIR}"/Sources/*.swift -o "${BIN}" 2>"${WORK}/cc.log"; then
  bad "编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/cc.log"; exit 1
fi
ok "swiftc 编译过"

run() { # 名字 status [stats] [history] [ledger]
  local name="$1"; shift
  if ! "${BIN}" --probe-copy "$@" > "${WORK}/${name}.out" 2>"${WORK}/${name}.err"; then
    bad "${name}：--probe-copy 没跑成（$(/bin/cat "${WORK}/${name}.err")）"
  fi
}

run both "${TD}/protecting.json" "${TD}/stats-ok.json" "${TD}/history-ok.json" "${TD}/ledger-mixed.json"
run memerr "${TD}/protecting.json" "${TD}/stats-mem-err.json"
run nostats "${TD}/needs-action.json" "-"
run hist0 "${TD}/off.json" "${TD}/stats-ok.json" "${TD}/history-empty.json" "${TD}/ledger-empty.json"
run badstats "${TD}/off.json" "${TD}/off.json"

printf '\n=== 台面四格：各答两个问题 ===\n'
O="${WORK}/both.out"
if [ "$( /usr/bin/grep -c '^surface_[0-9]=' "${O}" )" -eq 4 ]; then ok "台面正好四格"; else bad "台面格数!=4"; fi
expect_has "${O}" '^surface_lines=4' "格数由判定自己报出来"
L0="$(cell 0 "${O}")"; L1="$(cell 1 "${O}")"; L2="$(cell 2 "${O}")"; L3="$(cell 3 "${O}")"
expect_has <(printf '%s\n' "${L0}") '合盖保护=' "第一格是合盖保护"
expect_has <(printf '%s\n' "${L0}") '保护中' "protecting 那格说保护中"
expect_has <(printf '%s\n' "${L0}") '到 [0-9][0-9]:[0-9][0-9]' "并且带到什么时候（第二个问题）"
expect_has <(printf '%s\n' "${L1}") '防休眠=' "第二格是防休眠"
expect_has <(printf '%s\n' "${L1}") '断言 [0-9] 条' "断言在不在＋条数"
expect_has <(printf '%s\n' "${L1}") '屏幕' "屏幕一起保否"
expect_has <(printf '%s\n' "${L2}") '常驻核心=' "第三格是常驻核心"
expect_has <(printf '%s\n' "${L2}") 'pid' "装没装＋pid 看得见"
expect_has <(printf '%s\n' "${L3}") '负载=' "第四格是负载"
expect_has <(printf '%s\n' "${L3}") 'CPU 24.5%' "CPU 数按实采"
expect_has <(printf '%s\n' "${L3}") '内存 50%' "内存压力按 used/total"

printf '\n=== 读不到＝整格读不到，不许留半个数 ===\n'
M="${WORK}/memerr.out"
LM="$(cell 3 "${M}")"
expect_has <(printf '%s\n' "${LM}") '读不到（内存：vm_stat 超时没答）' "mem.error 那格直说为什么读不到"
expect_hasnt <(printf '%s\n' "${LM}") '24.5' "同一格里不许把还能读的 CPU 留下（半个数最骗人）"
expect_hasnt <(printf '%s\n' "${LM}") '0%' "0 不许被印成测量值"
# 一格塌了不许连带把别格说成读不到。
expect_has <(printf '%s\n' "$(cell 0 "${M}")") '保护中' "其余格照常出数"
expect_has <(printf '%s\n' "$(cell 1 "${M}")") '断言' "其余格照常出数（防休眠）"

printf '\n=== 核心整份没给实采：那一格也是读不到，不是空白 ===\n'
N="${WORK}/nostats.out"
LN="$(cell 3 "${N}")"
expect_has <(printf '%s\n' "${LN}") '读不到（' "没实采也要说为什么"
expect_has <(printf '%s\n' "$(cell 0 "${N}")") '未生效，需要重新开启' "needs-action 那格不许被说成在保护"
expect_hasnt "${N}" '^surface_0=合盖保护=保护中' "最禁止的一格：实测为 0 还印保护中"
LB="$(cell 3 "${WORK}/badstats.out")"
expect_has <(printf '%s\n' "${LB}") '读不到（' "拿错契约（把 status 当 stats 喂）＝读不到，不许崩也不许沿用旧数"

printf '\n=== 折线：点太少不许画出一条冒充走势 ===\n'
expect_has "${O}" '^spark_series=3' "三条线（CPU/内存/网速）"
expect_has "${O}" '^spark_points=3' "三个点"
H0="${WORK}/hist0.out"
expect_has "${H0}" '^spark_points=0' "一个点都没有＝零"
expect_has "${H0}" '还没有采样点' "并且把核心的那句原因原样带出来"

printf '\n=== 实读路径：exec 核心 → 从"JSON＋人读补充行"里抠对象 → 解契约 ===\n'
# 这一段吃的不是 fixture 文件名，而是核心真答出来的那份文本 —— 主窗口将来就是这么取的数。
export FAKE_STATE="${WORK}/fake-state"
echo protecting > "${FAKE_STATE}"
export STEWARD_CORE="${TD}/fake-core.sh" FAKE_STATS="${TD}/stats-ok.json" \
       FAKE_HIST="${TD}/history-ok.json" FAKE_LEDGER="${TD}/ledger-mixed.json"
if ! "${BIN}" --probe-live > "${WORK}/live.out" 2>"${WORK}/live.err"; then
  bad "--probe-live 没跑成：$(/bin/cat "${WORK}/live.err")"
fi
LV="${WORK}/live.out"
expect_has "${LV}" '^surface_lines=4' "核心答了就出四格"
expect_has "${LV}" '保护中' "状态是从核心读的（fake 处于 protecting）"
expect_has "${LV}" 'CPU 24.5%' "实采数字是解出来的，不是猜的"
expect_has "${LV}" '未还原' "台账那三行也是从核心读出来的"
expect_has "${LV}" 'spark_points=3' "折线点数按核心给的点算"
# 核心不答实采（只回一句人读的话）：那一格必须是读不到，不许留 0、也不许沿用上一轮的数。
FAKE_STATS= "${BIN}" --probe-live > "${WORK}/nostat.out" 2>"${WORK}/nostat.err"
expect_has <(cell 3 "${WORK}/nostat.out") '读不到（' "核心没答实采＝读不到，不是空白"
expect_hasnt <(cell 3 "${WORK}/nostat.out") '24.5' "上一轮的数不许留在格子里"
unset STEWARD_CORE FAKE_STATS FAKE_HIST FAKE_LEDGER FAKE_STATE

printf '\n=== 台账：未还原从这里出 ===\n'
expect_has "${O}" '^ledger_lines=3' "三条"
expect_has "${O}" '未还原' "settled=false 那条必须写着未还原"
if [ "$(/usr/bin/grep -c '未还原' "${O}")" -eq 1 ]; then ok "只有那一颗未还原"; else bad "未还原数!=1"; fi
expect_has "${O}" '^ledger_note=有 1 条没闭合' "整份台账的结论也带出来"
expect_has "${H0}" '^ledger_lines=0' "空台账就是空"
expect_has "${H0}" '还没有动过手' "并且直说还没有动过手（含台账路径）"

printf '\n'
if [ "${FAIL}" -eq 0 ]; then echo "metrics_probe 全绿"; else echo "metrics_probe 有没过的项目"; fi
exit "${FAIL}"
