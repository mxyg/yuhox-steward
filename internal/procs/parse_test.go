package procs

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("夹具 %s 读不到：%v", name, err)
	}
	return string(b)
}

// TestParsePsRedactsTokenInArgs 钉的是"凭证不出核心"这一条。
//
// 本机进程表里真有一条 cloudflared 隧道，`--token eyJ…` 就写在 args 列上，
// 而 `steward procs --json` 是把 args 原样打到 stdout 的 —— 界面上不显示不等于没出去：
// 这份 JSON 会被贴进工单、进终端回滚缓冲、进别人的搜索索引。
// 启动项那一路（internal/bootitem）已经因为这个改过读取层，进程这一路是同一个洞。
func TestParsePsRedactsTokenInArgs(t *testing.T) {
	const line = "  473     1 root               0.0  35568 Mon Sep 21 11:42:54 2026" +
		"     /opt/homebrew/bin/cloudflared tunnel run --token eyJhbGciOiJIUzI1NiJ9.eyJhdWQiOiJ4In0.c2ln"
	procs, err := ParsePs(line)
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if len(procs) != 1 {
		t.Fatalf("解析出 %d 条，想要 1 条", len(procs))
	}
	got := procs[0]
	if strings.Contains(got.Args, "eyJ") {
		t.Errorf("Args 里还带着 JWT：%q", got.Args)
	}
	if !strings.Contains(got.Args, "凭证已隐去") {
		t.Errorf("Args=%q：遮了却没说出来，人会以为这条命令本来就没参数", got.Args)
	}
	// 程序路径本身不是凭证，动了它就没法判断该不该动这个进程了。
	if got.Comm != "/opt/homebrew/bin/cloudflared" {
		t.Errorf("Comm=%q，想要 /opt/homebrew/bin/cloudflared（脱敏不许吃掉 argv[0]）", got.Comm)
	}
}

// TestParsePsRealCapture 吃本机真实采集（741 行），逐条钉住几个有代表性的进程。
func TestParsePsRealCapture(t *testing.T) {
	out := readFixture(t, "ps_ax.txt")
	procs, dropped, err := parsePsLines(out)
	if err != nil {
		t.Fatalf("真实采集解析失败：%v", err)
	}
	if len(procs) < 50 {
		t.Fatalf("只解析出 %d 条，真实采集应有几百条", len(procs))
	}
	// 全表零丢行：解析器和 reality 的对账就钉在这一条上。
	if dropped != 0 {
		t.Fatalf("真实采集丢了 %d 行，解析器与本机 ps 形状脱节了", dropped)
	}
	if procs[0].Pid != 1 {
		t.Errorf("第一条应是 pid 1，得的是 %d", procs[0].Pid)
	}
	for i := 1; i < len(procs); i++ {
		if procs[i].Pid <= procs[i-1].Pid {
			t.Fatalf("结果没按 pid 升序：%d 在 %d 后面", procs[i].Pid, procs[i-1].Pid)
		}
	}
	for _, p := range procs {
		if p.Args != "" && p.Comm == "" {
			t.Errorf("pid %d：args 非空而 comm 为空", p.Pid)
		}
		if strings.Contains(p.Args, "eyJ") {
			t.Errorf("pid %d 的 Args 里还有 JWT 形状的东西：%q", p.Pid, p.Args)
		}
		if p.Pid == 473 {
			// 本机这条隧道真的在跑，命令行里就写着 token。夹具里的值已经换成假串，
			// 但形状是真的：这一条要是没被遮，说明读取层漏了一路。
			if !strings.Contains(p.Args, "凭证已隐去") {
				t.Errorf("pid 473（cloudflared）的 Args 没标脱敏：%q", p.Args)
			}
			if !strings.HasPrefix(p.Args, "/opt/homebrew/bin/cloudflared tunnel run --token ") {
				t.Errorf("pid 473 的参数被吃得太狠了：%q", p.Args)
			}
		}
		if p.Started == "" {
			t.Errorf("pid %d 没有 lstart —— 复用 pid 将无法拆穿", p.Pid)
		}
	}

	want := map[int]Proc{
		1: {Pid: 1, Ppid: 0, User: "root", Comm: "/sbin/launchd", Args: "/sbin/launchd"},
	}
	byPid := make(map[int]Proc, len(procs))
	for _, p := range procs {
		byPid[p.Pid] = p
	}
	for pid, w := range want {
		got := byPid[pid]
		if got.Pid == 0 {
			t.Fatalf("pid %d 没解析出来", pid)
		}
		if got.Ppid != w.Ppid || got.User != w.User || got.Comm != w.Comm || got.Args != w.Args {
			t.Errorf("pid %d 解析成 %+v，想要 ppid=%d user=%s comm=%s args=%s", pid, got, w.Ppid, w.User, w.Comm, w.Args)
		}
		if got.RssKB == 0 {
			t.Errorf("pid %d 的 RSS 解析成 0，ps 明明给了数字", pid)
		}
	}
}

