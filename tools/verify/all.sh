#!/usr/bin/env bash
# all.sh —— v1.0「一键全绿」验收门（2026-12-04 落地）
# 方案出处：docs/audit/2026-12-04-测试盘点.md §三；验收总纲：docs/v1.0-产品总纲.md §6。
#
# 口径：
#   · 分级串行 L0→L5，每级失败即停，末行给出「死在哪一级、看哪个文件」；
#   · 末尾输出 PASS / FAIL / SKIPPED 汇总表；
#   · 本机环境受限的项（agent 宿主层禁 /bin/ps）单独跑、单独标注「环境受限，真机复核」，
#     不把环境红当通过，也不把真红当环境红——逐包看失败原因再归类；
#   · SKIPPED 不静默：必须带原因；有 SKIPPED 时退出码 2（全绿才是 0）；
#   · 反证战役（改源码、耗时长、只许串行）单列 --falsify，默认不跑；
#   · 单实例锁：all.sh 之间、all.sh 与反证战役互斥。
#
# 用法：
#   bash tools/verify/all.sh              # 日常门 L0～L5
#   bash tools/verify/all.sh --falsify    # 反证战役（改源码再还原，不许并发）
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
cd "${ROOT}"

MODE="gate"
[ "${1:-}" = "--falsify" ] && MODE="falsify"

LOCK="/tmp/steward-all.lock"
LOGDIR="$(/usr/bin/mktemp -d "${TMPDIR:-/tmp}/steward-all.XXXXXX")"

# 锁用 /bin/mkdir 的原子性：目录建成功才算拿到锁（macOS 没有 /usr/bin/mkdir，写错路径
# 会退 127，那条被当成「锁在」就把整个门挡死了——2026-12-04 首跑实测踩过）。
if ! /bin/mkdir "${LOCK}" 2>/dev/null; then
  printf '已有一份 all.sh / 反证战役在跑（锁目录 %s 在），不许并发。\n' "${LOCK}" >&2
  /bin/rm -rf "${LOGDIR}"
  exit 2
fi
cleanup() { /bin/rm -rf "${LOCK}"; }
trap cleanup EXIT

T0="${SECONDS}"

# ---------- 输出协议 ----------
printf '# 日志目录：%s\n\n' "${LOGDIR}"
SUM_ROWS=()
row() { SUM_ROWS+=("${1}|${2}|${3}|${4}"); }   # 级别|名字|状态|说明

level_head() { printf '\n=== %s %s ===\n' "$1" "$2"; }

# 死在这里：记录定位信息，打印失败日志最后 30 行。真正的收场（汇总表+退出码）统一走 finish()。
DIED_LEVEL=""; DIED_WHY=""; DIED_LOG=""
die() {   # $1=级别 $2=原因 $3=日志文件（可空）
  DIED_LEVEL="$1"; DIED_WHY="$2"; DIED_LOG="$3"
  printf '\n✗ 停在第 %s 级：%s\n' "${DIED_LEVEL}" "${DIED_WHY}"
  if [ -n "${DIED_LOG}" ] && [ -f "${DIED_LOG}" ]; then
    printf '—— %s 最后 30 行 ——\n' "${DIED_LOG}"
    /usr/bin/tail -30 "${DIED_LOG}"
  fi
}

