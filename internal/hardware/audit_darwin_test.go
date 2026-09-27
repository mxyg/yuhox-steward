//go:build darwin

package hardware

// Audit 这一层的测试：全部喂真机抓来的 fixture（testdata/），
// 用一个 Fake 执行器按"绝对路径 + 参数"精确回放。
//
// 这些测试锁的是产品的那条红线，不是字段好看：
//   - 少一个键 ⇒ 只有那一格塌，且它是"读不到（原因）"，不是空串、不是 0；
//   - 判定出来的"没有"（桌面机没电池、这台没接外接屏）必须和"读不到"分开；
//   - 一个来源整块挂掉，不许把别的四块一起带走；
//   - 最慢的那一路（唤醒历史）不许排在别人后面把整份报告拖过界面那条线，
//     且它被限时掐掉时要说"来不及读"，不许说成"这台机器没有唤醒记录"。

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

// --------------------------------------------------------------- Fake 装配

func keyOf(name string, args ...string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}

// auditCommands 把 Audit 会发出的每一条命令列成"键"，测试与实现用的是同一批常量，
// 这样命令拼装一改，这里立刻对不上（对不上就是测试红，而不是悄悄读不到）。
var auditCommands = map[string]string{
	"profiler": keyOf(cmdProfiler, profilerTypes...),
	"sysctl":   keyOf(cmdSysctl, sysctlKeys...),
	"sw_vers":  keyOf(cmdSwVers),
	"uptime":   keyOf(cmdUptime),
	"ioreg":    keyOf(cmdIOReg, "-rd1", "-c", "IOPlatformExpertDevice"),
	"batt":     keyOf(cmdPmset, "-g", "batt"),
	"therm":    keyOf(cmdPmset, "-g", "therm"),
	"sched":    keyOf(cmdPmset, "-g", "sched"),
	"assert":   keyOf(cmdPmset, "-g", "assertions"),
	"pmsetg":   keyOf(cmdPmset, "-g"),
	"metrics":  keyOf(cmdPowerMetrics, "--samplers", "thermal", "-n", "1", "-i", "1"),
	"pmlog":    keyOf(cmdSh, "-c", wakeLogScript()),
	"logshow":  keyOf(cmdLogShow, "show", "--last", "1h", "--predicate", `eventMessage CONTAINS "Wake"`),
	"du_list":  keyOf(cmdDiskutil, "list"),
	"du_root":  keyOf(cmdDiskutil, "info", "/"),
	"du_sys":   keyOf(cmdDiskutil, "info", "/System"),
	"du_data":  keyOf(cmdDiskutil, "info", "/System/Volumes/Data"),
	"du_disk0": keyOf(cmdDiskutil, "info", "disk0"),
}

// baseResults 是这台 M4 Max 的完整实抓：每一条都来自 testdata/ 里那次真抓取。
func baseResults(t *testing.T) map[string]execx.Result {
	t.Helper()
	return map[string]execx.Result{
		auditCommands["profiler"]: {Stdout: fixture(t, "combined_profiler.txt")},
		auditCommands["sysctl"]:   {Stdout: fixture(t, "sysctl_hw.txt")},
		auditCommands["sw_vers"]:  {Stdout: fixture(t, "sw_vers.txt")},
		auditCommands["uptime"]:   {Stdout: fixture(t, "uptime.txt")},
		auditCommands["ioreg"]:    {Stdout: fixture(t, "ioreg_expert.txt")},
		auditCommands["batt"]:     {Stdout: fixture(t, "pmset_batt.txt")},
		auditCommands["therm"]:    {Stdout: fixture(t, "pmset_therm.txt")},
		auditCommands["sched"]:    {Stdout: fixture(t, "pmset_sched.txt")},
		auditCommands["assert"]:   {Stdout: fixture(t, "pmset_assertions.txt")},
		auditCommands["pmsetg"]:   {Stdout: fixture(t, "pmset_g.txt")},
		// powermetrics 的拒答写在 stderr 里，Fake 照真机那样回。
		auditCommands["metrics"]: {Stderr: strings.TrimSpace(fixture(t, "powermetrics_attempt.txt")),
			Err: errors.New("exit status 1")},
		auditCommands["pmlog"]:    {Stdout: fixture(t, "pmset_log_wakes_done.txt")},
		auditCommands["logshow"]:  {Stdout: fixture(t, "log_show_wake.txt")},
		auditCommands["du_list"]:  {Stdout: fixture(t, "diskutil_list.txt")},
		auditCommands["du_root"]:  {Stdout: fixture(t, "diskutil_info_root.txt")},
		auditCommands["du_sys"]:   {Stdout: fixture(t, "diskutil_info_system.txt")},
		auditCommands["du_data"]:  {Stdout: fixture(t, "diskutil_info_data.txt")},
		auditCommands["du_disk0"]: {Stdout: fixture(t, "diskutil_info_disk0.txt")},
	}
}

