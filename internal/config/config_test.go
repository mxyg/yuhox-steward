package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 默认值必须是"什么都不开着"，且阈值取保守侧。
func TestZeroValueIsSafe(t *testing.T) {
	c := Default()
	if c.Lid.Enabled || c.KeepAwake.Enabled {
		t.Fatal("默认不许是开着的")
	}
	if !c.Guards.Valid() {
		t.Fatalf("默认阈值不合法：%+v", c.Guards)
	}
}

// 半写坏的文件（崩在写中途）必须退回默认，而不是让守护进程起不来。
func TestLoadToleratesCorruptFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(`{"lid":{"enable`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Lid.Enabled {
		t.Fatal("坏文件当成没开")
	}
	if !c.Guards.Valid() {
		t.Fatalf("坏文件还得把阈值兜回默认：%+v", c.Guards)
	}
}

// 文件不存在是正常首启，不是错误。
func TestLoadMissingFileIsDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Lid.Enabled || !c.Guards.Valid() {
		t.Fatalf("%+v", c)
	}
}

func TestRoundTripKeepsUntil(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	until := time.Now().Add(3 * time.Minute).UTC().Truncate(time.Second)
	c := Default()
	c.Lid = Switch{Enabled: true, Until: until}
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Lid.Enabled || !got.Lid.Until.Equal(until) {
		t.Fatalf("%+v", got.Lid)
	}
	// 写盘不许留下 .tmp，否则读到的就是两份
	if _, err := os.Stat(p + ".tmp"); err == nil {
		t.Fatal("留下了临时文件")
	}
}

// 意图到期就自动视为关 —— 但只改内存里的判读，不许顺手改系统值（那是 root 半边的活）。
func TestExpiredSwitchReadsAsOff(t *testing.T) {
	c := Default()
	c.Lid = Switch{Enabled: true, Until: time.Now().Add(-time.Second)}
	if c.Lid.WantOn(time.Now()) {
		t.Fatal("过期该算关")
	}
	c.Lid.Until = time.Now().Add(time.Minute)
	if !c.Lid.WantOn(time.Now()) {
		t.Fatal("未过期该算想开")
	}
	// 没设到期 = 一直想开（本期产品口径：这一次授权内有效）
	if !(Switch{Enabled: true}).WantOn(time.Now()) {
		t.Fatal("零值到期表示不设上限")
	}
	if (Switch{}).WantOn(time.Now()) {
		t.Fatal("没打开就是没打开")
	}
}

// 数据目录必须落在 ~/Library/Application Support/com.yuhox.steward，
// 而且 run/ 要在里面——root 半边只写那一个子目录。
func TestDataDirLayout(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p := DataDir()
	for _, s := range []string{p.Dir, p.Config, p.Actions, p.Run} {
		if s == "" {
			t.Fatalf("空路径：%+v", p)
		}
	}
	if filepath.Base(p.Dir) != BundleID {
		t.Fatalf("目录名不对：%s", p.Dir)
	}
	if filepath.Dir(p.Config) != p.Dir || filepath.Dir(p.Actions) != p.Dir || filepath.Dir(p.Run) != p.Dir {
		t.Fatalf("三份产物必须同目录：%+v", p)
	}
}
