#!/usr/bin/env bash
# 反证 internal/cli/watch.go 那条「起我的那个人一退场，这条流自己收」：
# 每一支变异都得让**指定的那条判据**变红，且只红名单里那几条（精确等集，少红＝有一问没被抓住）。
#
# 为什么这一族值得单独一个驱动：2026-09-29 现场漏放过一次 —— 验收脚本半路被打断，
# 它起的 `steward stats --watch` 又活了 1 小时 8 分钟（ppid 已经变成 1，临时目录早被删了）。
# 那一档的 stdout 指向文件：读者走了也没人关管道，靠"写不出去"发现不了，只能认 ppid 换了人。
#
# 规矩（每一条都是踩过才立的）：
# · 只能启动一次，不许两支变异战役同时跑（会互相盖备份，把半支变异留在源码里）。
# · 变异前先把源码抄进临时屋子并证明它非空；还原后按 sha 与起点核对。绝不 git checkout / git stash
#   —— 那是按 HEAD 还原，工作区领先时等于抹掉没提交的改动。
# · 「没跑」与「逃检」分两本记：编不过（红的是编译器不是判据）算没跑，整包绿才算逃检。
# · 连累的红要写进名单并说明为什么是同一支造的（见 ALIVE 那两句），名单外冒出来的红当场报出来。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
SRC="${ROOT}/internal/cli/watch.go"
BK="$(/usr/bin/mktemp -d)"
trap '/bin/rm -rf "${BK}"' EXIT
W="${BK}/watch.go.orig"
/bin/cp "${SRC}" "${W}" || { echo "BAD 备份这一步就没跑成：${SRC} 抄不进 ${W}"; exit 2; }
[ -s "${W}" ] || { echo "BAD 备份是空的（后面每支变异都会留在源码上）"; exit 2; }
ORIG_SHA="$(/usr/bin/shasum -a 256 "${SRC}" | /usr/bin/awk '{print $1}')"
echo "备份已在（$(/usr/bin/grep -c '' "${W}") 行），起点 sha ${ORIG_SHA}"

mutate() { # $1=file $2=old $3=new
  /usr/bin/python3 - "$1" "$2" "$3" <<'PY'
import sys
p, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
s = open(p, encoding="utf-8").read()
if s.count(old) != 1:
    print("WRONG-ANCHOR 锚点出现 %d 次（要 1 次）：%s" % (s.count(old), old)); sys.exit(3)
open(p, "w", encoding="utf-8").write(s.replace(old, new))
PY
}

REPORT=""
FAIL=0

round() { # $1=名 $2=期望红的名单（逗号分隔；空=整包必须绿） $3=old $4=new
  local name="$1" want="$2" old="$3" new="$4" row
  if ! mutate "${SRC}" "${old}" "${new}"; then
    row="没跑 ${name}：锚点在源码里对不上（这一轮一个字都没改，等于没问）"
    REPORT="${REPORT}${row}
"; FAIL=2; printf '%s\n' "${row}"; return
  fi
  local out rc reds want_norm
  out="$(cd "${ROOT}" && go test ./internal/cli/ -count=1 2>&1)"; rc=$?
  reds="$(printf '%s\n' "${out}" | /usr/bin/grep -E '^--- FAIL: ' | /usr/bin/sed -E 's/^--- FAIL: ([^ ]+).*/\1/' | /usr/bin/sort | /usr/bin/tr '\n' ',')"
  /bin/cp "${W}" "${SRC}"
  if [ "$(/usr/bin/shasum -a 256 "${SRC}" | /usr/bin/awk '{print $1}')" != "${ORIG_SHA}" ]; then
    printf 'BAD %s：还原后 sha 与起点不一致 —— 停下人工看\n' "${name}"; FAIL=2
  fi
  if [ "${rc}" = "0" ]; then
    if [ -n "${want}" ]; then
      row="逃检 ${name}：改成 ${new} 整包还绿，要的却是那几条变红"
      FAIL=1
    else
      row="OK   ${name}：基线，整包绿"
    fi
  elif printf '%s' "${out}" | /usr/bin/grep -q '\[build failed\]'; then
    row="没跑 ${name}：变异编不过，红的是编译器不是判据（${new}）"
    FAIL=2
  elif [ -z "${want}" ]; then
    row="半对 ${name}：基线档却红了：${reds}"
    FAIL=1
  else
    # 精确等集：少红＝这一支有一问没被抓住；多红＝名单外，得先解释才能进名单。
    want_norm="$(printf '%s' "${want}" | /usr/bin/tr ',' '\n' | /usr/bin/grep -v '^$' | /usr/bin/sort | /usr/bin/tr '\n' ',')"
    if [ "${reds}" = "${want_norm}" ]; then
      row="OK   ${name}：红的正好是要的那几条（$(printf '%s' "${reds}" | /usr/bin/tr -dc ',' | /usr/bin/wc -c | /usr/bin/tr -d ' ') 条）"
    elif printf '%s' "${reds}" | /usr/bin/grep -qF -- 'TestWatch_起它的人一没这条流自己收摊'; then
      row="多红 ${name}：孤儿那两条红了，名单外还红了 $(printf '%s' "${reds}" | /usr/bin/sed "s/${want_norm}//") —— 先解释这些红是不是这一支造的"
      FAIL=1
    else
      row="坏红 ${name}：要 ${want_norm}，实际红 ${reds}（要的那几条没全红）"
      FAIL=1
    fi
  fi
  REPORT="${REPORT}${row}
"
  printf '%s\n' "${row}"
}