func runAuditWith(t *testing.T, res map[string]execx.Result) (Report, *execx.Fake) {
	t.Helper()
	fake := &execx.Fake{Results: res}
	rep, err := Audit(context.Background(), fake, "/Users/tester")
	if err != nil {
		t.Fatalf("Audit 本身不该报错（单块失败是数据）：%v", err)
	}
	return rep, fake
}

func findFact(sections ...[]Fact) func(string) (Fact, bool) {
	return func(key string) (Fact, bool) {
		for _, s := range sections {
			for _, f := range s {
				if f.Key == key {
					return f, true
				}
			}
		}
		return Fact{}, false
	}
}

func wantMeasured(t *testing.T, find func(string) (Fact, bool), key, mustContain string) Fact {
	t.Helper()
	f, ok := find(key)
	if !ok {
		t.Fatalf("报告里没有 %s 这一格", key)
	}
	if !f.Measured {
		t.Fatalf("%s 应该是读到的，实际 Note=%q", key, f.Note)
	}
	if mustContain != "" && !strings.Contains(f.Value, mustContain) {
		t.Fatalf("%s 的值 %q 里没有 %q", key, f.Value, mustContain)
	}
	return f
}

// wantUnread 断言的是"这一格诚实空着"：没读到 ⇒ 值必须是空 + Note 是读不到（原因）。
func wantUnread(t *testing.T, find func(string) (Fact, bool), key, reasonMustContain string) Fact {
	t.Helper()
	f, ok := find(key)
	if !ok {
		t.Fatalf("报告里没有 %s 这一格", key)
	}
	if f.Measured {
		t.Fatalf("%s 本该是读不到，却报了值 %q", key, f.Value)
	}
	if f.Value != "" {
		t.Fatalf("%s 没读到还带着值 %q（这就是拿没测的数上界面）", key, f.Value)
	}
	if !strings.HasPrefix(f.Note, "读不到（") || !strings.HasSuffix(f.Note, "）") {
		t.Fatalf("%s 的 Note 形状不对：%q", key, f.Note)
	}
	if reasonMustContain != "" && !strings.Contains(f.Note, reasonMustContain) {
		t.Fatalf("%s 的读不到原因里没点名 %q：%q", key, reasonMustContain, f.Note)
	}
	return f
}

func allFacts(rep Report) []Fact {
	var all []Fact
	all = append(all, rep.System...)
	all = append(all, rep.Power...)
	all = append(all, rep.Disks...)
	all = append(all, rep.Wakes...)
	all = append(all, rep.Periphs...)
	return all
}

// --------------------------------------------------------------- 全量形状

// TestAudit真机抓取的全量形状：这台机器上每一项的正确答案长什么样，
// 全部以 testdata/ 里的实抓为准，不写任何猜出来的数。
func TestAudit真机抓取的全量形状(t *testing.T) {
	rep, fake := runAuditWith(t, baseResults(t))

	// Audit 发的每一条命令都得在 fixture 里有对应抓取——对不上就说明实现改了命令
	// 而测试还在通过（那种"绿"最危险）。
	seen := map[string]bool{}
	full := baseResults(t)
	for _, c := range fake.Calls {
		if _, ok := full[c]; !ok {
			t.Errorf("Audit 发了一条测试没准备好的命令：%q（它会静默回空输出）", c)
		}
		seen[c] = true
	}
	for k, cmd := range auditCommands {
		if k == "ioreg" {
			// 序列号第二来源：profiler 给了序列号时根本不该跑它（分开测）。
			continue
		}
		if !seen[cmd] {
			t.Errorf("命令 %s（%s）这一趟没被调用", k, cmd)
		}
	}
	if seen["ioreg"] || seen[auditCommands["ioreg"]] {
		t.Error("profiler 已经给出序列号时不该再跑 ioreg：多跑一条没用的命令也是成本")
	}

	find := findFact(rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs)
	wantMeasured(t, find, "system.model_id", "Mac16,5")
	wantMeasured(t, find, "system.chip", "Apple M4 Max")
	wantMeasured(t, find, "system.mem", "64 GB")
	wantMeasured(t, find, "system.os", "15.6")
	wantMeasured(t, find, "system.serial", "593D54B91D")
	wantMeasured(t, find, "power.percent", "100%")
	wantMeasured(t, find, "power.cycles", "263")
	wantMeasured(t, find, "power.maxcap", "90%")
	wantMeasured(t, find, "root.smart", "Verified")
	wantMeasured(t, find, "wake.sched", "ToDesk_Service")
	wantMeasured(t, find, "wake.history", "条唤醒事件")

	for _, s := range [][]Fact{rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs} {
		assertHonest(t, "Audit 报告", s)
	}
	if rep.Line == "" {
		t.Fatal("Line 是界面直接印的那一句，不能空")
	}
	if !strings.Contains(rep.Line, "项读到") {
		t.Errorf("Line got %q", rep.Line)
	}
	// 这一趟五个来源全给了，Errors 应该是空的：非空就是"退 0 但没干活"被放过了。
	if len(rep.Errors) > 0 {
		t.Errorf("全量 fixture 下不该有整体性错误：%v", rep.Errors)
	}
}

