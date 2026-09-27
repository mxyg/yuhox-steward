package netaudit

import (
	"strings"
	"testing"
)

// 表驱动跑真机夹具（2026-09-27 本机 macOS 15.6 实抓）。数字是从夹具里读出来的，不是记忆里的。

func TestParseLsofConns_realFixtures(t *testing.T) {
	cases := []struct {
		name        string
		fixture     string
		wantRows    int
		wantSkipped int
	}{
		// lsof 默认形状：COMMAND 被截到 9 字符。
		{"lsof -nP -i 全量", "lsof_i.txt", 231, 0},
		// +c 0 的形状（本包实际用的那条）：名字全，列数不变。
		{"lsof -nP -i +c 0 全量", "lsof_i_fullcmd.txt", 221, 0},
		{"lsof LISTEN 全量", "lsof_listen.txt", 55, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := mustFixture(t, tc.fixture)
			rows, skipped, err := ParseLsofConns(out)
			if err != nil {
				t.Fatalf("真机夹具不该报错：%v", err)
			}
			if len(rows) != tc.wantRows {
				t.Errorf("行数 = %d, 想要 %d", len(rows), tc.wantRows)
			}
			if skipped != tc.wantSkipped {
				t.Errorf("Skipped = %d, 想要 %d（夹具里不该有解不出的行）", skipped, tc.wantSkipped)
			}
			for _, c := range rows {
				if c.Pid <= 0 {
					t.Fatalf("pid 不合法：%+v", c)
				}
				if c.Proto == "" || c.Local == "" {
					t.Fatalf("协议或本地地址为空：%+v", c)
				}
			}
		})
	}
}

// 钉住 macOS 的几个坑：截断的命令名、`->`、IPv6 方括号、UDP 的 `*:*`、带空格的 `\x20`。
func TestParseLsofConns_shapes(t *testing.T) {
	out := mustFixture(t, "lsof_i.txt")
	rows, _, err := ParseLsofConns(out)
	if err != nil {
		t.Fatal(err)
	}
	full, _, err := ParseLsofConns(mustFixture(t, "lsof_i_fullcmd.txt"))
	if err != nil {
		t.Fatal(err)
	}

	// ① IPv6 双端 + `->`：本机 rapportd 那条 fe80 链路本地地址。
	v6, okV6 := pickConn(rows, func(c Conn) bool {
		return c.Pid == 505 && c.State == "ESTABLISHED" && strings.HasPrefix(c.Local, "[fe80:")
	})
	if !okV6 {
		t.Fatal("fe80 那条 ESTABLISHED 没进表")
	}
	if v6.Proto != "tcp6" || v6.Remote == "" || !strings.HasPrefix(v6.Remote, "[fe80:") {
		t.Errorf("IPv6 那条没解对：%+v", v6)
	}
	// ② UDP 的 `*:*`：没有远端也没有状态，但这一条必须进表。
	udp, okUdp := pickConn(rows, func(c Conn) bool { return c.Proto == "udp4" && c.Local == "*:*" })
	if !okUdp || udp.Pid == 0 || udp.State != "" || udp.Remote != "" {
		t.Errorf("UDP *:* 应该进表且状态为空：%+v", udp)
	}
	// ③ 通配监听：`*:62567 (LISTEN)`，IPv4/IPv6 各一条同一个 pid。
	var dual []Conn
	for _, c := range rows {
		if c.State == "LISTEN" && c.Local == "*:62567" {
			dual = append(dual, c)
		}
	}
	if len(dual) != 2 || dual[0].Pid != 505 || dual[1].Pid != 505 {
		t.Errorf("62567 的双栈两条应该是同一个进程：%+v", dual)
	}
	// ④ COMMAND 截断是 lsof 给的形状，原样保留（不假装补全成 identityservicesd）。
	trunc, okT := pickConn(rows, func(c Conn) bool { return c.Command == "identitys" })
	if !okT || trunc.Pid != 556 {
		t.Errorf("截断名 identitys 应该原样读到：%+v", trunc)
	}
	// ⑤ +c 0 那条命令给出全名，同一 pid 对得上。
	isFull, okF := pickConn(full, func(c Conn) bool { return c.Pid == 556 })
	if !okF || isFull.Command != "identityservicesd" {
		t.Errorf("+c 0 应该给全名，读到：%q", isFull.Command)
	}
	// ⑥ `\x20` 是 lsof 给空格加的转义，必须还原成人看得懂的名字。
	sp, okS := pickConn(full, func(c Conn) bool { return strings.Contains(c.Command, "Chrome") })
	if !okS || sp.Command != "Google Chrome Helper" {
		t.Errorf(`\x20 没还原：%q`, sp.Command)
	}
}

