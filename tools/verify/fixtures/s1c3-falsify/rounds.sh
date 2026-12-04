#!/usr/bin/env bash
# 球壳判据的反证轮：每一轮把一个已知缺陷种回源码，判据必须红。
#
# 上一版这个脚本自己就是假的：round() 开头先 restore，把调用方刚 sed 进去的变异又抹回原样，
# 于是六轮全部"编译过、判据全绿"，看着像判据有洞，实际是**变异根本没进二进制**。
# 这一轮把变异收进 round() 里，并且在编译前逐字节比对：源码没变＝这一轮作废，红着报出来。
#
# 还原只从 /tmp 副本拷回，绝不用 git checkout —— 工作区还有未提交的球壳代码，
# checkout 的还原点是 HEAD，那等于把这一整批抹掉。
set -uo pipefail
ROOT="${ROOT:-$(cd "$(dirname "$0")/../../.." && pwd)}"
SRC="${ROOT}/ui/macos/Sources"
ORIG="/tmp/steward-orig"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
BSPEC="ball_disc=14233C,ball_cpu=E8A33D,ball_base=CBD5E1,ball_mem=E8EDF4"
BALL="${SRC}/Ball.swift"
RUNS=0
FAILS=0

restore() { /bin/cp "${ORIG}"/*.swift "${SRC}/"; }

# 球壳判据跑一遍，返回 BAD 条数；结论原文留在 $1/j.txt 里，报第一句用。
judge() {
  local w="$1"
  for i in 1 2; do
    STEWARD_COLOR_SPEC="${BSPEC}" /tmp/steward-ball --ball-shell "${ROOT}/ui/macos/testdata/stats-ok.json" \
      --secs 3 --drag >"${w}/b${i}.txt" 2>&1
  done
  /usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" "${w}/b1.txt" "${w}/b2.txt" "${BSPEC}" \
      >"${w}/j.txt" 2>&1
  /usr/bin/grep -c '^BAD ' "${w}/j.txt" || true
}

# 让路判据跑一遍（四趟读数 + --hide-only）。正例那趟必须有替身：只有"日常桌面读到 none"
# 这一趟的话，「确实没人全屏」和「检测永远不亮」在读数上长成一个样，那种变异就抓不住。
hide_judge() {
  local w="$1" pid=""
  for c in lid fullscreen auto; do
    /tmp/steward-ball --ball-shell "${ROOT}/ui/macos/testdata/stats-ok.json" \
      --secs 3 --hide "${c}" >"${w}/h-${c}.txt" 2>&1
  done
  # 替身自己掐秒退出、不靠我们杀：SIGTERM 会把它 stdout 上没刷出去的缓冲整个丢掉。
  /tmp/steward-fs-win 12 >"${w}/fswin.log" 2>&1 &
  pid="$!"
  /bin/sleep 2
  /tmp/steward-ball --ball-shell "${ROOT}/ui/macos/testdata/stats-ok.json" \
    --secs 3 --hide auto >"${w}/h-auto-fs.txt" 2>&1
  wait "${pid}" 2>/dev/null || true
  /usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" --hide-only \
    "lid=${w}/h-lid.txt" "fullscreen=${w}/h-fullscreen.txt" \
    "auto-none=${w}/h-auto.txt" "auto-fs=${w}/h-auto-fs.txt" >"${w}/j.txt" 2>&1
  /usr/bin/grep -c '^BAD ' "${w}/j.txt" || true
}

# round <名字> <变异用的 sed 表达式> [落点文件] [判据函数]：种得进去才算这一轮成立。
round() {
  local name="$1" expr="$2" file="${3:-${BALL}}" judgy="${4:-judge}"
  restore
  /bin/cp "${file}" /tmp/steward-pre.swift
  if ! /usr/bin/sed -i '' "${expr}" "${file}" 2>/tmp/sed.err; then
    printf '  !! %s：sed 本身就没跑成（变异没种上，这一轮作废）：%s\n' "${name}" "$(/usr/bin/head -1 /tmp/sed.err)"
    FAILS=$((FAILS+1)); return
  fi
  # 这一条比对是上一版最该有却没有的：它当时调 /bin/cmp（这台机器上根本不存在），
  # 命令找不到返回非零 → "没改动" 这一支永远不会走，等于没判。现在用 diff，并且先确认它在。
  if /usr/bin/diff -q /tmp/steward-pre.swift "${file}" >/dev/null 2>&1; then
    printf '  !! %s：源码一个字都没变，这一轮根本没种上变异（不是判据的锅）\n' "${name}"
    FAILS=$((FAILS+1)); return
  fi
  if ! /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" "${SRC}"/*.swift -o /tmp/steward-ball 2>/tmp/f.log; then
    printf '  !! %s：变异后编译就没过，判据无从判起\n' "${name}"
    /usr/bin/head -3 /tmp/f.log | /usr/bin/sed 's/^/       /'
    FAILS=$((FAILS+1)); return
  fi
  local w; w="$(/usr/bin/mktemp -d)"
  local n
  n="$("${judgy}" "${w}")"
  if [ "${n}" -gt 0 ]; then
    printf '  ✓ %-34s 红了 %2d 条：%s\n' "${name}" "${n}" \
      "$(/usr/bin/grep '^BAD ' "${w}/j.txt" | /usr/bin/head -1 | /usr/bin/cut -c5-76)"
    RUNS=$((RUNS+1))
  else
    printf '  !! %s：变异确实进了二进制，判据却还全绿 = 覆盖洞\n' "${name}"
    FAILS=$((FAILS+1))
  fi
  /bin/rm -rf "${w}"
}

printf '=== 球壳判据反证（每种一个已知缺陷，判据必须红）===\n'

# 让路的正例靠这颗替身（整屏、layer 0、另一个进程）。它编不出来，那五轮就无从判起 —— 直接停，别往下混。
if ! /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" \
      "${ROOT}/ui/macos/testdata/fullscreen-window.swift" -o /tmp/steward-fs-win 2>/tmp/fswin.err; then
  printf '  !! 整屏替身编不出来，让路那五轮判不了：\n'
  /usr/bin/head -5 /tmp/fswin.err | /usr/bin/sed 's/^/       /'
  exit 1
fi
printf '  · 整屏替身已编好（/tmp/steward-fs-win）\n'

# 1) 盘面不许是实的：ballAlpha 写成 1 → disc_alpha 读 255
round "盘面改成不透明" 's/alpha: Brand\.M\.ballAlpha/alpha: 1/'
# 2) 弧盖掉底环（addArc 那个老缺陷的效果）：frac 一律按满圈画
round "弧铺满整圈" 's/let fracClamped = min(1, max(0, f))/let fracClamped = 1.0/'
# 3) 底环本身被改成曦金：手册禁曦金作状态色，这一条要抓得住
round "底环改成曦金" 's/NSColor(hex: Brand\.C\.lineRaw)\.cgColor/NSColor(hex: Brand.C.xiRaw).cgColor/'
# 4) 内存弧改成和盘面同色（等于那一档不画了）
round "内存弧颜色退成盘面色" 's/ring(read\.memFrac, radius: face\.width \* BallGeom\.memR, Brand\.C\.paperRaw)/ring(read.memFrac, radius: face.width * BallGeom.memR, Brand.C.shaftRaw)/'
# 5) 窗口不透明位写错：圆外会被填成实色
round "isOpaque 改 true" 's/^        p\.isOpaque = false/        p.isOpaque = true/'
# 6) 去掉 nonactivating：点一下就夺走别人
round "去掉 .nonactivatingPanel" 's/styleMask: \[\.borderless, \.nonactivatingPanel\]/styleMask: [.borderless]/'
# 7) 球窗允许当 key window
round "canBecomeKey 改 true" 's/canBecomeKey: Bool { false }/canBecomeKey: Bool { true }/'
# 8) 拖动中途就落盘：跟手与「只在松手落档」是两条口径
round "拖动中途就写盘" 's/^        dragged = true .*/        dragged = true; onSettle?()/'
# 9) 拖动不跟手（只在 mouseUp 才动 frame 的一种写法）
round "拖动不跟手" 's/^        w\.setFrameOrigin(BallShell\.clamp(NSPoint(x: p\.x - grabDX, y: p\.y - grabDY), to: w\.screen))/        \/\/ 只在松手落档/'
# 10) 圆外不再全透（把圆换成方块）
round "球面画成方块" 's/NSBezierPath(ovalIn: face)\.fill()/NSBezierPath(rect: bounds).fill()/'

# 11~15：让路那五条判据各自钉着的缺陷（都走 hide_judge：第 10 节那一批）
# 11) 合盖这条理由被删掉：hideReason 不再答 "lid"
round "合盖不隐藏" 's/if lidClosed \{ return "lid" \}//' "${BALL}" hide_judge
# 12) 全屏检测永远不亮：检测函数找到了整屏窗口也不答 active
round "全屏检测永远不亮" 's/return .active(name)/return .none/' "${BALL}" hide_judge
# 13) 藏了不回来：三段里的 back 那一趟被删
round "藏了不回来" 's/^    out += one("back", false, .none)/    \/\/ 少了摆回来那一趟/' "${BALL}" hide_judge
# 14) "藏"是假的：orderOut 换成 orderFront，hidden 位仍然报 1
round "orderOut 换成 orderFront" 's/^            panel?.orderOut(nil)/            panel?.orderFront(nil)/' "${BALL}" hide_judge
# 15) 尺寸这条判据松掉：任何窗口都算整屏（日常桌面会被误判成全屏，噪声基线那条必须红）
round "什么窗口都算整屏" 's/let full = sizes.contains \{ abs\($0.width - ww\) <= 1 && abs\($0.height - hh\) <= 1 \}/let full = true/' "${BALL}" hide_judge

# 对照：给一条绝对种不进去的变异，round 必须说"没种上"。
# 少了这条对照，"六轮全绿"和"六轮根本没跑"就长成一个样 —— 上一版栽的正是这个。
ctl="$(round "对照：种不进去的变异" 's/源码里绝无此串XYZ/Q/' 2>&1)"
if printf '%s\n' "${ctl}" | /usr/bin/grep -q '没种上变异'; then
  printf '  ✓ 对照：种不进去的变异被认出（不会冒充"覆盖洞"）\n'
else
  printf '  !! 对照失败：round 把"没种上"报成了别的：%s\n' "$(printf '%s\n' "${ctl}" | /usr/bin/head -1)"
  FAILS=$((FAILS+1))
fi

restore
if /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" "${SRC}"/*.swift -o /tmp/steward-ball 2>/tmp/f.log; then
  # 两套判据都得回绿：只回验球壳那一套，等于第 10 节的还原没判过。
  for jd in judge hide_judge; do
    w="$(/usr/bin/mktemp -d)"
    n="$("${jd}" "${w}")"
    if [ "${n}" = "0" ]; then
      printf '  ✓ 无条件还原后回绿（%s：BAD=0）\n' "${jd}"
    else
      printf '  !! 还原后 %s 仍有 %s 条红：还原没还原干净\n' "${jd}" "${n}"
      /usr/bin/grep '^BAD ' "${w}/j.txt" | /usr/bin/head -2 | /usr/bin/sed 's/^/       /'
      FAILS=$((FAILS+1))
    fi
    /bin/rm -rf "${w}"
  done
else
  printf '  !! 还原后编译没过\n'; FAILS=$((FAILS+1))
fi

# 判据程序自己：空输入与缺 spec 都不许当"过了"
printf 'panel=shown\n' > /tmp/steward-empty.txt
e1="$(/usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" /tmp/steward-empty.txt /tmp/steward-empty.txt "${BSPEC}" nohide=1 | /usr/bin/grep -c '^BAD ' || true)"
e2="$(/usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" /tmp/steward-empty.txt /tmp/steward-empty.txt "" nohide=1 | /usr/bin/grep -c '^BAD ' || true)"
if [ "${e1}" -gt 0 ] && [ "${e2}" -gt 0 ]; then
  printf '  ✓ 判据程序：空读数红（%s 条）、无外部规格红（%s 条）\n' "${e1}" "${e2}"
