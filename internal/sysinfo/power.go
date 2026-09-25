// Package sysinfo 把 macOS 电源相关的原始输出解析成可判定的值。
//
// 全部是纯函数：输入字节来自这台机器真实抓回来的输出（见 power_test.go 里的
// fixture），不碰 IO。带 IO 的只有末尾的 Probe，它只负责"跑一条命令、把 stdout 交回去"。
package sysinfo

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// root 半边（osascript 提权起的那一半）PATH 只有 /bin:/sbin:/usr/bin:/usr/sbin，
// 日常那串 pyenv/homebrew 都不在里面，所以一律绝对路径。
const (
	Pmset     = "/usr/bin/pmset"
	Ioreg     = "/usr/sbin/ioreg"
	Osascript = "/usr/bin/osascript"
	Launchctl = "/bin/launchctl"
)

var (
	reSleepDisabled = regexp.MustCompile(`(?m)^\s*SleepDisabled\s+(\d+)\s*$`)
	reClamshell     = regexp.MustCompile(`"AppleClamshellState"\s*=\s*(Yes|No)`)
	reBattery       = regexp.MustCompile(`(\d+)%`)
	reSleepEvent    = regexp.MustCompile(`(?m)^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\s+([+-]\d{4})\s+Sleep\b.*due to 'Clamshell Sleep'`)
)

// SleepDisabled 解析 `pmset -g` 的 SleepDisabled 取值。
//
// 缺键视为 0：macOS 26 arm64 上取值为 0 时 `pmset -g` 可能整行不打印这个键，
// 所以"读不到"和"读到 0"在这里是同一个安全方向——都不许当作"保护中"。
func SleepDisabled(out string) int {
	m := reSleepDisabled.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

// ClamshellClosed 只认 AppleClamshellState；隔壁那行 AppleClamshellCausesSleep 在
// Apple Silicon 上是不可当依据的残留字段。读不到一律当作"没合"——反过来会误触发补睡。
func ClamshellClosed(out string) bool {
	m := reClamshell.FindStringSubmatch(out)
	return m != nil && m[1] == "Yes"
}

// PowerReading 读不到电量返回 pct=-1；调用方必须按保守处理（宁可不承诺长时间）。
func PowerReading(out string) (onAC bool, pct int) {
	onAC = strings.Contains(out, "'AC Power'")
	m := reBattery.FindStringSubmatch(out)
	if m == nil {
		return onAC, -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return onAC, -1
	}
	return onAC, n
}

// Thermal 返回 warned=系统已记录热告警、readable=这台机器肯不肯告诉我们。
//
// 本机（M4 Max）三行全是 "No … recorded"，也就是 readable=false —— 温度守卫
// 在它上面只能兜底，界面不许宣称"正在看温度"。
func Thermal(out string) (warned, readable bool) {
	low := strings.ToLower(out)
	if !strings.Contains(low, "thermal warning level has been recorded") {
		return false, false
	}
	if strings.Contains(low, "no thermal warning level has been recorded") {
		return false, false
	}
	return true, true
}

const eventLayout = "2006-01-02 15:04:05"

// ClamshellSleepEvents 按日志自带时间戳落窗计数，不用"事后总数 − 基线"——
// 隔一小时重算时，增量口径会把窗口外的其它睡眠也算进来。
// from/to 为零值表示该侧不设界。时区取日志自己印的那个，不依赖进程本地时区。
func ClamshellSleepEvents(log string, from, to time.Time) int {
	n := 0
	for _, m := range reSleepEvent.FindAllStringSubmatch(log, -1) {
		off, err := parseOffset(m[2])
		if err != nil {
			continue
		}
		ts, err := time.ParseInLocation(eventLayout, m[1], time.FixedZone("pmset", off))
		if err != nil {
			continue
		}
		if (from.IsZero() || !ts.Before(from)) && (to.IsZero() || !ts.After(to)) {
			n++
		}
	}
	return n
}

func parseOffset(s string) (int, error) {
	sign := 1
	if strings.HasPrefix(s, "-") {
		sign = -1
	}
	digits := strings.TrimLeft(strings.TrimPrefix(s, "+"), "-")
	if len(digits) != 4 {
		return 0, strconv.ErrSyntax
	}
	h, err := strconv.Atoi(digits[:2])
	if err != nil {
		return 0, err
	}
	mm, err := strconv.Atoi(digits[2:])
	if err != nil {
		return 0, err
	}
	return sign * (h*3600 + mm*60), nil
}

type Probe struct{ R execx.Runner }

func (p Probe) out(ctx context.Context, name string, args ...string) (string, error) {
	stdout, _, err := p.R.Run(ctx, name, args...)
	return stdout, err
}

func (p Probe) PMSetG(ctx context.Context) (string, error) { return p.out(ctx, Pmset, "-g") }

// PMSetGLog 本机一次约 10 秒：调用方只许抓一次快照，多个计数从同一份里数。
// 另外 `pmset -g thermlog` 是流式、永不返回，绝对不许调。
func (p Probe) PMSetGLog(ctx context.Context) (string, error) { return p.out(ctx, Pmset, "-g", "log") }

func (p Probe) SleepDisabledNow(ctx context.Context) (int, error) {
	s, err := p.PMSetG(ctx)
	return SleepDisabled(s), err
}

func (p Probe) LidClosed(ctx context.Context) (bool, error) {
	s, err := p.out(ctx, Ioreg, "-r", "-k", "AppleClamshellState", "-d", "1")
	return ClamshellClosed(s), err
}

func (p Probe) Power(ctx context.Context) (bool, int, error) {
	s, err := p.out(ctx, Pmset, "-g", "batt")
	onAC, pct := PowerReading(s)
	return onAC, pct, err
}

func (p Probe) ThermalStatus(ctx context.Context) (bool, bool, error) {
	s, err := p.out(ctx, Pmset, "-g", "therm")
	w, r := Thermal(s)
	return w, r, err
}
