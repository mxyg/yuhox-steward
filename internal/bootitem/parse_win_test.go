package bootitem

// 这批夹具的出处：
//   testdata/schtasks_win.csv —— 按 `schtasks /query /fo csv` 的真机形状构造
//   （本仓库没有 Windows 真机，形状取自微软文档与常见输出；表头文字随系统语言变，
//   位置才是契约，所以解析按列序号取、不按表头名匹配）。真机抓回的原始字节
//   回来后应原样替换进 testdata 并补出处。
//   testdata/sc_query_win.txt —— 按 `sc query type= own state= all` 的
//   真机形状构造（SERVICE_NAME/DISPLAY_NAME/STATE 三行 + 括号续行 + 空行分块）。

import (
	"os"
	"strings"
	"testing"
)

func mustRead(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读夹具失败：%v", err)
	}
	return string(b)
}

func TestParseSchtasksCSV(t *testing.T) {
	items, err := ParseSchtasksCSV(mustRead(t, "schtasks_win.csv"))
	if err != nil {
		t.Fatalf("不该报错：%v", err)
	}
	if len(items) != 4 {
		t.Fatalf("要 4 条，拿到 %d 条：%+v", len(items), items)
	}
	// \Microsoft\ 前缀 → 系统域；其余 → 用户域
	if items[0].Scope != "system" || items[0].Label != "Microsoft\\Windows\\Sysmain\\WsappSync" {
		t.Errorf("第一条应是系统域的 WsappSync：%+v", items[0])
	}
	if items[1].Scope != "user" || items[1].Label != "AutoUpdate" {
		t.Errorf("第二条应是用户域的 AutoUpdate：%+v", items[1])
	}
	// 命令行里的 token 必须在解析层就被隐去（口径与 darwin 同族）
	if strings.Contains(items[1].Program, "abc123") {
		t.Errorf("token 没有脱敏：%q", items[1].Program)
	}
	if !strings.Contains(items[1].Note, "凭证类参数") {
		t.Errorf("脱敏了必须说明：%q", items[1].Note)
	}
	// CSV 引号里嵌引号的命令要原样解析出来
	if items[2].Program != `"C:\Program Files\App\run helper.exe" --flag` {
		t.Errorf("带引号命令解析错：%q", items[2].Program)
	}
	// 空命令行：Program 空、Note 要说实话
	if items[3].Program != "" {
		t.Errorf("空命令应为空串：%q", items[3].Program)
	}
}

func TestParseSchtasksCSVHeaderOnly(t *testing.T) {
	if _, err := ParseSchtasksCSV("\"HostName\",\"TaskName\"\r\n"); err == nil {
		t.Fatal("只有表头要报错（按读不到处理），不该当成「没有计划任务」")
	}
	if _, err := ParseSchtasksCSV(""); err == nil {
		t.Fatal("空输出要报错")
	}
}

func TestParseScQuery(t *testing.T) {
	items, err := ParseScQuery(mustRead(t, "sc_query_win.txt"))
	if err != nil {
		t.Fatalf("不该报错：%v", err)
	}
	if len(items) != 3 {
		t.Fatalf("要 3 条，拿到 %d 条：%+v", len(items), items)
	}
	byName := map[string]Item{}
	for _, it := range items {
		byName[it.Label] = it
	}
	sp := byName["Spooler"]
	if sp.Loaded == nil || !*sp.Loaded {
		t.Errorf("Spooler RUNNING，Loaded 应为 true：%+v", sp)
	}
	if sp.Scope != "system" || sp.Writable {
		t.Errorf("服务一律系统域、只报告：%+v", sp)
	}
	ws := byName["WSearch"]
	if ws.Loaded == nil || *ws.Loaded {
		t.Errorf("WSearch STOPPED，Loaded 应为 false：%+v", ws)
	}
	nl := byName["Netlogon"]
	if nl.Loaded != nil {
		t.Errorf("START_PENDING 是过渡态，Loaded 必须是 nil（不许塌成没在跑）：%+v", nl)
	}
	if !strings.Contains(nl.Note, "过渡态") {
		t.Errorf("过渡态要在 Note 里说清：%q", nl.Note)
	}
	if !strings.Contains(sp.Note, "显示名：Print Spooler") {
		t.Errorf("显示名要进 Note：%q", sp.Note)
	}
}

func TestParseScQueryGarbage(t *testing.T) {
	if _, err := ParseScQuery("随便一段没有 SERVICE_NAME 的输出\n"); err == nil {
		t.Fatal("认不出服务要报错（按读不到处理）")
	}
}

