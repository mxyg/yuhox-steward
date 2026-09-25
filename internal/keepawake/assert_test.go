package keepawake

import (
	"errors"
	"testing"
)

// 这里的 fake 喂给的是生产逻辑（holder.Hold），不是测试自己的桩：
// "同模式不许叠第二个断言、换模式必须先撤后建"这条规则只写一遍，平台各供 create/destroy。
type fake struct {
	holds      []Mode
	releases   int
	createErr  error
	destroyErr error
}

func (f *fake) create(m Mode) (uint32, error) {
	if f.createErr != nil {
		return 0, f.createErr
	}
	f.holds = append(f.holds, m)
	return uint32(len(f.holds) + 100), nil
}

func (f *fake) destroy(uint32) error {
	if f.destroyErr != nil {
		return f.destroyErr
	}
	f.releases++
	return nil
}

func newFake() (*fake, *holder) {
	f := &fake{}
	return f, &holder{create: f.create, destroy: f.destroy}
}

func TestHoldIsIdempotentPerMode(t *testing.T) {
	f, h := newFake()
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	if len(f.holds) != 1 {
		t.Fatalf("同模式重复 Hold 该只建一次（叠了就关不干净）：%v", f.holds)
	}
	if err := h.Hold(ModeDisplayAndSystem); err != nil {
		t.Fatal(err)
	}
	if len(f.holds) != 2 || f.releases != 1 {
		t.Fatalf("换模式该先撤旧再建新：holds=%v releases=%d", f.holds, f.releases)
	}
	if h.Mode() != ModeDisplayAndSystem || !h.Held() {
		t.Fatalf("%v %v", h.Mode(), h.Held())
	}
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
	if h.Held() {
		t.Fatal("Release 后仍 Held")
	}
	if f.releases != 2 {
		t.Fatalf("第二次 Release 不许再撤一次：%d", f.releases)
	}
}

// 建不出来就不许装作在保护：Held()/Mode() 必须留在"没有"。
func TestFailedCreateLeavesNoState(t *testing.T) {
	f, h := newFake()
	f.createErr = errors.New("IOKit 不给")
	if err := h.Hold(ModeSystemIdle); err == nil {
		t.Fatal("该报错")
	}
	if h.Held() || h.Mode() != ModeNone {
		t.Fatalf("建失败还报成在保护：%v %v", h.Held(), h.Mode())
	}
}

// 撤不掉的时候不许把句柄忘掉：忘了一次，那个断言就要挂到进程死才 release，
// 用户点"关"却还常亮着，是最难查的一种不干净。
func TestFailedDestroyKeepsHandleForRetry(t *testing.T) {
	f, h := newFake()
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	f.destroyErr = errors.New("撤不掉")
	if err := h.Release(); err == nil {
		t.Fatal("该报错")
	}
	if !h.Held() {
		t.Fatal("没撤掉就不许当成已释放（句柄还留着，下次 Release 要能重试）")
	}
	f.destroyErr = nil
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
	if h.Held() {
		t.Fatal("重试后该干净")
	}
}

// Hold(ModeNone) 就是关，界面只需要一个动作。
func TestHoldNoneIsRelease(t *testing.T) {
	f, h := newFake()
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	if err := h.Hold(ModeNone); err != nil {
		t.Fatal(err)
	}
	if h.Held() || f.releases != 1 {
		t.Fatalf("%v %d", h.Held(), f.releases)
	}
}

// 换模式时旧断言撤不掉，就不许再建新的（否则会叠出两个、且第一个永远关不掉）。
func TestModeSwitchAbortsIfOldCannotRelease(t *testing.T) {
	f, h := newFake()
	if err := h.Hold(ModeSystemIdle); err != nil {
		t.Fatal(err)
	}
	f.destroyErr = errors.New("撤不掉")
	if err := h.Hold(ModeDisplayAndSystem); err == nil {
		t.Fatal("该报错")
	}
	if len(f.holds) != 1 {
		t.Fatalf("旧的不去不许建新的：%v", f.holds)
	}
}

func TestModesAreDistinct(t *testing.T) {
	if ModeSystemIdle == ModeDisplayAndSystem || ModeNone == ModeSystemIdle {
		t.Fatal("Mode 常量撞了")
	}
}
