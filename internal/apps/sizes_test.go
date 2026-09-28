package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// du 那一趟在 healthyFixture 里是 200000 KB，换算成字节就是这个数。
const fixtureBytes = uint64(200000 * 1024)

// 这批测试钉的是同一件事：体积那一列到底来路何在。
//
// 本机 2026-09-28 实测：153 个应用一趟 `steward apps` 25.5 秒，短路掉 measure() 里那句
// du 后同一份清单 10.8 秒就回来了。界面等不起的那条线是 25 秒，所以 du 那一趟必须能复用。
// 但"复用"只有在"那个包确实没动过"时才成立，否则就是把上次的数当这次的结论——
// 下面每一条都在钉这两面：该命中的要命中（省掉那 14.7 秒），不该命中的一个都不许放过去。

// placeBundleOnDisk 在盘上放下真 bundle：Info.plist 与包内可执行文件都写出来。
// 存档认的是这两个文件的指纹（mtime+size），光注入命令输出测不到命中与失效。
func placeBundleOnDisk(t *testing.T, root, dirName, exe string) string {
	t.Helper()
	path := filepath.Join(root, dirName)
	if err := os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := fmt.Sprintf(`{"CFBundleName":"X","CFBundleIdentifier":"com.example.x","CFBundleShortVersionString":"1.0","CFBundleExecutable":%q}`, exe)
	if err := os.WriteFile(filepath.Join(path, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "Contents", "MacOS", exe), []byte("macho"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeArchive 把一份存档放到盘上，返回路径。测试用它来构造"上趟留下的实测"。
func writeArchive(t *testing.T, dir string, byApp map[string]sizeStamp) string {
	t.Helper()
	p := filepath.Join(dir, "app-sizes.json")
	b, err := json.Marshal(sizesFile{Version: sizesVersion, SavedAt: time.Now(), ByApp: byApp})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func archiveAt(t *testing.T, path string) sizesFile {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读不到存档：%v", err)
	}
	var f sizesFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("存档不是能认的 JSON：%v（内容 %s）", err, b)
	}
	return f
}

func duCalls(r *execx.Fake) int {
	n := 0
	for _, c := range r.Calls {
		if strings.HasPrefix(c, "/usr/bin/du -sk ") {
			n++
		}
	}
	return n
}

// scanOnce 跑一趟清单：sizesPath 给空串就是"没给存档位置"那一档。
// 每趟换新 Fake，因为 execx.Fake 记的是它自己挨过的调用——du 跑没跑要看这一趟的账。
func scanOnce(t *testing.T, dir, sizesPath string, m map[string]execx.Result) (Report, *execx.Fake) {
	t.Helper()
	r := &execx.Fake{Results: m}
	return scan(context.Background(), r, []root{{dir: dir}}, newSizeStore(sizesPath)), r
}

func Test体积存档命中要两个指纹都对上(t *testing.T) {
	root := t.TempDir()
	path := placeBundleOnDisk(t, root, "Foo.app", "Foo")
	plistSig, exeSig := bundleSigs(path, "Foo")
	if plistSig == "" || exeSig == "" {
		t.Fatalf("盘上明明有这两个文件，指纹却是空的：plist=%q exe=%q", plistSig, exeSig)
	}
	stamp := sizeStamp{Bytes: 409600, PlistSig: plistSig, ExeSig: exeSig}

	t.Run("都对上就命中", func(t *testing.T) {
		s := newSizeStore(writeArchive(t, t.TempDir(), map[string]sizeStamp{path: stamp}))
		b, ok := s.hit(path, plistSig, exeSig)
		if !ok || b != 409600 {
			t.Errorf("hit=(%d,%v)，要 (409600,true)", b, ok)
		}
	})
	// 下面每一档都该"抓"：宁可多走一次 du，也不许拿旧数当这次的结论。
	// stored 是存档里那一条挂的位置，path 是这一问的位置（两者不同就是"换了包"）。
	cases := []struct {
		why, stored      string
		path, plist, exe string
		known            sizeStamp
	}{
		{"plist 动过（包升级必然重写它）", path, path, "9999:1", exeSig, sizeStamp{Bytes: 409600, PlistSig: plistSig, ExeSig: exeSig}},
		{"可执行文件动过", path, path, plistSig, "9999:2", sizeStamp{Bytes: 409600, PlistSig: plistSig, ExeSig: exeSig}},
		{"可执行文件名没读到（指纹为空）", path, path, plistSig, "", sizeStamp{Bytes: 409600, PlistSig: plistSig, ExeSig: exeSig}},
		{"存档里那条本来就没量到", path, path, plistSig, exeSig, sizeStamp{Bytes: 0, PlistSig: plistSig, ExeSig: exeSig}},
		{"这个包换了位置", path, filepath.Join(root, "Other.app"), plistSig, exeSig, sizeStamp{Bytes: 409600, PlistSig: plistSig, ExeSig: exeSig}},
	}
	for _, tc := range cases {
		t.Run(tc.why, func(t *testing.T) {
			s := newSizeStore(writeArchive(t, t.TempDir(), map[string]sizeStamp{tc.stored: tc.known}))
			if b, ok := s.hit(tc.path, tc.plist, tc.exe); ok {
				t.Errorf("这一档不许命中（%s），却返回了 %d 字节", tc.why, b)
			}
		})
	}
}

func Test包一动过就得重新量并写回新数(t *testing.T) {
	root := t.TempDir()
	sizesDir := t.TempDir()
	sizesPath := filepath.Join(sizesDir, "app-sizes.json")
	path := placeBundleOnDisk(t, root, "Foo.app", "Foo")

	f := healthyFixture("Foo.app", "Foo", "com.example.foo", "Foo", "1.0")
	f.path = path
	m := map[string]execx.Result{}
	f.results(m)

	rep, _ := scanOnce(t, root, sizesPath, m)
	if rep.SizesFresh != 1 || rep.SizesReused != 0 {
		t.Fatalf("第一趟该 fresh=1 reused=0，got fresh=%d reused=%d（note=%q）", rep.SizesFresh, rep.SizesReused, rep.SizesNote)
	}
	before := archiveAt(t, sizesPath).ByApp[path]

	// 换掉包内的可执行文件（模拟一次升级）：指纹变了，上一趟那个数就不许再用。
	if err := os.WriteFile(filepath.Join(path, "Contents", "MacOS", "Foo"), []byte("a-larger-macho"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep2, r2 := scanOnce(t, root, sizesPath, m)
	if rep2.SizesReused != 0 || rep2.SizesFresh != 1 {
		t.Errorf("包动过之后 reused=%d fresh=%d，要 0/1", rep2.SizesReused, rep2.SizesFresh)
	}
	if n := duCalls(r2); n != 1 {
		t.Errorf("包动过却一次 du 都没跑（du 调用 %d 次）——那报出来的体积是上次的旧数", n)
	}
	// 新指纹要写回存档：还留着旧指纹，下一趟照样会误命中。
	after := archiveAt(t, sizesPath).ByApp[path]
	if after.ExeSig == before.ExeSig {
		t.Errorf("包都换过了，存档里的可执行文件指纹却没更新：%q", after.ExeSig)
	}
}

func Test没动过的包第二趟不再走du(t *testing.T) {
	root := t.TempDir()
	sizesPath := filepath.Join(t.TempDir(), "app-sizes.json")
	path := placeBundleOnDisk(t, root, "Foo.app", "Foo")
	f := healthyFixture("Foo.app", "Foo", "com.example.foo", "Foo", "1.0")
	f.path = path
	m := map[string]execx.Result{}
	f.results(m)

	if _, r1 := scanOnce(t, root, sizesPath, m); duCalls(r1) != 1 {
		t.Fatalf("第一趟必须真量一次 du")
	}
	rep2, r2 := scanOnce(t, root, sizesPath, m)
	if n := duCalls(r2); n != 0 {
		t.Errorf("第二趟跑了 %d 次 du：命中没起作用，那 14.7 秒一秒都没省下来", n)
	}
	if rep2.SizesReused != 1 || rep2.SizesFresh != 0 {
		t.Errorf("第二趟 fresh=%d reused=%d，要 0/1", rep2.SizesFresh, rep2.SizesReused)
	}
	if !rep2.Apps[0].Measured || rep2.Apps[0].Bytes != fixtureBytes {
		t.Errorf("复用回来的数要走完整通路：Measured=%v Bytes=%d，要 %d",
			rep2.Apps[0].Measured, rep2.Apps[0].Bytes, fixtureBytes)
	}
	// 存档不许缩水：命中的那条也要留在里面，否则第三趟又得从头量。
	if len(archiveAt(t, sizesPath).ByApp) != 1 {
		t.Errorf("第二趟写完的存档空了：上一趟的实测没能带走")
	}
}

func Test指纹拿不到的包永远当场量(t *testing.T) {
	// 这一档是真家伙：plist 读得出来但里面没有 CFBundleExecutable（本机就有这种包），
	// 于是可执行文件那一路指纹是空串——"这个包动过没有"根本无从判断。
	// 规矩是两头各管一半：没指纹的照样当场量（省不了那 14.7 秒），且绝不写进存档，
	// 因为存一条空指纹的记录进去，下一趟就会把它读成"这个包没动过"。
	root := t.TempDir()
	path := placeBundleOnDisk(t, root, "NoExe.app", "NoExe")
	f := healthyFixture("NoExe.app", "NoExe", "com.example.noexe", "NoExe", "1.0")
	f.path = path
	f.plist = `{"CFBundleName":"NoExe","CFBundleIdentifier":"com.example.noexe","CFBundleShortVersionString":"1.0"}`
	m := map[string]execx.Result{}
	f.results(m)
	sizesPath := filepath.Join(t.TempDir(), "app-sizes.json")

	_, r1 := scanOnce(t, root, sizesPath, m)
	if n := duCalls(r1); n != 1 {
		t.Fatalf("第一趟没量（du %d 次）", n)
	}
	if len(archiveAt(t, sizesPath).ByApp) != 0 {
		t.Fatal("没有可执行文件指纹的包写进了存档：下一趟会把这条读成「包没动过」")
	}
	rep2, r2 := scanOnce(t, root, sizesPath, m)
	if n := duCalls(r2); n != 1 {
		t.Errorf("第二趟省下了 du（%d 次）：靠一个空指纹认的「没动过」不算数", n)
	}
	if rep2.SizesReused != 0 {
		t.Errorf("reused=%d，这种包一个都不许算复用", rep2.SizesReused)
	}
	if rep2.SizesFresh != 1 {
		t.Errorf("fresh=%d，这一趟确实走了一遍文件树，那个数得报出来", rep2.SizesFresh)
	}
}

func Test存档塌了要说原话且全部当场量(t *testing.T) {
	root := t.TempDir()
	path := placeBundleOnDisk(t, root, "Foo.app", "Foo")
	f := healthyFixture("Foo.app", "Foo", "com.example.foo", "Foo", "1.0")
	f.path = path
	m := map[string]execx.Result{}
	f.results(m)

	wrongVer := filepath.Join(t.TempDir(), "app-sizes.json")
	if err := os.WriteFile(wrongVer, []byte(`{"version":99,"byApp":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	garbage := filepath.Join(t.TempDir(), "app-sizes.json")
	if err := os.WriteFile(garbage, []byte("这一份压根不是 JSON"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		why, want string
		write     func(t *testing.T) string
	}{
		{"不是 JSON", "体积存档不是能认的 JSON", func(t *testing.T) string { return garbage }},
		{"版本对不上", "体积存档是第 99 版写的", func(t *testing.T) string { return wrongVer }},
		{"这台机器还没量过", "", func(t *testing.T) string {
			return filepath.Join(t.TempDir(), "app-sizes.json") // 不存在：那是第一趟，不是事故
		}},
	}
	for _, tc := range cases {
		t.Run(tc.why, func(t *testing.T) {
			sizesPath := tc.write(t)
			rep, r := scanOnce(t, root, sizesPath, m)
			if tc.want == "" {
				if rep.SizesNote != "" {
					t.Errorf("第一趟本来就没东西可读，note 却写了：%q", rep.SizesNote)
				}
			} else if !strings.Contains(rep.SizesNote, tc.want) {
				t.Errorf("note=%q，要含 %q", rep.SizesNote, tc.want)
			}
			// 塌了不等于没体积：这一趟必须自己量出来。
			if n := duCalls(r); n != 1 {
				t.Errorf("读了塌存档之后 du 跑了 %d 次，要 1 次（塌了不许退化成 0）", n)
			}
			if rep.SizesFresh != 1 || rep.SizesReused != 0 {
				t.Errorf("fresh=%d reused=%d，塌档那一趟要 1/0（%q）", rep.SizesFresh, rep.SizesReused, rep.SizesNote)
			}
			if !strings.Contains(rep.Line, "体积 1 个当场量") {
				t.Errorf("总结句没报来路：%q", rep.Line)
			}
			if tc.want != "" && !strings.Contains(rep.Line, tc.want) {
				t.Errorf("总结句把原因弄丢了：%q（要含 %q）", rep.Line, tc.want)
			}
		})
	}
}

func Test没量到的体积不许进存档(t *testing.T) {
	// du 拒读时 ParseDU 就失败了（Measured=false）。这种位置绝不能带着 0 进存档——
	// 存一个 0 进去，下一趟就会把它读成"这个应用是空的"。
	root := t.TempDir()
	sizesPath := filepath.Join(t.TempDir(), "app-sizes.json")
	path := placeBundleOnDisk(t, root, "Bad.app", "Bad")
	f := healthyFixture("Bad.app", "Bad", "com.example.bad", "Bad", "1.0")
	f.path = path
	m := map[string]execx.Result{}
	f.results(m)
	m["/usr/bin/du -sk "+path] = execx.Result{Stderr: "du: directory not readable", Err: fmt.Errorf("exit status 1")}

	rep, _ := scanOnce(t, root, sizesPath, m)
	if rep.Apps[0].Measured || rep.SizesFresh != 0 {
		t.Fatalf("du 失败却还是记进了存档：Measured=%v fresh=%d", rep.Apps[0].Measured, rep.SizesFresh)
	}
	if len(archiveAt(t, sizesPath).ByApp) != 0 {
		t.Error("存档里出现了那条没量到的应用：下一趟会把一个 0 读成结论")
	}

	// 再照着句柄本身钉一遍这道门：存档只收量到的数。du 那一头是先解析失败才走不到这儿，
	// 但"0 不进存档"是这道门自己的规矩，得有一条直接指着它的判——不然哪天来路换个写法，
	// 这道门就没人看着了。
	s := newSizeStore(sizesPath)
	s.record(path, "1:1", "2:2", 0)
	if len(s.kept) != 0 {
		t.Errorf("record 把没量到的那条留下了（kept=%d 条）：下一趟会把一个 0 读成结论", len(s.kept))
	}
	if s.fresh != 0 {
		t.Errorf("fresh=%d：一次没量到的事不该记成「这一趟走了文件树」", s.fresh)
	}
}

func Test没给存档位置就每次当场量且不落盘(t *testing.T) {
	dir := t.TempDir()
	s := newSizeStore("")
	if b, ok := s.hit("/Applications/Foo.app", "1:1", "2:2"); ok || b != 0 {
		t.Errorf("没给路径却命中了：%d %v", b, ok)
	}
	if !strings.Contains(s.note, "没给存档位置") {
		t.Errorf("note=%q，要写明没给位置", s.note)
	}
	if got := s.save(); got != "" {
		t.Errorf("没给位置时 save 写了字：%q", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("临时目录里冒出东西：%v", entries)
	}
}

func Test存档写不回去要留一句原话(t *testing.T) {
	// 目录不存在又建不了（这儿拿一个已存在的普通文件当目录）：
	// 这一趟照样能给出体积，但下一趟还是全当场量——那句话必须传出去。
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newSizeStore(filepath.Join(blocker, "sub", "app-sizes.json"))
	if got := s.save(); !strings.Contains(got, "下次进页还要重走一遍") {
		t.Errorf("save 的答复=%q，要说明白下一趟还得重走", got)
	}
}

func Test总结句报体积出处(t *testing.T) {
	line := summaryLine(Report{Apps: []App{{Measured: true}}, SizesFresh: 7, SizesReused: 3})
	if !strings.Contains(line, "体积 7 个当场量、3 个用的是包没动过的上次实测") {
		t.Errorf("Line=%q", line)
	}
	// 存档出事时：数照报、原因也照报。少了数就说不清这一屏有几个当场量的，
	// 少了原因就会把一次读不出来读成"这台机器没什么可复用的"。
	bad := summaryLine(Report{Apps: []App{{Measured: true}}, SizesFresh: 15, SizesReused: 0,
		SizesNote: "体积存档读不出来（坏），这一趟全部当场量"})
	if !strings.Contains(bad, "体积 15 个当场量、0 个用的是包没动过的上次实测") {
		t.Errorf("塌档时把数弄丢了：%q", bad)
	}
	if !strings.Contains(bad, "体积存档读不出来") {
		t.Errorf("塌档时没带上那句原话：%q", bad)
	}
}
