#!/bin/bash
# 双击启动「昱弘设备管家」（macOS）。
#
# 为什么根目录要放这一份：这扇 app 是 LSUIElement（没有 Dock 图标），而菜单栏那一格
# 在菜单栏排满的机器上会被系统整个挪走（2026-09-29 本机实测：格子被摆到应用菜单底下，
# 按坐标去截那一格，屏上只有菜单字）。两个入口同时失效时，双击 .app 的人看到的就是
# 「屏上什么都没多出来」—— 那句「这个 app 打不开」。这一份至少给一条不用记路径、
# 双击就有回声的入口，并且把"到底起没起来"当场读出来，不许印一句假安心。
#
# 路径一律从 $0 推（不写死绝对路径：这份文件跟着仓库走，换台机器还成立）。
set -u

DIR="$(cd "$(dirname "$0")" && pwd)"
APP="${DIR}/输出/Steward.app"
BUILD="${DIR}/tools/build/macos-app.sh"
CORE="${APP}/Contents/Resources/bin/steward"

if [ ! -d "${APP}" ]; then
  echo "还没出包（${APP} 不在），先跑一次出包脚本。"
  if [ ! -f "${BUILD}" ]; then
    echo "BAD 出包脚本也不在：${BUILD}"
    exit 1
  fi
  bash "${BUILD}" || { echo "BAD 出包没通过，先看上面报错。"; exit 1; }
fi

open "${APP}" || { echo "BAD open 没接住，看上面有没有报错"; exit 1; }

# 起没起、窗口开没开，都用软件自己的读数回答（同一份 CGWindowList 来源），
# 不拿「我执行了 open」当「屏上有东西」。
sleep 2
PID="$(/usr/bin/pgrep -f "Steward.app/Contents/MacOS/steward-ui" | /usr/bin/head -1)"
if [ -z "${PID}" ]; then
  echo "BAD 没看到 steward-ui 进程：软件没起来，把上面几行原样发我。"
  exit 1
fi

WIN="$("/usr/bin/python3" - "${CORE}" <<'PY' 2>/dev/null
import json, subprocess, sys
out = subprocess.run([sys.argv[1], "windows", "--json"],
                     capture_output=True, text=True).stdout
try:
    d = json.loads(out)
except Exception:
    print("读不到"); raise SystemExit
n = sum(1 for w in d.get("windows", [])
        if w.get("appWindow") and "昱弘设备管家" in (w.get("owner") or ""))
print(n if n > 0 else "0")
PY
)"
case "${WIN}" in
  ""|"读不到") echo "起来了（pid ${PID}），但窗口那一趟没读到 —— 屏上有没有主窗口，看一眼再说。" ;;
  "0")  echo "起来了（pid ${PID}），可屏上没有自家窗口：再双击一次这一份，或直接双击 Steward.app。" ;;
  *)    echo "起来了（pid ${PID}），主窗口 ${WIN} 扇在屏上。" ;;
esac
echo "平时这扇 app 住在菜单栏右上角那一格；那一格被别的菜单栏应用挤掉时，双击 Steward.app 就能回到主窗口。"
