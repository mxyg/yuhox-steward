#!/usr/bin/env bash
# S1-c 的真机验收。第一批：实采面（第 0～4 节）；第二批：品牌真源与主窗口（第 5～7 节，含 7b 人读文案）；
# 第三批：悬浮球（第 8～10 节）。
# 跑不出绿就不许说"采到了"，也不许说"界面做到了"。
# 口径：能机判的全机判；界面的判据一律读**渲染结果**，不读代码里写的字。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/macos"
WORK="$(/usr/bin/mktemp -d)"
GO="$(command -v go || true)"
BIN="${WORK}/steward"
SW="${WORK}/steward-ui"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path 2>/dev/null || true)"
# 品牌色板真源：采色的期望值只许从这里出，不许从 Brand.swift 取（那等于让被验的东西自己出题）。
TOKENS="$(cd "${ROOT}/.." && pwd)/05-网站/packages/brand/src/tokens.ts"
# 从品牌真源取一支 token 的十六进制色（取不到退非 0，调用处照红处理）。
# 为什么要收成一处函数：采色的期望值只有这一个出口，§7d 与 §7e 各抄一份 python 正则的话，
# 真源改一次就必然有一处拿到过期色 —— 那是把考卷判成"界面颜色不对"。
tok() {  # $1=token 名；stdout=大写十六进制，没有这支 token 时退 1
  [ -f "${TOKENS}" ] || return 1
  /usr/bin/python3 - "$1" "${TOKENS}" <<'PY'
import re, sys
src = open(sys.argv[2], encoding="utf-8").read()
m = re.search(r"\b" + sys.argv[1] + r":\s*'#([0-9A-Fa-f]{6})'", src)
if not m:
    print("真源里找不到 token " + sys.argv[1], file=sys.stderr)
    sys.exit(1)
sys.stdout.write(m.group(1).upper())
PY
}
# 「这一页拿到的是空表」这句话长什么样，只在这里定义一次。
# 为什么不能就地写 grep '0行'：上一版 §7 的闸和 §7d/§7e 两处考卷自检各抄了一份宽到
# 认不出边界的 `0行`，于是 hw=120行、disk=30行 这类真读数也被当成空表判红
# （本机实测 I 页 reads=hw=120行 撞在这一条上）。界面那句原话的形状是 `<名字>=0行（…）`
# （Shell.swift 的 groupReads），零只能紧跟在等号后面。
emptyRead() { printf '%s' "$1" | /usr/bin/grep -qE '=0行'; }
# 「哪几组做完了」只写这一处：§6 的 nav_done 期望值与 §7 的逐页名单都从这里取。
# 之所以收成一处：F 组进来的这一轮，§7 已经按八组在跑，§6 的判据里还抄着一份 7 ——
# 两处各抄一遍的期望值，加一组就必然有一处过期。
DONEPG=(A B C D E F G H I J)
# 十组现在都做完了：这份名单是空的，而它不是"没意义"——它是"未做页零控件"那一判的对象。
# 所以这一判在名单空着的时候必须自己说一声"没有对象"，不许悄悄一条都不跑还报绿。
UNDONEPG=()
# 控件数那一判的名单＝做了的页去掉 A。为什么单独派生一份：A 页的动作全在菜单栏面板里，
# 主窗口那一页只摆读数（实测自绘/原生两通道都 0），把它算进来只会让这条判据变成一个永远绕开某页的摆设。
# 之所以不写死九个字母：上一轮 H 进来时这份名单就得手动补一次，漏了就是那页空壳没人抓。
CTLPG=()
for _p in "${DONEPG[@]}"; do [ "${_p}" = A ] || CTLPG+=("${_p}"); done
unset _p
# 收尾这一档不只删临时屋子：屋子跑掉之前，先把这一跑自己按 pid 文件起过的进程收干净。
# 为什么是这一条：2026-09-29 实测漏放过一次 —— §11 那趟 `stats --watch --procs-every 0`
# 在反证驱动把父脚本打断之后又活了 1 小时 8 分钟（pid 39149，PPID=1，它自己的临时目录早没了）。
# 那一档的 sleep+kill 写在子 shell 里，父脚本半路退出去轮不到它；
# 而旧版 trap 只 `rm -rf "${WORK}"`，把 pid 文件先烧了，后面谁也没法再收那个进程。
# 三档都挂：只挂 EXIT 的话，Ctrl-C 那一下走不到这里。
cleanup_work() {
  for _pf in "${WORK}"/*.pid; do
    [ -f "${_pf}" ] || continue
    /bin/kill "$(/bin/cat "${_pf}")" >/dev/null 2>&1 || true
  done
  /bin/rm -rf "${WORK}"
}
trap cleanup_work EXIT
trap 'cleanup_work; exit 130' INT
trap 'cleanup_work; exit 143' TERM
unset _pf

FAIL=0
note() { printf '\n=== %s ===\n' "$1"; }
ok()   { printf '  ✓ %s\n' "$1"; }
bad()  { printf '  ✗ %s\n' "$1"; FAIL=1; }
skip() { printf '  · %s\n' "$1"; }
# 判据程序（s1c_ball.py 那一类）统一按 OK/BAD/INFO 前缀说话，这里分派到计数器上。
# 空输出单独判红：一次都没出结论和全绿长成一个样，不许混。
feed() {  # $1=判据输出文件
  if [ ! -s "$1" ]; then
    bad "判据程序没出任何结论（$1 是空的）：空输出不等于全绿"
    return
  fi
  while IFS= read -r line; do
    case "${line}" in
      'OK '*)   ok "${line#OK }" ;;
      'BAD '*)  bad "${line#BAD }" ;;
      'INFO '*) printf '  · %s\n' "${line#INFO }" ;;
      *)        printf '  %s\n' "${line}" ;;
    esac
  done < "$1"
}

# 屏上探针的闸。真源在 ui/macos/Sources/Shell.swift 的 refuseScreenUnlessAllowed —— 闸做在二进制里，
# 脚本、手工、别条来路都关不掉它。为什么要这一道：§6、§7、§7d~§7i、§9~§11、§13 每一跑都要在
# 桌面上真开一扇窗（不开就没有像素可采、没有树可数），在那台机器正在被用的时候这就是
# 「怎么又来回闪上了，影响我使用电脑了」（2026-09-30 老板的原话）。
SCREEN="${STEWARD_ALLOW_SCREEN:-0}"
if [ "${SCREEN}" = 1 ]; then
  note "屏上闸：开 —— 这一跑会在桌面上真开窗"
else
  note "屏上闸：关（默认）—— §6/§7/§7d~§7i/§9~§11/§13 的探针会被界面二进制拒开（退 3），"
  printf '  它们报出来的红是「没跑」，不是回归。这台机器腾开了再跑全量：\n'
  printf '  STEWARD_ALLOW_SCREEN=1 bash tools/verify/s1c.sh\n'
fi

note "0. 中文 locale 冒烟（本机 bash 3.2 会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
fi
for s in "${HERE}/s1c.sh" "${HERE}/s1b.sh" "${HERE}/s1a.sh" "${HERE}/stats_fixture_refresh.sh" "${ROOT}/tools/build/macos-app.sh"; do
  if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${s}"; then
    ok "$(/usr/bin/basename "${s}") 自身可解析"
  else
    bad "解析不了：${s}"
  fi
done

note "1. 编译与测试（含三个平台）"
if [ -z "${GO}" ]; then
  bad "找不到 go（command -v go 为空），后面全不算"
else
  ok "go 在 ${GO}"
fi
if [ -n "${GO}" ] && ( cd "${ROOT}" && "${GO}" test -count=1 ./... ) >"${WORK}/test.log" 2>&1; then
  ok "go test ./... 全过"
else
  bad "go test 没过"
  # 上一版只 tail -20，结果把 `--- FAIL:` 和它上面那几行判红的话挤掉了：
  # 2026-09-28 那一跑里 tail 剩下的全是 t.Logf 的流水，真凶（"这一趟跑了 51 秒，界面上等不起"）
  # 在更上面，于是红完还不知道为什么红。
  # Go 的排版是"判红行在 --- FAIL 上面"，所以留的是前八行，不是后三行。
  /usr/bin/grep -E '^(--- FAIL|FAIL[[:space:]])' "${WORK}/test.log" | /usr/bin/sed 's/^/    /'
  /usr/bin/grep -B 8 -E '^--- FAIL' "${WORK}/test.log" | /usr/bin/head -60 | /usr/bin/sed 's/^/    /'
fi
for pair in "linux/amd64:0" "windows/amd64:0" "darwin/arm64:1"; do
  p="${pair%%:*}"; cg="${pair##*:}"; os="${p%%/*}"; arch="${p##*/}"
  if [ -n "${GO}" ] && ( cd "${ROOT}" && CGO_ENABLED="${cg}" GOOS="${os}" GOARCH="${arch}" "${GO}" build -o /dev/null ./cmd/steward ) 2>"${WORK}/b.log"; then
    ok "跨平台编译 ${p}（CGO_ENABLED=${cg}）过"
  else
    bad "跨平台编译 ${p} 没过："
    /usr/bin/head -5 "${WORK}/b.log" | /usr/bin/sed 's/^/    /'
  fi
done

note "2. stats 契约：九块一块不许少，取不到要带上原因"
if [ -n "${GO}" ]; then
  ( cd "${ROOT}" && "${GO}" build -o "${BIN}" ./cmd/steward ) >"${WORK}/build.log" 2>&1
fi
if [ ! -x "${BIN}" ]; then
  bad "核心没编出来（这一条不绿，下面所有实采判据都是假的）"
