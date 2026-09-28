//go:build unix

package execx

// Real 这一层的测试打的是"限时到底有没有生效"这件事。
//
// 立这一族的理由（2026-09-28 实测抓出来的）：hardware 那一路用 `sh -c "pmset -g log | awk ..."`
// 取唤醒历史，代码给了 12 秒预算，真机却跑了 39.9 秒——因为 CommandContext 只杀直接儿子 sh，
// 管道里的 pmset/awk 还活着、还握着 stdout 那根管子，cmd.Wait() 就一直在等管道排空。
// 也就是说：凡是走管道的预算，在此之前都是纸面上的。
//
// 判据两头都要钉：既要"按时回来"，也要"孙子真的死了"。只判前者的话，
// 光靠 WaitDelay 就能蒙过去——它让 Wait 早点返回，但那个 tail/pmset 还在后台烧 CPU，
// 客户看到的是一台"查完唤醒历史就开始发热"的机器。

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// leakToken 带上测试进程的 pid：命令行里要有这样一段独一无二的字，pgrep 才只认我们这条管道。
// 第一版用 "sleep 27.31" 当标记，当场被一台 Chrome 渲染进程的启动参数撞出假阳性
// （那条参数里正好有 27.31 这串数字），判据于是把外人当成了我们的泄漏。
func leakToken() string { return fmt.Sprintf("steward-execx-leak-%d", os.Getpid()) }

func pipelineCmd(token string) string {
	// tail -f 挂在一个真实存在的临时文件上：它会一直等下去，正好演"被杀掉才松手"的孙子。
	return "tail -f /tmp/" + token + ".log | cat"
}

// pgrepCount 数一下命令行里带着 token 的进程有几个。
// 查不到就返回 -1：调用方必须把它当"这条通道没验过"，不许当"证明没泄漏"。
func pgrepCount(t *testing.T, token string) int {
	t.Helper()
	out, err := exec.Command("/usr/bin/pgrep", "-f", token).Output()
	if err != nil {
		// pgrep 没找到匹配时退 1，输出为空——那是真的一个都没有。
		if len(strings.TrimSpace(string(out))) == 0 && err.Error() == "exit status 1" {
			return 0
		}
		t.Logf("pgrep 这一趟没跑成（%v），这一判等于没判", err)
		return -1
	}
	return len(strings.Fields(string(out)))
}

