package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/config"
)

// 接了线却没写进帮助 = 下一个人找不到它。上一批立过这条教训：
// 界面里印着「后端还没做」的那句谎，就是因为命令其实已经在了而没人查得到。
// 所以这一格钉的是「security 这条子命令在帮助里以可用的形状出现」。
func TestUsageListsSecurity(t *testing.T) {
	out := captureStdout(t, usage)
	if !strings.Contains(out, "security [status] [--json]") {
		t.Error("帮助里没有 security 这一条（接了 switch 却没写帮助，命令行上等于不存在）")
	}
	// 帮助里那句"只摊开不动手"必须在场：安全这一格最容易被当成杀毒软件，
	// 范围由核心在帮助里说一次，而不是等客户装完才发现。
	if !strings.Contains(out, "只摊开不动手") {
		t.Errorf("security 那段没写清范围：%s", securityHelpLine(out))
	}
}

func TestSecurityCmdRejectsUnknownSubcommand(t *testing.T) {
	c := &core{}
	err := c.securityCmd(context.Background(), []string{"nuke"})
	if err == nil {
		t.Fatal("不认的子命令静悄悄返了成功")
	}
	if !strings.Contains(err.Error(), "可用：status") {
		t.Errorf("报错没给可用项：%v", err)
	}
}

// 空的 argv 与 "status" 走的是同一条路：界面 probe 传的是前者，人敲的是后者，
// 两边行为不同就会有一个"在界面上跑不通"的假 bug。
func TestSecurityCmdSubcommandAliases(t *testing.T) {
	for _, argv := range [][]string{{}, {"status"}, {"list"}, {"scan"}} {
		// 不真跑（会打实机命令）：这里只钉"这四个都不返「不认这个子命令」"。
		// 用 --json 让它在扫描前就要求 JSON 出口是不行的——扫描本来就要跑，
		// 所以这一条只检查 switch 的入口形状：拿一个已取消的 ctx，
		// 让所有命令立刻塌成 unread，Scan 仍应返 0 error（单路塌了不带走整趟）。
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		c := &core{home: t.TempDir(), paths: config.Paths{
			// 指一个不存在的缓存：这条路的默认形态就是"这台机器还没活读过"，
			// 而它必须仍然出一份完整报告，不是报错、也不是 0 条。
			SecurityBTM: t.TempDir() + "/不在这里的.json"}}
		if err := c.securityCmd(ctx, append(argv, "--json")); err != nil {
			t.Errorf("%v 这条路返了 error：%v", argv, err)
		}
	}
}

// 帮助文本里那些"本机实测几秒"是会过期的谎：这一版换掉的不是数字，
// 是"进这一页不去问苹果"这条规矩。所以这一格钉的是规矩在不在，
// 并且钉住那个已经作废的数不许再印回来（那一趟实测是 5 分钟 0 字节）。
func TestUsageSaysBTMNeedsAuthorizationNotSpeed(t *testing.T) {
	out := captureStdout(t, usage)
	block := securityHelpLine(out)
	for _, want := range []string{"--refresh", "授权"} {
		if !strings.Contains(block, want) {
			t.Errorf("security 那段帮助没写 %q：%s", want, block)
		}
	}
	if strings.Contains(block, "93 KB") {
		t.Errorf("帮助里还留着那个只在授权已缓存时才成立的数：%s", block)
	}
}

// securityHelpLine 取的是帮助里 security 那**一整段**（含续行）。
// 只回第一行的话，规矩写在续行上也会被读成"没写"。
func securityHelpLine(out string) string {
	var b []string
	inBlock := false
	for _, ln := range strings.Split(out, "\n") {
		if strings.HasPrefix(ln, "  security ") {
			inBlock = true
		} else if inBlock && len(ln) > 2 && ln[:2] == "  " && ln[2] != ' ' {
			break // 下一个命令那一行（两个空格直接接命令名）
		}
		if inBlock {
			b = append(b, ln)
		}
	}
	if len(b) == 0 {
		return "(帮助里一段都没提到 security)"
	}
	return strings.Join(b, "\n")
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("管子搭不起来：%v", err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				b.Write(buf[:n])
			}
			if err != nil {
				done <- b.String()
				return
			}
		}
	}()
	fn()
	w.Close()
	os.Stdout = old
	return <-done
}