CALL='if parentGone(startPPID, os.Getppid()) {'
RET='return currentPPID != startPPID'
STREAM='TestWatch_起它的人一没这条流自己收摊'
TABLE='TestParentGone只认起我的那个人换没换'
# 这两条本来只靠 ctx 收。一旦变异让 Watch 在**读者还活着**的第一个 tick 就自己收摊，它们跟着红，
# 是同一支造的连带，不是别处的洞 —— 所以写进名单，而不是当成意外。
ALIVE='TestWatch先播种再出行,TestWatch一行一份'

round W0 "" "os.Getppid()) {" "os.Getppid()) {"
# W1 撤掉「认换人」这件事：ppid 跟自己比，永远看不出换人 → 又变成那个没人看的常驻采集器
round W1 "${STREAM}" "${CALL}" "if parentGone(startPPID, startPPID) {"
# W2 判反：起它的人还在就自己收 → 球每秒断流，那是把功能做没了
round W2 "${STREAM},${ALIVE}" "${CALL}" "if !parentGone(startPPID, os.Getppid()) {"
# W3 谓词永远说「没换人」
round W3 "${TABLE},${STREAM}" "${RET}" "	return false"
# W4 谓词永远说「换人了」
round W4 "${TABLE},${STREAM},${ALIVE}" "${RET}" "	return true"
# W5 换成「爸是 1 号就是孤儿」：一起手就 detached（nohup / setsid）那种本来没有读者，不该掐
round W5 "${TABLE}" "${RET}" "	return currentPPID == 1"

echo "----"
printf '认到的档数：%d（OK %d、逃检/坏红/半对 %d、没跑 %d）\n' \
  "$(printf '%s\n' "${REPORT}" | /usr/bin/grep -c .)" \
  "$(printf '%s\n' "${REPORT}" | /usr/bin/grep -c '^OK')" \
  "$(printf '%s\n' "${REPORT}" | /usr/bin/grep -c -E '^(逃检|坏红|半对)')" \
  "$(printf '%s\n' "${REPORT}" | /usr/bin/grep -c '^没跑')"
printf '源码 sha 收尾核对：%s（要和 %s 一致）\n' \
  "$(/usr/bin/shasum -a 256 "${SRC}" | /usr/bin/awk '{print $1}')" "${ORIG_SHA}"
[ "${FAIL}" = "0" ] || { echo "本轮反证退出码 ${FAIL}"; exit "${FAIL}"; }
echo "本轮反证退出码 0（五支变异加一支基线全过，源码 sha 与改前一致）"