# 汇总表：PASS/FAIL/SKIPPED 清单 + 定位行 + 退出码。
# 退出码口径：0=全绿；1=有 FAIL；2=无 FAIL 但有 SKIPPED（盘点口径：缺前提印 SKIP+原因并计非 0）。
finish() {
  printf '\n==================== 汇总 ====================\n'
  printf '%-4s %-30s %-9s %s\n' "级别" "项目" "状态" "说明"
  printf '%s\n' "------------------------------------------------------------------"
  NPASS=0; NFAIL=0; NSKIP=0
  for r in ${SUM_ROWS[@]+"${SUM_ROWS[@]}"}; do
    L="${r%%|*}"; rest="${r#*|}"; N="${rest%%|*}"; rest="${rest#*|}"; S="${rest%%|*}"; W="${rest#*|}"
    printf '%-4s %-30s %-9s %s\n' "${L}" "${N}" "${S}" "${W}"
    case "${S}" in PASS) NPASS=$((NPASS+1)) ;; FAIL) NFAIL=$((NFAIL+1)) ;; *) NSKIP=$((NSKIP+1)) ;; esac
  done
  printf '%s\n' "------------------------------------------------------------------"
  printf 'PASS %s ｜ FAIL %s ｜ SKIPPED %s ｜ 用时 %ss ｜ 日志在 %s\n' \
    "${NPASS}" "${NFAIL}" "${NSKIP}" "$((SECONDS - T0))" "${LOGDIR}"
  if [ "${NFAIL}" -gt 0 ]; then
    printf '停在第 %s 级：%s\n' "${DIED_LEVEL:-?}" "${DIED_WHY:-见上表 FAIL 行}"
    exit 1
  elif [ "${NSKIP}" -gt 0 ]; then
    printf '结论：无 FAIL，但有 SKIPPED——缺前提的项已注明原因，这份不算全绿。\n'
    exit 2
  else
    printf 'ALL GREEN（共 %s 级，用时 %ss）\n' "${NPASS}" "$((SECONDS - T0))"
    exit 0
  fi
}

if [ "${MODE}" = "falsify" ]; then
  # ---------- 反证战役（单列，默认不跑） ----------
  # 三个驱动都会改源码→重编→判据必须红→还原；带单实例锁与 sha 逐支还原，只许串行。
  level_head "F" "反证战役（--falsify）"
  for s in mutate_s1c_ball.sh mutate_s13_launch.sh mutate_watch.sh; do
    FLOG="${LOGDIR}/falsify-${s}.log"
    printf '  → 跑 %s（日志 %s）\n' "${s}" "${FLOG}"
    if bash "${HERE}/${s}" >"${FLOG}" 2>&1; then
      printf '  ✓ %s 反证过：判据咬住了每一处变异\n' "${s}"
      row "F" "反证·${s}" "PASS" ""
    else
      row "F" "反证·${s}" "FAIL" "变异没被咬住或有轮没跑完（日志 ${FLOG}）"
      die "F" "${s} 反证失败：判据有洞或还原出了问题" "${FLOG}"
      finish
    fi
  done
  finish
fi

# ---------- L0 环境门 ----------
level_head "L0" "环境门"
L0_BAD=0
need() {  # $1=命令 $2=用途
  if P="$(command -v "$1" 2>/dev/null)" && [ -n "${P}" ]; then
    printf '  ✓ %-10s %s\n' "$1" "${P}"
  else
    printf '  ✗ %-10s 缺失（%s要用）\n' "$1" "$2"; L0_BAD=1
  fi
}
need go "编译/单测"
need node "JS 语法门"
need xcrun "swiftc/打包"
need python3 "判据脚本"
if [ -n "$(command -v xcrun || true)" ] && /usr/bin/xcrun -f swiftc >/dev/null 2>&1; then
  printf '  ✓ %-10s %s\n' swiftc "$(/usr/bin/xcrun -f swiftc)"
else
  printf '  ✗ swiftc 缺失（界面壳编不了）\n'; L0_BAD=1
fi
# 中文 locale 冒烟：沿用 s1a §0 的判法（bash 3.2 + 全角标点会把参数展开吃掉）
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  printf '  ✓ LC_ALL=zh_CN.UTF-8 参数展开冒烟过\n'
else
  printf '  ✗ 中文 locale 冒烟没过，后面跑出的结论都不算\n'; L0_BAD=1
fi
# /bin/ps 探测：决定 L2 的归类口径、L5 是否可跑（s1b/s1c §1 内嵌 go test ./...）
PS_DENIED=0
PS_MSG="$(/bin/ps -axo pid= 2>&1 >/dev/null || true)"
if ! /bin/ps -axo pid= >/dev/null 2>&1; then
  PS_DENIED=1
  printf '  · /bin/ps 执行被拒（%s）—— 本机是 agent 受限环境，L2 的 ps 类包按「环境受限」归类\n' \
    "$(printf '%s' "${PS_MSG}" | /usr/bin/head -1)"
else
  printf '  ✓ /bin/ps 可执行（本机不是受限环境，L2/L5 按真机口径判）\n'
