#!/usr/bin/env bash
# 判据：状态→文案的判定只有一处（Sources/Status.swift 的 panelCopy），
# 这里把五份真机/半真机 fixture 喂进 --probe-copy，逐条核对出口的字。
# 最禁止的状态：系统实测 SleepDisabled 不是 1，界面任何一处出现"保护中"。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC_DIR="$(cd "${HERE}/.." && pwd)"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
ok() { printf '  ✓ %s\n' "$1"; }
bad() { printf '  ✗ %s\n' "$1"; FAIL=1; }

expect_has() { # 文件 关键词 说明
  if /usr/bin/grep -q -- "$2" "$1"; then ok "$3"; else bad "$3（缺 $2）"; fi
}
expect_hasnt() {
  if /usr/bin/grep -q -- "$2" "$1"; then bad "$3（不该出现 $2）"; else ok "$3"; fi
}
# 按整行正则判：跨字段的 grep 会误伤（"常亮：未开启"里也有"未开启"四个字），
# 判文案就得指到哪一行。
expect_no_match() {
  if /usr/bin/grep -Eq -- "$2" "$1"; then bad "$3（命中 /$2/）"; else ok "$3"; fi
}

printf '=== 编译 Swift 读数层 ===\n'
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
if ! /usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk "${SDK}" \
    "${SRC_DIR}"/Sources/*.swift -o "${BIN}" 2>"${WORK}/cc.log"; then
  bad "编译没过："
  /usr/bin/sed 's/^/    /' "${WORK}/cc.log"
  exit 1
fi
ok "swiftc 编译过"

for f in off protecting protecting-flag0 needs-action unknown pending ceiling ceiling-tiny ceiling-none awake-intent awake-orphan; do
  if [ ! -f "${SRC_DIR}/testdata/${f}.json" ]; then bad "缺 fixture：${f}.json"; continue; fi
  if ! "${BIN}" --probe-copy "${SRC_DIR}/testdata/${f}.json" > "${WORK}/${f}.out" 2>"${WORK}/${f}.err"; then
    bad "${f}：--probe-copy 没跑成（$(/bin/cat "${WORK}/${f}.err")）"
  fi
done

printf '\n=== off：没开就说没开 ===\n'
O="${WORK}/off.out"
expect_has "${O}" '未开启（系统实测 SleepDisabled=0）' "off 直说未开启"
expect_has "${O}" 'canEnable=true'  "off 时开启按钮可用"
expect_has "${O}" 'canDisable=false' "off 时没有东西可关"
expect_hasnt "${O}" '保护中' "off 不许说保护中"

printf '\n=== protecting：真在保护，且如实报被重置与窗口 ===\n'
P="${WORK}/protecting.out"
expect_has "${P}" '保护中（系统实测 SleepDisabled=1）' "protecting 说保护中并带实测值"
expect_has "${P}" '重置 2 次' "被系统重置过要数给用户看"
expect_has "${P}" '本次窗口到 14:37' "窗口只按实测为 1 的时候说"
expect_has "${P}" 'canDisable=true' "protecting 时可关"
expect_has "${P}" 'canEnable=false' "protecting 时不重复给一颗开启"

printf '\n=== protecting-flag0：核心说要保护而实测为 0 —— 界面只认实测 ===\n'
G="${WORK}/protecting-flag0.out"
expect_has "${G}" '按实测算未生效' "两边不一致时以实测为准"
expect_has "${G}" '重新开启' "并且那颗按钮按得下去"
expect_hasnt "${G}" '保护中' "实测为 0 时不许说保护中"
expect_hasnt "${G}" 'SleepDisabled=1' "更不许把 1 当成实测值写进文案"

printf '\n=== needs-action：开关开着而实测为 0 —— 这一档是全部判据里最要紧的 ===\n'
N="${WORK}/needs-action.out"
expect_has "${N}" '未生效，需要重新开启' "needs-action 说未生效"
expect_has "${N}" '重新开启' "并给一颗当场按得下去的按钮"
expect_hasnt "${N}" '保护中' "needs-action 最禁止说保护中"
expect_hasnt "${N}" '本次窗口到' "未生效时不许拿旧到期时间冒充还在保护"
expect_hasnt "${N}" 'SleepDisabled=1' "未生效时不许出现实测为 1 的字"

printf '\n=== unknown：标志为 1 但不是我们开的 ===\n'
U="${WORK}/unknown.out"
expect_has "${U}" '不是我们开的' "unknown 直说来路不明"
expect_has "${U}" '归零（要授权）' "给一颗归零"
expect_has "${U}" '读不出' "pmset 读不出必须单说，不许并入'一条都没有'"

printf '\n=== pending：上次退出的登记没闭合 ===\n'
D="${WORK}/pending.out"
expect_has "${D}" '没闭合' "启动欠账要说出来"
expect_has "${D}" '立刻归零' "并给一颗当场按得下去的归零"
expect_no_match "${D}" '^lidLine=.*未开启' "欠账状态不许把合盖那行说成未开启"

printf '\n=== 时长档位：按守卫上限筛过，读不到上限就直说 ===\n'
C1="${WORK}/ceiling.out"
expect_has "${C1}" 'lidSlots=60,120' "上限 150 分钟 → 只给到 2 小时那一档"
expect_no_match "${C1}" '^lidSlots=.*240' "超过上限的档位不许出现在按钮上"
C2="${WORK}/ceiling-tiny.out"
expect_has "${C2}" 'lidSlots=20' "上限比最短一档还小 → 按上限给一档，不藏"
expect_hasnt "${C2}" 'lidSlots=60' "这一档不许还是 60"
C3="${WORK}/ceiling-none.out"
expect_has "${C3}" '读不到守卫上限' "读不到上限要说出来"
expect_has "${C3}" 'lidSlots=60' "并且只给最短的一档"
expect_has "${O}" 'lidSlots=60,120,240' "上限宽（8 小时）时三档都在"

printf '\n=== 按钮按实测定态：开关意图不算数 ===\n'
AI="${WORK}/awake-intent.out"
expect_has "${AI}" '开关是开的，但系统实测没有我们的断言' "意图与实测不一致要直说不一致"
expect_has "${AI}" 'awakeAction=开启常亮' "实测没断言 → 按钮给的是重新挂上，不是撤下"
expect_has "${AI}" 'awakeActive=false' "按实测报没挂上"
AO="${WORK}/awake-orphan.out"
expect_has "${AO}" '没撤干净' "开关没开而系统里挂着断言，要说出来"
expect_has "${AO}" 'awakeAction=撤下常亮' "实测有断言 → 按钮给的是撤下"
expect_has "${AO}" 'awakeActive=true' "按实测报挂上了"
expect_has "${AO}" '系统里属于本产品的断言 1 条' "条数按实测读出来的算"
expect_has "${AO}" 'agentAction=装成登录常驻' "常亮那颗的走向不许连带影响常驻那颗"
expect_has "${O}" 'agentAction=装成登录常驻' "没加载 → 给装"
expect_has "${P}" 'agentAction=卸载常驻核心' "已加载 → 给卸"
expect_has "${P}" 'awakeAction=撤下常亮' "实测挂着 → 给撤"

printf '\n=== 小节标题不许在正文里重复一遍（截图上看着像坏了一半） ===\n'
for f in off protecting needs-action awake-orphan; do
  for spec in "lidLine:合盖保护" "awakeLine:常亮：" "assertionsHeader:谁在阻止休眠" "agentLine:常驻核心"; do
    key="${spec%%:*}"; word="${spec#*:}"
    expect_no_match "${WORK}/${f}.out" "^${key}=.*${word}" "${f} 的 ${key} 不许自带「${word}」前缀"
  done
done

printf '\n'
if [ "${FAIL}" -eq 0 ]; then echo "probe_copy 全绿"; else echo "probe_copy 有没过的项目"; fi
exit "${FAIL}"
