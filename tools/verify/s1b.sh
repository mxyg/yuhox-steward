#!/usr/bin/env bash
# S1-b 的真机验收。跑不出绿就不许说"界面做到了"。
# 口径：能机判的全机判（契约、文案、回读、出包、渲染、菜单栏像素）；
# 需要人点的那两条只在最后一节打印说明，不代点、不代判。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/macos"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
CORE="${WORK}/steward"
GO="$(command -v go || true)"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
SC="$(command -v screencapture || echo /usr/sbin/screencapture)"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
note() { printf '\n=== %s ===\n' "$1"; }
ok()   { printf '  ✓ %s\n' "$1"; }
bad()  { printf '  ✗ %s\n' "$1"; FAIL=1; }
skip() { printf '  · %s\n' "$1"; }

note "0. 中文 locale 冒烟（本机 bash 3.2 会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
fi
if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${HERE}/s1b.sh"; then ok "本脚本自身在中文 locale 下可解析"; else bad "脚本自身解析失败"; fi
for t in "${UI}/Tests/probe_copy.sh" "${UI}/Tests/actions.sh" "${ROOT}/tools/build/macos-app.sh"; do
  if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${t}"; then ok "$(/usr/bin/basename "${t}") 可解析"; else bad "$(/usr/bin/basename "${t}") 解析失败"; fi
done

note "1. Go：测试 + 跨平台编译（界面吃的是核心，核心塌了界面没意义）"
if [ -z "${GO}" ]; then
  bad "PATH 里找不到 go"
else
  if ( cd "${ROOT}" && "${GO}" test ./... ) >"${WORK}/gotest.log" 2>&1; then
    ok "go test ./... 全过"
  else
    bad "go test 没过："; /usr/bin/grep -v '^ok\|no test files' "${WORK}/gotest.log" | /usr/bin/head -12
  fi
  if ( cd "${ROOT}" && "${GO}" test ./internal/cli -count=1 -run 'TestJSON' ) >"${WORK}/cli.log" 2>&1 \
     && /usr/bin/grep -q '^ok' "${WORK}/cli.log"; then
    ok "契约测试（status --json 的键与布尔不许缺席）单独跑过"
  else
    bad "契约测试没过："; /usr/bin/sed 's/^/    /' "${WORK}/cli.log" | /usr/bin/head -8
  fi
  # darwin 那侧必须带 cgo（IOKit 断言只在 cgo 文件里），关了就 undefined: keepawake.New —— 
  # 这不是可移植性问题，是这一条判据本身要按平台给口径。
  for pair in "linux amd64 0" "windows amd64 0" "darwin arm64 1"; do
    set -- ${pair}
    os="$1"; arch="$2"; cgo="$3"
    if ( cd "${ROOT}" && CGO_ENABLED="${cgo}" GOOS="${os}" GOARCH="${arch}" "${GO}" build -o "${WORK}/probe-${os}-${arch}" ./cmd/steward ) \
         >"${WORK}/x-${os}.log" 2>&1; then
      ok "跨平台编译 ${os}/${arch}（CGO_ENABLED=${cgo}）过"
    else
      bad "跨平台编译 ${os}/${arch} 没过："; /usr/bin/sed 's/^/    /' "${WORK}/x-${os}.log" | /usr/bin/head -5
    fi
  done
fi

