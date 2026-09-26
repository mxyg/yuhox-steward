// Package stats 是核心的第二个能力：机器现在什么样。
//
// 全是只读的，不提权、不写任何系统状态。这个包最要紧的一条不是「取到数」，
// 而是**取不到时说真话**：每个解析函数在没有可信输出时返回 error，
// 调用方把那一格标成「读不到」，绝不允许留一个 0 在界面上被读成「占用 0%」。
package stats

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func fixture(name string) (string, error) {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		return "", err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return "", fmt.Errorf("fixture %s 是空的——空文件上的「通过」不算通过", name)
	}
	return string(b), nil
}

var (
	rePageSize = regexp.MustCompile(`page size of (\d+) bytes`)
	// vm_stat 的行有两类：`Pages active:` 和带引号的 `"Translation faults":`。只认前者。
	rePageLine = regexp.MustCompile(`(?m)^Pages ([a-zA-Z -]+?):\s+([\d,]+)\.\s*$`)
)

func toU(s string) uint64 {
	n, _ := strconv.ParseUint(strings.ReplaceAll(s, ",", ""), 10, 64)
	return n
}

// ParseVMStat 认标签，不认行号；页大小**从输出自己那行读**（本机 16384，硬编码 4096 的会在
// 任何一台 M 系机器上把内存算成 4 倍）。返回的 map 键统一小写：
// free/active/inactive/speculative/purgeable/wired/compressor。
func ParseVMStat(out string) (map[string]uint64, uint64, error) {
	pm := rePageSize.FindStringSubmatch(out)
	if pm == nil {
		return nil, 0, errors.New("vm_stat 里没认出页大小那一行")
	}
	pageSize := toU(pm[1])
	if pageSize == 0 {
		return nil, 0, errors.New("页大小读成 0")
	}
	pages := map[string]uint64{}
	for _, m := range rePageLine.FindAllStringSubmatch(out, -1) {
		label := strings.ToLower(strings.TrimSpace(m[1]))
		switch label {
		case "wired down":
			label = "wired"
		case "occupied by compressor":
			label = "compressor"
		}
		pages[label] = toU(m[2])
	}
	for _, need := range []string{"active", "inactive", "free", "wired", "compressor"} {
		if _, ok := pages[need]; !ok {
			return nil, 0, fmt.Errorf("vm_stat 里没认出 %s 这一项", need)
		}
	}
	return pages, pageSize, nil
}

type Mem struct {
	Total       uint64 `json:"total"`
	Used        uint64 `json:"used"`
	Reclaimable uint64 `json:"reclaimable"`
	Wired       uint64 `json:"wired"`
	Compressed  uint64 `json:"compressed"`
	PageSize    uint64 `json:"pageSize"`
}

// MemView 是内存的口径，界面上要能把这条式子说出来：
//
//	已用   = active + wired + compressor      （拿不回来的那三坨）
//	可回收 = free + speculative + inactive    （inactive 常常最大，算进「已用」就是吓人）
//
// 这不是「提速百分比」那种没口径的数——两边一起印，用户才知道关掉一个 App 到底能回多少。
func MemView(pages map[string]uint64, pageSize, totalBytes uint64) (Mem, error) {
	if totalBytes == 0 {
		return Mem{}, errors.New("内存总量是 0，分母不能用")
	}
	for _, k := range []string{"active", "inactive", "free", "speculative", "wired", "compressor"} {
		if _, ok := pages[k]; !ok {
			return Mem{}, fmt.Errorf("缺 %s 这一项，算不出可信的内存口径", k)
		}
	}
	m := Mem{
		Total: totalBytes, PageSize: pageSize,
		Used:        (pages["active"] + pages["wired"] + pages["compressor"]) * pageSize,
		Reclaimable: (pages["free"] + pages["speculative"] + pages["inactive"]) * pageSize,
		Wired:       pages["wired"] * pageSize,
		Compressed:  pages["compressor"] * pageSize,
	}
	if m.Used+m.Reclaimable > m.Total*11/10 {
		// 页大小或总量有一边读错了：这两坨不该比总内存大出 10% 以上。
		return Mem{}, fmt.Errorf("算出来的内存对不上总量（used=%d +可回收=%d > 总=%d），按读不出处理", m.Used, m.Reclaimable, m.Total)
	}
	return m, nil
}

type Counter struct {
	In, Out uint64
	OK      bool
}

// ParseNetIBN 解析 `netstat -ibn`。
// 三个真机坑：① Link 行没有 Address 列，所以同一文件里有 10 和 11 字段两种行；
// ② 同一接口每个地址族重复一行，计数器值相同；③ 数字列里会出现 "-"（Ierrs 那些），
// 所以**从尾部数列**：Coll / Obytes / Oerrs / Opkts / Ibytes / Ierrs / Ipkts。
func ParseNetIBN(out string) (map[string]Counter, error) {
	res := map[string]Counter{}
	lines := strings.Split(out, "\n")
	seen := 0
	for _, ln := range lines[1:] { // [0] 是表头
		f := strings.Fields(ln)
		if len(f) < 10 {
			continue
		}
		name := strings.TrimSuffix(f[0], "*")
		if name == "Name" { // -ibn 在接口多时会重印一次表头
			continue
		}
		in, outBytes := toU(f[len(f)-5]), toU(f[len(f)-2])
		c := res[name]
		if in > c.In {
			c.In = in
		}
		if outBytes > c.Out {
			c.Out = outBytes
		}
		c.OK = true
		res[name] = c
		seen++
	}
	if seen == 0 {
		return nil, errors.New("netstat -ibn 一行都没认出来（列形状变了）")
	}
	return res, nil
}