else
  ok "核心真编出来了"
  "${BIN}" stats --json >"${WORK}/s.json" 2>&1
  if ! /usr/bin/python3 -c 'import json,sys; json.load(open(sys.argv[1]))' "${WORK}/s.json" 2>/dev/null; then
    bad "stats --json 不是合法 JSON，后面不用判了"
    /usr/bin/head -5 "${WORK}/s.json" | /usr/bin/sed 's/^/    /'
  else
    ok "stats --json 解得出（缩进版也是合法 JSON）"
    for k in generatedAt windowSec cpu mem swap net disk procs host; do
      if /usr/bin/grep -q "\"${k}\":" "${WORK}/s.json"; then ok "顶层键 ${k} 在"; else bad "顶层键 ${k} 缺席：界面会把它读成 0"; fi
    done
    # 页大小必须从 vm_stat 自己那行出来。本机是 16384；写死 4096 的实现会在这里红。
    PS="$(/usr/bin/grep -o '"pageSize": *[0-9]*' "${WORK}/s.json" | /usr/bin/head -1 | /usr/bin/tr -dc '0-9')"
    if [ "${PS}" = "16384" ]; then
      ok "页大小 ${PS} 从系统读出来（不是硬编码 4096）"
    else
      bad "页大小读成 ${PS:-空}，本机应为 16384"
    fi
    if /usr/bin/grep -q '"iface": *"en0' "${WORK}/s.json"; then
      ok "网速算的是 en0"
    else
      bad "没认出 en0：$(/usr/bin/grep -o '"iface": *"[^"]*"' "${WORK}/s.json")"
    fi
    if /usr/bin/grep -q '"error": *"[^"]' "${WORK}/s.json"; then
      skip "有块读不到（这台机器上正常应该一条都没有）："
      /usr/bin/grep -o '"error": *"[^"]*"' "${WORK}/s.json" | /usr/bin/sed 's/^/      /'
      bad "本机 vm_stat/netstat/ps 都在，任何一块读不到都是缺陷"
    else
      ok "没有一块读不到"
    fi
  fi
fi

note "3. lo0 排除与量级（本机 loopback 累计 2.1 万亿字节，混进来网速会荒谬）"
if [ -x "${BIN}" ] && [ -s "${WORK}/s.json" ]; then
  "${BIN}" stats --json 2>/dev/null | /usr/bin/python3 -c '
import json, sys
d = json.load(sys.stdin)
net, mem = d["net"], d["mem"]
iface = net.get("iface", "")
assert "lo0" not in iface.split(","), "lo0 混进来了：%s" % iface
assert net.get("totalIn", 0) > 0, "en0 的累计字节应为正，got %s" % net
assert mem.get("total", 0) > 0 and mem["used"] > 0, "内存为空：假读数"
assert mem["used"] + mem["reclaimable"] <= mem["total"] * 11 // 10, "已用+可回收超出总内存 10%%：口径错了"
gib = 1024 ** 3
print("  ✓ 网卡=%s 已用=%.1fGiB 可回收=%.1fGiB 总=%.1fGiB" % (
    iface, mem["used"] / gib, mem["reclaimable"] / gib, mem["total"] / gib))
' || bad "上面这条 python 断言没过（或 stats --json 不是合法 JSON）"
else
  bad "第 2 节没出 JSON，这一节判不了"
fi

note "4. --watch：hello 先行、一行一份、播种点不进流、退出干净"
if [ -x "${BIN}" ]; then
  "${BIN}" stats --watch --every 0.5 >"${WORK}/w.jsonl" 2>&1 &
  WP=$!
  /bin/sleep 3.5
  /bin/kill "${WP}" 2>/dev/null
  /bin/sleep 0.3
  if /usr/bin/pgrep -f "${WORK}/steward stats --watch" >/dev/null 2>&1; then
    bad "--watch 没跟着退（留着就是一个没人看的常驻采集器）"
  else
    ok "--watch 退干净"
  fi
  FIRST="$(/usr/bin/head -1 "${WORK}/w.jsonl")"
  if printf '%s' "${FIRST}" | /usr/bin/grep -q '"kind": *"hello"'; then
    ok "第一行是 hello（界面靠它判断流活了，而不是等第一个数）"
  else
    bad "第一行不是 hello：${FIRST}"
  fi
  NLINES="$(/usr/bin/grep -c . "${WORK}/w.jsonl" || true)"
  if [ "${NLINES:-0}" -ge 4 ]; then ok "3.5 秒出了 ${NLINES} 行（≥4）"; else bad "行数太少：${NLINES:-0}"; fi
  /usr/bin/tail -n +2 "${WORK}/w.jsonl" | /usr/bin/python3 -c '
import json, sys
n = 0
for i, ln in enumerate(sys.stdin):
    ln = ln.strip()
    if not ln:
        continue
    d = json.loads(ln)          # 解不出就直接抛：一行一份是硬要求
    if d.get("kind") == "error":
        continue
    assert d.get("windowSec", 0) > 0, "第 %d 行窗口为 %s：播种点漏进流了" % (i, d.get("windowSec"))
    assert d.get("mem", {}).get("total", 0) > 0, "第 %d 行内存为空：那是假读数" % i
    n += 1
assert n >= 3, "可用读数太少：%d 行" % n
print("  ✓ %d 行都是可用的完整读数" % n)
' || bad "有行解不出 / 窗口为 0（播种点漏进流）"
else
  bad "第 2 节核心没编出来，这一节判不了"
fi

note "5. 品牌真源：色值与字号只许出现在 Brand.swift 一处"
if [ ! -f "${UI}/Sources/Brand.swift" ]; then
  bad "Brand.swift 不在，这一节判不了"
else
  # 同一条正则先在 Brand.swift 上跑一遍：那边必须命中。
  # 整仓命中为零只说明正则写坏了（或品牌文件被搬空），不能当成"别处都干净"。
  SELF="$(/usr/bin/grep -cE "Color\(red:|0x[0-9A-Fa-f]{6}|Font\.system\(size:" "${UI}/Sources/Brand.swift" || true)"
  if [ "${SELF:-0}" -ge 20 ]; then
    ok "Brand.swift 自身命中 ${SELF} 处（正则有效，真源确实住着值）"
  else
    bad "正则打不动 Brand.swift（只命中 ${SELF:-0} 处）：这条 grep 出不了结论"
  fi
  HITS="$(/usr/bin/grep -nE "Color\(red:|0x[0-9A-Fa-f]{6}|\.foregroundColor\(\.(red|green|blue)\)|Font\.system\(size:" "${UI}/Sources/"*.swift 2>/dev/null | /usr/bin/grep -v "/Brand\.swift:" || true)"
  if [ -z "${HITS}" ]; then
    ok "视图里没有第二个色值/字号来源（Brand.swift 之外零命中）"
  else
    bad "品牌值漏到视图里了："
    printf '%s\n' "${HITS}" | /usr/bin/sed 's/^/    /'
  fi
  # 行高也只许走 Brand 那一把尺子：视图里出现裸数字 lineSpacing 就是各算各的。
  BARE="$(/usr/bin/grep -nE "\.lineSpacing\(\[0-9]" "${UI}/Sources/"*.swift 2>/dev/null | /usr/bin/grep -v "/Brand\.swift:" || true)"
  if /usr/bin/grep -q "static func lineSpacing" "${UI}/Sources/Brand.swift" && [ -z "${BARE}" ]; then
    ok "中文行高走 Brand.lineSpacing 一处，视图里没有裸数字"
  else
    bad "行高尺子不唯一：$(printf '%s' "${BARE}" | /usr/bin/head -2)"
  fi
  if [ ! -f "${TOKENS}" ]; then
    bad "品牌真源 tokens.ts 找不到（${TOKENS}）：第 6 节的期望值没有出处"
  else
    ok "期望值出处在 ${TOKENS##*/}"
  fi
fi

note "6. 主窗口：由代码开壳 + 从渲染像素采色（含状态点禁曦金）"
if [ -z "${SDK}" ]; then
  bad "xcrun 找不到 macOS SDK，界面编不了，这一节判不了"
elif ! ( /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" \
        "${UI}"/Sources/*.swift -o "${SW}" ) >"${WORK}/swift.log" 2>&1; then
  bad "界面编译没过"
  /usr/bin/head -20 "${WORK}/swift.log" | /usr/bin/sed 's/^/    /'
elif [ ! -x "${SW}" ]; then
  bad "界面二进制没落盘"
else
  ok "界面编出来了（swiftc，无 Xcode 工程）"
  SPEC="$(/usr/bin/python3 - "${TOKENS}" <<'PY'
import re, sys
src = open(sys.argv[1], encoding="utf-8").read()
def g(k):
    m = re.search(r"\b" + k + r":\s*'#([0-9A-Fa-f]{6})'", src)
    if not m:
        print("真源里找不到 token " + k, file=sys.stderr)
        sys.exit(1)
    return m.group(1).upper()
print("deck=%s,sidebar=%s,card=%s,mainAction=%s,state-lid=%s,state-ledger=%s,"
      "mark_xi=%s,mark_gan=%s"
      % (g("shaft"), g("shaft"), g("surface"), g("xi"), g("ok"), g("alarm"),
         g("xi"), g("gan")))
PY
)"
  if [ -z "${SPEC}" ]; then
    bad "规格没从 tokens.ts 取出来（期望值没有出处，采色判据全部作废）"
  else
    ok "规格取自真源：${SPEC}"
    /bin/chmod +x "${UI}/testdata/fake-core.sh"
    printf 'protecting' > "${WORK}/fake-state"
    # 固定输入跑两遍：第二遍专供量本机渲染抖动（同一处两次的通道差）。
    # 容差不许拍脑袋给，先测噪声再定 —— 不然 0 是"没差"还是"被容掉了"分不清。
    #
    # 两页各跑一遍，各量各的：A 页（默认页）上有台面与那两颗状态灯，
    # 主行动那颗曦金底现在住在 G 页 —— 「开机常驻」原来是 A 页的一块，按
    # 「不常用的功能不许占默认版面」搬走了。判据一条都不减：
    # 换页不等于换考卷，拿 G 页的文件去查状态灯就会查了个空（我踩过一次）。
    probe_window() {
      STEWARD_COLOR_SPEC="${SPEC}" STEWARD_PROBE_OUT="$1" \
      STEWARD_CORE="${UI}/testdata/fake-core.sh" FAKE_STATE="${WORK}/fake-state" \
      FAKE_STATS="${UI}/testdata/stats-ok.json" FAKE_HIST="${UI}/testdata/history-ok.json" \
      FAKE_LEDGER="${UI}/testdata/ledger-mixed.json" \
        "${SW}" --window-probe 6 "${@:3}" >"$2" 2>&1
    }
    for i in 1 2; do
      probe_window "${WORK}/w${i}.txt" "${WORK}/w${i}.log"
      probe_window "${WORK}/g${i}.txt" "${WORK}/g${i}.log" --page G
    done
    # 标志那两笔（曦/绀）走另一条路：把产品自己的视图代码离屏铺一次，再采它自己的像素。
    # 主按钮采的是 xiRaw、状态点采的是 tonePad —— 两处都不碰 Brand.C.xi，
    # 上一批"把 xi 改成绀"的变异四条采色全绿，缺的就是这一条。
    for i in 1 2; do
      STEWARD_COLOR_SPEC="${SPEC}" "${SW}" --brand-probe >"${WORK}/b${i}.txt" 2>&1
    done
    STEWARD_NAV_DONE="${#DONEPG[@]}" /usr/bin/python3 "${HERE}/s1c_window.py" \
      "${WORK}/w1.txt" "${WORK}/w2.txt" "${SPEC}" \
      "${WORK}/b1.txt" "${WORK}/b2.txt" \
      "${WORK}/g1.txt" "${WORK}/g2.txt" >"${WORK}/j6.txt" 2>&1
    JR=$?
    if [ ! -s "${WORK}/j6.txt" ]; then
      bad "判据程序没出结论（退出 ${JR}）：空输出不等于全绿"
      [ -f "${WORK}/j6.txt" ] && /usr/bin/head -5 "${WORK}/j6.txt" | /usr/bin/sed 's/^/    /'
    fi
    while IFS= read -r line; do
      case "${line}" in
        'OK '*)   ok "${line#OK }" ;;
        'BAD '*)  bad "${line#BAD }" ;;
        'INFO '*) printf '  · %s\n' "${line#INFO }" ;;
        *)        printf '  %s\n' "${line}" ;;
      esac
    done < "${WORK}/j6.txt"
  fi
fi

note "7. 十组导航：未做的 ${#UNDONEPG[@]} 组零控件，做了的 ${#DONEPG[@]} 组真的在出数"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
elif [ ! -x "${BIN}" ]; then
  bad "核心没编出来：这一节要用真核心逐页开壳，判不了"
else
  # 控件有两个通道，两边都得看：controls= 数带 ctl- 身份的真 NSView（我们自绘的卡片按钮），
  # buttons= 数落成真 NSButton/NSSwitch 的（G 页那颗开关走的是这条）。
  # 上一版只数 buttons=，对自绘卡片全瞎（实测整窗 0 颗）；反过来只数 controls= 又会把
  # G 页那颗真开关判成"没有控件"。两个都是 0 才叫零控件。
  # 退出定时器不等实采：本机实测 `steward hw` 要 17 秒，慢页单独给足秒数 ——
  # 不然那一页永远读成"探针文件是空的"。
  # C 页以前要 150 秒，因为进页就跑整盘扫描（实测一趟 213 秒）。现在进页读的是
  # 上一趟存的实测（实测 0.52 秒），深扫只在人按那颗按钮时才走，所以它跟普通页一样。
  PROBE_SLOW=90 PROBE_SECS=45
  # ${UNDONEPG[@]+"${UNDONEPG[@]}"}：名单空着时 bash 3.2 在 set -u 下会当场炸
  # （本机实测 /bin/bash 3.2.57 报 unbound variable），加守卫才允许"十组全做完"这一种形状。
  for p in "${DONEPG[@]}" ${UNDONEPG[@]+"${UNDONEPG[@]}"}; do
    case "${p}" in
      I) s="${PROBE_SLOW}" ;;
      *) s="${PROBE_SECS}" ;;
    esac
    STEWARD_PROBE_OUT="${WORK}/p${p}.txt" STEWARD_CORE="${BIN}" \
      "${SW}" --window-probe "${s}" --page "${p}" >"${WORK}/p${p}.log" 2>&1
  done
  getp() { /usr/bin/sed -n "s/^$2=\(.*\)\$/\1/p" "${WORK}/p$1.txt" 2>/dev/null | /usr/bin/head -1; }  # $1=组号 $2=键
  # 名单空着＝十组都做完了，"未做页零控件"这一判就没有对象。
  # 这一句必须自己说出来：一条都不跑还报绿，和跑完全过长得一模一样（上一轮就是靠
  # 「认出几档」这一类结算行抓到"考卷少喂了一档"的，这里同一口径）。
  if [ "${#UNDONEPG[@]}" -eq 0 ]; then
    skip "这一轮没有未做的组，零控件那一判没有对象（不是过了）"
  fi
  for p in ${UNDONEPG[@]+"${UNDONEPG[@]}"}; do
    if [ ! -s "${WORK}/p${p}.txt" ]; then
      bad "${p} 页探针文件是空的（未做页不该取数，跑满 ${PROBE_SECS}s 仍没写读数）"
      continue
    fi
    V="$(getp "${p}" views)"; CT="$(getp "${p}" controls)"; BT="$(getp "${p}" buttons)"
    PG="$(getp "${p}" page)"; PW="$(getp "${p}" page_wanted)"; NA="$(getp "${p}" nav_items)"
    if [ "${PG}" != "${p}" ]; then
      # 两个读数成对才分得清是谁的锅：开壳时就停错＝界面自己的导航缺陷；
      # 时就停对了、读的时候变了＝这一跑里有事件打到了这个窗口上。
      if [ "${PW}" = "${p}" ]; then
        bad "${p} 页没停在 ${p}（实测 page=${PG:-无}）：这一跑里页面自己挪了（时停在 ${PW}）"
      else
        bad "${p} 页没停在 ${p}（实测 page=${PG:-无}，探针自己要求的是 page_wanted=${PW:-无}）：开壳时就没停对"
      fi
    elif [ "${V:-0}" -lt 30 ]; then
      bad "${p} 页视图树只有 ${V:-0} 个：树是空的，控件读 0 是假绿"
    elif [ "${CT:-1}" != "0" ] || [ "${BT:-1}" != "0" ]; then
      bad "${p} 页（未做）数出 ${CT} 个自绘控件 / ${BT} 颗原生按钮：不许有按不动的假控件"
    elif [ "${NA:-0}" != "10" ]; then
      bad "${p} 页左栏只渲染出 ${NA:-读不到} 行，应为 10"
    elif [ "$(getp "${p}" reads)" != "这一页没有实采" ]; then
      # 未做页不许去取数：它一取就动盘（C 页那一路整盘扫描本机实测一趟 213 秒）、起动子进程，
      # 而这些页面上没有一处能看结果的地方 —— 白跑一趟机器。
      bad "${p} 页（未做）却去取了实采：reads=$(getp "${p}" reads)"
    else
      ok "${p} 页（未做）零控件、停在位、左栏十行齐、没去取数"
    fi
  done
  # 做了的页：判「这一页真拿到了核心读数并铺出来了」。判据读 reads= 那一行——它是实采状态本身
  # （没取 / 读不到（原因）/ 拿到 N 行），比视图树个数准：光数树会把"扫砸了"和"扫完就这几行"读成同一个数。
  # 做了的页全都过这一关，不再豁免任何一页：A 页吃 status＋stats，G 页吃 status＋悬浮球两档，
  # 它们没有整页扫描，但"核心有没有答话"这一条一样要量得到。
  for p in "${DONEPG[@]}"; do
    if [ ! -s "${WORK}/p${p}.txt" ]; then bad "${p} 页探针文件是空的（跑满了给它的秒数仍没写读数）"; continue; fi
    PG="$(getp "${p}" page)"; ER="$(getp "${p}" error)"; SL="$(getp "${p}" surface_lines)"
    RD="$(getp "${p}" reads)"
    if [ "${p}" = J ]; then
      # J 页的 reads 里带着核心原话（secBTM=「读不到：这台机器上我们还没活读过这一路」是正当形状：
      # 常驻账那一路只在人按下那颗按钮时才活读，本机现在就是这一档，而这一格本来就该印这句话）。
      # 下面那条 grep 判的是"这一路整个没落地"，拿它去扫原话会把正当形状判成红 ——
      # 所以这一页只按 security= 那一条的头部判；逐句原话由 §7i 拿替身核心钉。
      RD="${RD%% secLine=*}"; RD="${RD%% secBTM=*}"; RD="${RD%% secSig=*}"
    fi
    NA="$(getp "${p}" nav_items)"; V="$(getp "${p}" views)"
    # 只有 A 与 G 两页不按「N行」判：它们吃的是 status／悬浮球那种"有没有答话"，不是整页清单的行。
    # 取向是"默认要行数"：以后再加一组，忘了往这份名单里补就是判红，不会悄悄放过。
    case "${p}" in
      A|G) rows=no ;;
      *)   rows=yes ;;
    esac
    if [ "${PG}" != "${p}" ]; then
      bad "${p} 页没停在 ${p}（实测 page=${PG:-无}）"
    elif [ -n "${ER}" ]; then
      bad "${p} 页报着错：error=${ER}"
    elif [ "${V:-0}" -le 102 ] || [ "${NA:-0}" != "10" ]; then
      # 102 是"这一页还是那棵没铺内容的树"（J 未做的那几轮实测一律 102，现在它是做了的页；
      # H 做完的那一轮涨到 215）。真铺出内容的页本机实测 137（G）～1074（C）。
      bad "${p} 页没铺开：views=${V:-0}（未做页那棵树实测 102），左栏 ${NA:-读不到} 行"
    elif [ "${SL:-0}" -lt 1 ]; then
      bad "${p} 页台面一格都没铺（surface_lines=${SL:-0}）：页面在，数据不在"
    elif [ -z "${RD}" ] || [ "${RD}" = "这一页没有实采" ]; then
      bad "${p} 页做了却报「这一页没有实采」：reads 通道自己塌了"
    elif [ "${p}" = C ] && printf '%s' "${RD}" | /usr/bin/grep -q 'diskScan=没扫过'; then
      # 这台机器还没扫过：屏幕上是一张「这张表还没数」的卡，表是空的，但那是正当形状。
      # §7 不把它判成事故（两种形状的文案由 §7f 用替身核心钉死），可也不许放过：
      # 这一档必须仍然给得出那颗「扫一趟」，否则用户进页看到的是一张没有出路的空表。
      CC="$(getp C ctl_c)"
      if [ "${CC:-0}" -lt 1 ]; then
        bad "C 页（没扫过那一档）一颗控件都没有（ctl_c=${CC:-读不到}）：只报「还没数」不给「扫一趟」，这一页是死路"
      else
        ok "C 页这台机器还没扫过：印的是「这张表还没数」那张卡，ctl_c=${CC}（带按钮）"
      fi
    elif emptyRead "${RD}"; then
      # 「核心返了一份空报告」与「核心没答话」「答了但一条都没铺」是第三件事：
      # 它不含"没取/读不到"那些字，落在下面那条 grep 上会被当成过了一页在出数的页。
      bad "${p} 页拿到的是空报告：reads=${RD}（一行都没铺出来就不许算这页出了数）"
    elif printf '%s' "${RD}" | /usr/bin/grep -qE '没取|读不到'; then
      bad "${p} 页的实采没落地：reads=${RD}"
    elif [ "${rows}" = yes ] && ! printf '%s' "${RD}" | /usr/bin/grep -qE '[1-9][0-9]*行'; then
      # 「0 行」和「拿不到行数」都算没出数：核心返空表时界面会印一句空态话，树也是满的。
      bad "${p} 页的实采没报出行数：reads=${RD}（一行都没铺出来就不许算这页做了）"
    else
      ok "${p} 页真出数：views=${V} 台面 ${SL} 格 reads=${RD}"
    fi
  done
  # 未做页两个通道都读 0 的镜像判据：真做过、带动作的页至少得有一颗按得动的控件。
  # 名单在文件头由 DONEPG 派生（CTLPG），加一组就自动进这一判，不用回来补字母。
  printf '  · 做了的页控件数（自绘/原生）：'
  for p in "${CTLPG[@]}"; do
    printf '%s=%s/%s ' "${p}" "$(getp "${p}" controls)" "$(getp "${p}" buttons)"
  done
  printf '\n'
  for p in "${CTLPG[@]}"; do
    CT="$(getp "${p}" controls)"; BT="$(getp "${p}" buttons)"
    if [ "$(( ${CT:-0} + ${BT:-0} ))" -lt 1 ]; then
      bad "${p} 页一颗真控件都没有（自绘 ${CT:-无} / 原生 ${BT:-无}）：这页是空壳"
    fi
  done
  DONE="$(getp A nav_done)"
  if [ "${DONE:-0}" = "${#DONEPG[@]}" ]; then
    ok "标「做完了」的组数=${#DONEPG[@]}（与这份脚本开头那份名单一致：${DONEPG[*]}）"
  else
    bad "可进的组数读成 ${DONE:-无}，应为 ${#DONEPG[@]}（名单：${DONEPG[*]}）—— 多了就是没做的被当成功能在"
  fi
