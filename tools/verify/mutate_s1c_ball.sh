#!/usr/bin/env bash
# 悬浮球那批常驻判据（s1c.sh 第 8～12 节）的反证：每轮改坏一处 → 重建被测产物 → 跑对应那几节 → 必须红，
# 而且红在该钉的那一行上。
#
# 规矩（每一条都是踩过才立的，别再改回去）：
# · 战役只能启动一次，不许并发：两支同时跑会互相盖 /tmp 备份，把半支变异留在源码里。
# · 还原只从 /tmp 备份拷回，逐支验 sha；绝不 git checkout / git stash —— 还原点是 HEAD，
#   工作区领先，那就是抹掉没提交的改动。
# · 每轮先自证变异真落进文件了（锚点命中恰好一次），没落进就不算这一轮。
# · 归因只读 ✕ 行：判据程序的输出里 ✓ 行也带着同样的键名，全文 grep 会把绿的那几条算成咬红。
# · 识别面自己也得活着：✕ 行一条都没有＝考卷塌了，那一轮不算抓住，报 BAD。
# · 但「一条 ✕ 都没有」分两本记：日志里连 ✓ 都没有＝这一轮根本没跑（产物没编出来、切片半路退出），
#   那是缺前提，不是判据的洞；有 ✓ 却没 ✕ 才是逃检。混成一句会把「没问」报成「问了没问到」。
# · M0 基线不绿就先停：绿树上都不绿，后面的红说明不了任何事。
# · 结束时逐文件验 sha，印 git diff --stat 让人复核没留手。
#
# 记一笔被撤掉的 round（2026-09-29 那一趟的实测，别再原样加回来）：
#   一、改坏 setExpanded 的竖向**上界**（hi 从 visibleFrame 换成 frame）跑第 11 节，0 条 ✕ —— 逃检。
#   原因是这一支改不出后果：面板要越过菜单栏那一条带时系统自己按回来。等价变异，不是判据的洞。
#   二、同一件事在"球停哪儿"那一侧也成立：把 clamp 的上界改回 screen.frame 跑同一节，还是 0 条 ✕。
#   实测过为什么：请求 y=1065 时系统把面板落在 1025（可视区顶上），而自己请求 y=4 时它照收 ——
#   也就是说屏顶那一侧的越界根本存不进记录，摆位档只能从屏底那一侧把盒子喂坏。
#   于是第 11 节的 top 摆位档撤掉了（连同 Shell.swift 里那个 case），M2 这一轮跟着撤：
#   留着它，下一批人会把「这一档在夹具里」读成「上界这件事被验过了」。
#   真正有后果的是下界：M2b 改坏它，bottom 那一档当场红。
#   要重新钉上界，得先找到一条系统不按回来的路径（无头/外接屏那一档还没做），不是加一档假探针。
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "${HERE}/../.." && pwd)"
GEN="${HERE}/slice.sh"          # 从盘上那份 s1c.sh 现抽，不另抄考卷
MUT="${TMPDIR:-/tmp}/steward-ball-mut"
RUNLOG="${MUT}/run.out"
mkdir -p "${MUT}"
FAIL=0

# ONLY=逗号分隔的轮次编号：只跑那几支（补一支轮次时不必重跑四十分钟的整场）。
# 跳过的那些不算绿：收尾把实际跑过的编号与支数印出来，只跑子集就别读成全量；
# ONLY 里写了名册上没有的编号（＝一个都没跑上）当场判 BAD，不会报成「退出码 0」。
ONLY="${ONLY:-}"
RAN=""
BASELINED=""

# 三套考卷：每轮只跑它该判的那几节（第 11 节那几档探针一趟两分钟，全跑一遍要四十分钟起）。
# 都是 slice.sh 从盘上那份 s1c.sh 抽的，不另抄。
SEC_S8="8"    # 第 8~10 节：读数三档、球壳与拖动、让路
SEC_S11="11"  # 第 11 节：球的产品路径（五档探针）
SEC_S12="12"  # 第 12 节：界面不许自己起进程（静态闸）

