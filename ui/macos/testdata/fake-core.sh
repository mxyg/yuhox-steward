#!/usr/bin/env bash
# 替身核心：只用来给界面的动作层做判据，不碰任何真机器设置。
# 状态存在 ${FAKE_STATE} 指的文件里（off / protecting）。
# FAKE=never 这一档是专门造出来撞"命令退 0 但值没动"的：
# 返回码一律不可信，界面只许按回读结果说话。
# FAKE=deny 这一档演的是"授权没给"：核心认得出来，界面不许并入"按下去了"。
set -uo pipefail
STATE="${FAKE_STATE:-/tmp/steward-fake-state}"
[ -f "${STATE}" ] || echo off > "${STATE}"
NOW="$(/bin/date -u +%Y-%m-%dT%H:%M:%SZ)"

# FAKE=never：命令照样退 0，但什么都不改。返回码不可信这条就是靠它测的。
no_change() {
  if [ "${FAKE:-}" = never ]; then
    echo "已提交（值没动，这一档验的就是这个）"; return 0
  fi
  # 授权窗口里点了取消：核心认得出这一类（elevate.ErrCanceled），界面必须单说。
  if [ "${FAKE:-}" = deny ]; then
    echo "授权没给（用户取消或系统拒绝）"; return 0
  fi
  return 1
}

out() {
  local st flag until resets
  st="$(/bin/cat "${STATE}")"
  if [ "${st}" = protecting ]; then
    flag=1; resets=0; until="\"until\": \"${NOW}\","
  else
    flag=0; resets=""; until=""
  fi
  # 常亮与代理的"实测值"也从盘上读：改状态的那条命令必须真的改到东西，
  # 否则回读判据就是在读一个不会动的假人。
  ka=false; [ "$(/bin/cat "${STATE}.ka" 2>/dev/null)" = true ] && ka=true
  ag=false; [ "$(/bin/cat "${STATE}.agent" 2>/dev/null)" = true ] && ag=true
  printf '{\n  "state": "%s",\n  "sleepDisabled": %s,\n%s  "lidClosed": false,\n  "lidRecoveryRolledBack": false,\n  "lidRecoveryPending": false,\n  "keepAwake": %s,\n  "keepAwakeActive": %s,\n  "keepDisplay": false,\n  "assertions": [],\n  "agentLoaded": %s,\n  "maxMinutes": 480\n}\n' \
    "${st}" "${flag}" "${until}" "${ka}" "${ka}" "${ag}"
}

case "${1:-} ${2:-}" in
  "status --json") out ;;
  # 实采三份：内容从盘上指过来。stats 那份后面故意再印一行**人读的话** ——
  # 界面必须从这种"JSON + 补充行"里把对象抠出来，不许整份丢给 JSONDecoder 然后判"读不到"。
  "stats --json")
    [ -f "${FAKE_STATS:-}" ] && /bin/cat "${FAKE_STATS}"
    /usr/bin/printf '已按窗口 %.1fs 采完\n' 1.5 ;;
  "history --json"*) [ -f "${FAKE_HIST:-}" ] && /bin/cat "${FAKE_HIST}" ;;
  "actions --json"*) [ -f "${FAKE_LEDGER:-}" ] && /bin/cat "${FAKE_LEDGER}" ;;
  # F 页那一份体检报告：内容由 ${FAKE_CHECK} 指过来。五档（正常 / 只有一条要紧 / 整条缺判语 /
  # 空表 / 压根不是 JSON）是故意分开给的 —— 界面对这五档印的是五句不同的话，给一份就只考得到其中一句。
  "check --json") [ -f "${FAKE_CHECK:-}" ] && /bin/cat "${FAKE_CHECK}" ;;
  # H 页那一份窗口与显示器报告：内容由 ${FAKE_WINDOWS} 指过来。
  # 六档（都在屏内 / 有被点名的窗 / 没给屏幕录制权限 / 一块屏都没读到 / 空表 / 不是 JSON）
  # 各钉屏幕上的一句不同的话，给一份就只考得到其中一句。
  "windows --json") [ -f "${FAKE_WINDOWS:-}" ] && /bin/cat "${FAKE_WINDOWS}" ;;
  "lid on") no_change || echo protecting > "${STATE}" ;;
  "lid off") echo off > "${STATE}" ;;
  "keepawake on") no_change || echo true > "${STATE}.ka" ;;
  "keepawake off") no_change || echo false > "${STATE}.ka" ;;
  "install-agent"*) no_change || echo true > "${STATE}.agent" ;;
  "uninstall-agent"*) no_change || echo false > "${STATE}.agent" ;;
  *) echo "替身核心不认：$*" >&2; exit 2 ;;
esac
