//go:build darwin

package procs

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

var (
	reFreePct = regexp.MustCompile(`System-wide memory free percentage:\s*(\d+)%`)
	reTotal   = regexp.MustCompile(`The system has (\d+) \((\d+) pages with a page size of (\d+)\)`)
)

// MemoryPressure 取 memory_pressure 的实测口径：苹果自己的
// 「System-wide memory free percentage」行，不做二次加工 ——
// 我们自己攒的口径（free+inactive+speculative）是 internal/stats 的展示口径，
// 两个口径同屏时必须各说各的名字，这里只用苹果那条。
//
// 取不到时 err 必须非空，返回值里的 0 只是 Go 的零值占位，
// 界面必须先判 err、err 非空就印「读不到」——和 internal/stats 同一族规矩。
// note 是把口径说给人看的一句话，含总内存与页大小实数。
func MemoryPressure(ctx context.Context, r execx.Runner) (freePct int, note string, err error) {
	out, stderr, runErr := r.Run(ctx, "memory_pressure")
	pct, n, perr := parseMemoryPressure(out)
	if perr != nil {
		if runErr != nil {
			return 0, "读不到", fmt.Errorf("memory_pressure 这一路读不到（%v），输出也认不出（%v），stderr：%s",
				runErr, perr, strings.TrimSpace(stderr))
		}
		return 0, "读不到", perr
	}
	return pct, n, nil
}

// parseMemoryPressure 是纯函数，吃捕获的 stdout。
func parseMemoryPressure(out string) (int, string, error) {
	m := reFreePct.FindStringSubmatch(out)
	if m == nil {
		return 0, "", errors.New("memory_pressure 输出里没有「System-wide memory free percentage」这一行 —— 按读不到处理")
	}
	pct, err := strconv.Atoi(m[1])
	if err != nil || pct < 0 || pct > 100 {
		return 0, "", fmt.Errorf("memory_pressure 的百分比读成了 %q，不是 0~100 的数", m[1])
	}
	note := "口径：memory_pressure 实测的 System-wide memory free percentage"
	if t := reTotal.FindStringSubmatch(out); t != nil {
		note += fmt.Sprintf("（总内存 %s 字节 = %s 页 × %s 字节/页）", t[1], t[2], t[3])
	} else {
		note += "（总内存那行没认出来，此数仅百分比可信）"
	}
	return pct, note, nil
}
