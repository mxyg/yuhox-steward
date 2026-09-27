package netaudit

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// nettop 在这台 macOS 15.6 上的实测形状（-P -x 的 CSV）：
//
//	time,,interface,bytes_in,bytes_out,
//	11:22:01.941169,apsd.137,,60637,49887,
//
// 两个坑：① 进程那一列的**表头是空的**（值才是 `名字.pid`），按固定下标读会把时间当名字；
// ② 进程名里带空格且不加分号引号（Google Chrome H.36668，名字被 nettop 自己截到 15 字符），
// 所以只能按逗号切、再按最后一个点取 pid。
var reNettopNamePid = regexp.MustCompile(`^(.+)\.(\d{1,7})$`)

// parseNettop 按表头认列，不认列号；返回的第二个值是解不出的行数。
//
// 多轮样本（-L ≥ 2）取**最后一轮**的值：bytes_in/bytes_out 是累计计数器，把它们相加会把
// 同一段流量算两遍——那种数字没错但结论是假，比读不到更难发现。
func parseNettop(out string) ([]PerProc, int, error) {
	cols, ok := nettopColumns(out)
	if !ok {
		return nil, 0, errors.New("nettop 的输出里没有可认的表头，列位置无从判断（不猜列，猜了就是编数据）" +
			" —— 按读不到处理，不是「没有进程在用网络」")
	}
	ni, inIdx, outIdx, ifIdx := cols.name, cols.in, cols.out, cols.iface
	if inIdx < 0 || outIdx < 0 {
		return nil, 0, fmt.Errorf(
			"nettop 没交出 bytes_in/bytes_out 这两列（它这次的表头是：%s）—— 命令退出了 0，但我们要的那两列它没测",
			strings.Join(cols.header, ","))
	}
	if ni < 0 {
		return nil, 0, fmt.Errorf("nettop 的表头里没有进程那一列（表头：%s）", strings.Join(cols.header, ","))
	}

	type agg struct{ p PerProc }
	byProc := map[string]*agg{}
	var keys []string
	skipped := 0
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		f := strings.Split(ln, ",")
		if !hasNamePid(f) {
			// 表头行（每轮样本各印一次）与别的杂行从这挡掉。
			if !looksLikeHeader(f) {
				skipped++
			}
			continue
		}
		name, pid, ok := splitNamePid(fieldAt(f, ni))
		if !ok {
			name, pid, ok = firstNamePid(f) // 表头与实际列数对不上时，退而找那个 name.pid
			if !ok {
				skipped++
				continue
			}
		}
		in, e1 := parseUint(fieldAt(f, inIdx))
		outb, e2 := parseUint(fieldAt(f, outIdx))
		if e1 != nil || e2 != nil {
			skipped++
			continue
		}
		k := name + "\x00" + strconv.Itoa(pid)
		a := byProc[k]
		if a == nil {
			a = &agg{p: PerProc{Name: name, Pid: pid}}
			byProc[k] = a
			keys = append(keys, k)
		}
		if ifIdx >= 0 {
			a.p.Iface = strings.TrimSpace(fieldAt(f, ifIdx))
		}
		a.p.In, a.p.Out = in, outb // 覆盖而不是累加：见函数头那句
	}
	if len(keys) == 0 {
		return nil, skipped, fmt.Errorf(
			"nettop 一行进程都没解出来（跳过 %d 行）—— 按读不到处理，不是「没有进程在用网络」", skipped)
	}
	rows := make([]PerProc, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, byProc[k].p)
	}
	// 谁在用网络的排序：字节多的在前；打平时按 pid，保证输出稳定。
	sort.Slice(rows, func(i, j int) bool {
		ti, tj := rows[i].In+rows[i].Out, rows[j].In+rows[j].Out
		if ti != tj {
			return ti > tj
		}
		return rows[i].Pid < rows[j].Pid
	})
	return rows, skipped, nil
}

type nettopCols struct {
	header     []string
	name, in   int
	out, iface int
}

// nettopColumns 找第一个表头行并把关心的列翻成下标。找不到表头返回 false（调用方按读不到处理）。
//
// 认表头的凭据是**列名**而不是行号：bytes_in/bytes_out/interface/state/time 这些标签只可能出现在
// 表头行，数据行里全是数字与 `名字.pid`。这样即使输出前面被塞了别的东西，也不会把杂行当表头。
func nettopColumns(out string) (nettopCols, bool) {
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(ln, "\r"), ",")
		if len(f) < 3 || hasNamePid(f) {
			continue
		}
		c := nettopCols{header: f, name: -1, in: -1, out: -1, iface: -1}
		tagged := false
		for i, h := range f {
			switch strings.TrimSpace(h) {
			case "bytes_in":
				c.in, tagged = i, true
			case "bytes_out":
				c.out, tagged = i, true
			case "interface":
				c.iface, tagged = i, true
			case "time", "state", "rx_dupe", "rx_ooo", "re-tx", "rtt_avg", "rcvsize", "tx_win":
				tagged = true
			case "":
				// 进程列的空表头：本机实测就长这样。取**第一个**空位，末尾那个空字段是分隔符尾巴。
				if c.name < 0 && i > 0 {
					c.name = i
				}
				if i == 0 {
					c.name = 0 // `-k` 那种把 time 也排掉了的表头：名字在第一列
				}
			}
		}
		if tagged {
			return c, true
		}
	}
	return nettopCols{}, false
}

// hasNamePid 判断这行是不是数据行：有 `名字.pid` 就是。表头行永远没有（state、bytes_in 都不带数字尾巴）。
func hasNamePid(f []string) bool {
	for _, x := range f {
		if _, _, ok := splitNamePid(x); ok {
			return true
		}
	}
	return false
}

func looksLikeHeader(f []string) bool {
	for _, x := range f {
		x = strings.TrimSpace(x)
		if x == "time" || x == "bytes_in" || x == "bytes_out" || x == "interface" || x == "state" || x == "rx_dupe" {
			return true
		}
	}
	return false
}

func splitNamePid(s string) (string, int, bool) {
	m := reNettopNamePid.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", 0, false
	}
	pid, err := strconv.Atoi(m[2])
	if err != nil || pid <= 0 {
		return "", 0, false
	}
	return m[1], pid, true
}

// firstNamePid 在整行里找那个 name.pid（表头列数与实际不一致时的兜底，仍然是"读到的"而不是猜的：
// nettop 的 -P 模式每行只有一个 name.pid 形状的值）。
func firstNamePid(f []string) (string, int, bool) {
	for _, x := range f {
		if n, p, ok := splitNamePid(x); ok {
			return n, p, true
		}
	}
	return "", 0, false
}

func fieldAt(f []string, i int) string {
	if i < 0 || i >= len(f) {
		return ""
	}
	return f[i]
}

func parseUint(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0, errors.New("空的字节列")
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, err
	}
	return n, nil
}
