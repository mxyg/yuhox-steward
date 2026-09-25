#!/usr/bin/env bash
# S1-a 的真机验收。每一步都对应规格里的一条可数口径，跑不出绿就不许说"做到了"。
#
# 这台机器的两条既有事实决定了脚本的写法：
# ① bash 3.2 + 中文 locale 会把全角标点算进变量名，所以一律 ${VAR}，且第 0 段先冒烟；
# ② 一批系统命令办砸了仍然退 0，所以判据一律是"回读到的内容"，不是返回码。
set -euo pipefail
# 二进制放进 mktemp 的目录：它落在 $TMPDIR 下面，正好也是第 4 段要验的"临时目录拒绝安装"那条。
WORK="$(/usr/bin/mktemp -d)"
BIN="${WORK}/steward"
REPO="$(cd "$(dirname "$0")/../.." && pwd)"
PMSET=/usr/bin/pmset
FAIL=0
# 只在仓库里跑 go，避免在别的上下文误编译
cd "${REPO}"
trap '/bin/rm -rf "${WORK}"' EXIT

note() { printf '\n=== %s ===\n' "$1"; }
ok()   { printf '  ✓ %s\n' "$1"; }
bad()  { printf '  ✗ %s\n' "$1"; FAIL=1; }

note "0. 中文 locale 冒烟（本机 bash 3.2 在这个 locale 下会把全角标点算进变量名）"
if LC_ALL=zh_CN.UTF-8 /bin/bash -c 'set -u; X=1; echo "值=${X}，好"' | /usr/bin/grep -q '值=1，好'; then
  ok "LC_ALL=zh_CN.UTF-8 下 \${X}＋全角逗号 的参数展开正常"
else
  bad "locale 冒烟没过，后面跑出的结论都不算"
  exit 1
fi
if LC_ALL=zh_CN.UTF-8 /bin/bash -n "${REPO}/tools/verify/s1a.sh"; then
  ok "本脚本自身在中文 locale 下可解析"
else
  bad "脚本自身解析失败"
  exit 1
fi

note "1. 格式、单元测试与跨平台编译"
if [ -n "$(gofmt -l . 2>/dev/null)" ]; then
  bad "gofmt 没过：$(gofmt -l . | tr '\n' ' ')"
else
  ok "gofmt 干净"
fi
if go test ./... >/tmp/steward-verify.test 2>&1; then
  ok "go test ./... 全绿"
else
  bad "go test 有失败，看 /tmp/steward-verify.test"
  tail -20 /tmp/steward-verify.test
fi
if GOOS=windows go build ./... >/dev/null 2>&1 && GOOS=linux go build ./... >/dev/null 2>&1; then
  ok "win/linux 编译过（cgo 没漏出 darwin 之外）"
else
  bad "跨平台编译被打断：cgo 文件必须带 //go:build darwin"
fi

note "2. §2.1 常亮：断言归属我们的 pid、Release 后 5 秒内消失"
if go test -tags integration ./internal/keepawake/ -run 'TestAssertion' -v >/tmp/steward-verify.ka 2>&1; then
  ok "常亮这条在真机上过了"
else
  bad "常亮这条没过"
  tail -25 /tmp/steward-verify.ka
fi
if go test -tags integration ./internal/launchd/ -run TestRealLaunchctl -v >/dev/null 2>&1; then
  ok "launchctl 回读形状与真机一致（未加载不会读成已加载）"
else
  bad "launchctl 真机形状测试没过"
fi

note "3. 对账口径：CLI 报的必须是系统实测的，不是配置里想要的"
go build -o "${BIN}" ./cmd/steward
JSON_OUT="$("${BIN}" status --json)"
echo "${JSON_OUT}" | /usr/bin/sed 's/^/    /'
# 3a 实测值和 pmset 自己对上
FLAG_CLI="$(printf '%s' "${JSON_OUT}" | /usr/bin/sed -n 's/.*"sleepDisabled": *\([0-9]*\).*/\1/p')"
FLAG_OS="$("${PMSET}" -g | /usr/bin/sed -n 's/^[[:space:]]*SleepDisabled[[:space:]]*\([0-9]*\).*/\1/p')"
FLAG_OS="${FLAG_OS:-0}"
if [ "${FLAG_CLI}" = "${FLAG_OS}" ]; then
  ok "SleepDisabled 口径一致：CLI=${FLAG_CLI} 系统=${FLAG_OS}"
else
  bad "口径不一致：CLI=${FLAG_CLI} 系统=${FLAG_OS}"
fi
# 3b 没有窗口时不许冒出一个 1 年后的到期时间
if printf '%s' "${JSON_OUT}" | /usr/bin/grep -q '0001-01-01'; then
  bad "零值时间漏进了 --json"
else
  ok "--json 里没有假到期时间"
fi
# 3c 值读出来是 0 时，人读文案里不许出现"保护中"
if [ "${FLAG_OS}" = "0" ] && "${BIN}" status | /usr/bin/grep -q '保护中'; then
  bad "实测为 0 却说了保护中"
else
  ok "实测为 0 的文案没越线"
fi

note "4. §2.2 的未提权边界（这一段不该弹任何授权框）"
if "${BIN}" restore-root >/dev/null 2>&1; then
  bad "restore-root 在非 root 下居然成功了"
else
  ok "restore-root 拒绝非提权调用（不弹窗、不动值）"
fi
if "${BIN}" lid on --minutes 0 >/dev/null 2>&1; then
  bad "--minutes 0 被接受了"
else
  ok "--minutes 0 被拒绝"
fi
# 先取输出再判：pipefail 下"预期中的失败"（rc=1）会把整条管道判成失败，grep 就没机会跑了。
INSTALL_OUT="$("${BIN}" install-agent 2>&1 || true)"
if printf '%s' "${INSTALL_OUT}" | /usr/bin/grep -q '临时目录'; then
  ok "本体在临时目录时拒绝安装代理（免得装出一个指空气的 LaunchAgent）"
else
  bad "临时目录里的本体没被拦住：${INSTALL_OUT}"
fi

note "5. 需要人点授权框的那几条（不自动跑，跑之前先说清最坏情况）"
cat <<'EOF'
  这两条会弹系统授权框，而且会真的改变这台机器的休眠行为，所以留给人跑。
  最坏情况：合盖保护开着时你合上盖子，远程会话不会断（这正是产品要的效果），
            但机器会一直不休眠——到点自动归零，最长不会超过守卫上限。
  回到安全态：`steward lid off`（它只写取消标记，由 root 半边去归零），
            或者手动 `sudo /usr/bin/pmset -a disablesleep 0`，然后 `pmset -g` 回读确认是 0。

  手工步骤（产品口径 = 你的远程会话断没断；机器口径 = tools/lidprobe 的电源日志）：
    1) steward lid on --minutes 3        # 点授权框
    2) steward status                    # 应该读 SleepDisabled=1 并说"保护中"
    3) 合上盖子，等 4 分钟（超过 3 分钟的窗口），再打开
    4) pmset -g | grep SleepDisabled     # 必须是 0
    5) 合盖期间远程不该掉线；掉线就是这条能力没做到，别记成"正常现象"
EOF

if [ "${FAIL}" -eq 0 ]; then
  printf '\n全部可自动判定的口径都过了。第 5 段还没跑，别宣称整批验收完成。\n'
else
  printf '\n有口径没过，看上面的 ✗。\n'
fi
exit "${FAIL}"