// DefaultIfaces 从 `netstat -rn` 认默认路由指向的网卡（本机 en0；`route` 命令在这台机器上根本没有）。
func DefaultIfaces(rnOut string) []string {
	var out []string
	for _, ln := range strings.Split(rnOut, "\n") {
		f := strings.Fields(ln)
		if len(f) >= 4 && f[0] == "default" && f[1] != "Destination" {
			out = append(out, f[3])
		}
	}
	return out
}

// NetIfaces 决定「网速算哪几块口」。lo0 永远排除：本机 loopback 累计 2.1 万亿字节，
// 算进去的数会让人以为在跑满 100G。默认路由落在隧道（utun/ppip/ipsec，VPN 常见）时，
// 隧道口自己不计数，退回「名字像物理口且这一轮计数器有动静」的那些。
func NetIfaces(counters map[string]Counter, defs []string) []string {
	var pick []string
	for _, d := range defs {
		if isTunnel(d) {
			continue
		}
		if c, ok := counters[d]; ok && c.OK {
			pick = append(pick, d)
		}
	}
	if len(pick) > 0 {
		return pick
	}
	for name, c := range counters {
		if name == "lo0" || isTunnel(name) || !c.OK || !isPhysical(name) {
			continue
		}
		if c.In+c.Out > 0 {
			pick = append(pick, name)
		}
	}
	sort.Strings(pick)
	return pick
}

func isTunnel(n string) bool {
	return strings.HasPrefix(n, "utun") || strings.HasPrefix(n, "ppip") || strings.HasPrefix(n, "ipsec")
}

func isPhysical(n string) bool {
	return strings.HasPrefix(n, "en") || strings.HasPrefix(n, "bridge") || strings.HasPrefix(n, "bond")
}

type NetPair struct{ In, Out uint64 }

func SumNet(counters map[string]Counter, ifaces []string) (NetPair, error) {
	if len(ifaces) == 0 {
		return NetPair{}, errors.New("没有可算的网卡")
	}
	var p NetPair
	for _, i := range ifaces {
		c, ok := counters[i]
		if !ok || !c.OK {
			return NetPair{}, fmt.Errorf("网卡 %s 的计数器读不出", i)
		}
		p.In += c.In
		p.Out += c.Out
	}
	return p, nil
}

// NetRate 摊成每秒。计数器只会往前走，变小意味着升级/重建/换口 —— 这一轮直接报读不出，
// 取绝对值会得到一个从没发生过的速度（这是本包里最像「数字没错但结论是假」的一格）。
func NetRate(prev, cur NetPair, secs float64) (rx, tx float64, err error) {
	if secs <= 0 {
		return 0, 0, errors.New("窗口秒数不大于 0")
	}
	if cur.In < prev.In || cur.Out < prev.Out {
		return 0, 0, fmt.Errorf("网卡计数器回绕（in %d→%d, out %d→%d），这一轮网速读不出", prev.In, cur.In, prev.Out, cur.Out)
	}
	return float64(cur.In-prev.In) / secs, float64(cur.Out-prev.Out) / secs, nil
}

type Proc struct {
	PID    int     `json:"pid"`
	CPUPct float64 `json:"cpuPct"`
	MemPct float64 `json:"memPct"`
	Comm   string  `json:"comm"`
}

// ParsePS 解析 `ps -Aceo pid,pcpu,pmem,comm -r`。
// 名字里带空格与括号（"Google Chrome Helper (Renderer)"），所以只切前三个字段，剩下的整体当名字。
// 排序自己来一遍，不依赖 -r 的输出顺序。
func ParsePS(out string, top int) ([]Proc, error) {
	var list []Proc
	for _, ln := range strings.Split(out, "\n") {
		f := strings.Fields(ln)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		cpu, err2 := strconv.ParseFloat(f[1], 64)
		mem, err3 := strconv.ParseFloat(f[2], 64)
		if err1 != nil || err2 != nil || err3 != nil || pid <= 0 {
			continue // 表头行与别的表都从这里被挡掉：pid 不是数字
		}
		list = append(list, Proc{PID: pid, CPUPct: cpu, MemPct: mem, Comm: strings.Join(f[3:], " ")})
	}
	if len(list) == 0 {
		return nil, errors.New("ps 输出里没认出一条进程 —— 按读不出处理，不是「0 个进程」")
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CPUPct != list[j].CPUPct {
			return list[i].CPUPct > list[j].CPUPct
		}
		return list[i].PID < list[j].PID
	})
	if top > 0 && len(list) > top {
		list = list[:top]
	}
	return list, nil
}

var reSwap = regexp.MustCompile(`total = ([\d.]+)([KMG]?)\s+used = ([\d.]+)([KMG]?)`)

// ParseSwap 认 `sysctl -n vm.swapusage`（形如 `total = 1024.00M  used = 262.19M  free = ...`）。
func ParseSwap(out string) (total, used uint64, err error) {
	m := reSwap.FindStringSubmatch(out)
	if m == nil {
		return 0, 0, errors.New("vm.swapusage 形状不认识")
	}
	t, err1 := binary(m[1], m[2])
	u, err2 := binary(m[3], m[4])
	if err1 != nil || err2 != nil {
		return 0, 0, errors.New("swap 数字解析失败")
	}
	return t, u, nil
}

func binary(num, unit string) (uint64, error) {
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, err
	}
	mul := uint64(1)
	switch unit {
	case "K":
		mul = 1024
	case "M":
		mul = 1024 * 1024
	case "G":
		mul = 1024 * 1024 * 1024
	case "":
	}
	return uint64(f * float64(mul)), nil
}
