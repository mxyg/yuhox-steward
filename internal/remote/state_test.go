package remote

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 定态文件是 serve 与 status/stop（以及后续 Electron IPC）之间的契约，形状要钉住。
func TestStateFileRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run", "remote.json")
	st := StateFile{PID: 12345, Port: 52888, Addr: "192.168.1.8", Code: "654321", StartedAt: time.Now()}
	if err := SaveState(path, st); err != nil {
		t.Fatal(err)
	}
	// 0600：里面带着配对码，同机其它用户不许读。
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("定态文件应 0600，得到 %v", fi.Mode().Perm())
	}
	got, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.PID != st.PID || got.Port != st.Port || got.Addr != st.Addr || got.Code != st.Code {
		t.Fatalf("定态回读不一致：got %+v want %+v", got, st)
	}
}

func TestLoadStateMissing(t *testing.T) {
	if _, err := LoadState(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("没在跑必须报错，不许静默当成空状态")
	}
	// 坏文件也不许当成"在跑"。
	p := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(p, []byte("{garbage"), 0o600)
	if _, err := LoadState(p); err == nil {
		t.Fatal("坏定态必须报错")
	}
}

func TestRemoveState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "remote.json")
	if err := SaveState(path, StateFile{PID: 1, Port: 2}); err != nil {
		t.Fatal(err)
	}
	RemoveState(path)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("摘除后不该再存在")
	}
}

func TestProcessAlive(t *testing.T) {
	if ProcessAlive(0) || ProcessAlive(-1) {
		t.Fatal("非法 pid 不许报活着")
	}
	self := os.Getpid()
	if !ProcessAlive(self) {
		t.Fatalf("自己（pid %d）应该活着", self)
	}
}
