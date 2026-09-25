// Package elevate 是把"要 root 的那一半"交给 macOS 授权弹窗的唯一出口。
//
// 这台机器 sudo 要交互密码、给不了，所以 root 只能走 osascript 的图形授权。
// 三条不可让步的形状：
//  1. 参数一律单引号转义 —— 这段文本会以 root 身份经 /bin/sh 执行，引号错了就是命令注入；
//  2. root 半边必须自脱后台跑 —— `do shell script` 会一直等到命令返回才关窗，
//     而我们要的是"点一下授权、拿到值、然后各自继续"；
//  3. "授权没给"是一种独立结果，绝不许并进"开成功了"。
package elevate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/sysinfo"
)

var ErrCanceled = errors.New("授权没给（用户取消或系统拒绝）")

func IsCanceled(err error) bool { return errors.Is(err, ErrCanceled) }

// ShellQuote 整体单引号，内部的 ' 换成 '\”。
// 这是唯一能同时挡住 $()、反引号、分号的写法（双引号挡不住 $()）。
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Script 拼出交给 root shell 的那条命令：自脱、断掉三个 fd、立刻返回。
func Script(binPath string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, ShellQuote(binPath))
	for _, a := range args {
		parts = append(parts, ShellQuote(a))
	}
	return "nohup " + strings.Join(parts, " ") + " </dev/null >/dev/null 2>&1 & exit 0"
}

// AppleScriptStatement 生成 osascript 的语句。单独导出是为了让测试能钉住转义形状。
func AppleScriptStatement(script string) string {
	return `do shell script "` + escapeAppleScript(script) + `" with administrator privileges`
}

func escapeAppleScript(s string) string {
	// AppleScript 字符串字面量里只有 \ 与 " 需要转义；shell 那一层的引号已由 ShellQuote 处理。
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// Run 请一次授权。返回的 error 只说明"授权/执行这一层"的结果，
// 不代表系统值改成了什么 —— 那必须由调用方回读。
func Run(ctx context.Context, r execx.Runner, script string) (string, error) {
	out, errStr, err := r.Run(ctx, sysinfo.Osascript, "-e", AppleScriptStatement(script))
	if Canceled(out, errStr) {
		return out, ErrCanceled
	}
	if err != nil {
		return out, fmt.Errorf("osascript 没能跑起来：%w", err)
	}
	if strings.TrimSpace(errStr) != "" {
		return out, errors.New(strings.TrimSpace(errStr))
	}
	return out, nil
}

// Canceled 认"授权没拿到"这一类。
//
// -128 必须带冒号：错误码形状才是取消，路径里随便一个 "-128" 不是。
func Canceled(out, errStr string) bool {
	combined := out + " " + errStr
	for _, m := range []string{
		"-128:", "User canceled", "user canceled", "errAEEventNotPermitted",
		"interaction not allowed", "-9876", "authorization denied",
	} {
		if strings.Contains(combined, m) {
			return true
		}
	}
	return false
}
