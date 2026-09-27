package junk

import (
	"strings"
	"testing"
	"time"
)

// 这一份是纯解析器的表驱动测试，全部跑在 testdata/ 里的真机抓取上。
// 目的不是「函数返回了什么」，而是钉住那两句谎话不许说：
//   - 读不到 → 不许报 0；
//   - 扫到一半 → 不许说扫完了。

func TestParseDu_真机样本(t *testing.T) {
	cachesOut := fixture(t, "du_caches.txt")
	cachesErr := fixture(t, "du_caches_err.txt")

	cases := []struct {
		name         string
		out          string
		errOut       string
		wantKB       uint64
		wantMeasured bool
		wantNoteHas  []string
	}{
		{
			// 这条是本包最重要的一条测试：du 被 TCC 挡了七个子目录，
			// stdout 有数字、退出码 0，只有 stderr 说了实话。
			// 于是 measured 必须是 false，note 必须带原文，bytes 必须是那个非 0 的下界。
			name:         "有 stderr 权限错误：measured=false、note 带原文、字节不是 0",
			out:          cachesOut,
			errOut:       cachesErr,
			wantKB:       34534008,
			wantMeasured: false,
			wantNoteHas:  []string{"读不到（权限）", "com.apple.HomeKit", "Operation not permitted", "同类还有"},
		},
		{
			name:         "干净的单行",
			out:          "1024\t/tmp/ok\n",
			errOut:       "",
			wantKB:       1024,
			wantMeasured: true,
		},
		{
			name:         "空 stdout 且空 stderr：按读不到，不是 0 字节",
			out:          "\n",
			errOut:       "",
			wantKB:       0,
			wantMeasured: false,
			wantNoteHas:  []string{"按读不到处理"},
		},
		{
			name:         "只有 stderr（整个根都读不到）",
			out:          "",
			errOut:       "du: /Users/x/.Trash: Operation not permitted\n",
			wantKB:       0,
			wantMeasured: false,
			wantNoteHas:  []string{"读不到（权限）", ".Trash"},
		},
		{
			name:         "带空格的路径按第一个制表符切",
			out:          "2048\t/Users/x/Library/Group Containers\n4096\t/Users/x/Library/Application Support\n",
			wantMeasured: true,
			wantKB:       6144,
		},
		{
			name:         "表头与非数字行被丢掉后没有可信行",
			out:          "KB\tfile\tblocks\tused\tavailable\n",
			wantMeasured: false,
			wantNoteHas:  []string{"一行都没吐出来"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kb, measured, note := ParseDu(c.out, c.errOut)
			if kb != c.wantKB {
				t.Fatalf("KB=%d，期望 %d", kb, c.wantKB)
			}
			if measured != c.wantMeasured {
				t.Fatalf("measured=%v，期望 %v（note=%q）", measured, c.wantMeasured, note)
			}
			for _, want := range c.wantNoteHas {
				if !strings.Contains(note, want) {
					t.Fatalf("note 里没有 %q：%q", want, note)
				}
			}
			if c.wantMeasured && note != "" {
				t.Fatalf("量到了还留 note：%q", note)
			}
		})
	}
}

// 这条盯的是「读不到」和「0」的分工：bytes 是下界，绝不能因为 measured=false
// 就被调用方当成 0 用；也不能因为它是 0 就宣布 measured=true。
func TestParseDu_读不到不是零(t *testing.T) {
	kb, measured, note := ParseDu(fixture(t, "du_caches.txt"), fixture(t, "du_caches_err.txt"))
	if measured {
		t.Fatal("du 明确报了七处权限失败，还宣布 measured=true 就是假话")
	}
	if kb == 0 {
		t.Fatalf("读到的下界不能抹成 0：%d", kb)
	}
	if note == "" {
		t.Fatal("measured=false 却没带原因，界面就只能印一个没来路的读不到")
	}
	if rows, _, _ := ParseDuByPath(fixture(t, "du_caches.txt"), ""); len(rows) != 1 {
		t.Fatalf("du_caches.txt 应该正好一行，got %d", len(rows))
	}
}

func TestParseDuByPath_摊到路径(t *testing.T) {
	out := fixture(t, "du_caches_entries.txt")
	rows, measured, note := ParseDuByPath(out, "")
	if !measured {
		t.Fatalf("干净的样本被判读不到：%s", note)
	}
	n := len(fixtureLines(t, "du_caches_entries.txt", 2))
	if len(rows) != n {
		t.Fatalf("行数不对：fixture %d 行，摊出 %d 条（少一条就是有一条被静默丢了，多一条是拆错了列）", n, len(rows))
	}
	// 本机确实存在的两个条目：数字来自真机抓取，这里只验「摊到了正确的键上」。
	for _, k := range []string{"/Users/liuman/Library/Caches/go-build", "/Users/liuman/Library/Caches/Homebrew"} {
		if _, ok := rows[k]; !ok {
			t.Fatalf("没摊出 %s（键的形状：路径原样、不含制表符）", k)
		}
	}
	if got := rows["/Users/liuman/Library/Caches/Homebrew"]; got != 607304 {
		t.Fatalf("Homebrew 缓存 KB=%d，和抓取不符", got)
	}
}

