#!/usr/bin/env bash
# 判据：按钮按下之后，界面只许按"再读一次"的结果说话。
# 替身核心专门留了一档 FAKE=never —— 命令退 0 但值没动，
# 这一档要是还能报"成功"，动作层就是假的。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC="$(cd "${HERE}/.." && pwd)"
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward-ui"
STATE="${WORK}/state"
trap '/bin/rm -rf "${WORK}"' EXIT

FAIL=0
ok()  { printf '  ✓ %s\n' "$1"; }
bad() { printf '  ✗ %s\n' "$1"; FAIL=1; }
has()     { if /usr/bin/grep -q -- "$2" "$1"; then ok "$3"; else bad "$3（缺 $2）"; fi }
nohas()   { if /usr/bin/grep -q -- "$2" "$1"; then bad "$3（不该出现 $2）"; else ok "$3"; fi }
outcome() { /usr/bin/sed -n 's/^outcome=\(.*\)$/\1/p' "$1" | /usr/bin/head -1; }

SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
if ! /usr/bin/xcrun swiftc -O -target arm64-apple-macos13.0 -sdk "${SDK}" "${SRC}"/Sources/*.swift -o "${BIN}" 2>"${WORK}/cc.log"; then
  bad "编译没过："; /usr/bin/sed 's/^/    /' "${WORK}/cc.log"; exit 1
fi
ok "编译过"

# 每次跑动作前把替身核心复位到 off。
reset_off() { echo off > "${STATE}"; rm -f "${STATE}.ka" "${STATE}.agent"; }
# 名字 输出文件 [VAR=值 ...] [传给 --act 的参数...]
# （早先这里把 `--minutes 60` 当成 env 前缀拼在命令前面，等于跑了一个不存在的子命令，
#   判据于是全都报成空 —— 判据自己得先是对的。）
# 20 秒红线：动作层卡住（早先 .still 回主线程把自己堵死过）必须报成判据红，
# 不许让整份脚本静默挂着。
spawn() {
  local out="$1"; shift
  "$@" > "${out}" 2>&1 &
  local pid=$! waited=0
  while /bin/kill -0 "${pid}" 2>/dev/null; do
    waited=$((waited + 1))
    if [ "${waited}" -ge 20 ]; then
      /bin/kill -9 "${pid}" 2>/dev/null
      printf 'outcome=hang\nline=动作 20 秒没回来\n' >> "${out}"
      break
    fi
    /bin/sleep 1
  done
  wait "${pid}" 2>/dev/null || true
}

act() {
  local name="$1" out="$2"; shift 2
  local envs=() args=()
  for a in "$@"; do
    case "$a" in *=*) envs+=("$a") ;; *) args+=("$a") ;; esac
  done
  reset_off
  spawn "${out}" env STEWARD_CORE="${SRC}/testdata/fake-core.sh" FAKE_STATE="${STATE}" \
    ${envs[@]+"${envs[@]}"} "${BIN}" --act "${name}" ${args[@]+"${args[@]}"}
}

printf '\n=== 正常路径：开合盖保护，回读到了才算数 ===\n'
act lid-on "${WORK}/a1.out" --minutes 60
[ "$(outcome "${WORK}/a1.out")" = done ] && ok "回读到 SleepDisabled=1 → 报 done" \
  || bad "报成了 $(outcome "${WORK}/a1.out")"
has "${WORK}/a1.out" '保护中（系统实测 SleepDisabled=1）' "done 的这句话由回读拼出来"

printf '\n=== 命令退 0 但值没动：这一档最要紧 ===\n'
act lid-on "${WORK}/a2.out" FAKE=never --minutes 60
[ "$(outcome "${WORK}/a2.out")" = still ] && ok "值没动 → 只能报 still" \
  || bad "报成了 $(outcome "${WORK}/a2.out") —— 假成功"
nohas "${WORK}/a2.out" '保护中' "没回读到 1 就不许说保护中"
has "${WORK}/a2.out" '还是' "要说清系统实测还是什么"

printf '\n=== 授权没给：不许说成"按下去了" ===\n'
act lid-on "${WORK}/a2b.out" FAKE=deny --minutes 60
[ "$(outcome "${WORK}/a2b.out")" = notGiven ] && ok "核心报授权没给 → 单列一档 notGiven" \
  || bad "报成了 $(outcome "${WORK}/a2b.out")"
has "${WORK}/a2b.out" '授权没给，什么都没改' "要照核心的口径说"
has "${WORK}/a2b.out" '还是' "并给一句系统实测"
nohas "${WORK}/a2b.out" '按下去了' "没授权就没有'按下去了'这回事"
nohas "${WORK}/a2b.out" '已按实测确认' "更不许报成确认成功"

printf '\n=== 关：回读到 0 才说未开启 ===\n'
echo protecting > "${STATE}"
spawn "${WORK}/a3.out" env STEWARD_CORE="${SRC}/testdata/fake-core.sh" FAKE_STATE="${STATE}" "${BIN}" --act lid-off
[ "$(outcome "${WORK}/a3.out")" = done ] && ok "关掉了" || bad "$(outcome "${WORK}/a3.out")"
has "${WORK}/a3.out" '未开启（系统实测 SleepDisabled=0）' "关完的话按实测说"

printf '\n=== 常亮：按的是系统实测断言在不在，不是开关 ===\n'
act keepawake-on "${WORK}/a4.out"
[ "$(outcome "${WORK}/a4.out")" = done ] && ok "断言挂上了 → done" || bad "$(outcome "${WORK}/a4.out")"
act keepawake-on "${WORK}/a5.out" FAKE=never
[ "$(outcome "${WORK}/a5.out")" = still ] && ok "断言没挂上 → still（开关是意图，不是结果）" \
  || bad "$(outcome "${WORK}/a5.out")"

printf '\n=== LaunchAgent：装完回读 print 才算装上 ===\n'
act install-agent "${WORK}/a6.out"
[ "$(outcome "${WORK}/a6.out")" = done ] && ok "回读到了 → done" || bad "$(outcome "${WORK}/a6.out")"
has "${WORK}/a6.out" '已加载' "文案按回读说"

printf '\n'
if [ "${FAIL}" -eq 0 ]; then echo "actions 全绿"; else echo "actions 有没过的项目"; fi
exit "${FAIL}"
