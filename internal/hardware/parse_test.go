package hardware

import (
	"errors"
	"strings"
	"testing"
)

// ------------------------------------------------------------------ 1 机器身份

func TestParseSysctl只认点名的键(t *testing.T) {
	v := ParseSysctl(fixture(t, "sysctl_hw.txt"))
	if v["hw.model"] != "Mac16,5" {
		t.Errorf("机型标识 got %q want Mac16,5", v["hw.model"])
	}
	if v["machdep.cpu.brand_string"] != "Apple M4 Max" {
		t.Errorf("芯片 got %q", v["machdep.cpu.brand_string"])
	}
	if v["hw.memsize"] != "68719476736" {
		t.Errorf("内存字节 got %q", v["hw.memsize"])
	}
	if v["vm.swapusage"] == "" {
		t.Error("vm.swapusage 这一行要收进来（虚拟内存那一格靠它）")
	}
	// 缺键必须表现为"map 里没有这一项"，而不是一个空串或 0：
	// 调用方就是靠 ok 分支落成"读不到"的。
	if _, ok := v["hw.gpu.count"]; ok {
		t.Error("没查过的键不该凭空出现")
	}
	if got, ok := ParseSysctl("sysctl: unknown oid 'hw.nope'\nhw.model: Mac16,5\n")["hw.nope"]; ok {
		t.Errorf("sysctl 的报错行不该被当成一个键：%q", got)
	}
}

func TestMemSizeHuman(t *testing.T) {
	got, err := MemSizeHuman("68719476736")
	if err != nil {
		t.Fatal(err)
	}
	if got != "64 GB（68719476736 字节）" {
		t.Errorf("内存要同时给苹果口径与字节原值，got %q", got)
	}
	for _, bad := range []string{"", "0", "-1", "abc"} {
		if _, err := MemSizeHuman(bad); err == nil {
			t.Errorf("hw.memsize=%q 必须报错：拿它算出 0 GB 就是假话", bad)
		}
	}
}

