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
# 每被叫起一次就留一行 argv。为什么要有这一份：有一判问的是"这一页跑起来到底叫了哪几条命令"，
# 而屏幕上的读数看不出来 —— J 页（安全）那条硬规矩「进这一页一次都不许去现问苹果」
# （sfltool dumpbtm 要人在屏幕上点一次系统授权）只能这么钉：读不到这一行，判据就得改成
# 去猜界面上印的那句话，而话是核心写的、不是这一页叫了哪条命令的证据。
if [ -n "${FAKE_LOG:-}" ]; then printf '%s\n' "$*" >> "${FAKE_LOG}"; fi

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
  # 连续流那一路（球与主窗口吃的就是这条）。为什么整条流重播**同一份**点：
  # 探针里动作与读数各隔 0.45 秒拍一拍，卡上那一列吃的是"最后落进模型的那个点"，
  # 流里每行各不相同的话，读到的就是赛跑的结果，同一份判据没法写死期望值。
  # 节奏仍然按秒走（真核心那条也是 --every 1），这样"沿用上一份 + 报年龄"这一档才考得到。
  "stats --watch")
    printf '{"kind":"hello","everyMs":1000}\n'
    if [ -f "${FAKE_STATS_STREAM:-}" ]; then
      i=0
      while [ "${i}" -lt "${FAKE_STATS_STREAM_N:-30}" ]; do
        /bin/cat "${FAKE_STATS_STREAM}"
        i=$((i + 1))
        sleep 1
      done
    fi ;;
  "history --json"*) [ -f "${FAKE_HIST:-}" ] && /bin/cat "${FAKE_HIST}" ;;
  "actions --json"*) [ -f "${FAKE_LEDGER:-}" ] && /bin/cat "${FAKE_LEDGER}" ;;
  # F 页那一份体检报告：内容由 ${FAKE_CHECK} 指过来。五档（正常 / 只有一条要紧 / 整条缺判语 /
  # 空表 / 压根不是 JSON）是故意分开给的 —— 界面对这五档印的是五句不同的话，给一份就只考得到其中一句。
  "check --json") [ -f "${FAKE_CHECK:-}" ] && /bin/cat "${FAKE_CHECK}" ;;
  # H 页那一份窗口与显示器报告：内容由 ${FAKE_WINDOWS} 指过来。
  # 六档（都在屏内 / 有被点名的窗 / 没给屏幕录制权限 / 一块屏都没读到 / 空表 / 不是 JSON）
  # 各钉屏幕上的一句不同的话，给一份就只考得到其中一句。
  "windows --json") [ -f "${FAKE_WINDOWS:-}" ] && /bin/cat "${FAKE_WINDOWS}" ;;
  # 菜单栏那一格（同一页的第二路）：内容由 ${FAKE_TRAY} 指过来。
  # 为什么单独一路给：windows 那一路 good 的时候 tray 这一路可以整条塌（JSON 不是 JSON、
  # 或者清单里一层都不落在 25），界面对这两档印的是两张卡 —— 只给一份 windows 好数据，
  # "菜单栏那路塌了页面上还剩什么"这一判就永远是空的。
  "tray --json") [ -f "${FAKE_TRAY:-}" ] && /bin/cat "${FAKE_TRAY}" ;;
  # 动手那几条在探针里不该被叫到；认下来是免得哪天漏闸时替身退 2，把日志弄脏。
  "tray apply-hidden") printf '{"ok":true,"line":"替身核心：隐藏名单是空的，不用动手"}\n' ;;
  "tray allow-ax") printf '{"ok":false,"line":"替身核心不弹真的授权窗","axTrusted":false}\n' ;;
  "tray hide") printf '{"ok":false,"line":"替身核心不动真的菜单栏图标"}\n' ;;
  "tray show") printf '{"ok":false,"line":"替身核心不动真的菜单栏图标"}\n' ;;
  "tray close") printf '{"ok":false,"line":"替身核心不退出真的应用"}\n' ;;
  # C 页那一份空间与垃圾报告：内容由 ${FAKE_DISK} 指过来。
  # 这一页有两种都算正常的形状（有上一趟的实测 / 这台机器还没扫过），真机器上一次验收只会给
  # 其中一种（取决于这台机扫没扫过），另一种造不出来 —— 而界面对这两档印的是两张完全不同的卡。
  # 只认 `disk --json`（进页读缓存那一路）；`disk scan` 要动整盘、几分钟，探针这一跑不点它。
  "disk --json") [ -f "${FAKE_DISK:-}" ] && /bin/cat "${FAKE_DISK}" ;;
  # D 页那一份装机清单：内容由 ${FAKE_APPS} 指过来。这一页要单独造的是「体积那一列的来路」：
  # 真机器上进两次页就是「有复用」那一档，而「存档塌了」与「一个都没量到」这两档
  # 在验收这台机器上凑不出来（要么得毁掉用户目录里的存档，要么得让 du 全挂）。
  # 界面对这三档印的是三句不同的话，给一份就只考得到其中一句。
  "apps --json") [ -f "${FAKE_APPS:-}" ] && /bin/cat "${FAKE_APPS}" ;;
  # J 页那一趟。两档分开给：
  #   security --json            进页与「重新查一次」那一路（常驻账读落盘那份，不去问苹果）
  #   security --refresh --json  那颗「重新读苹果那本账」按下去那一路（会要一次系统授权）
  # 为什么两档：这一页最容易做错的两件事是「进页就去现问苹果（屏幕上摞密码框）」和
  # 「活读被掐掉之后屏幕上没有出路」，各要一档才考得到。
  "security --json") [ -f "${FAKE_SECURITY:-}" ] && /bin/cat "${FAKE_SECURITY}" ;;
  "security --refresh") [ -f "${FAKE_SECURITY_REFRESH:-}" ] && /bin/cat "${FAKE_SECURITY_REFRESH}" ;;
  "lid on") no_change || echo protecting > "${STATE}" ;;
  "lid off") echo off > "${STATE}" ;;
  "keepawake on") no_change || echo true > "${STATE}.ka" ;;
  "keepawake off") no_change || echo false > "${STATE}.ka" ;;
  "install-agent"*) no_change || echo true > "${STATE}.agent" ;;
  "uninstall-agent"*) no_change || echo false > "${STATE}.agent" ;;
  *) echo "替身核心不认：$*" >&2; exit 2 ;;
esac
