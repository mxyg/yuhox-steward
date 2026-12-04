#!/usr/bin/env bash
# 出 macOS 包：不建 Xcode 工程，swiftc 直接编壳，go 编核心，手工拼 .app，ad-hoc 签名。
# 口径（规格 §8）：不签名不分发 —— 客户首装要在「系统设置 → 隐私与安全性」里放行。
# 判据跑在脚本自己身上：出完包必须证明壳能从包里找到核心并真渲染出面板，光"文件齐了"不算。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/macos"
OUT="${ROOT}/输出"
APP="${OUT}/Steward.app"
CONTENTS="${APP}/Contents"
MACOS="${CONTENTS}/MacOS"
RES="${CONTENTS}/Resources"
VERSION="${STEWARD_VERSION:-0.1.0}"
BUILD="${STEWARD_BUILD:-$(/bin/date -u +%Y%m%d%H%M%S)}"
WORK="$(/usr/bin/mktemp -d)"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
ok()  { printf '  ✓ %s\n' "$1"; }
bad() { printf '  ✗ %s\n' "$1"; FAIL=1; }
note(){ printf '\n=== %s ===\n' "$1"; }

GO="$(command -v go || true)"
if [ -z "${GO}" ]; then
  printf 'PATH 里找不到 go，出不了包。\n' >&2
  exit 1
fi
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"

note "0. 中文 locale 冒烟（本机 bash 3.2 会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
fi
if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${HERE}/macos-app.sh"; then
  ok "本脚本自身在中文 locale 下可解析"
else
  bad "脚本自身解析失败"
fi

note "1. 核心（Go）：能出通用二进制就出，出不了就单 arch 并写明"
ARCHS_OK=""
for arch in arm64 amd64; do
  case "${arch}" in
    arm64) target="arm64-apple-macos13.0" ;;
    amd64) target="x86_64-apple-macos13.0" ;;
  esac
  if ( cd "${ROOT}" && CGO_ENABLED=1 GOOS=darwin GOARCH="${arch}" \
        CC="$(command -v clang)" CCFLAGS="-target ${target}" \
        "${GO}" build -ldflags "-s -w" -o "${WORK}/steward-${arch}" ./cmd/steward ) >"${WORK}/go-${arch}.log" 2>&1 \
     && [ -x "${WORK}/steward-${arch}" ]; then
    ARCHS_OK="${ARCHS_OK} ${arch}"
    ok "核心 ${arch} 编出来了"
  else
    printf '  · 核心 %s 没编出来（下面按单架构出，并在收尾写明）\n' "${arch}"
    /usr/bin/sed 's/^/      /' "${WORK}/go-${arch}.log" | /usr/bin/head -5
  fi
done

