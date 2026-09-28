// Package execx 是唯一的命令执行入口。
//
// 立这个包的理由：这台机器上有一批命令「办砸了却退出 0」（pmset 非 root、
// screencapture 拒写都退 0），所以 Runner 只把 stdout/stderr/err 原样交回去，
// 不做任何"成功与否"的判断——判断权在调用方，且必须以回读结果为准。
package execx

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Result struct {
	Stdout string
	Stderr string
	Err    error
}

type Runner interface {
	Run(ctx context.Context, name string, args ...string) (stdout, stderr string, err error)
}

type Real struct{}

// childEnv 给子进程把 locale 钉成 C，其余变量原样带过去。
//
// 为什么必须由这一层钉：我们解析的是系统命令的输出**形状**，而那形状跟着用户的
// 「通用→语言」变。本机（AppleLocale=zh_CN）实测：
//
//	LC_ALL=C         ps -o lstart=  →  Mon Sep 28 00:40:16 2026
//	LC_ALL=zh_CN.UTF-8 同上      →  一  9/28 00:40:16 2026
//
// 后面那一支我们所有 ps 解析器一条都不认（`steward procs --json` 当场退非 0，屏幕上
// 只剩「读不到」），而这台机器的界面语言正是客户的语言 —— 不是边角情况，是默认情况。
// 更要紧的是 Started 还用来判「同一个 pid 是不是已经换了进程」（pid 会被复用），
// 形状一变那条判据就悄悄失效，比读不到更坏。
//
// 为什么是"先剔掉 LC_* 再补一支"而不是直接 append：环境里已经有 LC_ALL 时，
// 重复项 libc 取到的是前面那一个，append 等于没改（本机实测过）。
func childEnv() []string {
	src := os.Environ()
	out := make([]string, 0, len(src)+1)
	for _, kv := range src {
		k := kv
		if i := strings.IndexByte(k, '='); i >= 0 {
			k = k[:i]
		}
		if k == "LANG" || k == "LC_ALL" || strings.HasPrefix(k, "LC_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "LC_ALL=C")
}

func (Real) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = childEnv()
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	// 把子进程单独放一个进程组，到点时整组掀掉。
	// 不加这一段的话，预算是假的：`sh -c "pmset -g log | awk ..."` 里 CommandContext 只杀 sh，
	// 管道里的 pmset 和 awk 还握着 stdout，cmd.Wait() 就一路等它们自己跑完
	// （2026-09-28 实测：给 200 毫秒的预算，实跑 20 秒；hardware 那一路给 12 秒，实跑 39.9 秒）。
	placeInNewProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	// 杀完再给排空留两秒：还有别的进程握着管子时，Wait 也不许无限等下去。
	// 没到点的正常读取走不到这里，所以这一条不会截正常货（专测钉着那一面）。
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	return so.String(), se.String(), err
}

type Fake struct {
	Results map[string]Result
	Calls   []string
	// mu 护 Calls：调用方（hardware 的 Audit）现在有两路并发取数，
	// 两路都往同一份 Calls 上记，没有锁就是竞态写。
	mu sync.Mutex
}

func key(name string, args []string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}

func (f *Fake) Run(_ context.Context, name string, args ...string) (string, string, error) {
	k := key(name, args)
	f.mu.Lock()
	f.Calls = append(f.Calls, k)
	f.mu.Unlock()
	r := f.Results[k]
	return r.Stdout, r.Stderr, r.Err
}
