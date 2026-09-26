package stats

import "testing"

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := fixture(name)
	if err != nil {
		t.Fatalf("fixture %s 读不到：%v（先抓真机字节）", name, err)
	}
	return b
}

func TestParseVMStat(t *testing.T) {
	pages, pageSize, err := ParseVMStat(readFixture(t, "vm_stat.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// 本机页大小是 16384，硬编码 4096 的实现会在这里就红。
	if pageSize != 16384 {
		t.Fatalf("页大小应从 vm_stat 自己那行读，got %d", pageSize)
	}
	for _, k := range []string{"free", "active", "inactive", "speculative", "wired", "compressor", "purgeable"} {
		if _, ok := pages[k]; !ok {
			t.Errorf("少了 %s 这一项（vm_stat 的标签改了要跟着认，不许默默缺）", k)
		}
	}
	if pages["active"] == 0 {
		t.Fatal("active 读到 0：正则没匹配上（真机不可能为 0 的时刻被抓进来了就重抓）")
	}
	if _, ok := pages["Translation faults"]; ok {
		t.Fatal(`"Translation faults" 这种带引号的行不是 Pages 行`)
	}
}

// inactive 是可回收的最大头，把它算进「已用」就是「内存占用 90%」那种骗人数字；
// free/speculative/inactive 三项一起算可回收，界面两条都要印。
func TestMemView口径(t *testing.T) {
	pages := map[string]uint64{
		"free": 100, "active": 600, "inactive": 300, "speculative": 50,
		"wired": 40, "compressor": 10, "purgeable": 5,
	}
	m, err := MemView(pages, 4096, 64*1024*1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	wantUsed := (600 + 40 + 10) * 4096
	if m.Used != uint64(wantUsed) {
		t.Errorf("已用 = (active+wired+compressor)*页大小，got %d want %d", m.Used, wantUsed)
	}
	wantRec := (100 + 50 + 300) * 4096
	if m.Reclaimable != uint64(wantRec) {
		t.Errorf("可回收 = (free+speculative+inactive)*页大小，got %d want %d", m.Reclaimable, wantRec)
	}
	if m.Wired != 40*4096 || m.Compressed != 10*4096 {
		t.Errorf("wired/compressed 单独给：界面要能说出这坨是谁占的")
	}
}

func TestMemView缺关键行报错(t *testing.T) {
	_, err := MemView(map[string]uint64{"free": 1}, 4096, 1024)
	if err == nil {
		t.Fatal("少了 active/wired/compressor 必须报错，不许返回 0 继续显示")
	}
}

// 真机 netstat -ibn 有两种行宽（10 与 11 字段：Link 行没有 Address 列），
// 且同一接口每族重复一行、计数器相同 —— 取最大去重，且字段要从尾部数。
func TestParseNetIBN(t *testing.T) {
	c, err := ParseNetIBN(readFixture(t, "netstat_ibn.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lo, ok := c["lo0"]
	if !ok {
		t.Fatal("lo0 该被解析出来（排除是下一步的事，解析器不许撒谎说自己没看见）")
	}
	if lo.In < 1_000_000_000_000 {
		t.Fatalf("本机 loopback 累计是 2.1 万亿量级，解析错列会小几个数量级：got %d", lo.In)
	}
	en, ok := c["en0"]
	if !ok || en.In == 0 {
		t.Fatalf("en0 没解析出来：%+v", c["en0"])
	}
	if _, ok := c["gif0*"]; ok {
		t.Fatal("接口名结尾的 * 要剥掉（gif0* 与 gif0 是同一块，别分成两个）")
	}
}

func TestDefaultIfaces(t *testing.T) {
	defs := DefaultIfaces(readFixture(t, "netstat_rn.txt"))
	if len(defs) == 0 {
		t.Fatal("一条默认路由都没认出来（netstat -rn 的列变了）")
	}
	if defs[0] != "en0" {
		t.Errorf("本机默认走 en0，got %v", defs)
	}
}

// 默认路由落在 utun（VPN）时，物理口的字节数仍然要说实话：退回「计数器在动的 en*/bridge*」。
func TestNetIfaces(t *testing.T) {
	c := map[string]Counter{
		"lo0": {In: 9, Out: 9, OK: true}, "en0": {In: 5, Out: 5, OK: true},
		"utun0": {In: 1, Out: 1, OK: true}, "anpi0": {In: 0, Out: 0, OK: true},
	}
	got := NetIfaces(c, []string{"utun0"})
	if len(got) != 1 || got[0] != "en0" {
		t.Fatalf("默认路由是隧道时要取活动物理口，got %v", got)
	}
	if got2 := NetIfaces(c, []string{"en0"}); len(got2) != 1 || got2[0] != "en0" {
		t.Fatalf("默认路由指到物理口就只算它，别把 lo0 一起加上：got %v", got2)
	}
}

func TestNetRate回绕不报负数(t *testing.T) {
	prev := NetPair{In: 100, Out: 100}
	cur := NetPair{In: 40, Out: 100}
	if _, _, err := NetRate(prev, cur, 1); err == nil {
		t.Fatal("计数器变小（升级/接口重建）必须报读不出，取绝对值之后是个假速度")
	}
	rx, tx, err := NetRate(prev, NetPair{In: 300, Out: 500}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if rx != 100 || tx != 200 {
		t.Fatalf("按窗口秒数摊平：got rx=%v tx=%v want 100/200", rx, tx)
	}
}

func TestParsePS(t *testing.T) {
	ps, err := ParsePS(readFixture(t, "ps.txt"), 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 5 {
		t.Fatalf("要 5 条，got %d", len(ps))
	}
	if ps[0].CPUPct < ps[4].CPUPct {
		t.Fatal("按 CPU 降序，第一名就是最烧的那个")
	}
	// 真机名字里带空格与括号（"Google Chrome Helper (Renderer)"），只能按前 3 列切、剩下的整体是名字。
	found := false
	for _, p := range ps {
		if p.Comm != "" && p.PID > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("pid 与 comm 都得有")
	}
	if _, err := ParsePS("  PID  %CPU %MEM COMM\n", 5); err == nil {
		t.Fatal("只有表头没有行：算读不出，不是「0 个进程在跑」")
	}
}

func TestParseSwap(t *testing.T) {
	total, used, err := ParseSwap(readFixture(t, "swap.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || used == 0 {
		t.Fatalf("本机 swap 有量：got total=%d used=%d", total, used)
	}
}
