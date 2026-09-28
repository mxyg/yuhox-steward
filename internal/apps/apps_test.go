package apps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/execx"
)

// noSizes 是给老测试用的那份存档：路径为空 = 每次都当场量、什么都不落盘。
// 这些测试钉的是清单本身，体积缓存的命中与失效由 sizes_test.go 单独钉。
// 每趟新建一个，不许共用一个包级实例：里面那两个计数是会累加的，
// 而"连跑两遍报告一模一样"那一判要的正是每趟各记各的账。
func noSizes() *sizeStore { return newSizeStore("") }

// fixture 描述一个假 bundle：磁盘上只放目录和可执行文件（scan 会 Stat 它们），
// 所有命令输出都从 execx.Fake 注入——测试永远不碰真实机器。
type fixture struct {
	dir      string // .app 目录名
	exec     string // CFBundleExecutable 名；空 = plist 读不到
	path     string
	plist    string // plutil stdout
	plistErr error
	csStderr string // codesign 输出（真机写在 stderr）
	csErr    error
	spctlOut string
	duOut    string
	lipoOut  string
}

func placeApp(t *testing.T, root string, f *fixture) {
	t.Helper()
	f.path = filepath.Join(root, f.dir)
	if err := os.MkdirAll(filepath.Join(f.path, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if f.exec != "" {
		if err := os.WriteFile(filepath.Join(f.path, "Contents", "MacOS", f.exec), []byte("macho"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) results(m map[string]execx.Result) {
	plist := filepath.Join(f.path, "Contents", "Info.plist")
	m[fmt.Sprintf("/usr/bin/plutil -convert json -o - %s", plist)] = execx.Result{Stdout: f.plist, Err: f.plistErr}
	m[fmt.Sprintf("/usr/bin/codesign -dv --verbose=2 %s", f.path)] = execx.Result{Stderr: f.csStderr, Err: f.csErr}
	m[fmt.Sprintf("/usr/sbin/spctl -a -vv %s", f.path)] = execx.Result{Stdout: f.spctlOut, Err: errors.New("exit status 3")}
	m[fmt.Sprintf("/usr/bin/du -sk %s", f.path)] = execx.Result{Stdout: f.duOut}
	if f.exec != "" {
		exe := filepath.Join(f.path, "Contents", "MacOS", f.exec)
		m[fmt.Sprintf("/usr/bin/lipo -archs %s", exe)] = execx.Result{Stdout: f.lipoOut}
	}
}

func healthyFixture(dir, exec, id, name, version string) fixture {
	plist := fmt.Sprintf(`{"CFBundleName":%q,"CFBundleIdentifier":%q,"CFBundleShortVersionString":%q,"CFBundleExecutable":%q}`, name, id, version, exec)
	return fixture{
		dir: dir, exec: exec, plist: plist,
		csStderr: fmt.Sprintf("Identifier=%s\nAuthority=Developer ID Application: Foo (TEAM000)\nSignature size=9059\n", id),
		duOut:    fmt.Sprintf("%d\t%s\n", 200000, dir),
		lipoOut:  "arm64\n",
	}
}

func TestScan_HappyPath(t *testing.T) {
	appsRoot := t.TempDir()
	f := healthyFixture("Foo.app", "Foo", "com.example.foo", "Foo", "1.2.3")
	// 整体换成真机 Audacity 的回读：plist（含 CFBundleExecutable=Wrapper）、
	// codesign stderr、du 输出、lipo 输出。
	f.exec = "Wrapper"
	f.plist = readTestdata(t, "info_plist_audacity.json")
	f.csStderr = readTestdata(t, "codesign_audacity.txt")
	f.duOut = readTestdata(t, "du_audacity.txt")
	f.lipoOut = readTestdata(t, "lipo_universal.txt")
	placeApp(t, appsRoot, &f)

	m := map[string]execx.Result{}
	f.results(m)
	r := &execx.Fake{Results: m}
	rep := scan(context.Background(), r, []root{{dir: appsRoot}}, noSizes())

	if len(rep.Apps) != 1 {
		t.Fatalf("该有 1 个应用，got %d", len(rep.Apps))
	}
	app := rep.Apps[0]
	if app.Name != "Audacity" || app.BundleID != "org.audacityteam.audacity" || app.Version != "203.0.113.42" {
		t.Errorf("plist 字段没认出来：%+v", app)
	}
	if !app.Measured || app.Bytes != 153380*1024 {
		t.Errorf("体积没按真机 du 输出算：%+v", app)
	}
	if app.Signed != "签名可读" || !strings.Contains(app.Note, "签名来源：codesign") {
		t.Errorf("签名判定要写明是谁答的：%q / %q", app.Signed, app.Note)
	}
	if app.Arch != "x86_64 + arm64" {
		t.Errorf("Arch=%q", app.Arch)
	}
	if !app.Removable {
		t.Error("TempDir 下用户可写的第三方应用该敢提供卸载")
	}
	for _, c := range r.Calls {
		if strings.HasPrefix(c, "/usr/sbin/spctl") {
			t.Error("codesign 已经回答了，不许再多问一次 spctl")
		}
	}
	if !strings.Contains(rep.Line, "扫了 1 个应用") {
		t.Errorf("Line=%q", rep.Line)
	}
}

func TestScan_UnreadablePlistStaysListed(t *testing.T) {
	appsRoot := t.TempDir()
	f := fixture{dir: "Broken.app"} // exec 空 + plutil 失败：最坏情况
	f.plistErr = errors.New("exit status 1")
	placeApp(t, appsRoot, &f)
	m := map[string]execx.Result{}
	f.results(m)
	m[fmt.Sprintf("/usr/bin/du -sk %s", f.path)] = execx.Result{Stderr: "du: Permission denied", Err: errors.New("exit status 1")}
	r := &execx.Fake{Results: m}
	rep := scan(context.Background(), r, []root{{dir: appsRoot}}, noSizes())

	if len(rep.Apps) != 1 {
		t.Fatal("读不到的应用也必须留在清单里，不许被抹掉")
	}
	app := rep.Apps[0]
	if app.Name != "Broken" {
		t.Errorf("plutil 失败时显示名退回目录名（看得见的路径事实）：%q", app.Name)
	}
	if !strings.Contains(app.Note, "读不到") {
		t.Errorf("Note 必须写明读不到及原因：%q", app.Note)
	}
	if app.Measured || app.Bytes != 0 {
		t.Error("du 失败时 Measured=false，Bytes 不许有数")
	}
	if !strings.Contains(app.Note, "体积读不到") {
		t.Errorf("体积失败也要单独写：%q", app.Note)
	}
	if app.Removable {
		t.Error("身份读不到的应用不敢提供卸载")
	}
	if !strings.Contains(rep.Line, "1 个的 Info.plist 读不到或不全") {
		t.Errorf("Line 要汇总失败面：%q", rep.Line)
	}
}

func TestScan_CodesignUnavailableIsNotUnsigned(t *testing.T) {
	appsRoot := t.TempDir()
	f := healthyFixture("Bar.app", "Bar", "com.example.bar", "Bar", "0.1")
	placeApp(t, appsRoot, &f)
	m := map[string]execx.Result{}
	f.results(m)
	// codesign 与 spctl 都失败（比如两个二进制都不在）：Signed 只能是读不到。
	m["/usr/bin/codesign -dv --verbose=2 "+f.path] = execx.Result{Err: errors.New("exec: \"/usr/bin/codesign\": no such file or directory")}
	m["/usr/sbin/spctl -a -vv "+f.path] = execx.Result{Err: errors.New("exec: \"/usr/sbin/spctl\": no such file or directory")}
	r := &execx.Fake{Results: m}
	rep := scan(context.Background(), r, []root{{dir: appsRoot}}, noSizes())
	app := rep.Apps[0]
	if app.Signed == "未签名" || !strings.HasPrefix(app.Signed, "读不到") {
		t.Errorf("两个工具都没答时 Signed=%q，必须是「读不到（…）」而不是「未签名」", app.Signed)
	}
}

func TestScan_PlistWithoutDisplayNameKeepsFolderName(t *testing.T) {
	// 真机回读发现的回归点：Wireshark 的 plist 合法但没有 CFBundleName，
	// 曾经把目录名兜底冲成空串。空名字在界面上等于把应用弄丢。
	appsRoot := t.TempDir()
	f := healthyFixture("Wireshark.app", "Wireshark", "org.wireshark.Wireshark", "ignored", "4.1.0")
	f.plist = `{"CFBundleIdentifier":"org.wireshark.Wireshark","CFBundleShortVersionString":"4.1.0","CFBundleExecutable":"Wireshark"}`
	placeApp(t, appsRoot, &f)
	m := map[string]execx.Result{}
	f.results(m)
	rep := scan(context.Background(), &execx.Fake{Results: m}, []root{{dir: appsRoot}}, noSizes())
	if rep.Apps[0].Name != "Wireshark" {
		t.Errorf("Name=%q，目录名兜底被冲掉了", rep.Apps[0].Name)
	}
}

func TestScan_SystemAppsReadOnly(t *testing.T) {
	appsRoot := t.TempDir()
	f := healthyFixture("Calc.app", "Calc", "com.apple.calc", "Calc", "1.0")
	placeApp(t, appsRoot, &f)
	m := map[string]execx.Result{}
	f.results(m)
	rep := scan(context.Background(), &execx.Fake{Results: m}, []root{{dir: appsRoot, system: true}}, noSizes())
	app := rep.Apps[0]
	if !app.System || app.Removable {
		t.Error("系统应用必须 system=true 且永远不给卸载选项")
	}
	if !strings.Contains(app.Note, "只列不删") {
		t.Errorf("要写明为什么不能删：%q", app.Note)
	}
}

func TestScan_DuplicatesAcrossRoots(t *testing.T) {
	r1, r2 := t.TempDir(), t.TempDir()
	old := healthyFixture("Old Copy.app", "Old", "com.example.dup", "Dup", "1.0")
	neu := healthyFixture("New Copy.app", "New", "com.example.dup", "Dup", "2.0")
	neu.duOut = "999999\tNew Copy.app\n"
	placeApp(t, r1, &old)
	placeApp(t, r2, &neu)
	m := map[string]execx.Result{}
	old.results(m)
	neu.results(m)
	rep := scan(context.Background(), &execx.Fake{Results: m}, []root{{dir: r1}, {dir: r2}}, noSizes())
	if len(rep.Duplicates) != 1 || len(rep.Duplicates[0]) != 2 {
		t.Fatalf("该报出一组两份额外安装，got %+v", rep.Duplicates)
	}
	if !strings.Contains(rep.Line, "1 组重复安装") {
		t.Errorf("Line 要提示人来选：%q", rep.Line)
	}
	// 两份都带各自体积——人只能对着数字选。
	for _, a := range rep.Duplicates[0] {
		if !a.Measured || a.Bytes == 0 {
			t.Errorf("重复对里每份都要有实测体积：%+v", a)
		}
	}
}

func TestScan_UnreadableRootGoesToErrors(t *testing.T) {
	dir := t.TempDir()
	// 存在但读不动的目录：进 Errors，不许静默变成「这个位置 0 个应用」。
	blocked := filepath.Join(dir, "locked.app-root")
	if err := os.Mkdir(blocked, 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root 无视模式位，这条只在普通用户下测")
	}
	rep := scan(context.Background(), &execx.Fake{}, []root{{dir: blocked}}, noSizes())
	if len(rep.Apps) != 0 || len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "读不到目录") {
		t.Fatalf("读不动的目录该落进 Errors：%+v", rep.Errors)
	}
	if !strings.Contains(rep.Line, "1 个目录整体读不到") {
		t.Errorf("Line 要数出整体失败：%q", rep.Line)
	}
	// 压根不存在的 ~/Applications 不是失败：安静跳过，不吓人。
	rep2 := scan(context.Background(), &execx.Fake{}, []root{{dir: filepath.Join(dir, "never-created")}}, noSizes())
	if len(rep2.Errors) != 0 {
		t.Errorf("不存在的目录不该报错：%+v", rep2.Errors)
	}
}