fi

note "7b. 人读文案：核心回来的每一句字符串里不许有工程内部词"
if [ ! -x "${BIN}" ]; then
  bad "核心没编出来，这一节判不了"
else
  LEAK="${WORK}/wordleak.txt"
  : > "${LEAK}"
  for cmd in status apps boot disk hw net procs check windows tray; do
    if ! "${BIN}" "${cmd}" --json >"${WORK}/wl_${cmd}.json" 2>"${WORK}/wl_${cmd}.err"; then
      printf 'BAD %s 命令退非 0：%s\n' "${cmd}" "$(/usr/bin/head -1 "${WORK}/wl_${cmd}.err")" >> "${LEAK}"
    fi
  done
  /usr/bin/python3 "${HERE}/wordleak.py" "${WORK}"/wl_*.json >> "${LEAK}" 2>&1
  feed "${LEAK}"
fi

note "7c. 身份泄漏：仓库里不许有这台机器的 MAC / UUID / 序列号 / 网卡地址 / 用户名"
# 名单不写死：idleak.py 当场问系统要本机身份，再拿这些值去扫受版本控制的文件。
# 下一批夹具抓回来带了新的身份（卷 UUID、蓝牙地址），这一节自己就会长眼睛。
IDLEAK="${WORK}/idleak.txt"
/usr/bin/python3 "${HERE}/idleak.py" > "${IDLEAK}" 2>&1
feed "${IDLEAK}"

