#!/usr/bin/env bash
# 重抓 J 页（安全）那几份报告进 ui/macos/testdata，给 §7i 的考卷当材料。
#
# 为什么要有这个脚本、而不是手抄一份 JSON 当夹具：这一页屏幕上印的每一句都必须
# 是真核心给的措辞。手抄一句「缓存来的」，界面判据考的就是苹果那句话长什么样 ——
# 核心哪天改措辞，判据还在考旧的那句（本项目在"界面里那句后端还没做"上踩过同类的亏）。
#
# 这个脚本能产的（都走真核心、真命令）：
#   security-cached.json   这台机器活读过、缓存还在 → 进页读那一路；签名那一格会真跑 spctl
#   security-nocache.json  这台机器一次都没活读过 → 常驻账与签名两格按读不到处理
#   这两档都在这台机器上现采，采回来的措辞就是核心此刻会说的。
#   但注意：家目录换成了临时目录，浏览器那两路读的是空目录里的偏好（本机真实浏览器在
#   真目录下），所以这两档里浏览器那几格的结论是"这台机器没装/没被改"的形状，
#   不是真机上"装了且被改过"的形状。§7i 判的是"屏幕上那句等于核心那句"，不是判核心该说啥。
#   security-partial.json  由 nocache 那份派生：只补两条「少了一处」和一个预算外用掉的数，
#   items 与 line 照抄 nocache，一个字不改（真机这两趟都没有 errors，而屏幕上
#   「有报告、但少一路」那一屏的 errors 行与那两个数没有别档能逼出来 ——
#   把 summaryCard 里那两段代码删掉，判据不会红；这一档就是补那个洞的）。
#
# 这两份这里产不出来、只能取自真跑过的那一趟（§7i 那段注释里记着出处）：
#   security-cut.json      活读弹了框、没人点、120 秒被核心掐掉的那一份
#   （这一档要人坐在这台机器前，屏幕上真的出现一层密码框并按着不点；脚本造不出来）
#
# 空表那份也不在这儿产：核心答 0 格要么是全路塌了、要么是写坏了 JSON，
# 现采拿不到 —— 手写的，§7i 那条注释里认了这笔账。
#
# 落盘前一律脱身：这台机器的家目录/用户名/主机名换成 example —— 仓库里不许有身份
# （§7c idleak.py 当场问系统要身份再扫全库，带了就红）。
set -uo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${DIR}/../.." && pwd)"
OUT="${ROOT}/ui/macos/testdata"
BTM="${ROOT}/internal/security/testdata/btm-real.txt"
GO="${GO:-$(command -v go || echo /opt/homebrew/bin/go)}"
WORK="$(/usr/bin/mktemp -d)"
trap '/bin/rm -rf "${WORK}"' EXIT
FAIL=0

[ -x "${GO}" ] || { printf '  ✗ 找不到 go（GO=%s）\n' "${GO}"; exit 1; }
[ -f "${BTM}" ] || { printf '  ✗ 没有那份活读回来的原文：%s\n' "${BTM}"; exit 1; }
# 原文必须是真 dumpbtm 的形状：里面带着苹果那三个字段名，少了就是夹具过期。
if ! /usr/bin/grep -q 'Team Identifier' "${BTM}"; then
  printf '  ✗ %s 不像一份 dumpbtm（认不出 Team Identifier 那行），这份材料不能用\n' "${BTM}"; exit 1
fi

BIN="${WORK}/steward"
( cd "${ROOT}" && "${GO}" build -o "${BIN}" ./cmd/steward ) || { printf '  ✗ 核心没编出来\n'; exit 1; }

HOME2="${WORK}/home"
CACHE="${HOME2}/Library/Application Support/com.yuhox.steward/security-btm.json"
/bin/mkdir -p "$(/usr/bin/dirname "${CACHE}")"

# 播种缓存：拿那份真原文 + 一个「三小时前活读过」的取值时间。
# 为什么不写死日期：核心那句「距今 X 小时 Y 分钟」是拿 now 减出来的，写死的日期
# 每过一小时就老一小时，夹具里的措辞会和屏幕上对不上。
/usr/bin/python3 - "${BTM}" "${CACHE}" <<'PY'
import datetime, json, sys
raw = open(sys.argv[1], encoding="utf-8", errors="replace").read()
taken = datetime.datetime.now().astimezone() - datetime.timedelta(hours=3)
body = {"version": 1, "takenAt": taken.isoformat(),
        "source": "/usr/bin/sfltool dumpbtm（要一次系统授权，只在显式重读时跑）",
        "raw": raw, "rawBytes": len(raw.encode())}
