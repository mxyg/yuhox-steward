package elevate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 路径来自 argv 与 config，会进 root shell。引号错了就是提权命令注入。
//
// 注意计划里原来那条断言写反了：它要求引号内看不到 "$(" 和反引号，可"关进单引号"
// 恰恰意味着原样留在里面而失去含义 —— 按那条改实现就只能改写取值本身，
// 而带 $ 的合法路径必须原样传过去。真正的不变量是这两条：
// 引号外不留任何元字符（见 TestInjectionScan…），且反转义后取值一字不差（下面这条）。
func TestShellQuoteNeutralizesMetachars(t *testing.T) {
	for _, in := range []string{
		"/tmp/a b", `/tmp/a'; rm -rf /; '`, "$(id)", "`id`", "a\nb", `a"b`, `$HOME/x`,
	} {
		q := ShellQuote(in)
		if !strings.HasPrefix(q, "'") || !strings.HasSuffix(q, "'") {
			t.Fatalf("该整体单引号：%q", q)
		}
		if got := throughSh(t, q); got != in {
			t.Fatalf("交给 /bin/sh 之后取值变了（要么被展开、要么被改写）：\n got %q\nwant %q\nq=%s", got, in, q)
		}
	}
}

// throughSh 让真的 shell 把这段引号读回来 —— 反引号/`$()`/分号这些只有真的 shell 说了算，
// 自己手写反转义函数只会把测试写成"我信我自己"。
func throughSh(t *testing.T, quoted string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stdout, stderr, err := execx.Real{}.Run(ctx, "/bin/sh", "-c", "printf %s "+quoted)
	if err != nil {
		t.Fatalf("sh 失败：%v stderr=%q", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("sh 抱怨了：%q", stderr)
	}
	return stdout
}

func TestScriptSelfDetachesSoDialogReturns(t *testing.T) {
	s := Script("/usr/local/bin/steward", []string{"lid-root", "--duration", "3m"})
	for _, want := range []string{"nohup", "&", "/dev/null"} {
		if !strings.Contains(s, want) {
			t.Fatalf("root 半边必须自脱（do shell script 会阻塞到命令返回）：缺 %s\n%s", want, s)
		}
	}
	if !strings.Contains(s, ShellQuote("/usr/local/bin/steward")) {
		t.Fatal("二进制路径必须已引号")
	}
	if !strings.HasSuffix(s, "exit 0") {
		t.Fatal("必须以 exit 0 收尾，否则弹窗会等到 root 半边跑完才关")
	}
}

// 引号状态扫描：参数里的每一个字符都必须落在单引号内部。
// 出现"引号外"的注入字符就是转义漏了。
func TestInjectionScanKeepsEverythingInsideQuotes(t *testing.T) {
	hostile := `/tmp/x"; touch /tmp/pwned; echo $(id); echo ` + "`id`" + `; #`
	s := Script(hostile, []string{hostile, "--duration", "3m"})
	var outside strings.Builder
	inQuote := false
	for _, c := range s {
		switch {
		case c == '\'':
			inQuote = !inQuote
		case inQuote:
			// 引号内不算
		default:
			outside.WriteRune(c)
		}
	}
	open := outside.String()
	for _, bad := range []string{";", "$(", "`", "touch", "pwned", `"`} {
		if strings.Contains(open, bad) {
			t.Fatalf("引号外出现了 %q（注入面）：引号外内容=%q", bad, open)
		}
	}
}

// 上面那条是"看形状"，这条是真的交给 /bin/sh 跑一遍，两边都要有判据：
// 该执行的确实执行了（否则测试是空跑），不该被注入出来的命令绝对不许留下文件。
func TestInjectedArgDoesNotExecuteUnderSh(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "pwned")
	ran := filepath.Join(dir, "ran")

	// 一个真的会干点事的"假二进制"：它只留一个文件，不碰 marker。
	fakebin := filepath.Join(dir, "fake bin")
	body := "#!/bin/sh\ntouch " + ShellQuote(ran) + "\n"
	if err := os.WriteFile(fakebin, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}

	// 参数里塞一段"闭合引号 + 造 marker"的注入
	hostile := `x"; touch ` + marker + `; echo $(id); #`
	script := Script(fakebin, []string{hostile})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stdout, stderr, err := execx.Real{}.Run(ctx, "/bin/sh", "-c", script)
	t.Logf("sh: stdout=%q stderr=%q err=%v", stdout, stderr, err)

	// 反证：假二进制没跑起来的话，下面那条"没造出 marker"就是假绿
	if !waitFor(ran, 10*time.Second) {
		t.Fatalf("假二进制压根没被执行，这条测试是空跑的（marker 检查因此不算证据）\nscript=%s", script)
	}
	if _, e := os.Stat(marker); e == nil {
		t.Fatalf("注入成功了：marker 被创建出来\nscript=%s", script)
	}
}

