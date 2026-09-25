// Package action 是「对机器动过的手」的登记处（规格 §4）。
//
// 它存在的唯一理由：合盖保护要在系统里留下一个非自然的取值（SleepDisabled=1），
// 一旦进程在"改了还没还原"的窗口里死掉，那个值会留在 1，机器就会醒着待在包里跑到没电。
// 所以每次动手都必须先落一条 intent，收尾必须闭合；下次启动第一件事是扫未闭合的。
package action

import "time"

type State string

const (
	Intent     State = "intent"
	Applied    State = "applied"
	Verified   State = "verified"
	RolledBack State = "rolled-back"
	Abandoned  State = "abandoned"
)

// 已闭合 = 这条动作不再欠机器一次还原。
// 注意 applied 不算闭合：值可能正留在 1。
func (s State) Settled() bool {
	return s == Verified || s == RolledBack || s == Abandoned
}

type Record struct {
	ID         string    `json:"id"`
	Capability string    `json:"capability"`
	Intent     string    `json:"intent"`
	Before     string    `json:"before"`
	Cmd        string    `json:"cmd"`
	Verify     string    `json:"verify"`
	Rollback   string    `json:"rollback"`
	State      State     `json:"state"`
	TS         time.Time `json:"ts"`
}