func TestParseLsofConns_synthetics(t *testing.T) {
	cases := []struct {
		name       string
		in         string
		wantErr    bool
		wantRows   int
		wantSkip   int
		wantRemote string
		wantState  string
	}{
		{
			name:    "只有表头 ⇒ 读不到（不是没人连网）",
			in:      "COMMAND     PID   USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME\n",
			wantErr: true, wantRows: 0, wantSkip: 0,
		},
		{
			name: "完全空 ⇒ 读不到", in: "", wantErr: true,
		},
		{
			name: "lsof 报错的那半截文本混进来 ⇒ 整路读不到",
			in: "lsof: WARNING: can't stat something\n" +
				"lsof：我没干活\n",
			wantErr: true, wantSkip: 2,
		},
		{
			name: "解不出的行计数而不是丢掉",
			in: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
				"WeChat 587 tester 315u IPv4 0x1 0t0 TCP 192.168.1.160:53053->203.0.113.17:443 (ESTABLISHED)\n" +
				"brokenline without any shape at all\n" +
				"node 0 tester 1u IPv4 0x2 0t0 TCP *:80 (LISTEN)\n", // pid=0 不合法
			wantRows: 1, wantSkip: 2, wantState: "ESTABLISHED",
		},
		{
			name: "括号通配 (*:*) 是远端不是状态",
			in: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
				"named 100 tester 5u IPv4 0x3 0t0 UDP 127.0.0.1:53 (*:*)\n",
			wantRows: 1, wantRemote: "*:*", wantState: "",
		},
		{
			name: "括号通配 (*) 也算远端",
			in: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
				"named 100 tester 5u IPv4 0x3 0t0 UDP 127.0.0.1:53 (*)\n",
			wantRows: 1, wantRemote: "*", wantState: "",
		},
		{
			name: "裸 IPv6 没有端口 ⇒ 不采信整行",
			in: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
				"x 1 u 1 IPv6 0x1 0t0 TCP fe80::1\n",
			wantErr: true, wantSkip: 1,
		},
		{
			name: "端口超出 65535 ⇒ 不采信",
			in: "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
				"x 1 u 1 IPv4 0x1 0t0 TCP 203.0.113.10:99999 (LISTEN)\n",
			wantErr: true, wantSkip: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, skipped, err := ParseLsofConns(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("该按读不到处理，却返回了 %d 行", len(rows))
				}
				if !strings.Contains(err.Error(), "读不到") {
					t.Errorf("错误措辞要说「读不到」，got：%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != tc.wantRows {
				t.Errorf("行数 = %d, 想要 %d（%+v）", len(rows), tc.wantRows, rows)
			}
			if skipped != tc.wantSkip {
				t.Errorf("Skipped = %d, 想要 %d", skipped, tc.wantSkip)
			}
			if tc.wantRemote != "" && len(rows) > 0 && rows[0].Remote != tc.wantRemote {
				t.Errorf("Remote = %q, 想要 %q", rows[0].Remote, tc.wantRemote)
			}
			if len(rows) > 0 && rows[0].State != tc.wantState {
				t.Errorf("State = %q, 想要 %q", rows[0].State, tc.wantState)
			}
		})
	}
}