FILES=(
  "${ROOT}/ui/macos/Sources/Ball.swift"
  "${ROOT}/ui/macos/Sources/BallUI.swift"
  "${ROOT}/ui/macos/Sources/Shell.swift"
  "${ROOT}/ui/macos/Sources/StatStream.swift"
  "${ROOT}/ui/macos/Sources/Metrics.swift"
  "${ROOT}/internal/stats/collector.go"
  "${ROOT}/ui/macos/testdata/fake-core.sh"
)
sha() { /usr/bin/shasum "$1" | /usr/bin/cut -d' ' -f1; }
for f in "${FILES[@]}"; do
  b="${MUT}/bk_$(/usr/bin/basename "$f")"
  /bin/cp -f "$f" "$b" || { echo "BAD 备份失败：$f"; exit 1; }
  [ "$(sha "$f")" = "$(sha "$b")" ] || { echo "BAD 备份与原文件不一致：$f"; exit 1; }
done
echo "=== 七份备份已验（sha 逐一对上）==="

restore_all() {
  for f in "${FILES[@]}"; do
    b="${MUT}/bk_$(/usr/bin/basename "$f")"
    /bin/cp -f "$b" "$f"
    if [ "$(sha "$f")" != "$(sha "$b")" ]; then
      echo "  BAD 还原后 sha 不符：$f —— 停下人工看"; exit 1
    fi
  done
}

apply() {  # $1=文件 $2=原串 $3=新串
  /usr/bin/python3 - "$1" "$2" "$3" <<'PY'
import sys
p, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
src = open(p, encoding="utf-8").read()
n = src.count(old)
if n != 1:
    print("  BAD 锚点命中 %d 次（要 1 次）：%r" % (n, old[:70])); sys.exit(1)
open(p, "w", encoding="utf-8").write(src.replace(old, new, 1))
print("  变异已落：%s" % __import__("os").path.basename(p))
PY
}

run_sec() {  # $1=哪几节（S8/S11/S12）：重建被测产物 + 从盘上那份抽出对应那一段
  case "$1" in
    8)  /bin/bash "${GEN}" '^note "8\.'  .slice810.sh '^note "11\.' >/dev/null || return 2
        LC_ALL=zh_CN.UTF-8 /bin/bash "${ROOT}/tools/verify/.slice810.sh" >"${RUNLOG}" 2>&1 ;;
    11) /bin/bash "${GEN}" '^note "11\.' .slice11.sh '^note "12\.' >/dev/null || return 2
        LC_ALL=zh_CN.UTF-8 /bin/bash "${ROOT}/tools/verify/.slice11.sh" >"${RUNLOG}" 2>&1 ;;
    12) /bin/bash "${GEN}" '^note "12\.' .slice12.sh >/dev/null || return 2
        LC_ALL=zh_CN.UTF-8 /bin/bash "${ROOT}/tools/verify/.slice12.sh" >"${RUNLOG}" 2>&1 ;;
    *)  echo "  BAD 不认识的考卷档：$1"; return 2 ;;
  esac
}

need_baseline() {  # $1=考卷档：这一档的绿基线只拍一次，拍的时候源码是原样
  local sec="$1"
  case ",${BASELINED}," in *",${sec},"*) return 0 ;; esac
  echo; echo "=== M0 基线（第 ${sec} 档那几节，不变异）==="
  run_sec "${sec}"
  local rc=$?
  if [ "${rc}" -ne 0 ] || [ "$(/usr/bin/grep -c -e '^  ✗' "${RUNLOG}")" -ne 0 ]; then
    echo "  BAD 第 ${sec} 档的基线不绿（退码 ${rc}）：先弄绿再谈反证"
    /usr/bin/grep -e '^  ✗' "${RUNLOG}" | /usr/bin/head -8 | /usr/bin/sed 's/^/      /'
    return 1
  fi
  echo "  OK 基线全绿（✓ $(/usr/bin/grep -c -e '^  ✓' "${RUNLOG}") 条）"
  BASELINED="${BASELINED:+${BASELINED},}${sec}"
}

