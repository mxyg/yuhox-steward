package caps

import (
	"strings"
	"testing"
)

func TestBuild计数与排序(t *testing.T) {
	groups := []Group{
		{Code: "J", Name: "安全", Level: LevelBuilt},
		{Code: "A", Name: "运行与守护", Level: LevelBuilt},
		{Code: "H", Name: "桌面与窗口", Level: LevelUnsupported},
		{Code: "B", Name: "进程与启动项", Level: LevelAbsent},
		{Code: "S", Name: "基础采样", Level: LevelPartial},
	}
	rep := Build(Platform{OSName: "macOS", OSVersion: "15.6", Arch: "arm64", Shell: "测试壳"}, groups)
	if rep.Built != 2 || rep.Partial != 1 || rep.Absent != 1 || rep.Unsupported != 1 {
		t.Fatalf("四档计数不对：built=%d partial=%d absent=%d unsupported=%d",
			rep.Built, rep.Partial, rep.Absent, rep.Unsupported)
	}
	// 按 Code 排序：界面照这个序铺，字典序稳定可考。
	if rep.Groups[0].Code != "A" || rep.Groups[len(rep.Groups)-1].Code != "S" {
		t.Fatalf("排序不对：第一组 %s、最后一组 %s", rep.Groups[0].Code, rep.Groups[len(rep.Groups)-1].Code)
	}
}

func TestLine必须说出平台与未做(t *testing.T) {
	rep := Build(Platform{OSName: "macOS", OSVersion: "15.6", Arch: "arm64", Shell: "菜单栏 + 主窗口"},
		[]Group{
			{Code: "A", Name: "运行与守护", Level: LevelBuilt},
			{Code: "H", Name: "桌面与窗口", Level: LevelUnsupported},
			{Code: "B", Name: "进程与启动项", Level: LevelAbsent},
		})
	for _, want := range []string{"macOS 15.6", "菜单栏 + 主窗口", "这一版没做", "能力矩阵"} {
		if !strings.Contains(rep.Line, want) {
			t.Fatalf("line 里没有 %q：%s", want, rep.Line)
		}
	}
	// 版本读不到就整段不出现：平台与架构照实印，中间不许插一个编出来的版本号。
	rep2 := Build(Platform{OSName: "Windows", Arch: "amd64", Shell: "托盘 + 主窗口"},
		[]Group{{Code: "A", Name: "运行与守护", Level: LevelAbsent}})
	if !strings.Contains(rep2.Line, "Windows（amd64）") {
		t.Fatalf("版本空着时 line 形状不对：%s", rep2.Line)
	}
}
