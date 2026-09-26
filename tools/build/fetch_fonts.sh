#!/usr/bin/env bash
# 取品牌字体的 ttf 落到 assets/brand/fonts/，供出包时随包。
#
# 为什么不是"把网站那套 woff2 拷进包里"：CoreText 认不了 woff2，
# 拷进去只会得到一个静默走系统回退的"带了字体"的包。
#
# 判据不看 curl 的退出码（这台机器的老毛病是命令退 0 而值没进去）：
# 每条下完回读文件头四个字节，再核字节数；两条通道都不通才算拿不到。
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
OUT="${ROOT}/assets/brand/fonts"
/bin/mkdir -p "${OUT}"

SRC="https://raw.githubusercontent.com/google/fonts/main"
MIRROR="https://ghfast.top/https://raw.githubusercontent.com/google/fonts/main"

FAIL=0
MIN_BYTES=40000

fetch() {   # 仓库内相对路径 落地的文件名
  local rel="$1" name="$2" dest="${OUT}/$2" url got magic size
  for base in "${SRC}" "${MIRROR}"; do
    url="${base}/${rel}"
    if ! /usr/bin/curl -fsSLg --max-time 90 -o "${dest}.part" "${url}" ; then
      printf '  · 这条没下来：%s\n' "${base}"
      /bin/rm -f "${dest}.part"
      continue
    fi
    [ -f "${dest}.part" ] || continue
    size="$(/usr/bin/stat -f%z "${dest}.part" 2>/dev/null || echo 0)"
    magic="$(/usr/bin/od -An -tx1 -N4 "${dest}.part" | /usr/bin/tr -d ' \n')"
    case "${magic}" in
      00010000|4f54544f|74727565)
        if [ "${size}" -lt "${MIN_BYTES}" ]; then
          printf '  · %s 只有 %s 字节，不像一支字体，当失败\n' "${name}" "${size}"
        else
          /bin/mv "${dest}.part" "${dest}"
          printf '  ✓ %s  %s 字节  magic=%s\n' "${name}" "${size}" "${magic}"
          return 0
        fi
        ;;
      *) printf '  · %s 头四个字节是 %s，不是 ttf/otf，丢掉\n' "${name}" "${magic}" ;;
    esac
    /bin/rm -f "${dest}.part"
  done
  printf '  ✗ %s 两条通道都没拿到\n' "${name}"
  FAIL=1
  return 1
}

printf '=== 取 ttf（google/fonts 直连，失败换 ghfast.top） ===\n'
fetch "ofl/archivo/Archivo[wdth,wght].ttf"        "Archivo.ttf"
fetch "ofl/sourcesans3/SourceSans3[wght].ttf"     "SourceSans3.ttf"
fetch "ofl/ibmplexmono/IBMPlexMono-Regular.ttf"   "IBMPlexMono-Regular.ttf"
fetch "ofl/ibmplexmono/IBMPlexMono-Medium.ttf"    "IBMPlexMono-Medium.ttf"
fetch "ofl/ibmplexmono/IBMPlexMono-SemiBold.ttf"  "IBMPlexMono-SemiBold.ttf"
fetch "ofl/ibmplexmono/IBMPlexMono-Bold.ttf"      "IBMPlexMono-Bold.ttf"

printf '\n=== 授权（OFL 一支字体一份，随包时必须带着） ===\n'
lic() {
  local rel="$1" dest="${OUT}/$2" base
  for base in "${SRC}" "${MIRROR}"; do
    if /usr/bin/curl -fsSLg --max-time 60 -o "${dest}.part" "${base}/${rel}" \
       && [ -s "${dest}.part" ] && /usr/bin/grep -q "OPEN FONT LICENSE" "${dest}.part"; then
      /bin/mv "${dest}.part" "${dest}"
      printf '  ✓ %s\n' "$2"
      return 0
    fi
    /bin/rm -f "${dest}.part"
  done
  printf '  ✗ %s 没拿到：没有授权文本就不许随包\n' "$2"
  FAIL=1
}
lic "ofl/archivo/OFL.txt"       "LICENSE-Archivo.txt"
lic "ofl/sourcesans3/OFL.txt"   "LICENSE-SourceSans3.txt"
lic "ofl/ibmplexmono/OFL.txt"   "LICENSE-IBMPlexMono.txt"

printf '\n=== 结论 ===\n'
/bin/ls -1 "${OUT}" | /usr/bin/sed 's/^/  /'
if [ "${FAIL}" -eq 0 ]; then
  printf '字体齐了（3 家 6 支 + 3 份授权）\n'
else
  printf '字体没拿全：本包将走系统回退（中文 PingFang SC / 拉丁 SF / 等宽 Menlo）。\n'
  printf '回退是允许的状态，但出包脚本必须把这句印出来，不许什么都不说。\n'
fi
exit "${FAIL}"