// 到点必须真的把整条管道掀掉：命令按时回来，且孙子进程一个不剩。
func Test到点要杀整条管道而不是只杀shell(t *testing.T) {
	token := leakToken()
	if err := os.WriteFile("/tmp/"+token+".log", nil, 0o600); err != nil {
		t.Fatalf("临时文件建不出来：%v", err)
	}
	defer os.Remove("/tmp/" + token + ".log")

	// 正例对照：先证明这条通道认得出"还在跑的管道"，也认得出它死了。
	// 没有这一对照，下面那个 0 可能只是"根本没查到"。
	ctrl := exec.Command("/bin/sh", "-c", pipelineCmd(token))
	// 对照自己也要独立成组：不设 Setpgid 时儿子的进程组号等于测试进程的组号，
	// 那么 kill(-子pid) 指向的是一个**不存在的组**（ESRCH），那个 tail 根本没人杀。
	ctrl.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := ctrl.Start(); err != nil {
		t.Fatalf("对照起不来：%v", err)
	}
	defer syscall.Kill(-ctrl.Process.Pid, syscall.SIGKILL)
	time.Sleep(400 * time.Millisecond)
	if alive := pgrepCount(t, token); alive < 2 {
		t.Fatalf("对照没立起来（查到 %d 个）：pgrep 这条通道认不出还在跑的管道，后面那个 0 不算证据", alive)
	}
	_ = syscall.Kill(-ctrl.Process.Pid, syscall.SIGKILL)
	_ = ctrl.Wait()
	time.Sleep(300 * time.Millisecond)
	if dead := pgrepCount(t, token); dead != 0 {
		t.Fatalf("对照杀掉后还剩 %d 个：这条通道分不清活人和死人，判据作废", dead)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	// 儿子是 sh（立刻就被杀），孙子 tail 还在写管子——这正是 pmset|awk 那一仗的形状。
	stdout, _, err := Real{}.Run(ctx, "/bin/sh", "-c", pipelineCmd(token))
	took := time.Since(start)
	if err == nil {
		t.Errorf("限时这一路本该报错，却回了成功（stdout %d 字节）", len(stdout))
	}
	if took > 3*time.Second {
		t.Errorf("给了 200 毫秒的预算，实际等了 %v：孙子进程还握着管道，Wait 在等它自己跑完",
			took.Round(time.Millisecond))
	}
	if left := pgrepCount(t, token); left != 0 {
		t.Errorf("限时回来之后还剩 %d 个进程在跑：管子是松开了，但孙子还在后台烧 CPU——"+
			"客户的机器会变成「查完唤醒历史就开始发热」，只判墙钟抓不到这一条", left)
	}
}

// 反过来也要钉住：没到点的正常读取一个字都不许少——修预算不能修成截断。
func Test没到点的正常读取不许被截断(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stdout, _, err := Real{}.Run(ctx, "/bin/sh", "-c", "printf 'a\\n'; sleep 0.2; printf 'b\\n'")
	if err != nil {
		t.Fatalf("正常读取不该报错：%v", err)
	}
	if !strings.Contains(stdout, "a") || !strings.Contains(stdout, "b") {
		t.Errorf("两行都要齐全，实际 %q", stdout)
	}
}

// 客户的界面语言就是中文（本机 AppleLocale=zh_CN），所以"取数时 locale 跟着用户走"
// 不是边角情况。2026-09-29 实测：中文 locale 下 ps 的 lstart 印成 `一  9/28 00:40:16 2026`，
// 我们所有 ps 解析器一条都不认，`steward procs --json` 当场退非 0、屏幕上只剩「读不到」。
// 这里两头钉：① 剔干净再补一支（父环境里已经有 LC_ALL 时直接 append 等于没改——
// 重复项 libc 取到的是前面那一支）；② 别的变量原样带着走（PATH 没了后面全塌）。
func Test子环境的locale钉成C且只剩一支(t *testing.T) {
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_TIME", "zh_CN.UTF-8")
	t.Setenv("STEWARD_KEEP_ME", "带着走")
	env := childEnv()
	n := 0
	kept := false
	for _, kv := range env {
		k := kv
		if i := strings.IndexByte(k, '='); i >= 0 {
			k = k[:i]
		}
		switch {
		case k == "LC_ALL":
			n++
			if kv != "LC_ALL=C" {
				t.Errorf("LC_ALL 没钉成 C：%q", kv)
			}
		case k == "LANG", strings.HasPrefix(k, "LC_"):
			t.Errorf("locale 变量没剔干净，子进程会跟着它走：%q", kv)
		case kv == "STEWARD_KEEP_ME=带着走":
			kept = true
		}
	}
	if n != 1 {
		t.Errorf("LC_ALL 应有且只有一支，实际 %d 支", n)
	}
	if !kept {
		t.Error("别的变量被丢掉了：子环境里没有 STEWARD_KEEP_ME")
	}
	// 上面判的是"准备好的那份数组"，这一条判的是"儿子真看到的那一份"：
	// 中间还隔着 exec 的拷贝，数组对了不等于传到了。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stdout, _, err := Real{}.Run(ctx, "/usr/bin/env")
	if err != nil {
		t.Fatalf("跑 env 取子环境失败：%v", err)
	}
	got := 0
	for _, ln := range strings.Split(stdout, "\n") {
		if ln == "LC_ALL=C" {
			got++
		}
		if (strings.HasPrefix(ln, "LANG=") || strings.HasPrefix(ln, "LC_")) && ln != "LC_ALL=C" {
			t.Errorf("儿子里还看得到别的 locale 变量：%q", ln)
		}
	}
	if got != 1 {
		t.Errorf("儿子里 LC_ALL=C 应有且只有一支，实际 %d 支（父环境 LC_ALL=%s）", got, os.Getenv("LC_ALL"))
	}
}