note "7d. F 页五档形状：报告换成另一种形状时，屏幕上印的到底是哪一句"
# 上一节吃的是**真核心**，它一年里只会给 F 页喂一种形状；而这一页最容易做错的地方恰恰是
# 「形状变了之后印哪句话」：空表印成「没事」、整条缺判语印成「没事」、命令没答话印成「0 行」——
# 三种都把人的判断往「这台机器没问题」那边推，而真机器一趟都不给这三种形状，只能靠替身核心喂。
# 五份夹具各钉一个变异目标，灯色的期望值按档从品牌真源取：报告里有读不到的条目→alarm，
# 只有要紧→warn。两档喂同一个色就等于「颜色不跟着判语走」，pagef.py 里那条交叉判专门抓它。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
elif [ ! -f "${TOKENS}" ]; then
  bad "品牌真源 tokens.ts 找不到：这一节的期望灯色没有出处"
else
  FIX7D="${UI}/testdata"
  ALARM="$(tok alarm || true)"; WARN="$(tok warn || true)"
  if [ -z "${ALARM}" ] || [ -z "${WARN}" ] || [ "${ALARM}" = "${WARN}" ]; then
    bad "灯色期望值没取干净（alarm=${ALARM:-空} warn=${WARN:-空}）"
  else
    ok "灯色取自真源：alarm=${ALARM} warn=${WARN}"
    /bin/chmod +x "${FIX7D}/fake-core.sh"
    printf 'protecting' > "${WORK}/fake-state"
    for c in "ok:check-ok.json:${ALARM}" \
             "warnonly:check-warnonly.json:${WARN}" \
             "nostatus:check-nostatus.json:${ALARM}" \
             "empty:check-empty.json:${ALARM}" \
             "nojson:check-garbage.txt:${ALARM}"; do
      name="${c%%:*}"; rest="${c#*:}"; fx="${rest%%:*}"; want="${rest##*:}"
      if [ ! -f "${FIX7D}/${fx}" ]; then
        printf 'BAD %s 档的夹具不存在：%s（加了档忘了配考卷）\n' "${name}" "${fx}" \
          > "${WORK}/f_${name}.txt"
        continue
      fi
      STEWARD_COLOR_SPEC="state-check=${want}" STEWARD_PROBE_OUT="${WORK}/f_${name}.txt" \
      STEWARD_CORE="${FIX7D}/fake-core.sh" FAKE_STATE="${WORK}/fake-state" \
      FAKE_CHECK="${FIX7D}/${fx}" FAKE_STATS="${FIX7D}/stats-ok.json" \
      FAKE_HIST="${FIX7D}/history-ok.json" FAKE_LEDGER="${FIX7D}/ledger-mixed.json" \
        "${SW}" --window-probe 12 --page F >"${WORK}/f_${name}.log" 2>&1
    done
    J7D="${WORK}/j7d.txt"
    /usr/bin/python3 "${HERE}/pagef.py" \
      "${WORK}/f_ok.txt" "${WORK}/f_warnonly.txt" "${WORK}/f_nostatus.txt" \
      "${WORK}/f_empty.txt" "${WORK}/f_nojson.txt" > "${J7D}" 2>&1
    feed "${J7D}"
    # 考卷自检：§7 那条「空报告」的闸和界面实际印的那句是两处代码。界面把措辞改一个字
    # （比如去掉那个 0），§7 的 grep 就悄悄瞎了 —— 后面 B/C/D/E/H/I 六页拿到空表全算过。
    # 这一条拿的是刚才那一跑的真读数，不是手抄的字符串：抄来的那句改了也算绿，等于没测。
    ZR="$(/usr/bin/sed -n 's/^reads=\(.*\)$/\1/p' "${WORK}/f_empty.txt" 2>/dev/null | /usr/bin/head -1)"
    if [ -z "${ZR}" ]; then
      bad "空报告那一档没有读数（f_empty.txt 里 reads= 是空的），§7 的空闸没法自检"
    elif emptyRead "${ZR}"; then
      ok "§7 的空报告闸对得上这一页的原话（reads=${ZR}）"
    else
      bad "§7 那条「0行」的闸抓不到这一页现在印的句子（reads=${ZR}）：措辞一改闸就关上了"
    fi
    # 同一把闸的反面：满表那句原话必须放过去。上一版缺的就是这一半——
    # 它把 hw=120行 也抓成空表，九页里三页被判成"这页是空壳"，而考卷自检只会跟着一起错。
    # 期望值取的还是真读数（f_ok.txt 那一跑），不是我手抄的一串字。
    NR="$(/usr/bin/sed -n 's/^reads=\(.*\)$/\1/p' "${WORK}/f_ok.txt" 2>/dev/null | /usr/bin/head -1)"
    if [ -z "${NR}" ]; then
      bad "满表那一档没有读数（f_ok.txt 里 reads= 是空的），空表闸的反面没法自检"
    elif emptyRead "${NR}"; then
      bad "空表闸把满表的原话也抓住了（reads=${NR}）：这条会把正在出数的页判成空壳"
    else
      ok "空表闸只抓空表：满表那句原话放过去了（reads=${NR}）"
    fi
  fi
fi

note "7e. H 页六档形状：那份窗口报告换成另一种形状时，屏幕上印的到底是哪一句"
# §7 那一节吃真核心，而这一页的核心只有一条路：真机器上它永远只给"全都判过没事"那一种形状。
# 这一页真正会做错的五件事全在别的形状上（缺权限当没事、没屏还照判"屏外 0 扇"、空表印成一切正常、
# 非 JSON 读成 0 条、有被点名的窗时灯不跟着换色），而这五种形状真机器一趟都不给 —— 只能人造。
# 灯色期望值按档从品牌真源取：判语 unread→alarm、warn→warn；两档喂同一个色就是"颜色是装饰"。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  E7A="$(tok alarm || true)"; E7W="$(tok warn || true)"
  if [ -z "${E7A}" ] || [ -z "${E7W}" ] || [ "${E7A}" = "${E7W}" ]; then
    bad "灯色期望值没从真源取干净（alarm=${E7A:-空} warn=${E7W:-空}）：这一节的判据没有出处"
  else
    FIX7E="${UI}/testdata"
    /bin/chmod +x "${FIX7E}/fake-core.sh"
    printf 'protecting' > "${WORK}/fake-state"
    for c in "ok:windows-ok.json:${E7A}" \
             "warn:windows-warn.json:${E7W}" \
             "noperm:windows-noperm.json:${E7A}" \
             "nodisplay:windows-nodisplay.json:${E7A}" \
             "empty:windows-empty.json:${E7A}" \
             "nojson:windows-garbage.txt:${E7A}"; do
      name="${c%%:*}"; rest="${c#*:}"; fx="${rest%%:*}"; want="${rest##*:}"
      if [ ! -f "${FIX7E}/${fx}" ]; then
        printf 'BAD %s 档的夹具不存在：%s（加了档忘了配考卷）\n' "${name}" "${fx}" \
          > "${WORK}/h_${name}.txt"
        continue
      fi
      # 其余几路一律给"正常"那份夹具：这一节只考 H 页，别的路塌了会去改左栏那颗点，
      # 数出来的控件与视图就说不清是谁的锅。
      STEWARD_COLOR_SPEC="state-windows=${want}" STEWARD_PROBE_OUT="${WORK}/h_${name}.txt" \
      STEWARD_CORE="${FIX7E}/fake-core.sh" FAKE_STATE="${WORK}/fake-state" \
      FAKE_STATS="${FIX7E}/stats-ok.json" FAKE_HIST="${FIX7E}/history-ok.json" \
      FAKE_LEDGER="${FIX7E}/ledger-mixed.json" FAKE_CHECK="${FIX7E}/check-ok.json" \
      FAKE_WINDOWS="${FIX7E}/${fx}" FAKE_TRAY="${FIX7E}/tray-ok.json" \
        "${SW}" --window-probe 12 --page H >"${WORK}/h_${name}.log" 2>&1
    done
    J7E="${WORK}/j7e.txt"
    /usr/bin/python3 "${HERE}/pageh.py" \
      "${WORK}/h_ok.txt" "${WORK}/h_warn.txt" "${WORK}/h_noperm.txt" \
      "${WORK}/h_nodisplay.txt" "${WORK}/h_empty.txt" "${WORK}/h_nojson.txt" > "${J7E}" 2>&1
    feed "${J7E}"
    # 同一把闸：§7 那条「空报告」判据现在也要抓得到 H 页的原话。
    # 这一条拿的是刚才那一跑的真读数，不是手抄的字符串。
    HR="$(/usr/bin/sed -n 's/^reads=\(.*\)$/\1/p' "${WORK}/h_empty.txt" 2>/dev/null | /usr/bin/head -1)"
    if [ -z "${HR}" ]; then
      bad "空表那一档没有读数（h_empty.txt 里 reads= 是空的），§7 的空闸对 H 页没法自检"
    elif emptyRead "${HR}"; then
      ok "§7 的空报告闸对得上 H 页的原话（reads=${HR}）"
    else
      bad "§7 那条「0行」的闸抓不到 H 页现在印的句子（reads=${HR}）：措辞一改闸就关上了"
    fi
  fi