note "2. 编译界面壳（中文 locale 下编）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c "/usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk '${SDK}' '${UI}'/Sources/*.swift -o '${BIN}'" 2>"${WORK}/cc.log"; then
  ok "swiftc 编译过"
else
  bad "编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/cc.log"
  printf '\n退出码 %s（编译都没过，后面不跑）\n' "${FAIL}"; exit "${FAIL}"
fi

note "3. 文案判据（probe_copy.sh：状态→文案的判定只有一处）"
if LC_ALL=zh_CN.UTF-8 /bin/bash "${UI}/Tests/probe_copy.sh" >"${WORK}/copy.log" 2>&1; then
  ok "三态文案与按钮走向：全绿"
else
  bad "文案判据有没过的项目："; /usr/bin/grep '✗' "${WORK}/copy.log" | /usr/bin/sed 's/^/    /'
fi

note "4. 动作判据（actions.sh：按下之后必须回读）"
if LC_ALL=zh_CN.UTF-8 /bin/bash "${UI}/Tests/actions.sh" >"${WORK}/act.log" 2>&1; then
  ok "done / notGiven / still 三态：全绿（命令退 0 但值没动那一档只能报 still）"
else
  bad "动作判据有没过的项目："; /usr/bin/grep '✗' "${WORK}/act.log" | /usr/bin/sed 's/^/    /'
fi

note "5. --render-probe：面板由代码弹出并真渲染"
: > "${WORK}/frame.txt"
PROBE="${WORK}/frame.txt"
# 核心现编一份给壳去 exec：判据要的是"面板按真读数渲染"，不是按 fixture。
# （早先这里写死 /usr/bin/go，这台机器上根本没有 —— 核心没编出来时面板会退化成
#   一句"核心读不出"，尺寸判据照样绿。所以现在先验核心真产出了，再跑壳。）
if [ -n "${GO}" ] && ( cd "${ROOT}" && "${GO}" build -o "${CORE}" ./cmd/steward ) >"${WORK}/go.log" 2>&1 \
   && [ -x "${CORE}" ]; then
  ok "核心现编出来了"
else
  bad "核心没编出来，第 5、6 节的渲染判据不算数"
  [ -f "${WORK}/go.log" ] && /usr/bin/sed 's/^/    /' "${WORK}/go.log" | /usr/bin/head -6
fi
STEWARD_CORE="${CORE}" STEWARD_PROBE_OUT="${PROBE}" "${BIN}" --render-probe 6 >"${WORK}/probe.out" 2>&1 &
PROBE_PID=$!
/bin/sleep 4.5
W="$(/usr/bin/sed -n 's/^frame_w=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}")"
H="$(/usr/bin/sed -n 's/^frame_h=\([0-9]*\)\.\([0-9]*\)$/\1/p' "${PROBE}")"
if [ -n "${W}" ] && [ -n "${H}" ] && [ "${W}" -ge 300 ] && [ "${H}" -ge 200 ]; then
  ok "面板窗口有实际尺寸：${W}x${H}"
else
  bad "面板没弹出来或尺寸不对：w=${W:-无} h=${H:-无}"
  printf '    壳的输出：%s\n' "$(/bin/cat "${WORK}/probe.out")"
fi
if /usr/bin/grep -q '^probe=shown' "${PROBE}"; then ok "面板是由代码弹出来的（不需要人点）"; else bad "探针没报 shown"; fi
# 面板上必须真有三颗可按的东西（合盖 / 常亮 / 常驻），只有一堆文字的界面不算交付。
N="$(/usr/bin/sed -n 's/^buttons=\([0-9]*\)$/\1/p' "${PROBE}" | /usr/bin/head -1)"
if [ -n "${N}" ] && [ "${N}" -ge 3 ]; then
  ok "面板上有 ${N} 颗可按控件（≥3）"
else
  bad "面板上可按控件数=${N:-读不到}，少于 3 颗"
fi
ERR="$(/usr/bin/sed -n 's/^error=//p' "${PROBE}" | /usr/bin/head -1)"
if [ -n "${ERR}" ]; then bad "核心读不出：${ERR}"; else ok "面板是按核心的真读数渲染的"; fi
wait "${PROBE_PID}" 2>/dev/null
if /usr/bin/pgrep -x steward-ui >/dev/null 2>&1; then
  bad "探针到点没自己退出（留着个壳会挡住后面的判据）"; /usr/bin/pkill -x steward-ui 2>/dev/null
else
  ok "探针到点自己退干净"
fi

note "6. 菜单栏图标：逐像素回读（SwiftUI MenuBarExtra 就是这么被当场抓出来的）"
# 只截顶部一条（菜单栏），比对"差异列数"。先做基线：不开我们的壳连拍两张，
# 基线就不为 0 的话（时钟在跳、别的图标在变），这条判据在这台机器上不成立，直说。
FFMPEG="$(command -v ffmpeg || true)"
mb_strip() {   # 截图文件 输出 raw
  "${SC}" -x "$1" >/dev/null 2>&1 || return 1
  "${FFMPEG}" -y -loglevel error -i "$1" -vf "crop=iw:40:0:0" -f rawvideo -pix_fmt gray "$2"
}
diff_cols() {  # 两份灰度 raw 的差异列数（raw 是行优先：一行 = 一条横贯屏幕的像素带）
  /usr/bin/python3 - "$1" "$2" <<'PY'
import sys
a = open(sys.argv[1], 'rb').read()
b = open(sys.argv[2], 'rb').read()
H = 40                      # 与上面 crop=iw:40 一致
n = min(len(a), len(b))
W = n // H
ra = [a[r*W:(r+1)*W] for r in range(H)]
rb = [b[r*W:(r+1)*W] for r in range(H)]
print(sum(1 for i in range(W) if any(ra[r][i] != rb[r][i] for r in range(H))))
PY
}
# 三张：a/b 是不开壳的两张基线，c 是开了壳的那张。
# 先由 a/b 算出"这台机器自己就在变的列"（时钟秒位、别人的图标在闪），
# 再只在与噪声不相交的那些列上找新增变化 —— 不然 45 列噪声就能冒充"图标画出来了"。
mask_cols() {
  /usr/bin/python3 - "$1" "$2" "$3" <<'PY'
import sys
a = open(sys.argv[1], 'rb').read()
b = open(sys.argv[2], 'rb').read()
c = open(sys.argv[3], 'rb').read()
H = 40
n = min(len(a), len(b), len(c))
W = n // H
def rows(x): return [x[r*W:(r+1)*W] for r in range(H)]
ra, rb, rc = rows(a), rows(b), rows(c)
vol = set(i for i in range(W) if any(ra[r][i] != rb[r][i] for r in range(H)))
sig = sum(1 for i in range(W) if i not in vol and any(ra[r][i] != rc[r][i] for r in range(H)))
print(len(vol), sig)
PY
}
if [ ! -x "${SC}" ] || [ -z "${FFMPEG}" ] || ! command -v python3 >/dev/null 2>&1; then
  skip "缺 screencapture / ffmpeg / python3，菜单栏像素这一判据没跑"
else
  /usr/bin/pkill -x steward-ui 2>/dev/null; /bin/sleep 1
  if ! mb_strip "${WORK}/mb-a.png" "${WORK}/mb-a.raw"; then bad "菜单栏截图没拍成";
  elif ! mb_strip "${WORK}/mb-b.png" "${WORK}/mb-b.raw"; then bad "第二张基线截图没拍成";
  else
    STEWARD_CORE="${CORE}" "${BIN}" >/dev/null 2>&1 &
    SHELL_PID=$!
    /bin/sleep 2.5
    if ! mb_strip "${WORK}/mb-c.png" "${WORK}/mb-c.raw"; then
      bad "开壳后截图没拍成"
    else
      read -r VOL SIG <<<"$(mask_cols "${WORK}/mb-a.raw" "${WORK}/mb-b.raw" "${WORK}/mb-c.raw")"
      BASE="$(diff_cols "${WORK}/mb-a.raw" "${WORK}/mb-b.raw")"
      printf '  · 这台机器自己就在变的列：%s（判据不看这些列）\n' "${VOL}"
      if [ "${VOL}" != "0" ]; then
        printf '  · 基线不为 0：整条带比对在这台机器上不成立，已改成扣除噪声后再判\n'
      fi
      if [ -n "${SIG}" ] && [ "${SIG}" -ge 10 ]; then
        ok "扣除噪声后仍有 ${SIG} 列新增变化 —— 图标真画出来了（差异 0 就是压根没渲染）"
      elif [ -n "${SIG}" ] && [ "${SIG}" -gt 0 ]; then
        bad "扣除噪声后只剩 ${SIG} 列变化，不像一颗图标（≥10 列才算），不许放行"
      else
        bad "开壳后扣除噪声为零变化：图标没画出来（这就是 MenuBarExtra 当时的表现）"
      fi
      /bin/kill "${SHELL_PID}" 2>/dev/null
      wait "${SHELL_PID}" 2>/dev/null || true   # 不等它就会甩一句 "Terminated: 15" 到输出里
      /usr/bin/pkill -x steward-ui 2>/dev/null
    fi
  fi
fi

note "7. 出包（tools/build/macos-app.sh，判据在它自己身上）"
if LC_ALL=zh_CN.UTF-8 /bin/bash "${ROOT}/tools/build/macos-app.sh" >"${WORK}/build.log" 2>&1; then
  ok "出包 + 包内自检全绿"
else
  bad "出包没跑过："; /usr/bin/grep '✗' "${WORK}/build.log" | /usr/bin/sed 's/^/    /'
fi
if [ -x "${ROOT}/输出/Steward.app/Contents/MacOS/steward-ui" ]; then
  ok "Steward.app 在 输出/ 下（gitignore 掉了，不进仓）"
else
  bad "输出/Steward.app 没产出"
fi

note "8. 需要人做的那两条（脚本不代点，也不代判）"
printf '  ① 点面板上那颗「开启（要授权）」：会弹一次系统授权框。\n'
printf '     不点它，界面就该显示"未生效 / 授权没给"，不许显示保护中。\n'
printf '     最坏情况：授权成功后这台机器合盖不会睡；到期自动写回 0，也可手动「停止保护」。\n'
printf '  ② 合盖实验会打断老板的远程会话（他正用这台机器远程干活）。\n'
printf '     最坏情况：掉线到开盖为止。回安全态：面板点「停止保护」，\n'
printf '     或 /usr/bin/pmset -a disablesleep 0（这条要密码，得他自己敲）。\n'

printf '\n退出码 %s\n' "${FAIL}"
exit "${FAIL}"
