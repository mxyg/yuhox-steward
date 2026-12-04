#!/usr/bin/env bash
# 设计壳出包：swiftc 编壳 → 手工拼 .app（照 tools/build/macos-app.sh 的口径，但独立于正壳，
# 不动 s1c 那套判据）。产物在 输出/昱弘设备管家设计壳.app。
# 口径：这是评审用的原生界面壳，内容吃夹具；通过评审后按设计文档 §12 往正壳搬。
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
UI="${ROOT}/ui/shell2"
OUT="${ROOT}/评审"  # 评审产物，不进发版目录（2026-11-27：老板问"设计壳怎么还在"——它不该混在 输出/ 里）
APP="${OUT}/昱弘设备管家设计壳.app"
/bin/mkdir -p "${OUT}"
CONTENTS="${APP}/Contents"
MACOS="${CONTENTS}/MacOS"
SDK="$(/usr/bin/xcrun --sdk macosx --show-sdk-path)"
WORK="$(/usr/bin/mktemp -d)"
trap '/bin/rm -rf "${WORK}"' EXIT

ARCH="$(/usr/bin/uname -m)"
echo "=== 1. 编壳（${ARCH}）==="
/usr/bin/xcrun swiftc -O -target "${ARCH}-apple-macos13.0" -sdk "${SDK}" \
  "${UI}"/Sources/*.swift "${ROOT}/ui/macos/Sources/Brand.swift" \
  -o "${WORK}/shell2" 2>"${WORK}/swift.log" \
  || { echo "编译失败："; /bin/cat "${WORK}/swift.log" | /usr/bin/head -20; exit 1; }
echo "  ✓ 壳编出来了"

echo "=== 2. 拼 bundle ==="
/bin/rm -rf "${APP}"
/bin/mkdir -p "${MACOS}"
/bin/cp "${WORK}/shell2" "${MACOS}/shell2"
/bin/chmod +x "${MACOS}/shell2"

# 核心二进制（可选）：带上它，能力契约（capabilities --json）在评审时就是活的，
# 侧栏档位闸按真实档位显示；不带则侧栏底部摆「契约读不到」，按夹具评审。
# 优先用正壳包里现成的核心（同机同架构），没有就明说不带。
RES_BIN="${CONTENTS}/Resources/bin"
for SRC in "${OUT}/Steward.app/Contents/Resources/bin/steward" \
           "${OUT}/Steward.app/Contents/MacOS/steward"; do
  if [ -x "${SRC}" ]; then
    /bin/mkdir -p "${RES_BIN}"
    /bin/cp "${SRC}" "${RES_BIN}/steward"
    /bin/chmod +x "${RES_BIN}/steward"
    echo "  ✓ 核心已带进包（能力契约生效）：${SRC}"
    break
  fi
done
if [ ! -x "${RES_BIN}/steward" ]; then
  echo "  · 未带核心（能力契约读不到，按夹具评审）；先跑 tools/build/macos-app.sh 再出本包即可带上"
fi

/bin/cat > "${CONTENTS}/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleName</key><string>昱弘设备管家设计壳</string>
    <key>CFBundleDisplayName</key><string>昱弘设备管家设计壳</string>
    <key>CFBundleIdentifier</key><string>com.yuhox.steward.shell2</string>
    <key>CFBundleExecutable</key><string>shell2</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleShortVersionString</key><string>0.1.0</string>
    <key>CFBundleVersion</key><string>20261126</string>
    <key>LSMinimumSystemVersion</key><string>13.0</string>
    <key>NSHighResolutionCapable</key><true/>
    <key>NSHumanReadableCopyright</key><string>© 2026 辽宁昱弘智能科技有限公司</string>
</dict>
</plist>
PLIST
/usr/bin/plutil -lint "${CONTENTS}/Info.plist" >/dev/null && echo "  ✓ Info.plist 合法"

/usr/bin/codesign --force --sign - --identifier com.yuhox.steward.shell2 "${APP}" >/dev/null 2>&1
/usr/bin/codesign --verify "${APP}" >/dev/null 2>&1 && echo "  ✓ ad-hoc 签名过"

echo "=== 3. 产物 ==="
/usr/bin/du -sh "${APP}" | /usr/bin/awk '{printf "  %s  %s\n", $1, $2}'