fi

note "7f. C 页四档形状：那份空间报告换成另一种形状时，屏幕上摆的是哪一张卡"
# §7 那一节吃真核心，而这一页给哪一种形状取决于**这台机器扫没扫过**：
# 同一份考卷在一台扫过的机器上过的是"表摆全"那一档，在没扫过的机器上过的是"还没数"那一档 ——
# 也就是说 §7 永远考不到另一档。而这一页最容易做错的两件事恰好都长在另一种形状上：
# 没扫过时把空表摆出来（旁边那句"敢动手的 0 格"就是"这台机器很干净"的谎）、
# 扫完确实没找到东西时又退化成"还没扫过"（那颗按钮白占版面）。只能人造。
# 夹具是从真核心裁下来的三份真读数（disk-cached / disk-noscan / disk-clean），字段一个没改，
# 只把行裁短、把本机身份换成 /Users/example；disk-garbage 那一档演的是"答回来的不是 JSON"。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  FIX7F="${UI}/testdata"
  /bin/chmod +x "${FIX7F}/fake-core.sh"
  printf 'protecting' > "${WORK}/fake7f-state"
  for c in "cached:disk-cached.json" "noscan:disk-noscan.json" \
           "clean:disk-clean.json" "nojson:disk-garbage.txt"; do
    name="${c%%:*}"; fx="${c#*:}"
    if [ ! -f "${FIX7F}/${fx}" ]; then
      printf 'BAD %s 档的夹具不存在：%s（加了档忘了配考卷）\n' "${name}" "${fx}" \
        > "${WORK}/c_${name}.txt"
      continue
    fi
    # 其余几路一律给"正常"那份夹具：这一节只考 C 页，别的路塌了会去改左栏那颗点与台面那几格，
    # 数出来的 views 与控件就说不清是谁的锅。
    STEWARD_PROBE_OUT="${WORK}/c_${name}.txt" \
    STEWARD_CORE="${FIX7F}/fake-core.sh" FAKE_STATE="${WORK}/fake7f-state" \
    FAKE_STATS="${FIX7F}/stats-ok.json" FAKE_HIST="${FIX7F}/history-ok.json" \
    FAKE_LEDGER="${FIX7F}/ledger-mixed.json" FAKE_CHECK="${FIX7F}/check-ok.json" \
    FAKE_WINDOWS="${FIX7F}/windows-ok.json" FAKE_DISK="${FIX7F}/${fx}" \
      "${SW}" --window-probe 12 --page C >"${WORK}/c_${name}.log" 2>&1
  done
  J7F="${WORK}/j7f.txt"
  /usr/bin/python3 "${HERE}/pagec.py" \
    cached "${WORK}/c_cached.txt" noscan "${WORK}/c_noscan.txt" \
    clean "${WORK}/c_clean.txt" nojson "${WORK}/c_nojson.txt" > "${J7F}" 2>&1
  feed "${J7F}"
fi

note "7g. D 页体积来路三档：那一行在「有复用 / 第一次量 / 存档塌了」时各说什么"
# 理由和 §7f 同一类，而且更窄：这一页给哪一档只取决于**这台机器的体积存档处在第几趟**。
# §7 那一跑吃真核心、这台机器早就清点过，所以它永远只过「有复用」那一档 ——
# 另两档（这台机器第一次量、体积存档塌了）真机器上一趟凑不出来，只能人造。
# 而这三档屏幕上说的是三句完全不同的话，界面最容易犯的两种错恰好都在另两档上：
# 没复用时印成「0 个用的是包没动过的上次实测」（把"我们还没留过数"说成"这台机器没什么可省的"）、
# 存档塌了时退化成前两句里的任意一句（把一次读不出来报成一次正常的量）。
# 夹具 apps-reuse / apps-first / apps-broken 是真核心印的三份读数（热趟 / 冷趟 / 把存档毁掉再跑一趟），
# 149 行一条没裁，只把本机身份换成 /Users/example —— 判据一个字都不吃身份。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  FIX7G="${UI}/testdata"
  /bin/chmod +x "${FIX7G}/fake-core.sh"
  printf 'protecting' > "${WORK}/fake7g-state"
  for c in reuse first broken; do
    if [ ! -f "${FIX7G}/apps-${c}.json" ]; then
      printf 'BAD %s 档的夹具不存在：apps-%s.json（加了档忘了配考卷）\n' "${c}" "${c}" \
        > "${WORK}/d_${c}.txt"
      continue
    fi
    # 其余几路一律给"正常"那份夹具：这一节只考 D 页，别的路塌了会去改台面那几格与左栏那颗点，
    # 数出来的 views 就说不清是谁的锅（这一节钉树厚钉到 474，而那一行没了实测 471，经不起别的页来碰）。
    STEWARD_PROBE_OUT="${WORK}/d_${c}.txt" \
    STEWARD_CORE="${FIX7G}/fake-core.sh" FAKE_STATE="${WORK}/fake7g-state" \
    FAKE_STATS="${FIX7G}/stats-ok.json" FAKE_HIST="${FIX7G}/history-ok.json" \
    FAKE_LEDGER="${FIX7G}/ledger-mixed.json" FAKE_CHECK="${FIX7G}/check-ok.json" \
    FAKE_WINDOWS="${FIX7G}/windows-ok.json" FAKE_DISK="${FIX7G}/disk-cached.json" \
    FAKE_APPS="${FIX7G}/apps-${c}.json" \
      "${SW}" --window-probe 12 --page D >"${WORK}/d_${c}.log" 2>&1
  done
  J7G="${WORK}/j7g.txt"
  /usr/bin/python3 "${HERE}/paged.py" \
    reuse "${WORK}/d_reuse.txt" first "${WORK}/d_first.txt" \
    broken "${WORK}/d_broken.txt" > "${J7G}" 2>&1
  feed "${J7G}"
fi

note "7h. H 页菜单栏那一张的五档形状：同一页的第二路换成另一种形状时，这一张摆哪一句、铺几格"
# 理由和 §7e 同一类，而且更窄：这一页的第二路（steward tray --json）在真机器上永远只给一种形状
# —— 这台机器的菜单栏满着、ps 跑着、苹果那边不给动手的口子。而这一张最容易做错的五件事
# 全在别的形状上：标题把格子行数当成图标格数（本机实测 22 行里只有 20 格是图标，另两格一条覆盖层、
# 一格 0×0 占位窗）、manageable 翻了屏幕上那句「不做动手」不换、一格都没读到却只印一个「0 格」、
# 归属那一整路（/bin/ps）塌了只少一句原因、核心答回来的不是 JSON 却读成 0 格。
# 夹具的出处：tray-ok 与 tray-none 是真核心印的两份读数（一份正常，一份是把 25 层那一族整个换成
# 另一台机器的形状）；tray-psfail 是真 Audit 拿一个起不来的 ps 跑出来的那份（21 格归属全读不到，
# errors 带着核心原话）；tray-can 是把 tray-ok 那一对字段翻过来（manageable→true、manageNote→空）——
# Windows 那一半还没在真机上验过，这一档演的就是"核心说能动"那一种形状，考的是界面不许替平台编一句谎；
# tray-garbage 演"答回来的不是 JSON"。身份一律换成 /Users/example，判据不吃身份。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  E7H="$(tok alarm || true)"
  if [ -z "${E7H}" ]; then
    bad "灯色期望值没从真源取到（alarm 是空的）：这一节的判据没有出处"
  else
    FIX7H="${UI}/testdata"
    /bin/chmod +x "${FIX7H}/fake-core.sh"
    printf 'protecting' > "${WORK}/fake7h-state"
    for c in "ok:tray-ok.json" "none:tray-none.json" "can:tray-can.json" \
             "psfail:tray-psfail.json" "nojson:tray-garbage.txt"; do
      name="${c%%:*}"; fx="${c#*:}"
      if [ ! -f "${FIX7H}/${fx}" ]; then
        printf 'BAD %s 档的夹具不存在：%s（加了档忘了配考卷）\n' "${name}" "${fx}" \
          > "${WORK}/t_${name}.txt"
        continue
      fi
      # 其余几路一律给"正常"那份夹具，其中 windows 那一路和上一节同一份：
      # 这一节只动菜单栏这一路，别的路塌了会去改整页的树厚与控件，格数就说不清是谁的锅。
      STEWARD_COLOR_SPEC="state-tray=${E7H}" STEWARD_PROBE_OUT="${WORK}/t_${name}.txt" \
      STEWARD_CORE="${FIX7H}/fake-core.sh" FAKE_STATE="${WORK}/fake7h-state" \
      FAKE_STATS="${FIX7H}/stats-ok.json" FAKE_HIST="${FIX7H}/history-ok.json" \
      FAKE_LEDGER="${FIX7H}/ledger-mixed.json" FAKE_CHECK="${FIX7H}/check-ok.json" \
      FAKE_WINDOWS="${FIX7H}/windows-ok.json" FAKE_TRAY="${FIX7H}/${fx}" \
        "${SW}" --window-probe 12 --page H >"${WORK}/t_${name}.log" 2>&1
    done
    J7H="${WORK}/j7h.txt"
    /usr/bin/python3 "${HERE}/pagetr.py" \
      ok "${WORK}/t_ok.txt" "${FIX7H}/tray-ok.json" \
      none "${WORK}/t_none.txt" "${FIX7H}/tray-none.json" \
      can "${WORK}/t_can.txt" "${FIX7H}/tray-can.json" \
      psfail "${WORK}/t_psfail.txt" "${FIX7H}/tray-psfail.json" \
      nojson "${WORK}/t_nojson.txt" - > "${J7H}" 2>&1
    feed "${J7H}"
  fi
