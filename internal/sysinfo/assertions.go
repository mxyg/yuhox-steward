package sysinfo

import (
	"context"
	"regexp"
	"strconv"
	"strings"
)

// Assertion 是 `pmset -g assertions` 里"Listed by owning process"的一条进程断言。
//
// 它存在的理由只有一个：常亮这件事的真实凭据在系统侧，不在我们进程的内存里。
// 另一个进程（CLI、界面）要能说"常亮确实生效了/没生效"，只能来读这张表。
type Assertion struct {
	PID     int    `json:"pid"`
	Process string `json:"process"`
	Elapsed string `json:"elapsed"`
	Type    string `json:"type"`
	Named   string `json:"named"`
}

// IOKit 的断言类型名，`pmset -g assertions` 里就是这两个字面值。
const (
	AssertPreventUserIdleSystemSleep  = "PreventUserIdleSystemSleep"
	AssertPreventUserIdleDisplaySleep = "PreventUserIdleDisplaySleep"
)

// reAssertion 只认带 [0x句柄] + 时长 + named: 的进程断言行。
// Kernel Assertions 那段（id=580 level=255 0x100=MAGICWAKE ...）形状不同，天然不会被吃进来——
// 吃进来的话"我们的断言数"会凭空多几条，那正是要拿来判定的数字。
var reAssertion = regexp.MustCompile(
	`pid (\d+)\(([^)]*)\):\s*\[0x[0-9a-f]+\]\s+(\S+)\s+(\w+)\s+named:\s*"([^"]*)"`)

func Assertions(out string) []Assertion {
	var list []Assertion
	for _, line := range strings.Split(out, "\n") {
		m := reAssertion.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		list = append(list, Assertion{
			PID: pid, Process: m[2], Elapsed: m[3], Type: m[4], Named: m[5],
		})
	}
	return list
}

// HeldBy 按断言名前缀找我们那几条。prefix 由调用方给（keepawake 才是名字的归属方），
// 这里不写死产品文案，免得两个包各存一份措辞。
func HeldBy(as []Assertion, prefix string) []Assertion {
	var mine []Assertion
	for _, a := range as {
		if prefix != "" && strings.HasPrefix(a.Named, prefix) {
			mine = append(mine, a)
		}
	}
	return mine
}

func (p Probe) PMSetGAssertions(ctx context.Context) (string, error) {
	return p.out(ctx, Pmset, "-g", "assertions")
}

func (p Probe) AssertionsNow(ctx context.Context) ([]Assertion, error) {
	s, err := p.PMSetGAssertions(ctx)
	return Assertions(s), err
}
