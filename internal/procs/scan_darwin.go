//go:build darwin

package procs

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// psArgs 是这台机器（macOS 15.6 / BSD ps）实测过的列布局：
// 自由文本（lstart、args）一律排在数字之后、且 args 收尾 —— args 是最后一列
// 才能整体取走，中间的列才可以用固定形状锁死。comm= 列被内核截到 16 字符、
// 时而全路径时而 basename，是现成的歧源，索性不要它。
// 常量 psFormat 在 parse.go。-ww 关掉 ps 自己的行宽截断（不加的话 args 会按终端宽度被切，pipe 场景实测
// 也会切，切了就是假话）。
// Scan 跑一次 ps 采集全表。一条都没解析出来 = error（见 ParsePs 的口径）。
// runErr 与解析结果各论各的：ps 退出码不判断成功与否（execx 的立论），
// 但「进程报错却吐了半张表」必须留在 Errors 里，让界面知道这轮有疑。
func Scan(ctx context.Context, r execx.Runner) (Snapshot, error) {
	out, stderr, runErr := r.Run(ctx, "ps", "-axww", "-o", psFormat)
	procs, dropped, perr := parsePsLines(out)
	if perr != nil {
		if runErr != nil {
			return Snapshot{}, fmt.Errorf("ps 这一路读不到（%w），输出也解析不出（%v），stderr：%s",
				runErr, perr, strings.TrimSpace(stderr))
		}
		return Snapshot{}, perr
	}
	s := Snapshot{Procs: procs}
	if dropped > 0 {
		s.Errors = append(s.Errors, fmt.Sprintf(
			"ps 输出里有 %d 行没能完整解析（多半是 args 内嵌换行），已丢弃 —— 它们不在返回的表里，别当成「没这个进程」", dropped))
	}
	if runErr != nil {
		s.Errors = append(s.Errors, fmt.Sprintf(
			"ps 进程返回了错误（%v，stderr：%s），但输出解析出了 %d 条 —— 表若看着短，先怀疑这一路",
			runErr, strings.TrimSpace(stderr), len(procs)))
	}
	return s, nil
}