func TestParseSwVers(t *testing.T) {
	p, v, b, err := ParseSwVers(fixture(t, "sw_vers.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if p != "macOS" || v != "15.6" || b != "24G84" {
		t.Fatalf("got %q/%q/%q", p, v, b)
	}
	// build 少了：另两个字段还得交回去，err 必须点名少了哪个。
	p, v, b, err = ParseSwVers("ProductName:\t\tmacOS\nProductVersion:\t\t15.6\n")
	if err == nil || !strings.Contains(err.Error(), "BuildVersion") {
		t.Fatalf("少 BuildVersion 必须点名，got %v", err)
	}
	if b != "" || p == "" || v == "" {
		t.Errorf("部分缺字段时其余字段不能一起作废：got %q/%q/%q", p, v, b)
	}
	if _, _, _, err := ParseSwVers(""); err == nil {
		t.Error("空输出必须报错，不是「版本是空串」")
	}
	if _, _, _, err := ParseSwVers("sw_vers: command not found\n"); err == nil {
		t.Error("命令没跑成的那一句必须报错")
	}
}

func TestParseUptime(t *testing.T) {
	up, load, err := ParseUptime(fixture(t, "uptime.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(up, "days") || !strings.Contains(up, ":") {
		t.Errorf("运行时长 got %q（本机实测是 5 天多）", up)
	}
	if strings.Count(load, "/") != 2 {
		t.Errorf("负载三档都要有，got %q", load)
	}
	if _, _, err := ParseUptime("something else entirely"); err == nil {
		t.Error("形状不认识要报错，不能返回两个空串当「没运行、没负载」")
	}
}

func TestParseSwapUsage(t *testing.T) {
	got, err := ParseSwapUsage("total = 1024.00M  used = 254.19M  free = 769.81M  (encrypted)")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "1024.00MB") || !strings.Contains(got, "254.19MB") || !strings.Contains(got, "已加密") {
		t.Errorf("swap 那行 got %q", got)
	}
	if _, err := ParseSwapUsage("swapusage: ?"); err == nil {
		t.Error("认不出形状必须报错，不能报「swap 0」")
	}
}

// ------------------------------------------------------------------ 2 电池与充电

func TestParsePmsetBatt真机形状(t *testing.T) {
	pct, state, left, onAC, err := ParsePmsetBatt(fixture(t, "pmset_batt.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if pct != 100 || state != "charged" || !onAC {
		t.Fatalf("got pct=%d state=%q onAC=%v", pct, state, onAC)
	}
	if left == "" {
		t.Error("剩余时间这一格得有值（本机是 0:00，原样带回去）")
	}
}

// 桌面机那一形状在本机抓不到（这是一台 MacBook Pro），所以这里用的是公开形状构造的输入，
// 并且把它和"读不到"分得很开：前者是一句人话，后者是 Note 里的 读不到（…）。
func TestParsePmsetBatt没有电池不等于读不到(t *testing.T) {
	desktop := "Now drawing from 'AC Power'\n"
	pct, state, _, onAC, err := ParsePmsetBatt(desktop)
	if err != nil {
		t.Fatalf("桌面机这句是有效输出，不该报错：%v", err)
	}
	if state != BatteryStateNone || pct != -1 {
		t.Fatalf("无电池要给 BatteryStateNone + pct=-1，got state=%q pct=%d", state, pct)
	}
	if !onAC {
		t.Error("电源来源照样要读到：这台是插着适配器的")
	}
	// 反过来：电池行存在却形状不对 ⇒ 读不到，绝不能落到"没有电池"那一格。
	if _, state, _, _, err := ParsePmsetBatt("Now drawing from 'AC Power'\n -InternalBattery-0 ????\n"); err == nil {
		t.Error("电池行形状对不上必须报错")
	} else if state == BatteryStateNone {
		t.Error("形状对不上时报「读不到」，不许报「这台没有电池」")
	}
	if _, _, _, _, err := ParsePmsetBatt(""); err == nil {
		t.Error("空输出必须报错")
	}
}

func TestParsePowerData真机健康三件套(t *testing.T) {
	cycles, cond, maxPct, measured, err := ParsePowerData(fixture(t, "power_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !measured {
		t.Fatal("三件套齐全时必须判为已读到")
	}
	if cycles != 263 || cond != "Normal" || maxPct != 90 {
		t.Fatalf("本机实测 263 循环 / Normal / 90%%，got %d/%q/%d", cycles, cond, maxPct)
	}
}

func TestParsePowerData缺一项就点名(t *testing.T) {
	// 把 Maximum Capacity 那一行删掉：这一格只能读不到，不许报 0%。
	full := fixture(t, "power_data.txt")
	var keep []string
	for _, ln := range strings.Split(full, "\n") {
		if strings.Contains(ln, "Maximum Capacity") {
			continue
		}
		keep = append(keep, ln)
	}
	cycles, cond, maxPct, measured, err := ParsePowerData(strings.Join(keep, "\n"))
	if err == nil || measured {
		t.Fatalf("缺最大容量必须 measured=false 且报错：%v", err)
	}
	if maxPct != -1 {
		t.Errorf("缺的那一格必须是 -1，不是 0：got %d", maxPct)
	}
	if cycles != 263 || cond != "Normal" {
		t.Errorf("读到的那两格不能一起作废：%d/%q", cycles, cond)
	}
	if !strings.Contains(err.Error(), "Maximum Capacity") {
		t.Errorf("err 必须点名缺哪一项，界面那句读不到（原因）要用它：%v", err)
	}
}

func TestParsePowerData无电池与截断(t *testing.T) {
	desktop := "Power:\n\n    System Power Settings:\n\n      AC Power:\n          Hibernate Mode: 3\n"
	_, cond, _, _, err := ParsePowerData(desktop)
	if !errors.Is(err, ErrNoBattery) {
		t.Fatalf("没有 Battery Information 段要落 ErrNoBattery，got %v", err)
	}
	if cond != BatteryStateNone {
		t.Errorf("无电池时 condition 给 BatteryStateNone，got %q", cond)
	}
	if _, _, _, _, err := ParsePowerData("Power:\n\n    Battery Information:\n\n      Model Information:\n"); err == nil {
		t.Error("只有小节标题、健康三项全被截断：必须报错，不是「0 循环、状况未知」")
	}
	if _, _, _, _, err := ParsePowerData("system_profiler: unable to lock"); !strings.Contains(err.Error(), "不是清单") {
		t.Errorf("命令自身的报错必须当读不到：%v", err)
	}
}

func TestParseChargeInfo(t *testing.T) {
	ch, full, soc, err := ParseChargeInfo(fixture(t, "power_data.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if ch {
		t.Error("本机实测 Charging: No")
	}
	if !full {
		t.Error("本机实测 Fully Charged: Yes")
	}
	if soc != 100 {
		t.Errorf("State of Charge got %d want 100", soc)
	}
	if _, _, _, err := ParseChargeInfo("Power:\n    System Power Settings:\n"); !errors.Is(err, ErrNoBattery) {
		t.Errorf("无电池段要落 ErrNoBattery，got %v", err)
	}
	if _, _, _, err := ParseChargeInfo("Power:\n    Battery Information:\n"); err == nil {
		t.Error("有电池却没有 Charge Information：必须读不到，不能报「没在充电」")
	}
}

// 温度/风扇这一格在本机的正确答案就是"读不到（苹果不给公开接口）"。
// 这条测试锁住的是：不许哪天有人拿 powermetrics 的输出凑一个温度数进去。
func TestPowermetrics在本机就是被拒的(t *testing.T) {
	out := fixture(t, "powermetrics_attempt.txt")
	if !strings.Contains(out, "unrecognized sampler") && !strings.Contains(out, "superuser") {
		t.Fatalf("这份抓取里没有拒答原话，说明抓的时候它竟然跑通了——重抓并复核：%q", out)
	}
	for _, banned := range []string{"temperature", "Temperature", "fan", "Fan"} {
		if strings.Contains(out, banned) {
			t.Errorf("powermetrics 的输出里出现了 %q：那意味着它真给了温度，需要重新审视「读不到」这一格", banned)
		}
	}
}

// ------------------------------------------------------------------ 3 唤醒历史与定时唤醒

func TestParsePmsetSched真机一条(t *testing.T) {
	es, err := ParsePmsetSched(fixture(t, "pmset_sched.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 {
		t.Fatalf("本机实测 1 条定时唤醒，got %d：%v", len(es), es)
	}
	if !strings.Contains(es[0], "wake at") || !strings.Contains(es[0], "ToDesk_Service") {
		t.Errorf("条目要带着是谁登记的（这正是「半夜自己醒」的嫌疑人）：%q", es[0])
	}
}

func TestParsePmsetSched三种空(t *testing.T) {
	if es, err := ParsePmsetSched("Scheduled power events:\n   no events\n"); err != nil || es != nil {
		t.Errorf("no events 是判定出来的「没有」：got %v / %v", es, err)
	}
	if _, err := ParsePmsetSched(""); err == nil {
		t.Error("空输出必须是读不到")
	}
	if _, err := ParsePmsetSched("Scheduled power events:\n 这一行没有方括号序号，认不出\n"); err == nil {
		t.Error("有内容却一行都认不出 ⇒ 读不到，绝不能报「没有定时唤醒」")
	}
}

func TestParsePmsetLog真机唤醒(t *testing.T) {
	wakes, note, err := ParsePmsetLog(fixture(t, "pmset_log_wakes_done.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(wakes) == 0 {
		t.Fatal("本机这份抓取里有几十条唤醒事件，一条都没认出来就是解析器的问题")
	}
	if !strings.Contains(note, "匹配") {
		t.Errorf("note 要说清查了多少行/匹配多少条：%q", note)
	}
	var sawDark, sawFull bool
	for _, w := range wakes {
		if !strings.HasPrefix(w.When, "2026-") {
			t.Fatalf("唤醒时间要带日志原样的日期：%q", w.When)
		}
		if w.Reason == "" {
			t.Fatalf("触发源不能是空串（没写就用那句「日志里没写触发源」）：%+v", w)
		}
		switch w.Kind {
		case "DarkWake":
			sawDark = true
		case "FullWake":
			sawFull = true
		case "Wake":
		default:
			t.Errorf("唤醒类型认生：%q", w.Kind)
		}
	}
	if !sawDark {
		t.Error("本机这份里必然有 DarkWake（后台暗醒）")
	}
	if !sawFull {
		t.Error("本机这份里必然有 FullWake（彻底醒过来）")
	}
	if got := SummarizeWakeReasons(wakes); got == "" || strings.HasPrefix(got, "读不到") {
		t.Errorf("触发源归纳应该有货：%q", got)
	}
}

func TestParsePmsetLog回读标记决定一切(t *testing.T) {
	// 标记缺失：管道没跑完，条数再漂亮也不许信。
	if _, _, err := ParsePmsetLog("2026-09-25 20:28:03 +0800 Wake  \tWake from Deep Idle [CDNVA] : due to lid Using AC\n"); err == nil {
		t.Error("没有回读标记必须报错（这就是「不以退出码为凭」那条规矩落的地方）")
	}
	// 标记在、pmset 真的吐了行、但一条唤醒都没有：这是判定出来的「没有」。
	note, err := func() (string, error) {
		_, n, e := ParsePmsetLog("2026-01-01 00:00:00 +0800 Assertions          PID 1(foo)\n" +
			logMarker + " lines=12 matches=0 shown=0\n")
		return n, e
	}()
	if err != nil {
		t.Fatalf("跑完且确实没有唤醒，不该报错：%v", err)
	}
	if !strings.Contains(note, "没有") || strings.HasPrefix(note, "读不到") {
		t.Errorf("这句话必须说清「判定出来的没有」：%q", note)
	}
	// store 一个字都没吐：读不到，而且不能等于「这台机器没睡过」。
	if _, _, err := ParsePmsetLog(logMarker + " lines=0 matches=0 shown=0\n"); err == nil {
		t.Error("lines=0 必须报错")
	}
}

func TestSummarizeWakeReasons空的时候不说谎(t *testing.T) {
	if got := SummarizeWakeReasons(nil); !strings.HasPrefix(got, "读不到") {
		t.Errorf("一条都没有时要落在读不到上：%q", got)
	}
}

// ------------------------------------------------------------------ 4 断言（sysinfo 复用面）
// syswideFlag / Assertions 的测试在 audit_darwin_test.go：那两个函数读的是
// `pmset -g assertions` 的输出，只有 macOS 那一半会跑到它们。
