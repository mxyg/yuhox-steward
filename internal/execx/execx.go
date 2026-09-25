// Package execx 是唯一的命令执行入口。
//
// 立这个包的理由：这台机器上有一批命令「办砸了却退出 0」（pmset 非 root、
// screencapture 拒写都退 0），所以 Runner 只把 stdout/stderr/err 原样交回去，
// 不做任何"成功与否"的判断——判断权在调用方，且必须以回读结果为准。
package execx

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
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

func (Real) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	return so.String(), se.String(), err
}

type Fake struct {
	Results map[string]Result
	Calls   []string
}

func key(name string, args []string) string {
	return strings.TrimSpace(name + " " + strings.Join(args, " "))
}

func (f *Fake) Run(_ context.Context, name string, args ...string) (string, string, error) {
	k := key(name, args)
	f.Calls = append(f.Calls, k)
	r := f.Results[k]
	return r.Stdout, r.Stderr, r.Err
}