round() {  # $1=编号 $2=考卷档 $3=文件 $4=原串 $5=新串 $6=钉词（必须出现在 ✕ 行里）
  local id="$1" sec="$2"; shift 2
  if [ -n "${ONLY}" ] && ! /usr/bin/printf '%s' ",${ONLY}," | /usr/bin/grep -q -- ",${id},"; then
    return
  fi
  # 基线得在没变异的原样源码上拍过，这一轮的红才说明得了事：全量跑时 M0 一次拍完三档，
  # ONLY 那几支按档现拍（第一次用到哪一档就拍哪一档）。
  need_baseline "${sec}" || { FAIL=2; return; }
  RAN="${RAN} ${id}"
  echo; echo "=== ${id}（跑第 ${sec} 档那几节）==="
  apply "$1" "$2" "$3" || { echo "  BAD ${id} 没做成变异，这一轮不算"; FAIL=1; return; }
  run_sec "${sec}"
  local reds greens
  reds="$(/usr/bin/grep -c -e '^  ✗' "${RUNLOG}")"
  greens="$(/usr/bin/grep -c -e '^  ✓' "${RUNLOG}")"
  # 两本记：一份 ✓ 都没有＝考卷压根没跑到（编不出产物、切片半路退出），这一轮的变异也没落进
  # 被测二进制，问「抓住没有」没有意义。它和「跑了、一条 ✕ 都没有」是两种缺陷，不能混报。
  if [ "${reds}" = "0" ] && [ "${greens}" = "0" ]; then
    echo "  BAD ${id} 这一轮没跑：考卷一条判据都没印（✓ 0 条）——缺前提，不算逃检也不算抓住"
    /usr/bin/grep -e 'error:' -e 'BUILD' "${RUNLOG}" | /usr/bin/head -4 | /usr/bin/sed 's/^/      /'
    restore_all; FAIL=2; return
  fi
  if [ "${reds}" = "0" ]; then
    echo "  BAD ${id} 逃检：✓ ${greens} 条全绿却一条 ✕ 都没有（这一轮改坏了没人问）"
    /usr/bin/tail -6 "${RUNLOG}" | /usr/bin/sed 's/^/      /'
    restore_all; FAIL=1; return
  fi
  if /usr/bin/grep -e '^  ✗' "${RUNLOG}" | /usr/bin/grep -q -- "$4"; then
    echo "  OK ${id} 被抓住（✕ ${reds} 行，钉词「$4」在 ✕ 行里）"
    /usr/bin/grep -e '^  ✗' "${RUNLOG}" | /usr/bin/grep -- "$4" | /usr/bin/head -2 | /usr/bin/sed 's/^/      /'
  else
    echo "  BAD ${id} 红得不是地方：✕ ${reds} 行里没有「$4」"
    /usr/bin/grep -e '^  ✗' "${RUNLOG}" | /usr/bin/head -5 | /usr/bin/sed 's/^/      /'
    restore_all; FAIL=1; return
  fi
  restore_all || { echo "  BAD 还原没验过"; exit 1; }
}

if [ -z "${ONLY}" ]; then
  echo; echo "=== M0 基线（不变异，第 8~12 节必须全绿）==="
  /bin/bash "${GEN}" '^note "8\.' .slice812.sh >/dev/null || exit 2
  LC_ALL=zh_CN.UTF-8 /bin/bash "${ROOT}/tools/verify/.slice812.sh" >"${RUNLOG}" 2>&1
  rc=$?
  if [ "${rc}" -eq 0 ] && [ "$(/usr/bin/grep -c -e '^  ✗' "${RUNLOG}")" = "0" ]; then
    echo "  OK M0 全绿（退码 0；✓ $(/usr/bin/grep -c -e '^  ✓' "${RUNLOG}") 条。下面每一轮的红都得是新出现在这份里没有的形状）"
    /usr/bin/grep -e '共认出' "${RUNLOG}" | /usr/bin/sed 's/^/      /'
  else
    echo "  BAD M0 不绿（退码 ${rc}），反证跑之前先把第 8~12 节弄绿"
    /usr/bin/grep -e '^  ✗' "${RUNLOG}" | /usr/bin/head -8 | /usr/bin/sed 's/^/      /'
    exit 1
  fi
  BASELINED="8,11,12"
else
  echo "ONLY=${ONLY}：这一趟只跑名册里列出的那几支，M0 那趟 8~12 全量基线不跑（改按档现拍）"
fi

B="${ROOT}/ui/macos/Sources/Ball.swift"
U="${ROOT}/ui/macos/Sources/BallUI.swift"
S="${ROOT}/ui/macos/Sources/Shell.swift"
G="${ROOT}/internal/stats/collector.go"

# --- 第 8~10 节那三条（读不到不许冒充 0 / 球不抢前台 / 合盖得让路） ---

