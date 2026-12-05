//go:build darwin

package caps

import (
	"context"
	"runtime"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/hardware"
)

// Groups 按编译进来的平台给组表。调用方（CLI、界面）不做 GOOS 判断 ——
// 判断在这包里，平台各自的表在各自的平台文件里。
func Groups() []Group { return DarwinGroups() }

// groups_darwin 表与 docs/能力矩阵.md 一一对照。改这里的每一行都要能在
// 能力矩阵里找到出处；反过来矩阵里落了一组新能力，也要回来把档位改掉。
// 现状（2026-11-26）：核心的十组只对 macOS 编出了实现，别的 GOOS 全是 stub。
func DarwinGroups() []Group {
	return []Group{
		{Code: "A", Name: "运行与守护", Key: "status/lid/keepawake", Level: LevelBuilt,
			Note: "合盖保护三态、常亮断言、动作台账；界面不含业务判定"},
		{Code: "B", Name: "进程与启动项", Key: "procs/boot", Level: LevelBuilt,
			Note: "按应用归组、残留与孤儿、启动项扫与启停（用户域）"},
		{Code: "C", Name: "空间与垃圾", Key: "disk/extensions", Level: LevelBuilt,
			Note: "编目、大文件、重复候选、快照、移入废纸篓；浏览器扩展盘点（五家 Chromium，只报不动手）"},
		{Code: "D", Name: "应用与卸载", Key: "apps", Level: LevelBuilt,
			Note: "四个安装位置实扫、卸载残留编目"},
		{Code: "E", Name: "网络", Key: "net", Level: LevelBuilt,
			Note: "连接表、监听口、DNS 与代理、谁在走流量（只读）"},
		{Code: "F", Name: "体检", Key: "check", Level: LevelBuilt,
			Note: "八条便宜判据，只判不修"},
		{Code: "G", Name: "界面与悬浮球", Level: LevelBuilt,
			Note: "开机常驻、悬浮球、深浅色；这些是 macOS 壳自己的能力，别的壳各是各的"},
		{Code: "H", Name: "桌面与窗口", Key: "windows/tray", Level: LevelBuilt,
			Note: "窗口清单、菜单栏盘点与图标隐藏（辅助功能）、托盘那一格 macOS 叫菜单栏"},
		{Code: "I", Name: "硬件与外设", Key: "hw", Level: LevelBuilt,
			Note: "机器身份、电池、盘、唤醒源、外设（system_profiler 七类）"},
		{Code: "J", Name: "安全", Key: "security", Level: LevelBuilt,
			Note: "五道防线、常驻账、签名；只摊开不动手"},
		{Code: "S", Name: "基础采样", Key: "stats/history", Level: LevelBuilt,
			Note: "CPU/内存/交换/网速/磁盘与每进程排行"},
	}
}

// Detect 问系统要「我是谁、跑在哪」。sw_vers 塌了就把版本空着 ——
// 平台与架构是编译期事实，版本是读出来的，两件事分开塌。
func Detect(ctx context.Context, r execx.Runner) Platform {
	p := Platform{
		GOOS:   runtime.GOOS,
		OSName: "macOS",
		Arch:   runtime.GOARCH,
		Shell:  "菜单栏常驻（NSStatusItem）+ 主窗口，另有悬浮性能球",
	}
	if _, ver, _, err := ParseOSVersion(ctx, r); err == nil {
		p.OSVersion = ver
	}
	return p
}

// ParseOSVersion 走 sw_vers，解析复用 internal/hardware 那一份 ——
// 同一个系统的同一个问题不许有两把尺子。
func ParseOSVersion(ctx context.Context, r execx.Runner) (product, version, build string, err error) {
	out, _, err := r.Run(ctx, "/usr/bin/sw_vers")
	if err != nil {
		return "", "", "", err
	}
	return hardware.ParseSwVers(out)
}
