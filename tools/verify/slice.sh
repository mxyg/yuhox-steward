#!/usr/bin/env bash
# 从盘上那份 s1c.sh 里抽一段跑（不另抄考卷：抄出来的那份绿了不算 s1c.sh 绿）。
# 用法：slice.sh '<note 起始正则>' <落盘文件名> ['<下一节的正则：抽到这儿为止>']
# 只有两件产物（${BIN} 核心、${SW} 界面）就地补编出来 —— 那是前置，不是判据。
# 抽出来的那份必须落在 tools/verify/ 里：前言的 HERE/ROOT/UI 都是从 $0 推的，
# 换目录就等于把 "${HERE}/xxx.py" 指到一个不存在的文件上（那叫判据没跑，不叫判过了）。
# 落盘名一律 .sliceNNN.sh：那是派生物，.gitignore 已经把它挡掉，别提交。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC="${HERE}/s1c.sh"
PAT="${1:-^note \"11\\.}"
END="${3:-}"
OUT="${HERE}/${2:-.slice.sh}"
{
  # 前言一字不改：HERE/ROOT/UI/WORK/BIN/SW/SDK/TOKENS/tok()/note()/ok()/bad()/skip()/feed()
  /usr/bin/awk '/^note "0\./{exit} {print}' "${SRC}"
  cat <<'BUILD'
note "补：只编这一跑要的两件产物（第 1 节的 go test 与其余各节这一跑不碰）"
FIX="${UI}/testdata"
( cd "${ROOT}" && "${GO}" build -o "${BIN}" ./cmd/steward ) >"${WORK}/build.log" 2>&1 || { /usr/bin/head -20 "${WORK}/build.log"; exit 1; }
/usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" "${UI}"/Sources/*.swift -o "${SW}" >"${WORK}/swift.log" 2>&1 || { /usr/bin/head -20 "${WORK}/swift.log"; exit 1; }
BUILD
  # 考卷本体：从盘上那份的匹配行起到脚本结束（给了截止正则就到那一节前），一字未改。
  /usr/bin/awk -v pat="${PAT}" -v stop="${END}" \
    '$0 ~ pat {f=1} f && stop != "" && $0 ~ stop {exit} f{print}' "${SRC}"
} > "${OUT}"
/bin/chmod +x "${OUT}"
printf '抽出：%s（%s 行；判据段自 %s 匹配 /%s/%s 那行起，未改写）\n' \
  "${OUT}" "$(/usr/bin/grep -c '' "${OUT}")" "${SRC}" "${PAT}" "${END:+到 }"