// 苹果不给的就是不给：温度与风扇必须空着，并且把拒答原话带在 Note 里。
func TestAudit温度和风扇永远是读不到(t *testing.T) {
	rep, _ := runAuditWith(t, baseResults(t))
	find := findFact(rep.Power)
	f := wantUnread(t, find, "power.temp", "superuser")
	if !strings.Contains(f.Source, cmdPowerMetrics) {
		t.Errorf("温度这一格的来源要写明试过 powermetrics：%q", f.Source)
	}
	wantUnread(t, find, "power.fans", "superuser")
	// 但"没过热告警记录"这一格是读到的，它不能被一起写成读不到。
	wantMeasured(t, find, "power.thermal_flag", "没有过热告警记录")
}

// 系统热告警那一格不许冒充温度——它的值里不许出现任何度数。
func TestAudit热告警那一格不许冒充温度(t *testing.T) {
	rep, _ := runAuditWith(t, baseResults(t))
	find := findFact(rep.Power)
	f := wantMeasured(t, find, "power.thermal_flag", "")
	if strings.Contains(f.Value, "℃") || strings.Contains(f.Value, "度") {
		t.Errorf("这一格冒充了温度读数：%q", f.Value)
	}
	// 反过来也要成立：温度那两格必须还是读不到。
	wantUnread(t, find, "power.temp", "")
	wantUnread(t, find, "power.fans", "")
}

// --------------------------------------------------------------- 逐格塌陷

// 少一个 sysctl 键：只有那一格塌，其余照常，且绝不落成空串或 0。
func TestAudit少一个sysctl键只塌那一格(t *testing.T) {
	res := baseResults(t)
	// 真机那份里删掉 hw.memsize 与 machdep.cpu.brand_string 两行。
	trimmed := removeLines(fixture(t, "sysctl_hw.txt"), "hw.memsize:", "machdep.cpu.brand_string:")
	res[auditCommands["sysctl"]] = execx.Result{Stdout: trimmed}
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.System)

	wantUnread(t, find, "system.mem", "hw.memsize")
	wantUnread(t, find, "system.chip", "machdep.cpu.brand_string")
	// 同一个来源里的其他键不许被连坐。
	wantMeasured(t, find, "system.model_id", "Mac16,5")
	wantMeasured(t, find, "system.swap", "1024.00M")
	assertHonest(t, "缺键的 System", rep.System)
}

// 序列号被隐私限制挡住：两条来源都没有才是读不到，而且要说出 TCC 这个原因。
func TestAudit序列号被挡住时说读不到(t *testing.T) {
	res := baseResults(t)
	hw := removeLines(fixture(t, "combined_profiler.txt"), "Serial Number (system)")
	res[auditCommands["profiler"]] = execx.Result{Stdout: hw}
	// 只挡 profiler：ioreg 还在，应该从第二来源拿到。
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.System)
	f := wantMeasured(t, find, "system.serial", "593D54B91D")
	if !strings.Contains(f.Source, cmdIOReg) {
		t.Errorf("profiler 被挡时应当改用 ioreg 这个第二来源，来源记成了 %q", f.Source)
	}

	// 两条都被挡：这时候必须空着，并且点名隐私限制。
	res[auditCommands["ioreg"]] = execx.Result{Stderr: "(EOF)", Err: errors.New("exit status 1")}
	rep2, _ := runAuditWith(t, res)
	find2 := findFact(rep2.System)
	f2 := wantUnread(t, find2, "system.serial", "TCC")
	if strings.Contains(f2.Note, "0") && strings.Contains(f2.Note, "序列号 0") {
		t.Errorf("读不到不许编一个序列号：%q", f2.Note)
	}
	// 机型那一格不能因为序列号被挡就一起塌。
	wantMeasured(t, find2, "system.model_id", "Mac16,5")
}

// 桌面机（Mac mini / Studio）：pmset 里没有电池那一行，答案是"这台没有电池"，
// 不是"读不到"——这两个在产品里是两句话。
func TestAudit没有电池不等于读不到(t *testing.T) {
	res := baseResults(t)
	res[auditCommands["batt"]] = execx.Result{Stdout: "Now drawing from 'AC Power'\n"}
	// profiler 的 Power 段换成桌面机形状：只有 System Power Settings，没有 Battery Information。
	res[auditCommands["profiler"]] = execx.Result{Stdout: desktopProfiler(t)}

	rep, _ := runAuditWith(t, res)
	find := findFact(rep.Power)
	bat := wantMeasured(t, find, "power.battery", "这台没有电池")
	if strings.HasPrefix(bat.Note, "读不到") {
		t.Errorf("判定出来的「没有」不许写成读不到：%q", bat.Note)
	}
	wantMeasured(t, find, "power.percent", "不适用")
	wantMeasured(t, find, "power.health", "不适用")
	wantMeasured(t, find, "power.charging", "不适用")
	// 电量那一格根本不该出现"0%"这种形状。
	for _, f := range rep.Power {
		if f.Value == "0%" || f.Value == "0" {
			t.Errorf("无电池的机器上冒出了 0：%s=%q", f.Key, f.Value)
		}
	}
	assertHonest(t, "桌面机 Power", rep.Power)
}