# N1 CPU 那一环的"读不到"守卫拆掉：核心答了而 cpu 带着 error 回来，也要画一圈 0%。
#    2026-09-29 实测这一支红的是 `stats-cpu-err.json` 那一行（✕ 2 行，钉词 cpu_arc=hidden）。
#    "-" 那一档（核心一个字没答）走的是读不到那条分支，cpuFrac 本来就是 nil，这一支碰不到它 ——
#    那一档的三行分开钉：why 那句是 N10，外圈与球心那两行是 N11、N12（各改坏 else 分支里的一件事）。
round N1 "${SEC_S8}" "${B}" \
'if (s.cpu.error ?? "").isEmpty { b.cpuFrac = clamp(s.cpu.busyPct / 100) }' \
'b.cpuFrac = clamp(s.cpu.busyPct / 100)' \
'cpu_arc=hidden'

# N2 球窗允许成 key：一颗悬浮读数球每一次点击都把别人的前台抢走。
round N2 "${SEC_S8}" "${B}" \
'override var canBecomeKey: Bool { false }' \
'override var canBecomeKey: Bool { true }' \
'球窗 canBecomeKey'

# N3 合盖那一条让路理由废掉：盖子已经合上，球还在往外发亮。
round N3 "${SEC_S8}" "${B}" \
'if lidClosed { return "lid" }' \
'if lidClosed && false { return "lid" }' \
'合盖 藏这一档'

# N5~N8 补第 8 节那一族的口径洞：原来只有 N1 动了 cpu 一道守卫，
#      net 与 mem 那两道拆掉照样跑得过去 —— "一块塌不许牵连别的"这句话只验了三分之一，
#      而「角度算错」这一整档根本没人问过。
# N5 网络那一块整块读不到（route 里没默认路由）：箭头该藏，而 0 字节/秒不许被当成量出来的数画出去。
round N5 "${SEC_S8}" "${B}" \
'if (s.net.error ?? "").isEmpty {' \
'if (s.net.error ?? "").isEmpty || true {' \
'down_arc=hidden'

# N6 内存的 error 守卫判反：读不到时该藏圈，判反就变成"有数才藏"——两块口径正好调了个。
round N6 "${SEC_S8}" "${B}" \
'if (s.mem.error ?? "").isEmpty, s.mem.total > 0 {' \
'if !(s.mem.error ?? "").isEmpty, s.mem.total > 0 {' \
'mem_arc=180.0/360.0'

# N7 total=0（vm_stat 一个字没答出来那种）不该画成 0%：这是「读不到」和"量出 0"分家的那一条。
round N7 "${SEC_S8}" "${B}" \
'if (s.mem.error ?? "").isEmpty, s.mem.total > 0 {' \
'if (s.mem.error ?? "").isEmpty, s.mem.total >= 0 {' \
'mem_arc=hidden'

# N8 角度算术本身：cpu 的百分比当千分比喂进弧（这一支钉的是 stats-ok 那四个手算的角度数，
#    之前这一族里只有"塌了藏不藏"被反证过，"比例算错"没人问过）。
round N8 "${SEC_S8}" "${B}" \
'b.cpuFrac = clamp(s.cpu.busyPct / 100)' \
'b.cpuFrac = clamp(s.cpu.busyPct / 1000)' \
'cpu_arc=88.2/360.0'

# N9 环心退到内存时把「内存」两个字丢了：屏幕上是一个像是 CPU 的数，其实是内存。
#    注释里那句「不标就是骗人」第一次有变异钉着。
round N9 "${SEC_S8}" "${B}" \
'else if let m = b.memFrac { b.center = String(format: "内存 %.0f%%", m * 100) }' \
'else if let m = b.memFrac { b.center = String(format: "%.0f%%", m * 100) }' \
'center=内存 50%'

# N10 一块都没读到的那一档，为什么那句得是「还没取到实采」而不是空字：
#     空字在屏上就是"球坏了但没说为什么"。这一支改的是那句兜底。
round N10 "${SEC_S8}" "${B}" \
'b.why = r.reason ?? "还没取到实采"' \
'b.why = r.reason ?? ""' \
'why=还没取到实采'

