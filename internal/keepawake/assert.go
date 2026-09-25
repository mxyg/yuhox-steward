// Package keepawake 是 §2.1「防自动休眠 / 屏幕常亮」。
//
// 它走 IOKit 电源断言，不提权、不装服务。一条安全性质决定了整个设计：
// 断言挂在活进程上，进程一死苹果自己收 —— 核心崩了不许留下一台永不休眠的机器。
package keepawake

import "fmt"

type Mode int

// ReasonPrefix 是断言在系统侧（`pmset -g assertions`）的可辨识前缀。
// 别的进程要判定"常亮到底生效没有"，只能拿这个名字去系统里认——所以它是产品字，
// 也必须和 darwin.go 里那两条 reason 同源，不许两处各写一份。
const ReasonPrefix = "Yuhox Steward"

const (
	ModeNone Mode = iota
	ModeSystemIdle
	ModeDisplayAndSystem
)

type Holder interface {
	Hold(mode Mode) error
	Release() error
	Held() bool
	Mode() Mode
}

// holder 是平台无关的那一半状态机。规则只在这里写一遍：
// 同一个模式重复 Hold 不叠第二个断言；换模式必须先撤旧的再建新的；
// 撤不掉就不许忘掉句柄，也不许接着建新的一一否则界面上"关了"而系统里还亮着。
type holder struct {
	create  func(Mode) (uint32, error)
	destroy func(uint32) error
	mode    Mode
	handle  uint32
}

func (h *holder) Hold(m Mode) error {
	if m == ModeNone {
		return h.Release()
	}
	if h.mode == m && h.handle != 0 {
		return nil // 幂等
	}
	if h.mode != ModeNone || h.handle != 0 {
		if err := h.Release(); err != nil {
			return fmt.Errorf("换模式前撤不掉旧断言：%w", err)
		}
	}
	id, err := h.create(m)
	if err != nil {
		return err
	}
	h.handle, h.mode = id, m
	return nil
}

func (h *holder) Release() error {
	if h.handle == 0 {
		h.mode = ModeNone
		return nil // 没持有过，重复 Release 不算错
	}
	if err := h.destroy(h.handle); err != nil {
		return err
	}
	h.handle, h.mode = 0, ModeNone
	return nil
}

func (h *holder) Held() bool { return h.handle != 0 }

func (h *holder) Mode() Mode { return h.mode }