// TestParsePsSmall 钉住几个解析雷区：args 带空格、带括号、僵尸行、
// argv[0] 自身带空格（Chrome）时 Comm 的真实形状。
func TestParsePsSmall(t *testing.T) {
	procs, err := ParsePs(readFixture(t, "ps_small.txt"))
	if err != nil {
		t.Fatalf("小夹具解析失败：%v", err)
	}
	tests := []struct {
		pid      int
		comm     string
		argsPref string
		rssMin   uint64
	}{
		{98, "/usr/libexec/UserEventAgent", "/usr/libexec/UserEventAgent (System)", 1},
		{413, "<defunct>", "<defunct>", 0},
		// Chrome 的 argv[0] 本身带空格：ps 不给切分点，Comm 只能是第一段。
		// 这条断言钉的是「我们如实报告残缺」，不是「我们修好了它」。
		{37417, "/Applications/Google", "/Applications/Google Chrome.app", 1},
	}
	byPid := map[int]Proc{}
	for _, p := range procs {
		byPid[p.Pid] = p
	}
	for _, tt := range tests {
		got, ok := byPid[tt.pid]
		if !ok {
			t.Errorf("pid %d 没解析出来", tt.pid)
			continue
		}
		if got.Comm != tt.comm {
			t.Errorf("pid %d Comm=%q，想要 %q", tt.pid, got.Comm, tt.comm)
		}
		if !strings.HasPrefix(got.Args, tt.argsPref) {
			t.Errorf("pid %d Args=%q，想要以 %q 开头", tt.pid, got.Args, tt.argsPref)
		}
		if got.RssKB < tt.rssMin {
			t.Errorf("pid %d RssKB=%d，想要 ≥%d", tt.pid, got.RssKB, tt.rssMin)
		}
		if !strings.Contains(got.Started, "2026") {
			t.Errorf("pid %d 的 Started=%q，lstart 没整段带出来", tt.pid, got.Started)
		}
	}
}

// TestParsePsHeaderOnly 是红线 5 的解析侧：只有表头的采集 = 读不到，
// 不许返回空表加 nil error 让界面写「0 个进程」。
func TestParsePsHeaderOnly(t *testing.T) {
	for _, in := range []string{
		readFixture(t, "ps_header_only.txt"),
		"", "\n\n   \n",
		"total 0\n",
		"PID PPID USER %CPU RSS STARTED ARGS\n",
	} {
		ps, err := ParsePs(in)
		if err == nil {
			t.Errorf("输入 %q 竟然解析成功了（还给出 %d 条），必须按读不到处理", in, len(ps))
		}
		if len(ps) != 0 {
			t.Errorf("输入 %q 失败时还夹带了 %d 条结果", in, len(ps))
		}
	}
}

// TestParsePsRejectsMalformed 验证「认不出的整行丢弃、不猜」：
// 好行 + 坏行混在一起，坏行一条都不许变成编造的进程；
// 并且有丢行时 ParsePs 必须开口（error 非 nil），静默少报就是假话。
func TestParsePsRejectsMalformed(t *testing.T) {
	good := "  123   1 liuman             0.5  1024 Mon Sep 21 11:42:12 2026     /bin/cat\n"
	garbage := []string{
		"abc def ghi jkl\n", // 全不是数字
		"1234 notanumber user 1.0 10 Mon Sep 21 11:42:12 2026 /x\n",
		"5678 1 user 1.0 10 NotAMo 21 11:42:12 2026 /bin/y\n", // 星期/月份对不上
		"9999 1 user X1.0 10 Mon Sep 21 11:42:12 2026 /bin/z\n",
	}
	out := good
	for _, g := range garbage {
		out += g
	}
	procs, err := ParsePs(out)
	if err == nil || !strings.Contains(err.Error(), "没能完整解析") {
		t.Fatalf("丢行必须报错，得的是 err=%v", err)
	}
	if len(procs) != 1 || procs[0].Pid != 123 {
		t.Fatalf("想要只剩 pid 123，得的是 %+v", procs)
	}
}

func TestClipArgs(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantLen int // 截断后（不含省略号）的字节数
		clipped bool
	}{
		{"短的原样", "/bin/cat file", 0, false},
		{"正好400", strings.Repeat("a", 400), 0, false},
		{"超长截断", strings.Repeat("b", 500), 400, true},
		{"边界断在UTF-8中间", strings.Repeat("c", 399) + "嗯嗯" + strings.Repeat("d", 50), 399, true},
	}
	for _, tt := range tests {
		got := clipArgs(tt.in)
		if !tt.clipped {
			if got != tt.in {
				t.Errorf("%s：不该动的动了", tt.name)
			}
			continue
		}
		if !strings.HasSuffix(got, "…") {
			t.Errorf("%s：截断后末尾没有省略号", tt.name)
		}
		body := strings.TrimSuffix(got, "…")
		if len(body) > argsCapBytes || len(body) < argsCapBytes-3 {
			t.Errorf("%s：截到 %d 字节，偏离 400 太多", tt.name, len(body))
		}
		if !utf8.ValidString(body) {
			t.Errorf("%s：把多字节字符切开了，Swift 那边会整串乱码", tt.name)
		}
	}
}
