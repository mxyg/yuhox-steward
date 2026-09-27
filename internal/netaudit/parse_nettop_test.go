package netaudit

import (
	"strings"
	"testing"
)

// 这三份夹具是本机实抓：
//
//	nettop -P -L 1 -x -k time,interface,bytes_in,bytes_out   → 退 0，但那四列被它自己排除了
//	nettop -P -L 1 -x -J time,interface,bytes_in,bytes_out   → 正常给数
//	nettop -P -L 2 -x -J …                                  → 两轮累计值（第二轮更大）
//
// -k 是 macOS nettop 的"排除列"选项（man 写着 Exclude columns），不是选列。
// 这条路径必须留在代码与测试里：它退出码是 0，光看 err 会以为量到了。

func TestParseNettop_realFixture(t *testing.T) {
	rows, skipped, err := parseNettop(mustFixture(t, "nettop_J.txt"))
	if err != nil {
		t.Fatalf("真机 -J 输出不该报错：%v", err)
	}
	if len(rows) != 66 || skipped != 0 {
		t.Fatalf("行数/跳过数 = %d/%d，想要 66/0", len(rows), skipped)
	}
	// 实测的第一名：Qoder CN(pid 88028) 入 30701721 / 出 876070489。
	top := rows[0]
	if top.Name != "Qoder CN" || top.Pid != 88028 || top.In != 30701721 || top.Out != 876070489 {
		t.Errorf("第一名对不上实抓：%+v", top)
	}
	// 名字带空格（nettop 不转义、也不加引号）与 python3.12 这种带点的名字都要能分开 pid。
	mdns, okM := findProc(rows, "mDNSResponder", 219)
	if !okM {
		t.Fatal("mDNSResponder.219 没进表")
	}
	if mdns.In < 100000000 {
		t.Errorf("mDNSResponder 的量级不对：%+v", mdns)
	}
	if _, okP := findProc(rows, "python3.12", 74487); !okP {
		t.Errorf("python3.12.74487 应该分成 name=python3.12 pid=74487")
	}
	for _, p := range rows {
		if p.Pid <= 0 || p.Name == "" {
			t.Fatalf("出现没名字的进程：%+v", p)
		}
		if p.Iface != "" {
			t.Errorf("-P 模式下接口列实测是空的，读到 %q 说明列认错了", p.Iface)
		}
	}
	if !sortDescByBytes(rows) {
		t.Errorf("没按字节从大到小排：%+v", rows[:3])
	}
}

// 多轮样本必须取**最后一轮**：这两列是累计计数器，相加会把同一段流量算两遍。
func TestParseNettop_multiSampleTakesLast(t *testing.T) {
	rows, _, err := parseNettop(mustFixture(t, "nettop_J_2samples.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// 夹具里 mDNSResponder.219 两轮分别是 104978457 / 104978991，取后者。
	p, ok := findProc(rows, "mDNSResponder", 219)
	if !ok {
		t.Fatal("mDNSResponder 没在表里")
	}
	if p.In != 104978991 {
		t.Errorf("该取第二轮的累计值 104978991，got %d（相加会得到 %d）", p.In, 104978457+104978991)
	}
	if p.Out != 30910794 {
		t.Errorf("出向该取第二轮：30910794，got %d", p.Out)
	}
}

// 这条是本任务里最值钱的失败：命令退 0、stderr 干净，但它把我们点名的四列**排除**掉了。
// 按"退出码=成功"写代码的人会把它当空表，界面上就成了"没有进程在用网络"。
func TestParseNettop_kExcludesOurColumns(t *testing.T) {
	_, skipped, err := parseNettop(mustFixture(t, "nettop_k_drops_columns.txt"))
	if err == nil {
		t.Fatal("缺 bytes_in/bytes_out 时必须报错，不能返回表格")
	}
	if !strings.Contains(err.Error(), "bytes_in/bytes_out") {
		t.Errorf("错误要指出缺的是哪两列：%v", err)
	}
	if !strings.Contains(err.Error(), "退出了 0") {
		t.Errorf("错误要说清命令退 0 却没干活：%v", err)
	}
	if skipped != 0 {
		t.Errorf("这份夹具没有杂行，skipped=%d", skipped)
	}
}

func TestParseNettop_negatives(t *testing.T) {
	cases := []struct {
		name string
		in   string
		need string
	}{
		{"空输出", "", "没有可认的表头"},
		{"只有表头", "time,,interface,bytes_in,bytes_out,\n", "一行进程都没解出来"},
		{"nettop 打用法（-J 给了不存在的列名，本机实测）", nettopUsage, "没有可认的表头"},
		{"只有杂行", "aaa\nbbb\nccc\n", "没有可认的表头"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, _, err := parseNettop(tc.in)
			if err == nil {
				t.Fatalf("该按读不到处理，却返回了 %d 行：%+v", len(rows), rows)
			}
			if !strings.Contains(err.Error(), tc.need) {
				t.Errorf("错误措辞该含 %q，got：%v", tc.need, err)
			}
			if !strings.Contains(err.Error(), "读不到") && !strings.Contains(err.Error(), "在用网络") {
				t.Errorf("错误里要留下「不是没有进程在用网络」这一层：%v", err)
			}
		})
	}
}

// 杂行计数：解不出的行不许静默消失（与 lsof 那路同一纪律）。
func TestParseNettop_countsUnparsableLines(t *testing.T) {
	in := "time,,interface,bytes_in,bytes_out,\n" +
		"11:22:01.941169,apsd.137,,60637,49887,\n" +
		"这一行是别的东西\n" +
		"11:22:01.941170,node.9,,0,0,\n"
	rows, skipped, err := parseNettop(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Errorf("行数 = %d, 想要 2：%+v", len(rows), rows)
	}
	if skipped != 1 {
		t.Errorf("解不出的那行没被计到：skipped=%d", skipped)
	}
}

const nettopUsage = `nettop [-n][-m <route | tcp | udp>][-t <interface-type>][-p <pid | process-name>][-c][-d][-x][-s <seconds>][-<l|L> samples][-P][-j <included-columns>][-k <excluded_columns>][-h]
-m Set the mode
  Without any parameters, nettop will monitor all tcp and udp sockets.
`

func findProc(rows []PerProc, name string, pid int) (PerProc, bool) {
	for _, p := range rows {
		if p.Name == name && p.Pid == pid {
			return p, true
		}
	}
	return PerProc{}, false
}

func sortDescByBytes(rows []PerProc) bool {
	for i := 1; i < len(rows); i++ {
		if rows[i-1].In+rows[i-1].Out < rows[i].In+rows[i].Out {
			return false
		}
	}
	return true
}
