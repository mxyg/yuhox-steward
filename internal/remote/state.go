package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// StateFile 是 serve 进程落在磁盘上的服务定态（run/remote.json，0600）。
//
// 为什么要有它：serve 是前台长跑进程，而 `steward remote status/stop` 是另开的
// 短命进程 —— 两个进程之间的契约就是这一份文件 + 一个 SIGTERM。
// Electron 主进程后续按 docs/design/remote-IPC-契约.md 接线时也读同一份。
type StateFile struct {
	PID       int       `json:"pid"`
	Port      int       `json:"port"`
	Addr      string    `json:"addr"`
	Code      string    `json:"code"`
	StartedAt time.Time `json:"startedAt"`
}

// SaveState 原子写（临时文件 + rename），权限 0600：里面带着配对码，
// 同机其它用户不许读。
func SaveState(path string, st StateFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadState 读服务定态。没在跑（文件不存在）返回 os.ErrNotExist 包着的错误。
func LoadState(path string) (StateFile, error) {
	var st StateFile
	b, err := os.ReadFile(path)
	if err != nil {
		return st, fmt.Errorf("没读到远程服务定态：%w", err)
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, fmt.Errorf("远程服务定态读坏了：%w", err)
	}
	if st.PID == 0 || st.Port == 0 {
		return st, errors.New("远程服务定态缺 pid/port，视为没在跑")
	}
	return st, nil
}

// RemoveState 摘掉定态文件（serve 退出时清；找不到不算错）。
func RemoveState(path string) {
	_ = os.Remove(path)
}

// ProcessAlive 用信号 0 探活：不杀进程、只问"还在不在"。
// 权限不够（不是自己起的进程）也按活着处理——宁可多问一句，不误报停服。
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// PortRefused 探一眼监听端口还在不在接客。只有「连接被拒」才算服务真停——
// 定态里的进程活着、端口却不收连接，就是「停服了但定态没摘」的实况
// （连错 5 次自动停服就是这个形状）。超时/网络错不算停：宁可存疑，不误判。
// 返回 true 表示实况是「端口已不接客，定态作废」。
func PortRefused(addr string, port int) bool {
	if port <= 0 {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, strconv.Itoa(port)), 1500*time.Millisecond)
	if err != nil {
		return errors.Is(err, syscall.ECONNREFUSED)
	}
	_ = c.Close()
	return false
}