// system_profiler 整块不可用（TCC 拒、命令没装、被截断都算）：
// 另外四块必须照常出，profiler 养的那几格各自落读不到。
func TestAudit的profiler整块挂掉时其他四块照常(t *testing.T) {
	res := baseResults(t)
	res[auditCommands["profiler"]] = execx.Result{
		Stderr: "system_profiler: error: unable to open device repo",
		Err:    errors.New("exit status 1"),
	}
	rep, _ := runAuditWith(t, res)

	if len(rep.Errors) == 0 {
		t.Error("profiler 全挂必须留一条整体性错误，界面才知道这份报告缺了什么")
	}
	// 不靠 profiler 的那几块照样有货。
	findS := findFact(rep.System)
	wantMeasured(t, findS, "system.model_id", "Mac16,5")
	wantMeasured(t, findS, "system.mem", "64 GB")
	findW := findFact(rep.Wakes)
	wantMeasured(t, findW, "wake.sched", "ToDesk_Service")
	wantMeasured(t, findW, "wake.history", "条唤醒事件")
	findD := findFact(rep.Disks)
	wantMeasured(t, findD, "root.smart", "Verified")

	// 靠 profiler 的：序列号走 ioreg 兜底仍然读到；外设清单落读不到。
	findP := findFact(rep.Periphs)
	wantUnread(t, findP, "dev.none", "system_profiler")
	f := wantMeasured(t, findS, "system.serial", "593D54B91D")
	if !strings.Contains(f.Source, cmdIOReg) {
		t.Errorf("profiler 挂了要靠 ioreg：%q", f.Source)
	}
	// 机型名称那类只能读不到，但值必须是空。
	wantUnread(t, findS, "system.model_name", "")
	for _, s := range [][]Fact{rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs} {
		assertHonest(t, "profiler 挂掉的报告", s)
	}
}

// 唤醒历史那条管道没跑完（没有回读标记）：条数再像样也不许信。
func TestAudit的唤醒历史没有回读标记就不许信(t *testing.T) {
	res := baseResults(t)
	// 只留几行唤醒记录、把 awk 的 END 标记丢掉：模拟管道被中途杀掉。
	lines := strings.Split(fixture(t, "pmset_log_wakes_done.txt"), "\n")
	var kept []string
	for _, ln := range lines {
		if strings.Contains(ln, logMarker) {
			continue
		}
		kept = append(kept, ln)
		if len(kept) >= 8 {
			break
		}
	}
	res[auditCommands["pmlog"]] = execx.Result{Stdout: strings.Join(kept, "\n"), Err: errors.New("signal: killed")}
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.Wakes)
	wantUnread(t, find, "wake.history", logMarker)
	// 历史没读成时，"最近一次唤醒/触发源归纳/事件明细"三格不许凭空出现。
	for _, k := range []string{"wake.last", "wake.reasons", "wake.events"} {
		if _, ok := find(k); ok {
			t.Errorf("%s 不该在历史读不到的时候出现", k)
		}
	}
	// 而定时唤醒/断言那几格与它无关，不能一起塌。
	wantMeasured(t, find, "wake.sched", "1 条")
}

// 唤醒历史跑完了、确实一条都没有：这是判定出来的「没有」，不是读不到。
func TestAudit没有唤醒记录时说判定出来的没有(t *testing.T) {
	res := baseResults(t)
	res[auditCommands["pmlog"]] = execx.Result{Stdout: logMarker + " lines=812 matches=0 shown=0\n"}
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.Wakes)
	f := wantMeasured(t, find, "wake.history", "没有")
	if strings.HasPrefix(f.Note, "读不到") || strings.Contains(f.Value, "0 条唤醒事件") {
		t.Errorf("这一句必须是「判定出来的没有」：%q / %q", f.Value, f.Note)
	}
	// 没有事件时就不该有"最近一次唤醒"这一格冒充。
	if _, ok := find("wake.last"); ok {
		t.Errorf("没有唤醒记录却出现了 wake.last")
	}
}

// 统一日志那一路：本机实测它可能超预算，超时/空输出必须点 named 原因继续。
func TestAudit的logshow拿不到时说原因(t *testing.T) {
	res := baseResults(t)
	res[auditCommands["logshow"]] = execx.Result{Err: context.DeadlineExceeded}
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.Wakes)
	wantUnread(t, find, "wake.logshow", "")
	// pmset 那条主路不受影响。
	wantMeasured(t, find, "wake.history", "条唤醒事件")

	// 正常给货时数的是记录行：苹果自己印的表头那一行不算一条记录。
	res2 := baseResults(t)
	rep2, _ := runAuditWith(t, res2)
	find2 := findFact(rep2.Wakes)
	rows := countLogRows(fixture(t, "log_show_wake.txt"))
	f2 := wantMeasured(t, find2, "wake.logshow", strconv.Itoa(rows)+" 行带 Wake 字样")
	if strings.Contains(f2.Value, strconv.Itoa(rows+1)) {
		t.Errorf("表头不该被算成一条记录：%q", f2.Value)
	}
}

