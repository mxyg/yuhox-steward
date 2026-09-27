//go:build windows

package execx

// windows 这一路只杀儿子本身，杀不掉管道里的孙子（苹果/unix 那个进程组掀法在 Windows 上
// 要换成 job object，这里没做）。**现状是已知的缺口，不是"已经一样准"**：
// 走管道的预算在 Windows 上仍然可能等到底。这一条写在这里，是因为它必须被看见，
// 而不是等哪天有人拿 Windows 的耗时数据当准的时候再被发现。

import (
	"os/exec"
)

func placeInNewProcessGroup(_ *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