fi

note "7i. J 页（安全）那六档形状：换成另一份报告时，这一页摆哪句、铺几行、那颗活读在不在"
# 先钉探针自己的计数形式：这四颗数的是「屏幕上那一行到底摆没摆」，必须逐字相等，不许用前缀版。
# 为什么在这儿常驻一句（而不是只靠下面那六档的红）：2026-09-29 的反证里 M4/M5 把 PageJ 的
# id 改成 sec-err-off / sec-sig-off —— 屏幕上那两行从此不再被任何身份认得，前缀计数却照旧算进去，
# 两轮都 ✕=0 全绿。变异跑是手工的，谁哪天把这两行换回 countIds(prefix:) 也不会响，所以判形式。
for probe7i in 'secErrs=sec-err' 'secSigOn=sec-sig' 'trayErrs=tray-err' 'trayNone=tray-none'; do
  ch7i="${probe7i%%=*}"; id7i="${probe7i#*=}"
  n_exact="$(/usr/bin/grep -c "countIdsExact(root, id: \"${id7i}\")" "${UI}/Sources/Shell.swift")"
  n_pfx="$(/usr/bin/grep -c "countIds(root, prefix: \"${id7i}\")" "${UI}/Sources/Shell.swift")"
  if [ "${n_exact}" = "1" ] && [ "${n_pfx}" = "0" ]; then
    ok "探针的 ${ch7i} 是逐字数 ${id7i}（前缀版对改名是瞎的，数得到不等于认得出）"
  else
    bad "探针的 ${ch7i} 计数形式不对：countIdsExact 命中 ${n_exact} 次、前缀版命中 ${n_pfx} 次（要 1 与 0）"
  fi
done
# 签名那一格「出处」那句必须带着今天实测的形状。
# 为什么钉这一句：屏幕上那句是从核心来的（PageJ 只照抄），而它曾经写的是
# 「批量会给第一家不干净的整批断掉而仍退 0」—— 2026-09-29 拿 spctl 重测：断批的是第一家
# 印不出「路径: accepted/rejected」那句形状的包（实测 12 家只出 9 家，停在 Blender 那句
# "a sealed resource is missing or invalid"），而只报 rejected 的那几家并不但不断批；
# 退码实测 0/1/3 三档，"办砸了还退 0"在这条命令上从没成立过。那是对客户的一句假话，
# 改对了就得钉住，不然哪天有人照着旧注释把那句顺回来，屏幕上又是一句没测过的话。
n_false="$(/usr/bin/grep -c -e '整批断掉而仍退 0' "${ROOT}/internal/security/signature.go" || true)"
n_true="$(/usr/bin/grep -c -e '12 家只出 9 家' "${ROOT}/internal/security/signature.go" || true)"
if [ "${n_false}" = "0" ] && [ "${n_true}" -ge 1 ]; then
  ok "签名那格的出处句带的是实测形状（旧那句「批量…而仍退 0」已被实测否掉，一处都不许留）"
else
  bad "签名那格的出处句不对：旧那句还剩 ${n_false} 处、实测那句「12 家只出 9 家」有 ${n_true} 处（要 0 与 ≥1）"
fi
# 理由和 §7h 同一类，但这一页多一条只有这儿钉得到的硬规矩：进这一页一次都不许去现问苹果。
# 为什么要单独钉：`sfltool dumpbtm` 停在一次系统授权上（本机实测：没人点那层密码框就五分钟 0 字节，
# 掐掉客户端还不把弹窗带走）。屏幕上摞一层只有人能点的框是这一页最坏的缺陷，而它在渲染树里量不到
# —— 只能拿替身核心的 argv 留底判（fake-core.sh 的 FAKE_LOG），所以每一档都另开一份留底文件。
# 六档各自钉屏幕上的一句不同的话：cached 读到的是缓存（哪天读的必须说清）/ nocache 这台机器还没活读
# / cut 活读被 120 秒掐掉（那层弹窗还在，要人自己关）/ partial 有报告但少一路（原因得逐行上屏，
# 签名那两个数也是）/ empty 一条都没有（不许读成"这台机器一切安全"）/ nojson 答回来的不是 JSON。
# 考卷出处与"哪几份是手写、哪几份派生"记在 tools/verify/pagesj.py 的抬头；期望值全部由夹具自己算。
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  W7I="$(tok warn || true)"
  E7I="$(tok alarm || true)"
  if [ -z "${W7I}" ] || [ -z "${E7I}" ]; then
    bad "灯色期望值没从真源取到（warn=${W7I:-空} alarm=${E7I:-空}）：这一节的判据没有出处"
  else
    FIX7I="${UI}/testdata"
    /bin/chmod +x "${FIX7I}/fake-core.sh"
    printf 'protecting' > "${WORK}/fake7i-state"
    for c in "cached:security-cached.json:warn" "nocache:security-nocache.json:alarm" \
             "cut:security-cut.json:alarm" "partial:security-partial.json:alarm" \
             "empty:security-empty.json:alarm" "nojson:security-garbage.txt:none"; do
      name="${c%%:*}"; rest="${c#*:}"; fx="${rest%%:*}"; lamp="${rest#*:}"
      if [ ! -f "${FIX7I}/${fx}" ]; then
        printf 'BAD %s 档的夹具不存在：%s（加了档忘了配考卷）\n' "${name}" "${fx}" \
          > "${WORK}/u_${name}.txt"
        continue
      fi
      # 灯色按档给：那三档读不到要 alarm、缓存档只有要紧是 warn、塌了那档不该点
      # （spec 给什么都不影响最后一档，判据那边管"没传就不许判"）。
      case "${lamp}" in
        warn) speccol="${W7I}" ;;
        *)    speccol="${E7I}" ;;
      esac
      # 其余几路一律给"正常"那份：这一节只动 security 那一路，别的路塌了会去改整页的树与控件，
      # 行数、那颗按钮在不在就说不清是谁的锅。
      : > "${WORK}/u_${name}.argv"
      STEWARD_COLOR_SPEC="state-security=${speccol}" STEWARD_PROBE_OUT="${WORK}/u_${name}.txt" \
      STEWARD_CORE="${FIX7I}/fake-core.sh" FAKE_STATE="${WORK}/fake7i-state" \
      FAKE_LOG="${WORK}/u_${name}.argv" \
      FAKE_STATS="${FIX7I}/stats-ok.json" FAKE_HIST="${FIX7I}/history-ok.json" \
      FAKE_LEDGER="${FIX7I}/ledger-mixed.json" FAKE_CHECK="${FIX7I}/check-ok.json" \
      FAKE_WINDOWS="${FIX7I}/windows-ok.json" FAKE_TRAY="${FIX7I}/tray-ok.json" \
      FAKE_DISK="${FIX7I}/disk-clean.json" FAKE_APPS="${FIX7I}/apps-reuse.json" \
      FAKE_SECURITY="${FIX7I}/${fx}" \
        "${SW}" --window-probe 12 --page J >"${WORK}/u_${name}.log" 2>&1
    done
    # 那条硬规矩：进这一页只许叫 `security --json`，一次都不许叫 `--refresh`。
    # 单独报一行是因为它不在 pagesj.py 的通道里（脚本读的是渲染树，argv 是另一件事）。
    for name in cached nocache cut partial empty nojson; do
      if [ ! -f "${WORK}/u_${name}.argv" ]; then
        bad "${name} 档没有 argv 留底：判不了「进这一页有没有去现问苹果」"
      elif /usr/bin/grep -q -- '--refresh' "${WORK}/u_${name}.argv"; then
        bad "${name} 档进这一页就去现问苹果了（argv 里有 --refresh）：屏幕上会摞一层只有人能点的密码框"
      elif ! /usr/bin/grep -qx 'security --json' "${WORK}/u_${name}.argv"; then
        bad "${name} 档那一页没叫 security --json（argv 留底前四行：$(/usr/bin/head -4 "${WORK}/u_${name}.argv" | /usr/bin/tr '\n' ' ')）"
      else
        ok "${name} 档进页叫的是 security --json，一次都没去现问苹果"
      fi
    done
    J7I="${WORK}/j7i.txt"
    /usr/bin/python3 "${HERE}/pagesj.py" \
      cached "${WORK}/u_cached.txt" "${FIX7I}/security-cached.json" \
      nocache "${WORK}/u_nocache.txt" "${FIX7I}/security-nocache.json" \
      cut "${WORK}/u_cut.txt" "${FIX7I}/security-cut.json" \
      partial "${WORK}/u_partial.txt" "${FIX7I}/security-partial.json" \
      empty "${WORK}/u_empty.txt" "${FIX7I}/security-empty.json" \
      nojson "${WORK}/u_nojson.txt" - > "${J7I}" 2>&1
    feed "${J7I}"
  fi
fi

note "8. 悬浮球：三档读数（读不到那一档不许冒充 0）"
FIX="${UI}/testdata"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 期望值是手算的：CPU 24.5% → 88.2 度、内存 32/64 GiB → 半圈、
  # 网速 1.25/4.3 MB/s 按 20 MB/s 满档 → 22.5 与 77.4 度。
  # 手算写在这儿是为了让「界面自己算的数」和「我们认的数」是两回事。
  ball_case() {  # $1=fixture $2=期望那一行
    "${SW}" --ball-probe "$1" > "${WORK}/ball.out" 2>&1 || true
    if /usr/bin/grep -qxF "$2" "${WORK}/ball.out"; then
      ok "$(/usr/bin/basename "$1") → $2"
    else
      bad "$(/usr/bin/basename "$1") 没印出「$2」"
      /usr/bin/head -8 "${WORK}/ball.out" | /usr/bin/sed 's/^/    /'
    fi
  }
  ball_case "${FIX}/stats-ok.json"      "cpu_arc=88.2/360.0"
  ball_case "${FIX}/stats-ok.json"      "mem_arc=180.0/360.0"
  ball_case "${FIX}/stats-ok.json"      "down_arc=22.5/360.0"
  ball_case "${FIX}/stats-ok.json"      "up_arc=77.4/360.0"
  # 球心只印数（"24.5%"），"CPU" 三个字在那么小一颗球上排不下：哪一环是 CPU 由环的颜色与
  # 展开卡上的标签说。这条期望跟着改成 24.5% —— 数字本身仍然是夹具算出来的那个。
  ball_case "${FIX}/stats-ok.json"      "center=24.5%"
  ball_case "${FIX}/stats-net-err.json" "down_arc=hidden"
  ball_case "${FIX}/stats-net-err.json" "net_arrow_hidden=1"
  ball_case "${FIX}/stats-net-err.json" "cpu_arc=88.2/360.0"
  # CPU 那一路单独塌（核心答了，cpu 带着 error 回来）：外圈不许画一圈 0.0 冒充量到了，
  # 球心退到内存时**必须标出来那个数不是外圈那一环**。
  # 上面几档抓不住这一支：mem-err/net-err 都还留着 CPU，"-" 那一档核心整条没答、走的是另一条守卫。
  ball_case "${FIX}/stats-cpu-err.json" "cpu_arc=hidden"
  ball_case "${FIX}/stats-cpu-err.json" "center=内存 50%"
  ball_case "${FIX}/stats-mem-err.json" "mem_arc=hidden"
  # 这一份演的是"核心给了零却没写 error"：分母是 0 时半圈都不许画。
  # 上一行抓不住这种（那块本来就带 error），去掉 total>0 那道守卫只有这条会红。
  ball_case "${FIX}/stats-mem-zero.json" "mem_arc=hidden"
  ball_case "${FIX}/stats-mem-zero.json" "center=24.5%"
  ball_case "-"                         "cpu_arc=hidden"
  ball_case "-"                         "center=读不到"
  ball_case "-"                         "why=还没取到实采"