// diskutil 整块读不到：磁盘那一块只能空着，但别的块不受影响。
func TestAudit的diskutil读不到时不报没盘(t *testing.T) {
	res := baseResults(t)
	delete(res, auditCommands["du_list"])
	delete(res, auditCommands["du_root"])
	delete(res, auditCommands["du_sys"])
	delete(res, auditCommands["du_data"])
	delete(res, auditCommands["du_disk0"])
	rep, _ := runAuditWith(t, res)
	find := findFact(rep.Disks)
	wantUnread(t, find, "disk.list", "diskutil list")
	wantUnread(t, find, "root.info", "")
	wantUnread(t, find, "disk.external", "")
	if len(rep.Disks) == 0 {
		t.Error("磁盘那块也要留下「读不到」的格子，界面才知道这一项没读到")
	}
	assertHonest(t, "diskutil 挂掉的 Disks", rep.Disks)
	wantMeasured(t, findFact(rep.System), "system.mem", "64 GB")
}

// 判定不许吃自己的输出：Audit 会把结论写成 display.verdict 放回外设清单，
// 而 HeadlessCheck 按 display. 前缀捞屏——真机第一次跑就把结论数成了"一块在线状态读不到的屏"。
// 症状是同一份报告判两次结果不一样，界面那句"有没有接显示器"会随调用次数漂移。
func TestHeadlessCheck不许把结论条目当成屏幕(t *testing.T) {
	rep, _ := runAuditWith(t, baseResults(t))
	first, evFirst := HeadlessCheck(rep.Periphs)
	var stripped []Fact
	for _, f := range rep.Periphs {
		if f.Key != DisplayVerdictKey {
			stripped = append(stripped, f)
		}
	}
	second, evSecond := HeadlessCheck(stripped)
	if first != second {
		t.Errorf("带不带结论条目判出的结果不一样：%v vs %v", first, second)
	}
	if evFirst != evSecond {
		t.Errorf("证据句随结论条目漂移：%q vs %q", evFirst, evSecond)
	}
	if strings.Contains(evFirst, "verdict") {
		t.Errorf("verdict 不该出现在屏幕名单里：%q", evFirst)
	}
	if !first || !strings.Contains(evFirst, "内置 1") || !strings.Contains(evFirst, "外接 0") {
		t.Errorf("本机这份抓取应该判成「内置 1、外接 0」：%v / %q", first, evFirst)
	}
	// Audit 自己写进报告的那一条必须和单独判定一致。
	find := findFact(rep.Periphs)
	v := wantMeasured(t, find, DisplayVerdictKey, "内置 1")
	if v.Value != evFirst {
		t.Errorf("报告里的 verdict 与复核结果不一致：%q vs %q", v.Value, evFirst)
	}
}

// --------------------------------------------------------------- 断言来源（复用 sysinfo）

// 断言那一路的条数判定必须完全走 sysinfo，本包不第二遍实现那条正则。
func TestSyswideFlag认不到就说认不到(t *testing.T) {
	raw := fixture(t, "pmset_assertions.txt")
	if got := syswideFlag(raw, "PreventUserIdleSystemSleep"); got != "1" {
		t.Errorf("本机这份抓取里 PreventUserIdleSystemSleep=1，got %q", got)
	}
	if got := syswideFlag(raw, "NoSuchAssertion"); got != "" {
		t.Errorf("认不到的键必须给空串而不是 0：%q", got)
	}
	if n := len(sysinfo.Assertions(raw)); n < 3 {
		t.Errorf("这份真机输出里至少该有几条进程断言，got %d", n)
	}
}

// --------------------------------------------------------------- 只读守卫
// 这个包的立身之本是"只量不改"：任何一条被发出的命令都不许是写操作。
// 这里把全部调用过一遍，防的是哪天有人顺手加了 `diskutil erase` / `pmset -a`。
func TestAudit只跑只读命令(t *testing.T) {
	rep, fake := runAuditWith(t, baseResults(t))
	if rep.Line == "" {
		t.Fatal("报告没生成")
	}
	banned := []string{"erase", "format", "unmount", "mount ", "repair", "verify", "-a ", "sleepnow",
		"disable", "enable", "remove", "delete", "dd ", "mkfs", "chflags", "pmset -c ", "uninstall"}
	for _, c := range fake.Calls {
		low := strings.ToLower(c)
		for _, b := range banned {
			if strings.Contains(low, b) {
				t.Errorf("出现了写操作命令：%q（含 %q）——这个包只许测量", c, b)
			}
		}
		if strings.Contains(low, "sysctl -a") || strings.Contains(low, "sysctl a") {
			t.Errorf("不许整棵 sysctl 树：%q", c)
		}
		if strings.Contains(low, "thermlog") {
			t.Errorf("pmset -g thermlog 是流式、永不返回，绝对不许调：%q", c)
		}
		if !strings.HasPrefix(c, "/") {
			t.Errorf("命令必须是绝对路径：%q", c)
		}
	}
}

