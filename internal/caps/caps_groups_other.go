package caps

// 非 darwin 平台的组表。这一文件不带 GOOS 标签：capabilities 命令在哪个平台
// 都要能编（darwin 编译时 default 分支也引用它），档位如实写「未做」，
// 不许借 macOS 的表充数 —— 这正是立这一包的理由：换一个系统，界面与功能就换一套。
// 每一行都要能在 docs/能力矩阵.md 里找到出处。

func OtherGroups() []Group {
	return []Group{
		{Code: "S", Name: "基础采样", Key: "stats/history", Level: LevelPartial,
			Note: "Windows 与 Linux 暂只到磁盘剩余（能力矩阵「机器实采」行）；其余一路没编"},
		{Code: "A", Name: "运行与守护", Level: LevelAbsent, Note: "平台做得到；Windows 走注册表/电源 API，待真机验证"},
		{Code: "B", Name: "进程与启动项", Level: LevelAbsent, Note: "平台做得到；Windows 的进程与启动项形状与 macOS 不同"},
		{Code: "C", Name: "空间与垃圾", Key: "disk/move/extensions", Level: LevelPartial,
			Note: "C 盘搬家（move：盘点+搬+链接）与浏览器扩展盘点（extensions）已编；编目/大文件/回收那半没编；Windows 侧真机未验"},
		{Code: "D", Name: "应用与卸载", Level: LevelAbsent, Note: "平台做得到"},
		{Code: "E", Name: "网络", Level: LevelAbsent, Note: "平台做得到"},
		{Code: "F", Name: "体检", Level: LevelAbsent, Note: "平台做得到；Windows 还有驱动与运行库修复那半"},
		{Code: "G", Name: "界面与悬浮球", Level: LevelAbsent,
			Note: "各平台壳各是各的：Windows 是托盘 + 主窗，悬浮球与菜单栏没有对应物"},
		{Code: "H", Name: "桌面与窗口", Level: LevelUnsupported,
			Note: "Windows 托盘图标不开放公开显隐手段（矩阵 ✗ 行）；这组在 macOS 叫菜单栏"},
		{Code: "I", Name: "硬件与外设", Level: LevelAbsent, Note: "平台做得到"},
		{Code: "J", Name: "安全", Key: "security", Level: LevelAbsent, Note: "平台做得到；五道防线在 Windows 是另一套（Defender、UAC…）；浏览器扩展盘点归 C 组那一路"},
	}
}