fi

note "9. 悬浮球壳：真开一颗球，量窗口属性与渲染像素（不吃桌面截图）"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 期望值仍然只从 tokens.ts 出。第 6 节那份 SPEC 里没有 ball_* 这四支，
  # 单独取一份：拿界面自己的 Brand.swift 当期望值＝让被验的东西自己出题。
  BSPEC="$(/usr/bin/python3 - "${TOKENS}" <<'PY'
import re, sys
src = open(sys.argv[1], encoding="utf-8").read()
def g(k):
    m = re.search(r"\b" + k + r":\s*'#([0-9A-Fa-f]{6})'", src)
    if not m:
        print("真源里找不到 token " + k, file=sys.stderr)
        sys.exit(1)
    return m.group(1).upper()
print("ball_disc=%s,ball_cpu=%s,ball_base=%s,ball_mem=%s"
      % (g("shaft"), g("xi"), g("line"), g("paper")))
PY
)"
  if [ -z "${BSPEC}" ]; then
    bad "球的规格没从 tokens.ts 取出来（采色判据全部作废）"
  else
    ok "球的四支采色规格取自真源：${BSPEC}"
    # 连跑两遍：第二遍专供量本机渲染抖动，容差 = 抖动 + 2（不许拍脑袋给）。
    for i in 1 2; do
      STEWARD_COLOR_SPEC="${BSPEC}" "${SW}" --ball-shell "${FIX}/stats-ok.json" \
        --secs 3 --drag >"${WORK}/ball${i}.txt" 2>&1
    done
    if [ ! -s "${WORK}/ball1.txt" ]; then
      bad "球壳探针第一遍没出读数（空文件）：后面每一条都是空的"
    fi
    /usr/bin/python3 "${HERE}/s1c_ball.py" \
      "${WORK}/ball1.txt" "${WORK}/ball2.txt" "${BSPEC}" nohide=由第10节判 \
      >"${WORK}/j9.txt" 2>&1
    feed "${WORK}/j9.txt"
  fi
fi

note "10. 让路：合盖或有人全屏时球要藏起来，撤了理由还得回来"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 正例必须是自己造出来的：只跑日常桌面那一趟读到 none，
  # 「确实没人全屏」和「检测永远不亮」两种情况在读数上一模一样。
  FSFIX="${WORK}/steward-fs-win"
  if [ -z "${SDK}" ]; then
    bad "没有 SDK，编不了整屏替身：正例那一趟判不了"
  elif ! /usr/bin/xcrun swiftc -target arm64-apple-macos13.0 -sdk "${SDK}" \
        "${UI}/testdata/fullscreen-window.swift" -o "${FSFIX}" >"${WORK}/fswin-build.log" 2>&1; then
    bad "整屏替身编不出来"
    /usr/bin/head -10 "${WORK}/fswin-build.log" | /usr/bin/sed 's/^/    /'
  else
    ok "整屏替身编出来了（另一个进程的 layer-0 整屏窗口）"
    # $1=档（lid/fullscreen/auto） $2=读数落哪 $3=要不要旁边摆替身
    FS_ALIVE=0
    hide_pass() {
      local pid=""
      if [ "$3" = "with-fs" ]; then
        # 替身自己掐秒退出、不靠我们杀：SIGTERM 会把它的 stdout 缓冲整个丢掉，
        # 那样连"它到底起没起"都留不下证据。探针这段时间只当旁边有人全屏。
        "${FSFIX}" 12 >"${WORK}/fswin.log" 2>&1 &
        pid="$!"
        /bin/sleep 2
        if kill -0 "${pid}" 2>/dev/null; then FS_ALIVE=1; fi
      fi
      "${SW}" --ball-shell "${FIX}/stats-ok.json" --secs 3 --hide "$1" >"$2" 2>&1
      if [ -n "${pid}" ]; then wait "${pid}" 2>/dev/null || true; fi
    }
    hide_pass lid           "${WORK}/h-lid.txt"        no-fs
    hide_pass fullscreen    "${WORK}/h-fs.txt"         no-fs
    hide_pass auto          "${WORK}/h-auto-none.txt"  no-fs
    hide_pass auto          "${WORK}/h-auto-fs.txt"    with-fs
    # 替身真在不在，单独报一行：正例读成 none 时分得清是检测坏了还是替身根本没起来。
    if [ "${FS_ALIVE}" = "1" ]; then
      ok "整屏替身当时活着（$(/usr/bin/head -1 "${WORK}/fswin.log" 2>/dev/null)）"
    else
      bad "整屏替身没起来：正例那一趟判不了，下面读到 none 不算检测通过"
    fi
    /usr/bin/python3 "${HERE}/s1c_ball.py" --hide-only \
      "lid=${WORK}/h-lid.txt" "fullscreen=${WORK}/h-fs.txt" \
      "auto-none=${WORK}/h-auto-none.txt" "auto-fs=${WORK}/h-auto-fs.txt" \
      >"${WORK}/j10.txt" 2>&1
    feed "${WORK}/j10.txt"
  fi
fi

note "11. 球的产品路径：默认关 → 开得出 → 卡上那三行吃实采 → 关掉收流（全程替身核心，不碰真机器设置）"
if [ ! -x "${SW}" ]; then
  bad "第 6 节界面没编出来，这一节判不了"
else
  # 为什么另拷一个二进制来跑：非 .app 的裸二进制，本机那档开关（UserDefaults）是**按可执行文件名**开域的
  # （实测这台上同时有 steward-ui.plist 与 steward-ball.plist，各是一份）。判"默认关"要一个
  # 从来没人开过的域：拿老板日常那一份跑，读到的是"他上一回开着"，不是产品默认。
  # 这一节只碰 steward-balllive 这一个域，开跑前删一次、跑完再删一次；
  # steward-ui / steward 那两份一个字都不动。
  BL="${WORK}/steward-balllive"
  /bin/cp "${SW}" "${BL}"
  /usr/bin/defaults delete steward-balllive >/dev/null 2>&1 || true
  /bin/chmod +x "${FIX}/fake-core.sh"
  printf 'off' > "${WORK}/ball-fake-state"
  ball_run() {  # $1=摆位档（空＝清掉记录、按默认位开）$2=流夹具（空＝不给）$3=探针落哪，后面是给界面的参数
    local park="$1" stream="$2" probe="$3"; shift 3
    STEWARD_CORE="${FIX}/fake-core.sh" FAKE_STATE="${WORK}/ball-fake-state" \
    STEWARD_BALL_PARK="${park}" \
    FAKE_STATS="${FIX}/stats-ok.json" FAKE_STATS_STREAM="${stream}" \
    STEWARD_SHOT_OUT="${WORK}/ball-card.png" STEWARD_PROBE_OUT="${probe}" \
    STEWARD_COLOR_SPEC="ballCard=$(tok surface)" \
      "${BL}" "$@" >>"${WORK}/ball-ui.log" 2>&1 || true
  }
  # 第一档：谁都不点，进程起来那一下球在不在（"默认关"这句只能让**没人动手**的那一趟判）。
  ball_run "" "" "${WORK}/b-boot.txt" --ball-boot 4
  # 中间三档同一条产品路径，换的是流里那份点的形状：三名榜 / 一岁以内的榜 / 榜整条塌。
  # 三档各钉卡上一句不同的话，只跑第一档的话，"沿用要自报年龄""没数不许印年龄"两条都没被问过。
  ball_run "" "${FIX}/stats-stream-ranks.jsonl"   "${WORK}/b-ranks.txt"  --ball-live 14
  ball_run "" "${FIX}/stats-stream-young.jsonl"   "${WORK}/b-young.txt"  --ball-live 14
  ball_run "" "${FIX}/stats-stream-noranks.jsonl" "${WORK}/b-norank.txt" --ball-live 14
  # 最后一档换的是**摆位**：恢复记录里存一个比屏底还低的位置，看产品自己把它钳回哪儿。
  # 球停在 Dock 压住的那条带子里时，展开卡摊不开——面板被按回可视区、球跟着跳，
  # "点开不许动球"当场失效，而默认那个位置永远测不到这一条。
  # 原来这里还有一档摆到屏顶之上，2026-09-29 的反证里撤掉了：把 clamp 的上界改回 screen.frame
  # 跑那一档，六档 0 条 ✕ —— 系统自己把面板按回可视区（实测请求 1065 落在 1025），
  # 我们的上界改坏了也量不出来。屏底那一档才有牙（反证 M2b 抓到的就是它）。
  ball_run bottom "${FIX}/stats-stream-ranks.jsonl" "${WORK}/b-bottom.txt" --ball-live 14
  /usr/bin/python3 "${HERE}/balllive.py" \
    "boot=${WORK}/b-boot.txt" "ranks=${WORK}/b-ranks.txt" \
    "young=${WORK}/b-young.txt" "noranks=${WORK}/b-norank.txt" \
    "bottom=${WORK}/b-bottom.txt" \
    "fixture=${FIX}/stats-stream-ranks.jsonl" \
    >"${WORK}/j11.txt" 2>&1
  feed "${WORK}/j11.txt"
  # 开关那档的落盘自己也得是个读数：跑完留下的应该是"关着"的（域是本节自己造的，跑完删掉）。
  # 走 defaults 而不是 plutil 读那个 .plist：写盘是 cfprefsd 异步做的，上一版拿 plutil 查文件，
  # 进程刚退出那一下文件常常还没落（实测读到"域里没有这一档"）—— 那是没测到，不是测出关着。
  case "$(/usr/bin/defaults read steward-balllive ball.enabled 2>&1)" in
    0) ok "跑完之后落盘那一档是关着的（defaults read → 0）" ;;
    *) skip "读不到 steward-balllive 那档的落盘值：这一条不作判据，只记现场（屏上那档由 ball_off_* 四条判）" ;;
  esac
  /usr/bin/defaults delete steward-balllive >/dev/null 2>&1 || true

  # 榜降一档这件事，在**真核心**上量这台机器自己的数（上面那几档吃的是替身核心的夹具）。
  # 判的是两问：一秒一个点里既出现"沿用上一份"（年龄 >0）也出现"重取"（年龄 =0），
  # 而 --procs-every 0 那趟每个点都该是刚取的。只判"跑得快不快"判不到节流本身。
  if [ ! -x "${BIN}" ]; then
    bad "第 2 节核心没编出来，节流这一判不了"
  else
    ( "${BIN}" stats --watch --every 1 --procs-every 3 >"${WORK}/cadence.txt" 2>&1 &
      echo "$!" > "${WORK}/cadence.pid"
      /bin/sleep 8
      /bin/kill "$(/bin/cat "${WORK}/cadence.pid")" 2>/dev/null || true )
    ( "${BIN}" stats --watch --every 1 --procs-every 0 >"${WORK}/cadence0.txt" 2>&1 &
      echo "$!" > "${WORK}/cadence0.pid"
      /bin/sleep 5
      /bin/kill "$(/bin/cat "${WORK}/cadence0.pid")" 2>/dev/null || true )
    /usr/bin/python3 - "${WORK}/cadence.txt" "${WORK}/cadence0.txt" <<'PY' >"${WORK}/j11b.txt" 2>&1
