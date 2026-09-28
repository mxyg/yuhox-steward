// Package procs 是 B 组「进程与启动项」的核心：看得见（采集/归组/树）、
// 判得准（残留/孤儿/白名单）、动得了手且只动该动的（两档处置 + 登记处）。
//
// 这个包立在仓库里最要紧的三条纪律，全部来自能力矩阵 B 组红线：
//
//  1. 系统关键进程白名单写死在代码里（protect.go），配置或调用方给的名单
//     只许往上添、不许从里删 —— 因此判定入口不接受任何「名单」参数。
//  2. 批量回收只碰登记处里来源可查的 pid（registry.go），其余一律只报告不动手。
//  3. 一次处置成功与否只由回读决定（那个 pid 在不在、lstart 还是不是同一个），
//     永远不由 kill() 的返回或信号「发出去了」决定 —— 发信号不等于杀死。
//
// 取不到的东西一律返回 error 而不是零值：0 个进程、0% 空闲内存在界面上都会被
// 读成一句没发生过的好话（internal/stats 同一口径）。
package procs

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuhox/steward/internal/redact"
	"unicode/utf8"
)

// Proc 是一条进程实采。Started 是 ps lstart 原样（含内核给的列对齐空格），
// 它的用途不是展示：pid 会被复用，「同一个 pid 其实已经换了一个进程」只能靠
// 动手前后各读一次 lstart 来拆穿，所以这个字段必须跟着走。
//
// Comm 取完整命令行（Args 的 argv[0]，即第一个词）。这里要说清平台的底：
// ps 的 comm= 列被内核截到 16 字符且时而全路径时而只有名字，给不了「全路径」；
// 唯一可信的整条命令行是 args=，所以 Comm 从它派生。argv[0] 本身含空格的
// （Chrome 这类 App）在 args 里没有可靠的切分点，Comm 会截半 —— 这是读到的
// 真实形状，不为它编一个「看起来完整」的路径。
type Proc struct {
	Pid     int     `json:"pid"`
	Ppid    int     `json:"ppid"`
	User    string  `json:"user"`
	CpuPct  float64 `json:"cpuPct"`
	RssKB   uint64  `json:"rssKB"`
	Started string  `json:"started"`
	Comm    string  `json:"comm"`
	Args    string  `json:"args"`
}

// psFormat 是采集与回读共用的列布局（解释见 scan_darwin.go）。
// 放在不带构建标签的文件里，是为了处置路径的回读在任何平台都拼得出同一形状。
const psFormat = "pid=,ppid=,user=,pcpu=,rss=,lstart=,args="

// Args 的截断上限：400 字节。截了要在末尾留 "…"，让看的人知道后面还有话。
const argsCapBytes = 400

// Snapshot 是一轮采集的全貌。Errors 的约定和 internal/stats 一样硬：
// 空数组只许表示「全都读到了」；哪一路缺了就写哪一路，不许沉默。
type Snapshot struct {
	Procs  []Proc   `json:"procs"`
	Errors []string `json:"errors"`
}

// rePsLine 锁死列形状：pid ppid user pcpu rss lstart args。
// lstart 固定是「三字母星期 空格 三字母月份 空格 日 空格 时间 空格 四位年」，
// 日可能是个位数且前面补空格，所以用 \d{1,2} 并允许多一个空格；
// args 是最后一列，吃掉年后的所有非空 —— 这就是为什么自由文本必须排在最后。
var rePsLine = regexp.MustCompile(`^(\d+) +(\d+) +(\S+) +([\d.]+) +(\d+) +([A-Za-z]{3} [A-Za-z]{3} +\d{1,2} \d{2}:\d{2}:\d{2} \d{4}) +(.*)$`)

var psMonths = map[string]bool{"Jan": true, "Feb": true, "Mar": true, "Apr": true, "May": true, "Jun": true,
	"Jul": true, "Aug": true, "Sep": true, "Oct": true, "Nov": true, "Dec": true}

// ParsePs 解析 ps 采集到的 stdout（列序 pid,ppid,user,pcpu,rss,lstart,args）。
// 认不出的整行丢弃、绝不猜半个字段；一条都没认出来返回 error ——
// 「0 个进程」在这台机器上从没发生过，解析失败和进程表为空必须分家。
func ParsePs(out string) ([]Proc, error) {
	procs, dropped, err := parsePsLines(out)
	if err != nil {
		return nil, err
	}
	if dropped > 0 {
		// 解析器单独被调用时（比如吃测试夹具），丢行必须说得出：
		// 静默少几条会被读成「机器上就只有这些」。
		return procs, fmt.Errorf("ps 输出里有 %d 行没能完整解析（已丢弃，未计入）", dropped)
	}
	return procs, nil
}

// parsePsLines 给 Scan 用：dropped 计数单独交回去，让 Snapshot.Errors 说话，
// 而不是把丢行混进 error 里让调用方误以为整路失败。
func parsePsLines(out string) ([]Proc, int, error) {
	var procs []Proc
	dropped := 0
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		m := rePsLine.FindStringSubmatch(ln)
		if m == nil {
			dropped++
			continue // 表头行（PID PPID …）与形状不对的行都从这挡住
		}
		mon := m[6][4:7]
		if !psMonths[mon] {
			dropped++
			continue
		}
		pid, err1 := strconv.Atoi(m[1])
		ppid, err2 := strconv.Atoi(m[2])
		cpu, err3 := strconv.ParseFloat(m[4], 64)
		rss, err4 := strconv.ParseUint(m[5], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || pid <= 0 {
			dropped++
			continue
		}
		argsRaw := m[7]
		comm := argsRaw
		if f := strings.Fields(argsRaw); len(f) > 0 {
			comm = f[0]
		}
		// 脱敏在解析这一层做，不等界面：这份 Args 会原样进 `steward procs --json` 的 stdout。
		// Comm 是从原始 argv[0] 派的 —— 程序路径不是凭证，被吃掉就没法判断该不该动这个进程。
		args, _ := redact.Secrets(argsRaw)
		procs = append(procs, Proc{
			Pid: pid, Ppid: ppid, User: m[3], CpuPct: cpu, RssKB: rss,
			Started: m[6], Comm: comm, Args: clipArgs(args),
		})
	}
	if len(procs) == 0 {
		// 这一句要带上"拿到的是什么"：2026-09-29 本机 §7 那一跑里 ps 退 0、stdout 一句都没被认出，
		// 屏幕上就只剩这一句 —— 分不清是 ps 真给了空表、给了半行、还是整表形状变了。
		// 没有这几个数，下一次撞上还得从头猜（这一路是"读不到"，不是"0 个进程"，更要说清凭什么）。
		return nil, dropped, fmt.Errorf(
			"ps 输出里没认出一条进程 —— 按读不出处理，不是「0 个进程」"+
				"（这一趟拿到 %d 字节 / %d 行，%d 行因形状不对被丢）",
			len(out), strings.Count(out, "\n"), dropped)
	}
	sort.Slice(procs, func(i, j int) bool { return procs[i].Pid < procs[j].Pid })
	return procs, dropped, nil
}

// clipArgs 截断到 400 字节并在末尾标 "…"。回退到 rune 边界是必须的：
// 截在多字节 UTF-8 中间，Swift 那边整串都编码不了。
func clipArgs(s string) string {
	if len(s) <= argsCapBytes {
		return s
	}
	i := argsCapBytes
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + "…"
}