open(sys.argv[2], "w", encoding="utf-8").write(json.dumps(body, ensure_ascii=False))
print("  ✓ 缓存已播种：%s 字节原文，取值时间 %s" % (len(raw), taken.strftime("%Y-%m-%d %H:%M")))
PY
/bin/chmod 600 "${CACHE}"

# 脱身 + 落盘。身份这三样当场问系统要，不写死名字（换台机器、换个用户都要能跑）。
# 先落到一份文件再交给 python：`python3 - <<'PY'` 的 stdin 是那段脚本本身，
# 再从 stdin 读核心那份 JSON 会读到空（第一版就栽在这儿：两档都印"核心没答 JSON"）。
grab() {  # $1=输出名
  local name="$1"
  if ! HOME="${HOME2}" "${BIN}" security --json >"${WORK}/${name}.raw" 2>"${WORK}/${name}.err"; then
    printf '  ✗ %s：核心退非 0（%s）\n' "${name}" "$(/usr/bin/head -1 "${WORK}/${name}.err")"
    FAIL=1; return
  fi
  /usr/bin/python3 - "${WORK}/${name}.raw" "${WORK}/${name}.json" <<'PY'
import json, os, socket, sys
text = open(sys.argv[1], encoding="utf-8", errors="replace").read()
host = socket.gethostname().split(".")[0]
user = os.path.basename(os.path.expanduser("~"))
for src, dst in ((os.path.expanduser("~"), "/Users/example"), ("/Users/" + user, "/Users/example"),
                 (host, "example-host")):
    if src:
        text = text.replace(src, dst)
start = text.find("{")
if start < 0:
    sys.stderr.write("核心没答 JSON（前 200 字：%s）\n" % text[:200]); sys.exit(1)
obj = json.loads(text[start:])          # 顺手验一次形状：解不出就别往仓库里落
open(sys.argv[2], "w", encoding="utf-8").write(
    json.dumps(obj, ensure_ascii=False, indent=2) + "\n")
print("  · %s（签名查了 %d 家、预算外用掉 %d 家）" % (
    obj.get("line", "（核心没给总结句）"), obj.get("sigChecked", 0), obj.get("sigSkipped", 0)))
PY
  if [ $? -ne 0 ]; then printf '  ✗ %s 这一档没抓到\n' "${name}"; FAIL=1; return; fi
  if [ -n "${user:-}" ] && /usr/bin/grep -q "${user}" "${WORK}/${name}.json"; then
    printf '  ✗ %s 里还留着这台机器的用户名，不落盘\n' "${name}"; FAIL=1; return
  fi
  /bin/mv "${WORK}/${name}.json" "${OUT}/security-${name}.json"
  printf '  ✓ %-8s %s 字节 → security-%s.json\n' "${name}" \
    "$(/usr/bin/wc -c < "${OUT}/security-${name}.json" | /usr/bin/tr -d ' ')" "${name}"
}

user="$(/usr/bin/id -un)"
grab cached
/bin/rm -f "${CACHE}"
grab nocache

# partial：从刚抓的 nocache 派生，只加两个字段，别的一律照抄。
# 为什么在这儿派生而不是在仓库里存一份手抄的：手抄的那份会跟着核心改措辞而过期，
# 派生的这份永远和 nocache 同源 —— 屏幕上那 15 格的原话是真核心此刻说的。
if [ "${FAIL}" -eq 0 ]; then
  /usr/bin/python3 - "${OUT}/security-nocache.json" "${OUT}/security-partial.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
# 这两条原因照核心那一路的说法写（collect_darwin.go 报错就是这个句式）：
# 判据只数「屏幕上摆了几行原因」、并把这行原话当 opaque 文本，不判核心该报什么。
d["errors"] = ["Chrome 的偏好文件读不到：那一路没跑通", "hosts 没读到"]
d["sigSkipped"] = 2      # 预算外用掉两家 —— 那两个数只有核心知道，不印出来就是"全查完了"
if not d.get("sigChecked"):
    d["sigChecked"] = 5   # nocache 那档核心没查签名；补一个数好让这一档真把那句画上屏
open(sys.argv[2], "w", encoding="utf-8").write(json.dumps(d, ensure_ascii=False, indent=2) + "\n")
print("  ✓ partial 派生完成：%d 格、%d 条原因、签名查 %d 家/用掉 %d 家"
      % (len(d.get("items", [])), len(d["errors"]), d["sigChecked"], d["sigSkipped"]))
PY
  [ $? -eq 0 ] || { printf '  ✗ partial 没派生出来\n'; FAIL=1; }
fi

if [ "${FAIL}" -eq 0 ]; then
  printf '抓取完成。下一步：cd 仓库根跑 bash tools/verify/s1c.sh 里的 §7i（或直接整脚本）\n'
fi
exit "${FAIL}"