fi
printf '  · go %s ｜ node %s\n' "$(go version 2>/dev/null | /usr/bin/awk '{print $3}')" "$(node --version 2>/dev/null)"
if [ "${L0_BAD}" != "0" ]; then
  row "L0" "环境门" "FAIL" "工具链缺失或 locale 冒烟没过"
  die "L0" "环境门没过，后面全不算" ""
  finish
fi
row "L0" "环境门" "PASS" "go/node/xcrun/swiftc/python3 齐，locale 冒烟过（ps 受限=${PS_DENIED}）"
printf '  ✓ L0 环境门 PASS\n'

# ---------- L1 编译门 ----------
level_head "L1" "编译门"
L1_LOG="${LOGDIR}/l1-build.log"
if go build ./... >"${L1_LOG}" 2>&1 \
   && GOOS=windows GOARCH=amd64 go build ./... >>"${L1_LOG}" 2>&1 \
   && GOOS=linux GOARCH=amd64 go build ./... >>"${L1_LOG}" 2>&1; then
  printf '  ✓ darwin/windows/linux 三平台 go build ./... 全过\n'
  row "L1" "编译门" "PASS" "darwin + GOOS=windows/linux"
else
  row "L1" "编译门" "FAIL" "go build 没过（日志 ${L1_LOG}）"
  die "L1" "编译门没过：go build ./... 或跨平台编译失败" "${L1_LOG}"
  finish
fi

# ---------- L2 单测门 ----------
# 环境受限包名单：这三个包的测试会真的去执行 /bin/ps
#   internal/procs（e2e_darwin_test.go）、internal/stats（collector.go）、internal/tray（collect_darwin.go）。
# agent 宿主层禁 ps 时它们必然红；真机终端不受此限。归类规则：
#   · 编译失败（build failed）在任何环境都算真红，不当环境红放过；
#   · ps 被禁时，这三个包的用例失败标「环境受限，真机复核」，失败明细照印，供人核对；
#   · ps 可用时（真机终端），它们的失败就是真红，直接停。
# 其余包必须真绿，不参与归类。
level_head "L2" "单测门"
RESTRICTED="internal/procs internal/stats internal/tray"
PKGS="$(go list ./... | /usr/bin/grep -v -e '/internal/procs$' -e '/internal/stats$' -e '/internal/tray$')"
MAIN_N="$(printf '%s\n' "${PKGS}" | /usr/bin/wc -l | /usr/bin/tr -d ' ')"
L2_LOG="${LOGDIR}/l2-test-main.log"
if go test -count=1 ${PKGS} >"${L2_LOG}" 2>&1; then
  printf '  ✓ 主体 %s 个包 go test -count=1 全绿\n' "${MAIN_N}"
  row "L2" "单测门·主体${MAIN_N}包" "PASS" "其余包真绿"
else
  row "L2" "单测门·主体${MAIN_N}包" "FAIL" "非受限包有真红（日志 ${L2_LOG}）"
  die "L2" "主体包单测没过（这些包不依赖 ps，是真好红）" "${L2_LOG}"
  finish
fi
for pkg in ${RESTRICTED}; do
  # 日志名取包名末段：包路径带斜杠，直接拼进文件名会当成目录（首跑踩过：l2-test-internal/procs.log 写不进去）。
  RLOG="${LOGDIR}/l2-test-${pkg##*/}.log"
  if go test -count=1 "./${pkg}" >"${RLOG}" 2>&1; then
    printf '  ✓ %-24s 绿（环境受限包在本机也能绿，更好）\n' "${pkg}"
    row "L2" "单测门·${pkg}" "PASS" ""
  elif /usr/bin/grep -q 'build failed' "${RLOG}"; then
    row "L2" "单测门·${pkg}" "FAIL" "编译失败——真代码缺陷，与 ps 无关（日志 ${RLOG}）"
    die "L2" "${pkg} 连编译都过不了：这是真缺陷，不算环境红" "${RLOG}"
    finish
  elif [ "${PS_DENIED}" = "1" ]; then
    NFAIL="$(/usr/bin/grep -c -- '--- FAIL' "${RLOG}" || true)"
    printf '  · %-24s %s 例失败，失败细节：\n' "${pkg}" "${NFAIL}"
    /usr/bin/grep -- '--- FAIL' "${RLOG}" | /usr/bin/sed 's/^/      /'
    printf '      → 本机 /bin/ps 被宿主层禁（L0 已探明），这些用例吃 ps 实采，归「环境受限，真机复核」。\n'
    printf '      → 真机终端复跑 go test ./%s/ 才是这条的最终口径。\n' "${pkg}"
    row "L2" "单测门·${pkg}" "SKIPPED" "环境受限，真机复核（ps 被禁，${NFAIL} 例红在 ps 依赖上）"
  else
    row "L2" "单测门·${pkg}" "FAIL" "ps 可用还红——真回归（日志 ${RLOG}）"
    die "L2" "${pkg} 在 /bin/ps 可用的环境下仍失败：这是真回归" "${RLOG}"
    finish
  fi