// 反证：上面那条绿必须"能红"。把同样的注入用不加引号的拼法跑一遍，
// marker 必须真的被创建出来 —— 否则上一条测试是空的。
func TestInjectionProofDetectsUnquotedSplice(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "pwned")
	fakebin := filepath.Join(dir, "fakebin")
	if err := os.WriteFile(fakebin, []byte("#!/bin/sh\ntrue\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	unquoted := fakebin + " x; touch " + marker
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, stderr, err := execx.Real{}.Run(ctx, "/bin/sh", "-c", unquoted)
	t.Logf("未转义拼法 stderr=%q err=%v", stderr, err)
	if !waitFor(marker, 10*time.Second) {
		t.Skip("本机 sh 没按预期执行这段拼接，反证不成立（不能据此说引号有效）")
	}
}

// waitFor 是给 fork+exec 留的时间窗，不是"多试几次就一定能成"。
// 原来这里写死 200×10ms：单包跑没事，`go test -race ./...` 全包并发时被压红过一次
// —— 判据窗口贴着调度噪声的边界，测出来的红是假的，绿也证明不了什么。
func waitFor(path string, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCanceledDetection(t *testing.T) {
	if !Canceled("", "-128: User canceled.") {
		t.Fatal("用户点取消要认出来，不能报成'开成功了'")
	}
	if !Canceled("", "osascript: error -9876: authorization denied") {
		t.Fatal("授权框被系统直接拒（本机没证书）也算没给")
	}
	if Canceled("ok", "") {
		t.Fatal("正常输出不得判成取消")
	}
	// 路径里带 -128 这种数字串不得被误判成"用户取消"
	if Canceled("", "/tmp/foo-128-bar: permission denied") {
		t.Fatal("裸 -128 不是取消，必须带错误码形状")
	}
}

func TestRunCallsOsascriptWithAdminPrivileges(t *testing.T) {
	r := &execx.Fake{Results: map[string]execx.Result{}}
	out, err := Run(context.Background(), r, "x")
	if len(r.Calls) != 1 {
		t.Fatalf("calls=%v", r.Calls)
	}
	want := `/usr/bin/osascript -e do shell script "x" with administrator privileges`
	if r.Calls[0] != want {
		t.Fatalf("调用形状不对：\n got %q\nwant %q", r.Calls[0], want)
	}
	if err != nil {
		t.Fatalf("假 Runner 下 stderr 为空，不该报错：%v", err)
	}
	if out != "" {
		t.Fatalf("自脱脚本本来就没有 stdout：%q", out)
	}
}

// 授权没给时返回哨兵错误，调用方据此显示"未生效"，绝不报成功。
func TestRunMapsCancelToSentinel(t *testing.T) {
	stmt := `do shell script "x" with administrator privileges`
	r := &execx.Fake{Results: map[string]execx.Result{
		"/usr/bin/osascript -e " + stmt: {Err: os.ErrPermission, Stderr: "-128: User canceled."},
	}}
	_, err := Run(context.Background(), r, "x")
	if !IsCanceled(err) {
		t.Fatalf("got %v", err)
	}
}

// 其它报错一律"不是成功"，原文交给调用方；判定权在回读。
func TestRunNeverReportsSuccessOnError(t *testing.T) {
	stmt := `do shell script "x" with administrator privileges`
	r := &execx.Fake{Results: map[string]execx.Result{
		"/usr/bin/osascript -e " + stmt: {Stderr: "some other failure"},
	}}
	_, err := Run(context.Background(), r, "x")
	if err == nil {
		t.Fatal("stderr 非空还判成成功，就是假绿")
	}
	if IsCanceled(err) {
		t.Fatal("普通报错不许冒充取消")
	}
}

// 引号本身要能安全穿过 AppleScript 的字符串字面量：双引号必须被转义。
func TestScriptTextIsAppleScriptEscaped(t *testing.T) {
	stmt := AppleScriptStatement(`echo "hi"`)
	if !strings.Contains(stmt, `\"hi\"`) {
		t.Fatalf("双引号没转义：%s", stmt)
	}
	if !strings.Contains(stmt, "with administrator privileges") {
		t.Fatalf("少了授权声明，osascript 会当普通命令跑：%s", stmt)
	}
}