func TestBuildRunItems(t *testing.T) {
	items := BuildRunItems(`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "user", map[string]string{
		"OneDrive":         `"C:\Users\a\AppData\Local\Microsoft\OneDrive\OneDrive.exe" /background`,
		"MyUpdater":        `C:\Tools\upd.exe --token=abc123`,
		"EmptyValue":       "",
		"WeChatActivated2": `C:\...\WeChat\WeChat.exe --activated`,
	})
	if len(items) != 4 {
		t.Fatalf("要 4 条，拿到 %d 条", len(items))
	}
	for _, it := range items {
		if it.Kind != "runKey" {
			t.Errorf("kind 要是 runKey：%+v", it)
		}
		if it.RunAtLoad != true {
			t.Errorf("Run 键就是登录时跑，RunAtLoad 要是 true：%+v", it)
		}
		if it.Loaded != nil {
			t.Errorf("Run 键没有「在不在跑」的回读路，Loaded 必须 nil：%+v", it)
		}
		if !it.Writable {
			t.Errorf("user 域的 Run 键值用户自己改得动：%+v", it)
		}
	}
	byName := map[string]Item{}
	for _, it := range items {
		byName[it.Label] = it
	}
	if !strings.Contains(byName["MyUpdater"].Note, "凭证类参数") {
		t.Errorf("token 脱敏要留说明：%q", byName["MyUpdater"].Note)
	}
	if strings.Contains(byName["MyUpdater"].Program, "abc123") {
		t.Errorf("token 没有脱敏：%q", byName["MyUpdater"].Program)
	}
	if !strings.Contains(byName["EmptyValue"].Note, "值是空的") {
		t.Errorf("空值要如实说明：%q", byName["EmptyValue"].Note)
	}
	if !strings.HasSuffix(byName["OneDrive"].Path, `\OneDrive`) {
		t.Errorf("Path 要是 键路径+值名：%q", byName["OneDrive"].Path)
	}

	// 系统域：可改必须为 false
	sys := BuildRunItems(`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "system", map[string]string{"X": "a.exe"})
	if len(sys) != 1 || sys[0].Writable {
		t.Errorf("HKLM 是系统域，Writable 必须 false：%+v", sys)
	}
}

func TestRunBackupRoundtrip(t *testing.T) {
	cases := []struct {
		key, name string
		val       backedValue
	}{
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "OneDrive", backedValue{regSz, []byte(`"C:\Users\a\OneDrive.exe" /background`)}},
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "带 空格=等号", backedValue{regExpandSz, []byte("%APPDATA%\\tool.exe")}},
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\RunOnce`, "Bin", backedValue{regBinary, []byte{0, 1, 2, 250, 255}}},
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "Dword", backedValue{regDword, []byte{1, 0, 0, 0}}},
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "Qword", backedValue{regQword, []byte{1, 2, 3, 4, 5, 6, 7, 8}}},
		{`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "引号\"内嵌", backedValue{regSz, []byte("data \"with\" quotes")}},
	}
	for _, c := range cases {
		line := runBackupText(c.key, c.name, c.val)
		if !strings.HasPrefix(line, runBackupPrefix) {
			t.Fatalf("备份行要带前缀：%q", line)
		}
		got, ok := parseRunBackup(line)
		if !ok {
			t.Fatalf("解码失败：%q", line)
		}
		if got.key != c.key || got.name != c.name {
			t.Errorf("key/name 往返不一致：want %q/%q got %q/%q", c.key, c.name, got.key, got.name)
		}
		if got.val.typ != c.val.typ || string(got.val.data) != string(c.val.data) {
			t.Errorf("值往返不一致：want typ=%d data=%q got typ=%d data=%q",
				c.val.typ, c.val.data, got.val.typ, got.val.data)
		}
	}
}

func TestParseRunBackupRejectsGarbage(t *testing.T) {
	for _, s := range []string{
		"",
		runBackupPrefix,
		runBackupPrefix + "key=HKCU\\x name=\"a\"",
		runBackupPrefix + "key=HKCU\\x name=\"a\" type=REG_UNKNOWN data=\"v\"",
		runBackupPrefix + "key=HKCU\\x name=\"a\" type=REG_SZ",
	} {
		if _, ok := parseRunBackup(s); ok {
			t.Errorf("这句不该解得出来：%q", s)
		}
	}
}