done

# ---------- L3 语法门 ----------
level_head "L3" "语法门"
L3_BAD=0
for f in desktop/src/main/main.js desktop/src/main/preload.js desktop/src/renderer/app.js desktop/scripts/copy-brand.js; do
  if node --check "${ROOT}/${f}" >/dev/null 2>&1; then
    printf '  ✓ node --check %s\n' "${f}"
  else
    printf '  ✗ node --check %s\n' "${f}"
    node --check "${ROOT}/${f}" 2>&1 | /usr/bin/head -5 | /usr/bin/sed 's/^/      /'
    L3_BAD=1
  fi
done
for f in "${HERE}"/*.sh "${HERE}"/fixtures/*/rounds.sh; do
  [ -f "${f}" ] || continue
  if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${f}" >/dev/null 2>&1; then
    printf '  ✓ bash -n %s\n' "${f#"${ROOT}"/}"
  else
    printf '  ✗ bash -n %s\n' "${f#"${ROOT}"/}"
    L3_BAD=1
  fi
done
for f in "${HERE}"/*.py; do
  [ -f "${f}" ] || continue
  if /usr/bin/python3 -m py_compile "${f}" >/dev/null 2>&1; then
    printf '  ✓ py_compile %s\n' "${f##*/}"
  else
    printf '  ✗ py_compile %s\n' "${f##*/}"
    L3_BAD=1
  fi
done
if [ "${L3_BAD}" != "0" ]; then
  row "L3" "语法门" "FAIL" "JS/bash/python 语法有没过的（见上方 ✗ 行）"
  die "L3" "语法门没过，看上面 ✗ 的文件" ""
  finish
fi
row "L3" "语法门" "PASS" "desktop JS 三件套+copy-brand；verify 全部 sh/py"
printf '  ✓ L3 语法门 PASS\n'

# ---------- L4 打包门 ----------
level_head "L4" "打包门"
L4_LOG="${LOGDIR}/l4-app.log"
if bash tools/build/macos-app.sh >"${L4_LOG}" 2>&1; then
  printf '  ✓ tools/build/macos-app.sh 出包 + 包内自检全绿\n'
else
  row "L4" "打包门" "FAIL" "出包脚本没跑过（日志 ${L4_LOG}）"
  die "L4" "macos-app.sh 失败" "${L4_LOG}"
  finish
fi
APP="${ROOT}/输出/Steward.app"
L4_BAD=0
for f in "${APP}/Contents/Info.plist" "${APP}/Contents/MacOS/steward-ui" "${APP}/Contents/MacOS/steward"; do
  if [ -e "${f}" ]; then printf '  ✓ 产物在：%s\n' "${f#"${ROOT}"/}"; else printf '  ✗ 产物缺：%s\n' "${f#"${ROOT}"/}"; L4_BAD=1; fi
done
# 目录纪律（总纲 §6.3）：输出/ 里只许有当次出的 Steward.app
STRAY="$(/bin/ls -A "${ROOT}/输出" 2>/dev/null | /usr/bin/grep -v '^Steward\.app$' || true)"
if [ -n "${STRAY}" ]; then
  printf '  ✗ 输出/ 目录纪律：夹杂物 %s（只许 Steward.app）\n' "$(printf '%s ' ${STRAY})"
  L4_BAD=1