else
  printf '  !! 判据程序把空输入读成了过（empty=%s nospec=%s）\n' "${e1}" "${e2}"; FAILS=$((FAILS+1))
fi
# 让路判据的同一件事：少喂一趟读数不等于那一趟判过了。
/usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" --hide-only \
    "lid=/tmp/steward-empty.txt" "fullscreen=/tmp/steward-empty.txt" \
    "auto-none=/tmp/steward-empty.txt" "auto-fs=/tmp/steward-empty.txt" > /tmp/steward-h.txt 2>&1
h0="$(/usr/bin/grep -c '^BAD ' /tmp/steward-h.txt || true)"
if [ "${h0}" -gt 0 ]; then
  printf '  ✓ 让路判据：喂空读数红 %s 条（缺档不许当判过）\n' "${h0}"
else
  printf '  !! 让路判据把空读数读成了过\n'; FAILS=$((FAILS+1))
fi
h1="$(/usr/bin/python3 "${ROOT}/tools/verify/s1c_ball.py" --hide-only \
      "lid=/tmp/steward-empty.txt" 2>/dev/null | /usr/bin/grep -c '^BAD ' || true)"
if [ "${h1}" -gt 0 ]; then
  printf '  ✓ 让路判据：只喂一档也红（缺的那三档 %s 条红）\n' "${h1}"
else
  printf '  !! 让路判据：缺三档读数还全绿\n'; FAILS=$((FAILS+1))
fi

if /usr/bin/diff -qr "${SRC}" "${ORIG}" >/dev/null 2>&1; then
  printf '  ✓ 源码与 /tmp 副本逐字节一致（%s 个文件）\n' "$(/bin/ls "${ORIG}" | /usr/bin/wc -l | /usr/bin/tr -d ' ')"
else
  printf '  !! 有文件没还原干净：\n'
  /usr/bin/diff -qr "${SRC}" "${ORIG}" | /usr/bin/sed 's/^/       /'
  FAILS=$((FAILS+1))
fi

printf '\n抓到缺陷的轮数 %s，没抓住/异常 %s\n' "${RUNS}" "${FAILS}"
exit "${FAILS}"