// --------------------------------------------------------------- 入口守卫

func TestAudit拒绝没有执行器与已取消的上下文(t *testing.T) {
	if _, err := Audit(context.Background(), nil, "/Users/x"); err == nil {
		t.Error("runner 为 nil 时必须报错：一份全空的报告不该拿去显示")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Audit(ctx, &execx.Fake{}, "/Users/x"); err == nil {
		t.Error("上下文已经取消时必须报错")
	}
	// 家目录没传：不影响读数，但要留下一句话。
	rep, err := Audit(context.Background(), &execx.Fake{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) == 0 || !strings.Contains(rep.Errors[0], "家目录") {
		t.Errorf("家目录没传要在 Errors 里留一句：rep=%+v", rep.Errors)
	}
}

// 一块都读不到时（Fake 里什么都没有）：Line 必须说"全没读到"，而不是"0 项异常"。
func TestAudit一路都没跑成时报全空而不是正常(t *testing.T) {
	rep, _ := runAuditWith(t, map[string]execx.Result{})
	for _, f := range allFacts(rep) {
		if f.Measured {
			t.Errorf("什么都没喂却有一格读到：%s=%q", f.Key, f.Value)
		}
	}
	assertHonest(t, "全空的报告", allFacts(rep))
	if !strings.Contains(rep.Line, "0 项读到") {
		t.Errorf("Line 要说清一项都没读到：%q", rep.Line)
	}
}

// --------------------------------------------------------------- powermetrics 分类

func TestPowermetrics结果分类不许把数据当拒答(t *testing.T) {
	// 本机实抓：非 root 被挡。
	refuse := powermetricsRefusal(strings.TrimSpace(fixture(t, "powermetrics_attempt.txt")), "exit status 1")
	if !strings.Contains(refuse, "superuser") {
		t.Errorf("拒答原话要带出来：%q", refuse)
	}
	// 万一以特权身份跑出了数据：不许把它当成"读到了温度"，也不许编一个数。
	data := "Machine model: MacBookPro\nThermal info:\n  Temperature (C):  Avg: 55.00\n"
	got := powermetricsRefusal(data, "")
	if !strings.Contains(got, "没解析") {
		t.Errorf("有数据这一支必须明说「没解析所以不报」：%q", got)
	}
	if strings.Contains(got, "55") {
		t.Errorf("不许把没解析过的数字带进界面：%q", got)
	}
	if v := powermetricsRefusal("", ""); !strings.Contains(v, "没有任何输出") {
		t.Errorf("空输出也要有一句话：%q", v)
	}
}

// --------------------------------------------------------------- 真机活测

// 真机只读跑一遍 Audit。-short 时跳过。
//
// 这里刻意不比对设备条数、唤醒条数：那些取决于这台机器此刻接着什么、昨晚醒过几次，
// 断言它们就是把测试写成了会随天气变红的东西。断言的只有"必须读到且自洽"的项。
func TestAudit真机只读跑一遍(t *testing.T) {
	if testing.Short() {
		t.Skip("-short：不跑真机（这一趟要读 pmset -g log 与 system_profiler，约十几秒）")
	}
	start := time.Now()
	rep, err := Audit(context.Background(), execx.Real{}, "")
	took := time.Since(start)
	if err != nil {
		t.Fatalf("Audit：%v", err)
	}
	if took > uiBudget {
		t.Errorf("这一趟跑了 %v，界面上等不起（预算 %v）", took, uiBudget)
	}
	t.Logf("真机耗时 %v / TookMs=%d / Line=%s", took.Round(time.Millisecond), rep.TookMs, rep.Line)
	if len(rep.Errors) > 0 {
		t.Logf("真机 Errors：%v", rep.Errors)
	}

	find := findFact(rep.System, rep.Power, rep.Disks, rep.Wakes, rep.Periphs)
	m := findFact(rep.System)
	model, ok := m("system.model_id")
	if !ok || !model.Measured || model.Value == "" {
		t.Fatalf("机型必须真的读到（读不到就是 sysctl 那一路有问题）：%+v", model)
	}
	mem, ok := m("system.mem")
	if !ok || !mem.Measured || !strings.Contains(mem.Value, "GB") {
		t.Fatalf("内存必须真的读到：%+v", mem)
	}
	// 磁盘：至少要有一格真读到。
	var diskOK int
	for _, f := range rep.Disks {
		if f.Measured {
			diskOK++
		}
	}
	if diskOK == 0 {
		t.Errorf("磁盘一块都没读到：%+v", rep.Disks)
	}
	// 五块都得留下格子（读到或读不到都算留了），空数组意味着这一路没跑。
	for name, s := range map[string][]Fact{
		"System": rep.System, "Power": rep.Power, "Disks": rep.Disks,
		"Wakes": rep.Wakes, "Periphs": rep.Periphs,
	} {
		if len(s) == 0 {
			t.Errorf("%s 一块都没留下", name)
		}
	}
	connected, evidence := HeadlessCheck(rep.Periphs)
	t.Logf("有没有接显示器：%v ｜ %s", connected, evidence)
	if w, ok := find("wake.history"); ok {
		t.Logf("唤醒历史：%s ｜ %s", w.Value, w.Note)
	} else {
		t.Errorf("唤醒历史那一格没出现")
	}
	if b, ok := find("power.percent"); ok {
		t.Logf("电量：%s（读到=%v，%s）", b.Value, b.Measured, b.Note)
	}
	if c, ok := find("power.cycles"); ok {
		t.Logf("循环次数：%s（读到=%v，%s）", c.Value, c.Measured, c.Note)
	}
	if s, ok := find("root.smart"); ok {
		t.Logf("根卷 SMART：%s（读到=%v，%s）", s.Value, s.Measured, s.Note)
	}
	if rep.Line == "" {
		t.Error("Line 不能空")
	}
	assertHonest(t, "真机报告", allFacts(rep))
}

// --------------------------------------------------------------- 小工具

// removeLines 从一份真机抓取里删掉含某些标记的行——用来构造"苹果这次没给"的形状。
func removeLines(out string, marks ...string) string {
	var keep []string
	for _, ln := range strings.Split(out, "\n") {
		drop := false
		for _, m := range marks {
			if strings.Contains(ln, m) {
				drop = true
				break
			}
		}
		if !drop {
			keep = append(keep, ln)
		}
	}
	return strings.Join(keep, "\n")
}

// desktopProfiler 是本机抓不到的桌面机形状（这台是 MacBook Pro）：
// Hardware 段照真机，Power 段只留 System Power Settings（苹果在 Mac mini 上就给这些）。
func desktopProfiler(t *testing.T) string {
	t.Helper()
	combined := fixture(t, "combined_profiler.txt")
	var b strings.Builder
	inPower := false
	for _, ln := range strings.Split(combined, "\n") {
		if strings.HasPrefix(ln, "Power:") {
			inPower = true
			b.WriteString("Power:\n\n    System Power Settings:\n\n      AC Power:\n          Hibernate Mode: 3\n\n")
			continue
		}
		if inPower {
			if ln != "" && !strings.HasPrefix(ln, " ") {
				inPower = false
				b.WriteString(ln + "\n")
			}
			continue
		}
		b.WriteString(ln + "\n")
	}
	return b.String()
}

// ------------------------------------------------------- 结构与预算（2026-09-28 加）

// slowRunner 每条命令都睡一段，同时记下"最多有几条命令在同时跑"。
// 唤醒历史那一条单独给更长的耗时——它对应真机上那条 37 秒的管道。
type slowRunner struct {
	inner execx.Runner
	delay time.Duration
	// logDelay 只给唤醒历史那条命令，别的命令用 delay。
	logDelay time.Duration
	mu       sync.Mutex
	live     int
	maxLive  int
	calls    int
}

func (s *slowRunner) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	d := s.delay
	if keyOf(name, args...) == auditCommands["pmlog"] {
		d = s.logDelay
	}
	s.mu.Lock()
	s.calls++
	s.live++
	if s.live > s.maxLive {
		s.maxLive = s.live
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.live--
		s.mu.Unlock()
	}()
	time.Sleep(d)
	return s.inner.Run(ctx, name, args...)
}

// 唤醒历史那一路必须和其余四块**同时**跑，不许排在别人后面。
//
// 立这一判的理由是实测：`pmset -g log` 在这台机器满载时要 39.9 秒（396,610 行 / 96MB，
// 2026-09-28 实测；空闲时 10~11 秒），整份 hw 报告实测 57 秒，而界面等不起 25 秒。
// 只把它的预算调小，仍然会在它跑的时候把所有别的来源堵住——所以并发是结构问题，
// 得用结构判据来钉：墙钟必须明显低于"顺序跑"的理论值，且同时在跑的命令数必须 ≥2。
func TestAudit的唤醒历史与其余四块并发(t *testing.T) {
	slow := &slowRunner{inner: &execx.Fake{Results: baseResults(t)},
		delay: 60 * time.Millisecond, logDelay: 300 * time.Millisecond}
	start := time.Now()
	rep, err := Audit(context.Background(), slow, "/Users/tester")
	took := time.Since(start)
	if err != nil {
		t.Fatalf("Audit：%v", err)
	}
	sequential := time.Duration(slow.calls)*slow.delay +
		(slow.logDelay - slow.delay) // 顺序跑的理论墙钟
	if slow.maxLive < 2 {
		t.Errorf("全程最多只有 %d 条命令在跑：唤醒历史这一路还在串行进别人的队伍里", slow.maxLive)
	}
	if took*10 > sequential*7 {
		t.Errorf("墙钟 %v 太接近顺序跑的 %v（判据要 ≤70%%）：并发没生效",
			took.Round(time.Millisecond), sequential.Round(time.Millisecond))
	}
	// 并发之后五块一块不许少——不然这是把唤醒历史挪出去时把别的块弄丢了。
	for name, s := range map[string][]Fact{
		"System": rep.System, "Power": rep.Power, "Disks": rep.Disks,
		"Wakes": rep.Wakes, "Periphs": rep.Periphs,
	} {
		if len(s) == 0 {
			t.Errorf("%s 空了：并发改造把这一块整块丢了", name)
		}
	}
	if len(rep.Errors) == 0 {
		t.Log("这一趟没有整体性错误（夹具齐时本来就可能没有），不算判据")
	}
}

// 并发合并必须留下**确定**的报告：同一份夹具连跑两遍，JSON 除了耗时一个字都不许变。
// 这条钉的是"两块各自攒事实、最后按固定顺序合并"这件事——顺序写成 append 竞争就是随机输出。
func TestAudit连跑两遍报告一模一样(t *testing.T) {
	res := baseResults(t)
	one, err := Audit(context.Background(), &execx.Fake{Results: res}, "/Users/tester")
	if err != nil {
		t.Fatalf("Audit：%v", err)
	}
	two, err := Audit(context.Background(), &execx.Fake{Results: res}, "/Users/tester")
	if err != nil {
		t.Fatalf("Audit：%v", err)
	}
	one.TookMs, two.TookMs = 0, 0
	a, _ := json.Marshal(one)
	b, _ := json.Marshal(two)
	if string(a) != string(b) {
		t.Errorf("两遍输出了两份不同的报告（合并顺序不确定）：\n第一遍 %d 字节\n第二遍 %d 字节", len(a), len(b))
	}
}

// 每条来源的预算加起来，必须装得进界面等不起的那条线。
// 这一判钉的是一个算术事实：上一版里 pmsetLogBudget 写了 40 秒，而真机活测的预算是 25 秒——
// 常量自己就把测试判红了，代码和考卷各执一词，早晚要红一个。
func Test各来源预算加起来不许超过界面那条线(t *testing.T) {
	sum := pmsetLogBudget + logShowBudget + powerMetricBudget
	if sum > uiBudget {
		t.Errorf("三条有预算的来源加起来 %v，超过界面等不起的 %v", sum, uiBudget)
	}
	if pmsetLogBudget >= 25*time.Second {
		t.Errorf("pmsetLogBudget=%v：单这一条就把界面那条线占满了", pmsetLogBudget)
	}
}

// 到点这一档的原因必须是一句人话，不能是两句套在一起的话。
// 真机上印出来过这种形状："读不到（pmset -g log 的抓取没有任何输出——唤醒历史读不到
// （这一路只给了 12s，…））"：客户读到的是套娃，不是解释。
func Test唤醒历史到点的原因不许套娃(t *testing.T) {
	raw := errors.New("pmset -g log 的抓取没有任何输出——唤醒历史读不到")
	if got := wakeLogWhy(raw, false); got != raw.Error() {
		t.Errorf("没到点时原话一个字都不许改：%q", got)
	}
	got := wakeLogWhy(raw, true)
	if strings.Contains(got, "读不到") {
		t.Errorf("这一句外面还要包一层「读不到（…）」，套娃：%q", got)
	}
	if !strings.Contains(got, "限时") {
		t.Errorf("到点必须点名是限时掐掉的，否则客户以为这台机器没有唤醒记录：%q", got)
	}
	if !strings.Contains(got, pmsetLogBudget.String()) {
		t.Errorf("原因里要带上给了多少预算（那才是可核对的数）：%q", got)
	}
	if wakeLogWhy(nil, true) != "" {
		t.Error("没报错就不该拼出一句原因")
	}
}

// 唤醒那一支的错误必须合进整份报告。
//
// 这条是反证跑出来的洞：把唤醒历史改成并发之后，两支各自攒 Errors、最后合并，
// 而变异"删掉那一句合并"时全套测试还绿——主干的 Errors 早就有人钉，这一支没人钉，
// 等于合并可以整块丢货。所以这里专门喂一支只有唤醒那一仗会失败的形状。
func TestAudit的唤醒分支错误要合进整份报告(t *testing.T) {
	res := baseResults(t)
	// 只有 pmlog 这一条挂掉（空输出 + 报错）：这是"整段来源没跑成"的形状。
	res[auditCommands["pmlog"]] = execx.Result{
		Stderr: "signal: killed", Err: errors.New("signal: killed")}
	rep, _ := runAuditWith(t, res)

	var hit string
	for _, e := range rep.Errors {
		if strings.Contains(e, "唤醒历史读取") {
			hit = e
		}
	}
	if hit == "" {
		t.Errorf("唤醒那一支的整段失败没合进 Errors（并发合并被拆开时就长这样）：%v", rep.Errors)
	}
	// 同一件事在格子上也要落"读不到"，不许留空值当"没有唤醒记录"。
	find := findFact(rep.Wakes)
	wantUnread(t, find, "wake.history", "没有任何输出")
	// 别的块不许被这一支带走。
	findS := findFact(rep.System)
	wantMeasured(t, findS, "system.model_id", "Mac16,5")
}