func TestParseLsofListen_realFixture(t *testing.T) {
	ls, err := ParseLsofListen(mustFixture(t, "lsof_listen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// 本机夹具 55 行 LISTEN 并成 50 个端口：62567/7000/5000 这些双栈各两条要并成一条。
	if len(ls) != 50 {
		t.Fatalf("端口条数 = %d, 想要 50", len(ls))
	}
	if ls[0].Port > ls[len(ls)-1].Port {
		t.Errorf("没按端口升序：%d 在 %d 前面", ls[0].Port, ls[len(ls)-1].Port)
	}
	// 双栈不是冲突：62567 上两条都是 rapportd(505)。
	p := findListen(ls, 62567)
	if p == nil {
		t.Fatal("62567 没在表里")
	}
	if p.Conflict {
		t.Errorf("同一进程的双栈被判成冲突：%+v", p)
	}
	if len(p.Pids) != 1 || p.Pids[0] != 505 {
		t.Errorf("62567 的 pid 应该是 [505]：%v", p.Pids)
	}
	if p.Family != "IPv4+IPv6" {
		t.Errorf("族应该并成 IPv4+IPv6，got %q", p.Family)
	}
	if !strings.Contains(p.Note, "不算冲突") {
		t.Errorf("Note 该说明多条已并成一条：%q", p.Note)
	}
	// 本机这条只绑回环：8440 DingTalk。
	p2 := findListen(ls, 8440)
	if p2 == nil || !strings.Contains(p2.Note, "只绑在本机回环") {
		t.Errorf("127.0.0.1:8440 的结论该是回环：%+v", p2)
	}
	// 这台机器上没有第二个进程抢同一个端口 ⇒ Conflicts 必须是"读出来是 0"，不是没读。
	conflicts := 0
	for _, l := range ls {
		if l.Conflict {
			conflicts++
		}
	}
	if conflicts != 0 {
		t.Errorf("真机夹具里没有跨进程冲突，读到 %d 个", conflicts)
	}
	for _, l := range ls {
		if l.Note == "" || l.Proto != "tcp" {
			t.Errorf("每条都要有一句话结论，proto 归并成 tcp：%+v", l)
		}
	}
}

func TestParseLsofListen_conflict(t *testing.T) {
	in := "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"node    100 tester 12u IPv4 0x1 0t0 TCP *:3000 (LISTEN)\n" +
		"python3 200 tester  3u IPv4 0x2 0t0 TCP *:3000 (LISTEN)\n" +
		"nginx   300 tester  6u IPv6 0x3 0t0 TCP *:80 (LISTEN)\n" +
		"nginx   300 tester  7u IPv4 0x4 0t0 TCP *:80 (LISTEN)\n"
	ls, err := ParseLsofListen(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 2 {
		t.Fatalf("同端口的多条要并成一条，got %d：%+v", len(ls), ls)
	}
	c := findListen(ls, 3000)
	if c == nil {
		t.Fatal("3000 不在表里")
	}
	if !c.Conflict {
		t.Errorf("两个不同进程占同一端口必须是 Conflict=true：%+v", c)
	}
	if len(c.Pids) != 2 || c.Pids[0] != 100 || c.Pids[1] != 200 {
		t.Errorf("两个 pid 都要列出来：%v", c.Pids)
	}
	if !strings.Contains(c.Note, "冲突") || !strings.Contains(c.Note, "分不出") {
		t.Errorf("冲突的一句话结论要说清只看到现象：%q", c.Note)
	}
	// 同进程双栈（80）不算冲突，但常见端口的用途要写出来。
	w := findListen(ls, 80)
	if w == nil || w.Conflict {
		t.Fatalf("80 是同进程双栈，不该判冲突：%+v", w)
	}
	if !strings.Contains(w.Note, "HTTPS 的常规端口") && !strings.Contains(w.Note, "HTTP 的常规端口") {
		t.Errorf("常见端口要给常规用途：%q", w.Note)
	}
}

// 常见端口 + 名字像代理 ⇒ 只报观察，绝不写"恶意"。
func TestParseLsofListen_proxyObservation(t *testing.T) {
	in := "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
		"mihomo  777 tester 10u IPv4 0x1 0t0 TCP *:7890 (LISTEN)\n"
	ls, err := ParseLsofListen(in)
	if err != nil {
		t.Fatal(err)
	}
	p := findListen(ls, 7890)
	if p == nil {
		t.Fatal("7890 不在表里")
	}
	if !strings.Contains(p.Note, "观察") || !strings.Contains(p.Note, "不判断") {
		t.Errorf("该是观察措辞：%q", p.Note)
	}
	for _, bad := range []string{"恶意", "木马", "病毒", "违规", "危险"} {
		if strings.Contains(p.Note, bad) {
			t.Errorf("Note 里出现了判性的词 %q：%q", bad, p.Note)
		}
	}
}

func TestParseLsofListen_negatives(t *testing.T) {
	cases := []struct {
		name string
		in   string
		need string // 错误里必须出现的词
	}{
		{"只有表头", "COMMAND     PID   USER   FD   TYPE DEVICE SIZE/OFF NODE NAME\n", "读不到"},
		{"空输出", "", "一条连接都没认出来"},
		{"有连接但没有 LISTEN", "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
			"WeChat 587 tester 1u IPv4 0x1 0t0 TCP 203.0.113.10:1->203.0.113.54:443 (ESTABLISHED)\n", "读不到"},
		{"LISTEN 但端口取不出", "COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\n" +
			"x 1 u 1 IPv4 0x1 0t0 TCP *:abc (LISTEN)\n", "一条连接都没认出来"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ls, err := ParseLsofListen(tc.in)
			if err == nil {
				t.Fatalf("该报错，却返回了 %+v", ls)
			}
			if len(ls) != 0 {
				t.Errorf("报错时不该带回半张表：%+v", ls)
			}
			if !strings.Contains(err.Error(), tc.need) {
				t.Errorf("错误措辞该含 %q，got：%v", tc.need, err)
			}
		})
	}
}

func TestParseNetstatAn_fallback(t *testing.T) {
	rows, skipped, err := parseNetstatAn(mustFixture(t, "netstat_an_slice.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 176 || skipped != 0 {
		t.Errorf("真机切片应 176 行全解出，got rows=%d skipped=%d", len(rows), skipped)
	}
	// 退路来源没有 pid/用户：那是空的，必须由调用方在 Source/Errors 里说明。
	for _, c := range rows {
		if c.Pid != 0 || c.User != "" || c.Command != "" {
			t.Fatalf("netstat 不该造出 pid/用户：%+v", c)
		}
	}
	// `*.*` 翻成 `*:*`、`127.0.0.1.4399` 翻成 `127.0.0.1:4399`，与 lsof 那路同一种写法。
	if _, ok := pickConn(rows, func(c Conn) bool { return c.State == "LISTEN" && c.Local == "127.0.0.1:4399" }); !ok {
		t.Error("netstat 的 127.0.0.1.4399 没被翻成 127.0.0.1:4399")
	}
	if _, ok := pickConn(rows, func(c Conn) bool { return c.Local == "*:5353" }); !ok {
		t.Error("netstat 的 *.5353 没被翻成 *:5353")
	}
	// 后面那三张 UNIX/kevt/kctl 表不参与计数（否则 Skipped 会被淹成几百）。
	for _, c := range rows {
		if !strings.HasPrefix(c.Proto, "tcp") && !strings.HasPrefix(c.Proto, "udp") {
			t.Fatalf("混进了非互联网族：%+v", c)
		}
	}
	_, sk, err := parseNetstatAn("Active Internet connections (including servers)\n" +
		"Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)\n")
	if err == nil {
		t.Fatal("只有表头的 netstat 该按读不到处理")
	}
	if sk != 0 {
		t.Errorf("表头不该进 Skipped，got %d", sk)
	}
}

func mustFixture(t *testing.T, name string) string {
	t.Helper()
	s, err := fixture(name)
	if err != nil {
		t.Fatalf("夹具 %s：%v", name, err)
	}
	return s
}

// pickConn 返回 (条目, 是否找到)。零值 Conn 长得和"没找到"一样，
// 而这个包的测试一旦把"没找到"当成"找到了一个空的"就变成自我说服。
func pickConn(rows []Conn, f func(Conn) bool) (Conn, bool) {
	for _, c := range rows {
		if f(c) {
			return c, true
		}
	}
	return Conn{}, false
}

func findListen(ls []Listen, port int) *Listen {
	for i := range ls {
		if ls[i].Port == port {
			return &ls[i]
		}
	}
	return nil
}
