package hardware

// 测试专用：真机字节存在 testdata/，全部由本次在 M4 Max / macOS 15.6 上实抓而来
// （命令就是各 Fixture 名字里那一条）。放在 _test.go 里而不是解析器文件里——
// 装进客户机的那份程序不需要、也不该会去读 testdata。

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("fixture %s 读不到：%v（先在真机抓一份，别拿猜的输出测解析器）", name, err)
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		t.Fatalf("fixture %s 是空的——空文件上的「通过」不算通过", name)
	}
	return string(b)
}

// 每个 fixture 是从哪条命令抓的，写在这里当一份可复核的台账：
// 界面那句"来源"和这里的口径必须一致，将来改了命令要回来改这张表。
var fixtureSources = map[string]string{
	"sysctl_hw.txt":                   "/usr/sbin/sysctl hw.model machdep.cpu.brand_string hw.memsize hw.ncpu hw.logicalcpu hw.physicalcpu hw.optional.arm64 vm.swapusage",
	"sw_vers.txt":                     "/usr/bin/sw_vers",
	"uptime.txt":                      "/usr/bin/uptime",
	"pmset_batt.txt":                  "/usr/bin/pmset -g batt",
	"pmset_sched.txt":                 "/usr/bin/pmset -g sched",
	"pmset_g.txt":                     "/usr/bin/pmset -g",
	"pmset_therm.txt":                 "/usr/bin/pmset -g therm",
	"pmset_assertions.txt":            "/usr/bin/pmset -g assertions",
	"pmset_log_wakes_done.txt":        "/usr/bin/pmset -g log | /usr/bin/awk 截尾（就是 audit_darwin.go 的 wakeLogScript() 那一条）",
	"log_show_wake.txt":               `/usr/bin/log show --last 1h --predicate 'eventMessage CONTAINS "Wake"'`,
	"hardware_data.txt":               "/usr/sbin/system_profiler SPHardwareDataType",
	"power_data.txt":                  "/usr/sbin/system_profiler SPPowerDataType",
	"storage_data.txt":                "/usr/sbin/system_profiler SPStorageDataType",
	"combined_profiler.txt":           "/usr/sbin/system_profiler SPHardwareDataType SPPowerDataType SPStorageDataType SPUSBDataType SPThunderboltDataType SPBluetoothDataType SPDisplaysDataType",
	"usb_data.txt":                    "/usr/sbin/system_profiler SPUSBDataType",
	"thunderbolt_data.txt":            "/usr/sbin/system_profiler SPThunderboltDataType",
	"bluetooth_data.txt":              "/usr/sbin/system_profiler SPBluetoothDataType",
	"displays_data.txt":               "/usr/sbin/system_profiler SPDisplaysDataType",
	"diskutil_list.txt":               "/usr/sbin/diskutil list",
	"diskutil_info_root.txt":          "/usr/sbin/diskutil info /",
	"diskutil_info_system.txt":        "/usr/sbin/diskutil info /System",
	"diskutil_info_data.txt":          "/usr/sbin/diskutil info /System/Volumes/Data",
	"diskutil_info_disk0.txt":         "/usr/sbin/diskutil info disk0",
	"diskutil_info_disk3.txt":         "/usr/sbin/diskutil info disk3",
	"diskutil_info_disk4_virtual.txt": "/usr/sbin/diskutil info disk4（磁盘镜像：苹果在这里直接不给 SMART/固态信息）",
	"ioreg_expert.txt":                "/usr/sbin/ioreg -rd1 -c IOPlatformExpertDevice",
	"powermetrics_attempt.txt":        "/usr/bin/powermetrics --samplers thermal -n 1 -i 1（非 root 的拒答原话，抓的是 stderr）",
}

// assertHonest 是这一整包的红线，每个 Fact 列表都过一遍：
// 值为空 ⇒ 必须同时是"没读到"，并且 Note 写成「读不到（…）」。
// 反过来也查：读到却空着的，在这里当场红。
func assertHonest(t *testing.T, where string, facts []Fact) {
	t.Helper()
	for _, f := range facts {
		if f.Value == "" && f.Measured {
			t.Errorf("%s：%s 值为空却标成已读到——界面会印出一个空白格", where, f.Key)
		}
		if !f.Measured {
			if f.Value != "" {
				t.Errorf("%s：%s 没读到却带着值 %q（这就是「报了一个没测的数」）", where, f.Key, f.Value)
			}
			if !strings.HasPrefix(f.Note, "读不到（") || !strings.HasSuffix(f.Note, "）") {
				t.Errorf("%s：%s 的 Note 不是「读不到（原因）」这个形状：%q", where, f.Key, f.Note)
			}
		}
		if f.Key == "" || f.Label == "" {
			t.Errorf("%s：有条 Fact 没给键或标签：%+v", where, f)
		}
	}
}

// fixtureNames 按字典序列出全部 fixture 名，保证测试顺序稳定、失败信息可比对。
func fixtureNames() []string {
	var names []string
	for k := range fixtureSources {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Test每个fixture都有来源 是一条"别拿猜的输出测解析器"的守卫：
// 新加 fixture 必须同时登记来源命令，否则这条先红。
func Test每个fixture都有来源(t *testing.T) {
	ents, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("testdata 读不到：%v", err)
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		if _, ok := fixtureSources[e.Name()]; !ok {
			t.Errorf("fixture %s 没在 fixtureSources 里登记来源命令（这份字节是从哪条命令抓的？）", e.Name())
		}
	}
	if len(fixtureNames()) < 20 {
		t.Errorf("fixture 只有 %d 份，覆盖面太薄", len(fixtureSources))
	}
}

// TestFixture不许是空的或只有一句错误 防的是"抓的时候命令就失败了，
// 于是解析器在一个错误输出上测出一个漂亮的通过"。
func TestFixture不许是空的或只有一句错误(t *testing.T) {
	for _, name := range fixtureNames() {
		out := fixture(t, name)
		if len(strings.TrimSpace(out)) < 20 && name != "diskutil_info_system.txt" {
			t.Errorf("fixture %s 只有 %d 字节（%q）：这份抓取本身可能失败了", name, len(strings.TrimSpace(out)), out)
		}
	}
}