import json, sys
def points(path):
    ps = []
    for line in open(path, encoding="utf-8"):
        line = line.strip()
        if not line:
            continue
        try:
            o = json.loads(line)
        except ValueError:
            continue
        if isinstance(o, dict) and "procsAgeSec" in o:
            ps.append(o)
    return ps
a, b = points(sys.argv[1]), points(sys.argv[2])
def report(ps, every):
    ages = [p["procsAgeSec"] for p in ps]
    empty = [p for p in ps if not p.get("procs")]
    print("INFO procs-every=%s：%d 个点，年龄 %s，空榜 %d 个"
          % (every, len(ps), ages, len(empty)))
    if len(ps) < 3:
        print("BAD procs-every=%s 只出 %d 个点，这一趟判不了节奏（流没起来？看 %s）"
              % (every, len(ps), "cadence" if every != "0" else "cadence0"))
        return False
    good = True
    if empty:
        print("BAD procs-every=%s 有 %d 个点榜是空的：这台机器上 ps 一直在跑，空榜＝榜那一档没接上"
              % (every, len(empty)))
        good = False
    reused = [x for x in ages if x > 0]
    fresh = [x for x in ages if x == 0]
    if every == "0":
        if len(fresh) != len(ages):
            print("BAD procs-every=0 里有 %d 个点年龄不是 0：说了每点都取就不许沿用" % len(reused))
            good = False
        else:
            print("OK procs-every=0：%d 个点全是刚取的" % len(ages))
        return good
    if not reused:
        print("BAD procs-every=%s 里没有一个是沿用的（年龄全 0）＝每点都去跑 ps，那一档没生效" % every)
        good = False
    if not fresh:
        print("BAD procs-every=%s 里没有一次重取（年龄全无 0）＝榜从此不更新" % every)
        good = False
    if reused and fresh:
        print("OK procs-every=%s：%d 次沿用、%d 次重取（榜比球面慢一档，且还在更新）"
              % (every, len(reused), len(fresh)))
    over = [x for x in ages if x > float(every) + 2]
    if over:
        print("BAD 年龄跑到 %s 秒：比 --procs-every=%s 还大出一截，沿用出去的那份没人再取" % (over, every))
        good = False
    return good
ok = report(a, "3") and report(b, "0")
sys.exit(0 if ok else 1)
PY
    feed "${WORK}/j11b.txt"
  fi
  # 起了就得当场验"收了"：2026-09-29 漏放过一次（那一趟在被中断的跑里活了 1 小时 8 分钟，
  # PPID=1，临时目录早没了 —— 现场看不见，只有按命令串数进程才看得见）。
  # 这句断言不写"trap 会收"：trap 挂没挂上、收没收回，都只由这一趟的进程数说话。
  /bin/sleep 1
  LEFT="$(/usr/bin/pgrep -f "${BIN} stats --watch" 2>/dev/null | /usr/bin/wc -l | /usr/bin/tr -d ' ')"
  if [ "${LEFT}" = "0" ]; then
    ok "这一跑起的两趟实采流都收干净了（pgrep 按 ${BIN} 那条命令串数 → 0）"
  else
    bad "这一跑还留着 ${LEFT} 趟实采流没收：起了进程的那一段自己得把它们带走"
  fi
fi

note "12. 界面这一半不许自己起进程：要动这台机器只能把意图交给核心"
# 界面上每一个能动手的控件，最终都得落到 `steward <意图>` 那一趟：核心的三重守卫、
# action 台账和凭据脱敏全长在那条路上。界面自己起进程 = 这三样一起绕过去。
# 允许起进程的只有两处，且两处的可执行文件都来自同一个解析：Core.swift 里那次一次性调用、
# StatStream.swift 里那条流。第三处不论起的是谁，都是绕过核心。
GATE12="$(/usr/bin/python3 - "${UI}/Sources" <<'PY'
import os, re, sys
root = sys.argv[1]
hits = []
for name in sorted(os.listdir(root)):
    if not name.endswith(".swift"):
        continue
    src = open(os.path.join(root, name), encoding="utf-8").read()
    if re.search(r"\.executableURL\s*=|\.launchPath\s*=", src):
        hits.append(name + ("（没走核心解析）" if "binary()" not in src else ""))
print(",".join(hits))
PY
)"
if [ "${GATE12}" = "Core.swift,StatStream.swift" ]; then
  ok "界面源码里给子进程指定可执行文件的只有那两处：${GATE12}"
else
  bad "界面这一半自己起了第三个进程：这些文件在源码里指定了可执行文件 → ${GATE12}"
fi

note "13. 双击 .app 必须有回声：启动即开窗，收窗之后再双击还得把窗叫回来"
# 为什么单开一节。这扇 app 是 LSUIElement（没有 Dock 图标），而菜单栏那一格在菜单栏排满的
# 机器上会被系统整个挪走 —— 2026-09-29 本机实测：格子被摆到应用菜单底下（x=272），
# 按那个坐标去截屏，屏上只有「显示 窗口 帮助」那几个菜单字，图标根本没画出来。
# 两个入口一起没有时，用户看到的就是「我点了，没反应」（老板原话：这个 app 打不开）。
# 所以入口这一半不许依赖几何：启动必须自己开一扇窗，收窗之后再双击还得能回来。
APPPATH="${ROOT}/输出/Steward.app"
if [ ! -d "${APPPATH}" ]; then
  echo "  — 没前提：${APPPATH} 不在（先跑 tools/build/macos-app.sh），这一节不判（不计红，也不计过）"
elif [ "${SCREEN}" != 1 ]; then
  echo "  — 没前提：屏上闸关着，这一节要在桌面真开窗（启动即开窗、收窗后重开），没跑 ≠ 过了"
else
  P13="${WORK}/bar-probe.txt"
  /bin/rm -f "${P13}"
  STEWARD_PROBE_OUT="${P13}" "${APPPATH}/Contents/MacOS/steward-ui" --bar-probe 4 >/dev/null 2>&1
  if [ ! -s "${P13}" ]; then
    bad "包里的壳跑 --bar-probe 一个字都没落：这一轮根本没跑，不是通过"
  elif /usr/bin/grep -q "^bar_window=visible$" "${P13}"; then
    ok "启动那一下主窗口就开出来了（格子几何只作读数：$(/usr/bin/grep '^bar_frame=' "${P13}")，slot=$(/usr/bin/grep '^bar_slot=' "${P13}" | /usr/bin/cut -d= -f2)）"
  else
    bad "启动没开窗：LSUIElement 无 Dock 图标，屏上零反馈就是那句「打不开」 → $(/usr/bin/tr '\n' ' ' < "${P13}")"
  fi

  # 重开那一条走真事件：脚本从外面发 LaunchServices 的 reopen（正是双击一个已经在跑的
  # .app 时系统发的那一发），中间我们一行代码都不替系统做 —— 自己调处理器判的是代码能跑通，
  # 不是"双击有反应"。
  /usr/bin/pkill -f "Steward.app/Contents/MacOS/steward-ui" >/dev/null 2>&1 || true
  /bin/sleep 1
  R13="${WORK}/reopen.txt"
  /usr/bin/open --env "STEWARD_PROBE_OUT=${R13}" --env "STEWARD_ALLOW_SCREEN=${SCREEN}" "${APPPATH}" --args --reopen-probe 9 >/dev/null 2>&1
  /bin/sleep 3
  /usr/bin/osascript -e 'tell application id "com.yuhox.steward" to reopen' >/dev/null 2>&1
  /bin/sleep 7
  if [ ! -s "${R13}" ]; then
    bad "重开那一跑没落读数（探针文件不在）：多半是上一台实例没退干净、--args 被 open 吞了，不是通过"
  elif ! /usr/bin/grep -q "^reopen_before=hidden$" "${R13}"; then
    echo "  — 没前提：窗口没收到（$(/usr/bin/tr '\n' ' ' < "${R13}")），「重开」这一条没判，不计红也不计过"
  elif /usr/bin/grep -q "^reopen_after=visible$" "${R13}"; then
    ok "收窗之后从外面发一次重开，窗口自己回来了（before=hidden after=visible）"
  else
    bad "重开发不出去：窗口收了就叫不回来 → $(/usr/bin/tr '\n' ' ' < "${R13}")（两种原因要分清：applicationShouldHandleReopen 没接，或这台机器拒了 AppleScript 自动化）"
  fi
fi

printf '\n本脚本覆盖 S1-c 四批：实采面（0～4）、品牌与主窗口（5～7）、悬浮球壳与让路（8～10）、球的产品路径（11）、界面不许自己起进程（12）、双击必须有回声（13）。\n'
printf '退出码 %s\n' "${FAIL}"
exit "${FAIL}"
