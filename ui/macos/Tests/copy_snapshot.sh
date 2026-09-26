#!/usr/bin/env bash
# 快照判据：颜色与字号可以改，**字不许改**。
# 基线 testdata/copy-baseline.txt 是 Metrics 落地之前那份二进制打出来的
# 11 个 fixture 全文（单份 status 入参那一版；换皮那次已逐字节证明字没动），这里逐行 diff。
# Metrics 那几行只在多给 fixture 时才印，所以基线（单份 status）里压根没有它们；
# "-" 是"这一份还没取到"的占位符，也只有多参时才用得上。
# 这条红线由这个脚本自己判：基线里一旦出现 surface_/spark_/ledger_，
# 说明有人拿扩展后的口径重打了基线 —— 那这份快照就变成自证了。
# 台面/皮新加的行不在基线里 —— 但只要面板那 14 行多一个空格，这里就红。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC_DIR="$(cd "${HERE}/.." && pwd)"
BASE="${SRC_DIR}/testdata/copy-baseline.txt"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
trap '/bin/rm -rf "${WORK}"' EXIT
FAIL=0

if [ ! -f "${BASE}" ]; then echo "  ✗ 基线不在：${BASE}"; exit 1; fi

if /usr/bin/grep -Eq '^(surface_|spark_|ledger_)' "${BASE}"; then
  echo "  ✗ 基线里已经有台面/折线/台账的行了：那份基线是拿扩展口径打的，"
  echo "    它只能证明\"后来没改\"，证明不了\"字没改\"。判据作废，去把改动回退掉重打。"
  exit 1
fi

SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
if ! /usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk "${SDK}" \
    "${SRC_DIR}"/Sources/*.swift -o "${BIN}" 2>"${WORK}/cc.log"; then
  echo "  ✗ 编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/cc.log"; exit 1
fi

while IFS= read -r f; do
  [ -n "${f}" ] || continue
  if ! "${BIN}" --probe-copy "${SRC_DIR}/testdata/${f}.json" > "${WORK}/${f}.out" 2>&1; then
    echo "  ✗ ${f}：--probe-copy 跑不过"; FAIL=1; continue
  fi
  /usr/bin/awk -v want="### ${f}" 'f{ if (/^### /) exit; print } /^### /{ f = ($0 == want) }' \
      "${BASE}" > "${WORK}/${f}.base"
  if ! /usr/bin/cmp -s "${WORK}/${f}.out" "${WORK}/${f}.base"; then
    echo "  ✗ ${f}：文案与基线不一致"
    /usr/bin/diff "${WORK}/${f}.base" "${WORK}/${f}.out" | /usr/bin/sed 's/^/      /'
    FAIL=1
  fi
done < <(/usr/bin/sed -n 's/^### \(.*\)$/\1/p' "${BASE}")

if [ "${FAIL}" -eq 0 ]; then
  printf '  ✓ 11 个 fixture 的文案与基线逐行相同\n'
else
  printf 'copy_snapshot 有没过的项目\n'
fi
exit "${FAIL}"