note "2. 壳（Swift）：同样先试双 arch"
UI_ARCHS_OK=""
for arch in arm64 x86_64; do
  if /usr/bin/xcrun swiftc -O -target "${arch}-apple-macos13.0" -sdk "${SDK}" \
       "${UI}"/Sources/*.swift -o "${WORK}/steward-ui-${arch}" >"${WORK}/swift-${arch}.log" 2>&1 \
     && [ -x "${WORK}/steward-ui-${arch}" ]; then
    UI_ARCHS_OK="${UI_ARCHS_OK} ${arch}"
    ok "壳 ${arch} 编出来了"
  else
    printf '  · 壳 %s 没编出来：\n' "${arch}"
    /usr/bin/sed 's/^/      /' "${WORK}/swift-${arch}.log" | /usr/bin/head -5
  fi
done
if [ -z "${UI_ARCHS_OK}" ]; then
  bad "壳一个架构都没编出来，后面不跑"
  exit 1
fi

note "3. 拼 bundle"
core_count="$(/usr/bin/printf '%s\n' "${ARCHS_OK}" | /usr/bin/tr ' ' '\n' | /usr/bin/grep -cv '^$' || true)"
if [ "${core_count}" = "0" ]; then
  bad "核心一个架构都没编出来，包里没有核心，直接停"
  exit 1
fi
/bin/rm -rf "${APP}"
/bin/mkdir -p "${MACOS}" "${RES}/bin"
ui_count="$(/usr/bin/printf '%s\n' "${UI_ARCHS_OK}" | /usr/bin/tr ' ' '\n' | /usr/bin/grep -cv '^$' || true)"
if [ "${ui_count}" = "2" ]; then
  /usr/bin/lipo -create "${WORK}/steward-ui-arm64" "${WORK}/steward-ui-x86_64" -o "${MACOS}/steward-ui"
else
  first="$(/usr/bin/printf '%s\n' "${UI_ARCHS_OK}" | /usr/bin/tr ' ' '\n' | /usr/bin/grep -v '^$' | /usr/bin/head -1)"
  /bin/cp "${WORK}/steward-ui-${first}" "${MACOS}/steward-ui"
fi
if [ "${core_count}" = "2" ]; then
  /usr/bin/lipo -create "${WORK}/steward-arm64" "${WORK}/steward-amd64" -o "${RES}/bin/steward"
else
  first_core="$(/usr/bin/printf '%s\n' "${ARCHS_OK}" | /usr/bin/tr ' ' '\n' | /usr/bin/grep -v '^$' | /usr/bin/head -1)"
  /bin/cp "${WORK}/steward-${first_core}" "${RES}/bin/steward"
fi
/bin/cp "${RES}/bin/steward" "${MACOS}/steward"
/bin/chmod +x "${MACOS}/steward-ui" "${MACOS}/steward" "${RES}/bin/steward"

# 随包字体与标志：字体只对本 app 生效（ATSApplicationFontsPath），不装进用户系统。
# 拿不到字体是允许的状态，撒谎不是 —— 数量与"到底用上了哪一支"都要印出来。
/bin/mkdir -p "${RES}/Fonts" "${RES}/brand"
FONT_N=0
if /bin/ls "${ROOT}"/assets/brand/fonts/*.ttf >/dev/null 2>&1; then
  /bin/cp "${ROOT}"/assets/brand/fonts/*.ttf "${ROOT}"/assets/brand/fonts/LICENSE-*.txt "${RES}/Fonts/"
  FONT_N="$(/bin/ls -1 "${RES}"/Fonts/*.ttf | /usr/bin/wc -l | /usr/bin/tr -d ' ')"
  ok "随包字体 ${FONT_N} 支（含 OFL 授权文本）"
else
  printf '  · 本包未带品牌字体，走系统回退（中文 PingFang SC / 拉丁 SF / 等宽 Menlo）。\n'
fi
for art in lockup-color.png lockup-reverse.png icon.png; do
  [ -f "${ROOT}/assets/brand/${art}" ] && /bin/cp "${ROOT}/assets/brand/${art}" "${RES}/brand/"
done
BRAND_N="$(/bin/ls -1 "${RES}"/brand 2>/dev/null | /usr/bin/wc -l | /usr/bin/tr -d ' ')"
ok "随包标志素材 ${BRAND_N} 件"

/usr/bin/sed -e "s/__VERSION__/${VERSION}/" -e "s/__BUILD__/${BUILD}/" \
  "${UI}/Info.plist.template" > "${CONTENTS}/Info.plist"
ok "Info.plist：CFBundleIdentifier=$(/usr/bin/plutil -extract CFBundleIdentifier raw "${CONTENTS}/Info.plist")"
if /usr/bin/plutil -lint "${CONTENTS}/Info.plist" >/dev/null 2>&1; then ok "Info.plist 合法"; else bad "Info.plist 不合法"; fi
if [ "$(/usr/bin/plutil -extract LSUIElement raw "${CONTENTS}/Info.plist")" = "true" ]; then
  ok "LSUIElement=true（不占 Dock，菜单栏常驻的前提）"
else
  bad "LSUIElement 没设成 true，会多出一个 Dock 图标"
fi
if [ "$(/usr/bin/plutil -extract CFBundleExecutable raw "${CONTENTS}/Info.plist")" = "steward-ui" ]; then
  ok "CFBundleExecutable 与 MacOS/ 下的文件名一致"
else
  bad "CFBundleExecutable 与实际可执行文件名不一致"
fi

# 「两条 arch 都编出来了」不等于「合出来的包里真是两条」——lipo 收错输入照样退 0，
# 所以这里回读 fat 清单，再用 Rosetta 真跑一次 x86_64 那片。
FAT_CORE="$(/usr/bin/lipo -info "${RES}/bin/steward" 2>&1)"
FAT_UI="$(/usr/bin/lipo -info "${MACOS}/steward-ui" 2>&1)"
if [ "${core_count}" = "2" ]; then
  if printf '%s' "${FAT_CORE}" | /usr/bin/grep -q 'x86_64' && printf '%s' "${FAT_CORE}" | /usr/bin/grep -q 'arm64'; then
    ok "核心回读为通用二进制：${FAT_CORE}"
  else
    bad "说要两条 arch，包里却只有：${FAT_CORE}"
  fi
fi
if [ "${ui_count}" = "2" ]; then
  if printf '%s' "${FAT_UI}" | /usr/bin/grep -q 'x86_64' && printf '%s' "${FAT_UI}" | /usr/bin/grep -q 'arm64'; then
    ok "壳回读为通用二进制：${FAT_UI}"
  else
    bad "说要两条 arch，壳里却只有：${FAT_UI}"
  fi
fi
if [ "${core_count}" = "2" ] && /usr/bin/arch -x86_64 "${RES}/bin/steward" status --json >"${WORK}/x86.log" 2>&1; then
  ok "x86_64 那片在 Rosetta 下真跑通了 status --json"
else
  printf '  · x86_64 那片没在这台机器上跑过（没装 Rosetta 或本来就单 arch）：Intel 机待实测\n'
fi

note "4. 图标（sips + iconutil，全系统自带工具，不引第三方）"
ICONSET="${WORK}/AppIcon.iconset"
/bin/mkdir -p "${ICONSET}"
if [ -f "${ROOT}/assets/brand/icon.png" ]; then
  for px in 16 32 128 256 512; do
    /usr/bin/sips -z "${px}" "${px}" "${ROOT}/assets/brand/icon.png" \
      --out "${ICONSET}/icon_${px}x${px}.png" >/dev/null
    dbl="$((px * 2))"
    /usr/bin/sips -z "${dbl}" "${dbl}" "${ROOT}/assets/brand/icon.png" \
      --out "${ICONSET}/icon_${px}x${px}@2x.png" >/dev/null
  done
  # iconutil 要的是 512@2x＝1024，上面 512 那两条已经把 16…1024 都铺齐了。
  if /usr/bin/iconutil -c icns "${ICONSET}" -o "${RES}/AppIcon.icns" && [ -s "${RES}/AppIcon.icns" ]; then
    ok "AppIcon.icns 生成：$(/usr/bin/du -h "${RES}/AppIcon.icns" | /usr/bin/cut -f1)"
  else
    bad "iconutil 没出 icns"
  fi
else
  bad "缺 assets/brand/icon.png，本仓不自存成品 logo，图标这一步不能省"
fi

note "5. ad-hoc 签名（不签名不分发：客户首装要手动放行）"
# 核心必须先单独签成与壳同一个 identifier，否则辅助功能放行的是管家应用，
# 真正去查权限、挪图标的子进程却是 a.out，界面会一直提示再放行。
# 若本机钥匙串里有「Yuhox Steward Local」，用它签（指定要求绑在这张证书上，
# 再出包不用反复勾辅助功能）。没有这张证书时仍走 ad-hoc。
SIGN_NAME="Yuhox Steward Local"
if /usr/bin/security find-identity -v -p codesigning 2>/dev/null | /usr/bin/grep -q "${SIGN_NAME}"; then
  SIGN_ID="${SIGN_NAME}"
  ok "用本机固定签名：${SIGN_NAME}"
else
  SIGN_ID="-"
  printf '  · 钥匙串没有「%s」，改用 ad-hoc；辅助功能勾选换包后可能失效\n' "${SIGN_NAME}"
fi
sign_id() {
  if [ "${SIGN_ID}" = "-" ]; then
    /usr/bin/codesign --force --sign - --identifier com.yuhox.steward "$1"
  else
    /usr/bin/codesign --force --sign "${SIGN_ID}" --identifier com.yuhox.steward --timestamp=none "$1"
  fi
}
# 顺序必须先核心后壳（2026-12-04 实测）：先签 steward-ui 时，同 bundle 里的 steward 还是
# 未签状态，codesign 直接报「code object is not signed at all. In subcomponent」退非 0，
# set -e 把整支脚本掐死在这。嵌套代码从里往外签，最外层 .app 最后。
sign_id "${MACOS}/steward" >"${WORK}/sign.log" 2>&1
sign_id "${RES}/bin/steward" >>"${WORK}/sign.log" 2>&1
sign_id "${MACOS}/steward-ui" >>"${WORK}/sign.log" 2>&1
if sign_id "${APP}" >>"${WORK}/sign.log" 2>&1 \
   && /usr/bin/codesign --verify --verbose "${APP}" >"${WORK}/verify.log" 2>&1; then
  ok "codesign --verify 过"
  ID_CORE="$(/usr/bin/codesign -dv "${MACOS}/steward" 2>&1 | /usr/bin/sed -n 's/^Identifier=//p')"
  if [ "${ID_CORE}" = "com.yuhox.steward" ]; then
    ok "核心 identifier 与壳一致：${ID_CORE}"
  else
    bad "核心 identifier 是 ${ID_CORE:-空}，不是 com.yuhox.steward；辅助功能会放行不到子进程"
  fi
else
  bad "签名或校验没过："; /usr/bin/sed 's/^/    /' "${WORK}/sign.log" "${WORK}/verify.log" | /usr/bin/head -8
fi

SCREEN="${STEWARD_ALLOW_SCREEN:-0}"
# 第 6、7 两节要在桌面上真把面板开出来才有像素可量。那台机器可能正在被人用（2026-09-30 老板：
# 「怎么又来回闪上了，影响我使用电脑了」），所以这两节跟着界面二进制那道屏上闸走：
# 闸没开 → 记「没跑」，既不计红也不计过（出包本身照出）。
screen_bad() {
  if [ "${SCREEN}" = 1 ]; then bad "$1"; else printf '  · 没跑（屏上闸关着）：%s\n' "$1"; fi
}
if [ "${SCREEN}" != 1 ]; then
  note "6/7 屏上自检没放行：包照出，这两节记「没跑」；这台机器腾开了再带 STEWARD_ALLOW_SCREEN=1 重跑"
fi

note "6. 判据：壳在包里能找到核心，并且面板真渲染出来"
# 关键：这一跑**不给 STEWARD_CORE**，壳只能从包里的 Contents/MacOS/steward（或回退的 Resources/bin/steward）找到核心。
# 找不到就是打包布局错了，跟界面无关。
PROBE="${WORK}/probe.txt"
: > "${PROBE}"
STEWARD_PROBE_OUT="${PROBE}" /usr/bin/env -u STEWARD_CORE "${MACOS}/steward-ui" --render-probe 6 >"${WORK}/run.log" 2>&1 &
RUN_PID=$!
/bin/sleep 4.5
W="$(/usr/bin/sed -n 's/^frame_w=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}" | /usr/bin/head -1)"
H="$(/usr/bin/sed -n 's/^frame_h=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}" | /usr/bin/head -1)"
N="$(/usr/bin/sed -n 's/^buttons=\([0-9]*\)$/\1/p' "${PROBE}" | /usr/bin/head -1)"
ERR="$(/usr/bin/sed -n 's/^error=//p' "${PROBE}" | /usr/bin/head -1)"
if [ -n "${W}" ] && [ -n "${H}" ] && [ "${W}" -ge 300 ] && [ "${H}" -ge 200 ]; then
  ok "包里的壳自己弹出面板并渲染：${W}x${H}"
else
  screen_bad "面板没渲染出来：w=${W:-无} h=${H:-无}"; /usr/bin/sed 's/^/    /' "${WORK}/run.log" | /usr/bin/head -5
fi
if [ -n "${N}" ] && [ "${N}" -ge 3 ]; then ok "面板上有 ${N} 颗可按控件"; else screen_bad "可按控件数=${N:-读不到}"; fi
# 这一跑没给 STEWARD_CORE，所以 error 非空只可能是包里的核心没被找到。
if [ -n "${ERR}" ]; then
  screen_bad "包里的壳找不到核心：${ERR}"
else
  ok "壳是从包里找到核心的（没靠环境变量兜底）"
fi
# 直跑包内二进制这一条路径上看不到随包字体：ATSApplicationFontsPath 是 LaunchServices
# 起来的那一份才注册的。所以这里只把数打出来当参照，判定放在第 7 节 open 那一跑。
FT="$(/usr/bin/sed -n 's/^font_text=//p' "${PROBE}" | /usr/bin/head -1)"
if [ -z "${FT}" ]; then
  screen_bad "探针没回读字体：这条判据是死的"
else
  printf '  · 直跑包内二进制时的字体读数：%s（这一档不作判据，见第 7 节）\n' "${FT}"
fi
/bin/kill -9 "${RUN_PID}" 2>/dev/null || true
wait "${RUN_PID}" 2>/dev/null || true

note "7. 判据：open 起得来、进程在、字体真注册上了、退得干净"
# 走 open（LaunchServices）才是用户实际的那条启动路径 —— 字体判据只能在这一跑上读。
/bin/rm -f "${WORK}/open.log" /tmp/steward-render-probe.txt
if [ "${SCREEN}" != 1 ]; then
  printf '  · 没跑（屏上闸关着）：字体与启动这两条只认 open 起来那一跑的回读，那一跑要开面板\n'
elif /usr/bin/open -n --env "STEWARD_ALLOW_SCREEN=${SCREEN}" "${APP}" --args --render-probe 12 >"${WORK}/open.log" 2>&1; then
  /bin/sleep 3
  PID="$(/usr/bin/pgrep -x steward-ui || true)"
  if [ -n "${PID}" ]; then
    ok "open 之后 steward-ui 在跑（pid ${PID}）"
  else
    bad "open 报了成功但进程不在 —— 返回码不算数"
  fi
  # 字体这一条只认 open 起来那一跑的回读：包里躺了几支不算数，系统真给了哪个家族才算。
  OP=/tmp/steward-render-probe.txt
  /bin/sleep 2
  FTO="$(/usr/bin/sed -n 's/^font_text=//p' "${OP}" 2>/dev/null | /usr/bin/head -1)"
  FMO="$(/usr/bin/sed -n 's/^font_mono=//p' "${OP}" 2>/dev/null | /usr/bin/head -1)"
  FTT="$(/usr/bin/sed -n 's/^font_title=//p' "${OP}" 2>/dev/null | /usr/bin/head -1)"
  if [ -z "${FTO}" ] || [ -z "${FMO}" ] || [ -z "${FTT}" ]; then
    bad "open 那一跑没回读字体：这条判据是死的（探针文件 ${OP}）"
  elif [ "${FONT_N}" = "0" ]; then
    printf '  · 本包未带品牌字体，读数 %s / %s / %s 是系统字，属允许状态。\n' "${FTT}" "${FTO}" "${FMO}"
  elif printf '%s\n' "${FTO}${FMO}${FTT}" | /usr/bin/grep -q 'fallback:'; then
    printf '  · 包里带了 %s 支字体，open 起来后系统给的是 %s / %s / %s：\n' "${FONT_N}" "${FTT}" "${FTO}" "${FMO}"
    printf '    ATSApplicationFontsPath 没注册上 —— 界面走系统回退，能看但不还原品牌字。\n'
  else
    ok "open 起来后品牌字体真注册上了：${FTT} / ${FTO} / ${FMO}"
  fi
  /usr/bin/pkill -x steward-ui 2>/dev/null || true
  /bin/sleep 1
  if /usr/bin/pgrep -x steward-ui >/dev/null 2>&1; then
    bad "没退干净，留着个壳会挡住后面的判据"
  else
    ok "退干净"
  fi
else
  bad "open 起不来："; /usr/bin/sed 's/^/    /' "${WORK}/open.log"
fi

note "8. 产物"
/usr/bin/du -sh "${APP}" | /usr/bin/awk '{printf "  %s  %s\n", $1, $2}'
printf '  核心架构：%s；壳架构：%s\n' "${ARCHS_OK:-无}" "${UI_ARCHS_OK:-无}"
if [ "${core_count}" != "2" ] || [ "${ui_count}" != "2" ]; then
  printf '  注意：这一份不是通用二进制，Intel 机器上要单独验（待实测）。\n'
fi
printf '\n退出码 %s\n' "${FAIL}"
exit "${FAIL}"