# N11/N12 把 "-" 那一档剩下两行钉上：核心一个字没答的时候，读不到那条分支里三件事各改坏一件。
#      这一档吃的不是夹具而是「核心没答」这个形状（ball_case 的第一个参数就是 "-"），
#      前面每一支变异都从 .value 那条路走，碰不到它。
# N11 没答也要画一圈外环：0.0/360.0 看上去就是"量到了、量出来是 0"，而这一个字都没量。
round N11 "${SEC_S8}" "${B}" \
'        b.why = r.reason ?? "还没取到实采"
        b.dead = true
        return b' \
'        b.why = r.reason ?? "还没取到实采"
        b.dead = true
        b.cpuFrac = 0
        return b' \
'cpu_arc=hidden'

# N12 没答就在球心印一个像是量出来的数：屏幕上是一个 "0%"，读的人以为机器闲到极点。
round N12 "${SEC_S8}" "${B}" \
'        b.why = r.reason ?? "还没取到实采"
        b.dead = true
        return b' \
'        b.why = r.reason ?? "还没取到实采"
        b.dead = true
        b.center = "0%"
        return b' \
'center=读不到'

# --- 第 11 节：球的产品路径（五档探针） ---

# M1 收起只挪原点、不换尺寸（这一支就是本轮实测抓到的那个缺陷的原样）。
round M1 "${SEC_S11}" "${B}" \
'            p.setFrame(NSRect(x: back.x.rounded(), y: back.y.rounded(), width: b, height: b),
                       display: true)' \
'            p.setFrameOrigin(back)' \
'ball_panel_collapsed_w'

# M2b 球能停的那条下边换回整屏：Dock 压住的那条带子里球真看不见，而卡片在那儿摊不开。
#     这一条有牙是因为屏底那侧系统不按回来（屏顶那侧它按，那一档连同 M2 一起撤了，见文件头）。
round M2b "${SEC_S11}" "${B}" 'max(p.y, s.visibleFrame.minY + edgeMargin)' \
'max(p.y, s.frame.minY + edgeMargin)' \
'bottom 档：菜单栏'

# M3 年龄阈值放宽到 0：一岁以内也要多印一句（屏幕上凭空多一行谎，说这列是隔了一档的）。
round M3 "${SEC_S11}" "${U}" 'let age = s.procsAgeSec, age >= 2' 'let age = s.procsAgeSec, age >= 0' \
'ball_proc_caption'

# M4 沿用不报年龄：榜降了一档却不说，读的人当成刚采的。
round M4 "${SEC_S11}" "${U}" 'return base + "，这一列是 \(String(format: "%.0f", age)) 秒前取的"' \
'return base' \
'ball_proc_caption'

# M5 卡上只留一名：limit 从 3 掉到 1（"前 3 名"这句话就成了假的）。
round M5 "${SEC_S11}" "${U}" 'ballProcLines(model.statsRead, limit: 3).enumerated()' \
'ballProcLines(model.statsRead, limit: 1).enumerated()' \
'ball_proc_rows'

# M6 探针抄近路：绕开 Shell.setBall 直接叫控制器关。
#    这一支钉的是"探针走的是产品那一条路"——上一轮就是这么读到 consumers=1 的漏放。
round M6 "${SEC_S11}" "${S}" 'steps.append { self.setBall(false) }' \
'steps.append { _ = self.ball.setWanted(false) }' \
'ball_stream_off'

# M7 默认档反过来：没落过盘就当用户要一颗球（"装完软件球不在"这句承诺没了）。
round M7 "${SEC_S11}" "${U}" 'get { UserDefaults.standard.bool(forKey: enabledKey) }' \
'get { !UserDefaults.standard.bool(forKey: enabledKey) }' \
'ball_wanted'

# M8 观众走了不收流：release 那一句删掉（用户看不见的白烧——每秒一趟 ps 一直跑到进程退出）。
#    这一支钉的是"流的生命周期挂在开关的产品路径上"，consumers 与 proc 各问一遍才分得开漏放。
round M8 "${SEC_S11}" "${U}" '            shell.close()
            stopTicker()
            StatStream.shared.release()' \
'            shell.close()
            stopTicker()' \
'ball_stream_off'

# M9 核心的沿用分支废掉（每点都跑 ps）：节奏那一档没生效。
round M9 "${SEC_S11}" "${G}" 'if c.ProcsEvery > 0 && !c.lastProcsAt.IsZero()' \
'if false && !c.lastProcsAt.IsZero()' \
'没有一个是沿用的'

