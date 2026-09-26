#!/usr/bin/env bash
# 重抓真机字节进 internal/stats/testdata。
# 改解析器之前先跑它：拿记忆里的输出形状写测试，是这个项目最容易自我说服的地方。
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
OUT="${DIR}/../../internal/stats/testdata"
/bin/mkdir -p "${OUT}"
FAIL=0
grab() { # 名称 命令...
  name="$1"; shift
  if "$@" > "${OUT}/${name}" 2>/dev/null && [ -s "${OUT}/${name}" ]; then
    printf '  ✓ %-20s %s 字节\n' "${name}" "$(/usr/bin/wc -c < "${OUT}/${name}" | /usr/bin/tr -d ' ')"
  else
    printf '  ✗ %s 抓失败或是空的\n' "${name}"; FAIL=1
  fi
}
grab vm_stat.txt      /usr/bin/vm_stat
grab netstat_ibn.txt  /usr/sbin/netstat -ibn
grab netstat_rn.txt   /usr/sbin/netstat -rn
grab ps.txt           /bin/ps -Aceo pid,pcpu,pmem,comm -r
grab swap.txt         /usr/sbin/sysctl -n vm.swapusage
grab hw_memsize.txt   /usr/sbin/sysctl -n hw.memsize
# 页大小是从 vm_stat 自己那行读的：抓回来的这份必须真带着那行，否则测试判的是空气。
if /usr/bin/grep -q 'page size of [0-9]* bytes' "${OUT}/vm_stat.txt"; then
  printf '  ✓ vm_stat 带着页大小那行：%s\n' "$(/usr/bin/grep -o 'page size of [0-9]* bytes' "${OUT}/vm_stat.txt")"
else
  printf '  ✗ vm_stat 里没有页大小那行，这份 fixture 不能用\n'; FAIL=1
fi
if [ "${FAIL}" -eq 0 ]; then
  printf '抓取完成。下一步：cd 仓库根跑 /opt/homebrew/bin/go test ./internal/stats -count=1\n'
fi
exit "${FAIL}"