// 这条钉住上一版的一个真 bug：note 有 220 字的预算，而 du 的原文每行都带全路径。
// 路径一长（临时目录、用户的深目录），预算先被路径吃光，
// 系统那句「为什么读不到」被掐在半条路径上——用户看到的是路径碎片，不是原因。
func TestReadFailNote_预算留给原因而不是路径(t *testing.T) {
	long := "/private/var/folders/94/yctj77655yvfvbz0c7rw1zpc0000gn/T/somewhere/deep/Library/Caches"
	errOut := ""
	for _, n := range []string{"com.apple.HomeKit", "CloudKit", "com.apple.Safari", "Assistants"} {
		errOut += "du: " + long + "/" + n + ": Operation not permitted\n"
	}
	note := readFailNote(errOut)
	if len([]rune(note)) > 220 {
		t.Fatalf("note 超预算：%d 字", len([]rune(note)))
	}
	// 三条各自的原因都在，第四条被收成计数——被挡这件事一条都不许静默。
	for _, want := range []string{"com.apple.HomeKit", "CloudKit", "com.apple.Safari", "Operation not permitted", "同类还有 1 条"} {
		if !strings.Contains(note, want) {
			t.Fatalf("note 里没有 %q：%q", want, note)
		}
	}
	// 认不出形状的行不许被改写（那是我们看不懂的话）。
	if got := briefDuLine("du: 完全不像的那句话"); got != "du: 完全不像的那句话" {
		t.Fatalf("原样保留失败：%q", got)
	}
}

func TestParseTmutilSnapshots(t *testing.T) {
	names, err := ParseTmutilSnapshots(fixture(t, "tmutil_listlocalsnapshots.txt"))
	if err != nil {
		t.Fatalf("真机样本解析失败：%v", err)
	}
	if len(names) != 3 {
		t.Fatalf("本机抓到 3 个快照，got %d：%v", len(names), names)
	}
	for _, s := range names {
		if strings.ContainsAny(s, " \t") {
			t.Fatalf("快照名里混进了空格，说明表头没被切掉：%q", s)
		}
	}
	if names[2] != "com.apple.os.update-MSUPrepareUpdate" {
		t.Fatalf("第三个快照名不对：%q", names[2])
	}

	// 另一个卷的抓取：同一个卷组，快照列表相同——用来钉「表头按前缀认，不认整句」。
	other, err := ParseTmutilSnapshots(fixture(t, "tmutil_snapshots_datavol.txt"))
	if err != nil || len(other) != 3 {
		t.Fatalf("Data 卷的样本没解析出 3 个：%v / %v", other, err)
	}

	// 卷不存在的真机抓取：必须报错，不能返回空列表——
	// 空列表在界面上会被印成「这台机器没有本地快照」。
	if _, err := ParseTmutilSnapshots(fixture(t, "tmutil_snapshots_badvol.txt")); err == nil {
		t.Fatal("读不到的卷被当成了「没有快照」")
	}
}

// 这一条用的是 tmutil 文档里的文案（本机一直有 os.update 快照，采不到这句）：
// 认前缀不认整句，所以文案改字会走到「报错」那一支，而不是谎报「没有」。
func TestParseTmutilSnapshots_明确说没有(t *testing.T) {
	names, err := ParseTmutilSnapshots("Snapshots for volume group containing disk /:\nNo local snapshots found for this disk.\n")
	if err != nil {
		t.Fatalf("tmutil 明确说了没有，不该报错：%v", err)
	}
	if len(names) != 0 {
		t.Fatalf("got %v", names)
	}
}

func TestParseTmutilSnapshots_形状不认识要报错(t *testing.T) {
	for _, out := range []string{
		"",
		"\n\n",
		"Snapshots for volume group containing disk /:\n",
		"some other tool chatter here\n",
	} {
		if _, err := ParseTmutilSnapshots(out); err == nil {
			t.Fatalf("空/未知输出 %q 被当成了「读到 0 个」", out)
		}
	}
}

func TestBudgetNote_话说全(t *testing.T) {
	got := budgetNote(20*time.Second, 3, "du")
	for _, want := range []string{"20s", "只扫到了这些", "未扫完", "偏小"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q 里缺 %q", got, want)
		}
	}
}