# M10 年龄照实报但加出一百年：沿用出去的榜没人再取，读的人看不出榜已经老了。
round M10 "${SEC_S11}" "${G}" 'ProcsAgeSec: round1(now.Sub(p.procsAt).Seconds())' \
'ProcsAgeSec: round1(now.Sub(p.procsAt).Seconds()) + 100' \
'年龄跑到'

# M11 榜塌了那一档返回空表：屏幕上什么都不印（读不到被印成了"没有这回事"）。
round M11 "${SEC_S11}" "${U}" '            return [s.procsError.map { "读不到（\($0)）" } ?? "这一轮没取进程榜"]' \
'            return []' \
'ball_proc_rows'

# M12 卡上多塞一颗真按钮：球这一层承诺的是"点开只看谁在烧"，动手那一档在 S2。
#     数到一颗就红 —— 摆一个这一版还不会用的控件给客户按，比不摆更糟。
round M12 "${SEC_S11}" "${U}" '            HStack(spacing: 8) {
                // 时长走筛过的第一档（60 分钟）：球上只给"要/不要"，挑时长去主窗口那三档。' \
'            HStack(spacing: 8) {
                Button("强杀") {}
                // 时长走筛过的第一档（60 分钟）：球上只给"要/不要"，挑时长去主窗口那三档。' \
'ball_card_buttons'

# M13 卡上那一列把核心给的名字换成界面自己编的：三行还是三行、年龄照样自报，只有名字是假的。
#     这一支专门钉新加的那条判据（期望名从夹具那份流现读，不再是脚本里抄的三个字）。
round M13 "${SEC_S11}" "${U}" '"\(String(p.comm.prefix(18))) \(String(format: "%.1f", p.cpuPct))% \(String(format: "%.0f", p.memPct))%"' \
'"\(String("某个进程".prefix(18))) \(String(format: "%.1f", p.cpuPct))% \(String(format: "%.0f", p.memPct))%"' \
'少了夹具里那几名'

# --- 第 12 节：界面这一半不许自己起进程 ---

# N4 界面自己伸手改机器设置（这就是计划里点名的那档风险：收个界面顺手把守护撤了）。
#    走 pmset 而不是走核心，核心的三重守卫、action 台账、凭据脱敏一个都不生效。
#    这一支改的是源码形状，编译得过才谈得上"跑没跑"：上一轮这里写成 `: Void`（Swift 不认），
#    产物没编出来、切片在建产物那一步就退了，日志里 ✓ 与 ✕ 都是 0 条，被老版本的归因逻辑
#    当成"逃检"报了出去 —— 那是没跑，不是抓住与否，现在 round() 分两本记。
round N4 "${SEC_S12}" "${S}" '    func probeBall() {' \
'    private func pmsetDirect() {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/usr/bin/pmset")
        p.arguments = ["-a", "disablesleep", "0"]
        try? p.run()
        p.waitUntilExit()
    }

    func probeBall() {' \
'界面这一半自己起了第三个进程'

echo; echo "=== 这一趟实际跑了哪几支（子集不许读成全量）==="
RAN_N=0
for got in ${RAN}; do RAN_N=$((RAN_N + 1)); done
echo "  跑过 ${RAN_N} 支：${RAN:-（一支都没有）}"
if [ -n "${ONLY}" ]; then
  for want in $(/usr/bin/printf '%s' "${ONLY}" | /usr/bin/tr ',' ' '); do
    case " ${RAN} " in
      *" ${want} "*) ;;
      *) echo "  BAD ONLY 里那支「${want}」名册上没有：一个变异都没落下去，这一趟不算绿"; FAIL=1 ;;
    esac
  done
fi

echo; echo "=== 收尾自证：七份文件回到变异前的样子 ==="
for f in "${FILES[@]}"; do
  b="${MUT}/bk_$(/usr/bin/basename "$f")"
  if [ "$(sha "$f")" = "$(sha "$b")" ]; then
    echo "  在 $(/usr/bin/basename "$f")"
  else
    echo "  BAD $(/usr/bin/basename "$f") 与备份不一致 —— 停下人工看"; FAIL=1
  fi
done
cd "${ROOT}" && /usr/bin/git diff --stat -- ui/macos/Sources internal/stats tools/verify
echo; echo "本轮反证退出码 ${FAIL}（0＝每一支都红在该红的那一行上）"
exit "${FAIL}"