else
  printf '  ✓ 输出/ 目录纪律：只有 Steward.app，无夹具无 .DS_Store\n'
fi
if [ "${L4_BAD}" != "0" ]; then
  row "L4" "打包门" "FAIL" "产物缺件或 输出/ 有夹杂物"
  die "L4" "产物校验没过，见上方 ✗" ""
  finish
fi
row "L4" "打包门" "PASS" "Steward.app 产出且自检过；输出/ 目录纪律干净"
printf '  ✓ L4 打包门 PASS\n'

# ---------- L5 界面截图门 ----------
# 前置自检（盘点 §三）：GUI 会话、屏幕录制权限、品牌真源、ffmpeg、ps 可用。
# 为什么 ps 也要查：s1b/s1c §1 内嵌 go test ./...，ps 被禁时它们必在 §1 环境红，
# 这一门就出不了真实结论——与其跑出一个假红/假绿，不如 SKIPPED 并写明原因（不许假装绿）。
level_head "L5" "界面截图门"
L5_SKIP=()
launchctl print "gui/$(id -u)" >/dev/null 2>&1 \
  || L5_SKIP+=("没有 GUI 会话（launchctl print gui/$(id -u) 失败）——本门要在真实桌面开窗采像素")
[ -f "${ROOT}/../05-网站/packages/brand/src/tokens.ts" ] \
  || L5_SKIP+=("品牌真源 ../05-网站/packages/brand/src/tokens.ts 不在盘上——s1c 采色判据没期望值")
command -v ffmpeg >/dev/null 2>&1 \
  || L5_SKIP+=("缺 ffmpeg——s1b §6 菜单栏逐像素回读裁不动")
SC_TMP="${LOGDIR}/sc-probe.png"
if ! /usr/sbin/screencapture -x "${SC_TMP}" >/dev/null 2>&1 || [ ! -s "${SC_TMP}" ]; then
  L5_SKIP+=("screencapture 拍不出图——屏幕录制权限没给或无显示器")
fi
[ "${PS_DENIED}" = "0" ] || L5_SKIP+=("/bin/ps 被宿主层禁——s1b/s1c §1 内嵌 go test ./... 必然环境红，本门出不了真实结论")
if [ "${#L5_SKIP[@]}" -gt 0 ]; then
  printf '  · SKIPPED（不许假装绿），原因：\n'
  for r in ${L5_SKIP[@]+"${L5_SKIP[@]}"}; do printf '      – %s\n' "${r}"; done
  printf '  · 真机口径：人在前台、授权屏幕录制、/bin/ps 可用的终端里跑\n        bash tools/verify/s1b.sh && STEWARD_ALLOW_SCREEN=1 bash tools/verify/s1c.sh\n'
  row "L5" "界面截图门" "SKIPPED" "本机 GUI 前提不齐：${L5_SKIP[*]}"
else
  printf '  · 前提齐（GUI 会话/截屏/品牌真源/ffmpeg/ps），开始跑 s1b → s1c；桌面上会真开窗。\n'
  L5B_LOG="${LOGDIR}/l5-s1b.log"
  if bash tools/verify/s1b.sh >"${L5B_LOG}" 2>&1; then
    printf '  ✓ s1b.sh（界面壳面）全绿\n'
  else
    row "L5" "界面截图门" "FAIL" "s1b.sh 有红（日志 ${L5B_LOG}）"
    die "L5" "s1b.sh 没过" "${L5B_LOG}"
    finish
  fi
  L5C_LOG="${LOGDIR}/l5-s1c.log"
  if STEWARD_ALLOW_SCREEN=1 bash tools/verify/s1c.sh >"${L5C_LOG}" 2>&1; then
    printf '  ✓ s1c.sh（全量战役，屏上闸开）全绿\n'
  else
    row "L5" "界面截图门" "FAIL" "s1c.sh 有红（日志 ${L5C_LOG}）"
    die "L5" "s1c.sh 没过" "${L5C_LOG}"
    finish
  fi
  row "L5" "界面截图门" "PASS" "s1b + s1c（屏上闸开）全绿"
fi

finish
