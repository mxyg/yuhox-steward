#!/bin/bash
# 双击启动「昱弘管家」（新版 Electron 桌面应用，跨平台）。
#
# 历史：这份脚本原来启动旧版 Swift 应用（输出/Steward.app，菜单栏常驻那扇）。
# 2026-11-26 起新版昱弘管家（desktop/ 工程）接棒，双击这份启动的就是新版；
# 旧版没删，仍可去 输出/Steward.app 手动打开。
#
# 路径一律从 $0 推（不写死绝对路径：这份文件跟着仓库走，换台机器还成立）。
# 起没起来都用进程自己的读数回答，不许印一句假安心。
set -u

DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="${DIR}/desktop"

if [ ! -d "${APP_DIR}" ]; then
  echo "BAD 找不到 ${APP_DIR}，新版管家工程不在，把这几行原样发我。"
  exit 1
fi
if [ ! -x "${APP_DIR}/node_modules/.bin/electron" ]; then
  echo "第一次运行要先装依赖（npm install），现在就装……"
  (cd "${APP_DIR}" && npm install) || { echo "BAD 依赖没装上，看上面报错。"; exit 1; }
fi

echo "正在启动昱弘管家……这个窗口可以关，不影响软件运行。"
cd "${APP_DIR}"
# ELECTRON_RUN_AS_NODE 是某些开发工具会话带来的环境变量，会让 electron 退化成纯 node，必须去掉
env -u ELECTRON_RUN_AS_NODE ./node_modules/.bin/electron . &
EPID=$!

sleep 4
if kill -0 "${EPID}" 2>/dev/null; then
  echo "起来了（pid ${EPID}）：主窗口在屏上，屏幕右侧还有一颗悬浮球——悬停看实时网速/CPU/内存，点球一键加速，右键球可隐藏，设置页里有开关。"
else
  echo "BAD 进程退了：启动失败，把上面几行原样发我。"
  exit 1
fi
