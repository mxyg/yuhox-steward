//go:build unix

package execx

// 这一层的存在理由见 execx.go 里 Real.Run 那段注释：CommandContext 只杀直接儿子，
// 管道里的孙子进程会握着 stdout 不放，于是所有"预算"都变成纸面上的。
// unix 上把儿子放进新进程组，到点整组一起掀。

import (
	"os/exec"
	"syscall"
)

func placeInNewProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup 杀的是整个组（负号那一位是进程组号，等于儿子的 pid）。
// 儿子已经没了就返回 nil：调用方（cmd.Cancel）只关心"管子有没有松开"。
func killProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}
