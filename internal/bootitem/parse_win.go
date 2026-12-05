package bootitem

import (
	"encoding/csv"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/yuhox/steward/internal/redact"
)

// Windows 三路来源的解析层。全部是纯函数：吃命令/注册表吐回来的文本，
// 不碰系统 —— 这样在 darwin 开发机上也能拿真机抓回来的夹具直接测，
// 跟 parse.go 里 plist/crontab 那批同一个待遇。
//
// 口径与 darwin 侧完全同族：
//   认不出的行原样收录带 Note，绝不悄悄丢（丢掉的代价是"看起来一条都没有"）；
//   命令行里凡有凭证类参数（token / password / secret 那一类）在这里就脱敏。

// backedValue 是一条可以安全删/可以安全还的键值快照（停用前备份的形状）。
type backedValue struct {
	typ  uint32
	data []byte
}

// REG_* 的取值来自 Win32 稳定常量（winnt.h），不引 windows 包：
// 本文件不带构建标签，解析层要在 darwin 开发机上拿真机夹具直接测。
const (
	runBackupPrefix        = "runkey-backup v1 "
	regNone         uint32 = 0
	regSz           uint32 = 1
	regExpandSz     uint32 = 2
	regBinary       uint32 = 3
	regDword        uint32 = 4
	regQword        uint32 = 11
)

// winSourceTag 是 Windows 三路来源的描述（Scan 的 Report.Source）。
// 单独放在无标签文件并给出 WinSourceTag：security 的常驻账一格跨包拿它当出处，
// 出处与实现只有这一处定义，才不会漂移。
const winSourceTag = "HKCU/HKLM Run·RunOnce(registry 原生) + schtasks /query CSV + sc query type= own"

// WinSourceTag 给跨包引用（security 的 judgeBootAccounts）。
func WinSourceTag() string { return winSourceTag }

// appendWinNote 与 scan_darwin.go 的 appendNote 同一条规矩：第一条不带分隔符。
// （darwin 那份带构建标签，这份留在无标签文件里给 Windows 解析器共用。）
func appendWinNote(dst, s string) string {
	if s == "" || strings.Contains(dst, s) {
		return dst
	}
	if dst == "" {
		return s
	}
	return dst + "；" + s
}

// ParseSchtasksCSV 解析 `schtasks /query /fo csv` 的输出。
//
// 形状（任务名与命令列在 CSV 里的位置不随系统语言变，表头文字会变，
// 所以按列序号取，不按表头名匹配）：
//
//	0 主机名, 1 任务名, 2 下次运行时间, 3 状态, 4 登录模式,
//	5 上次运行时间, 6 上次结果, 7 作者, 8 要运行的任务
//
// 任务名以 \ 开头（`\Microsoft\Windows\...`）。域按前缀判：
// \Microsoft\ 开头的是系统自带，其余按用户域报——但两域这一版都**只报告不动手**，
// 任务计划程序的停用要能写 C:\Windows\System32\Tasks\ 下的任务文件，未做。
// 只有表头（一行任务都没有）返回 error：真 Windows 机器上 \Microsoft 下必有任务，
// 空表更可能是这一趟没读到，按读不到处理。
func ParseSchtasksCSV(out string) ([]Item, error) {
	// PowerShell 重定向出来的 CSV 带 UTF-8 BOM：不剥掉第一列的名字就全废。
	out = strings.TrimPrefix(out, "\ufeff")
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("schtasks 的 CSV 读不通（%v）", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("schtasks 没有任何输出（命令没跑起来？）——这不是「没有计划任务」")
	}
	var items []Item
	for _, row := range rows[1:] { // 第一行是表头（文字随系统语言变，位置才是契约）
		rawName := strings.TrimSpace(col(row, 1))
		if rawName == "" {
			continue // 连任务名都没有的行没法收录成一条事实
		}
		it := Item{
			Kind:  "scheduledTask",
			Scope: "system",
			Label: strings.TrimPrefix(rawName, `\`),
		}
		if !strings.HasPrefix(rawName, `\Microsoft\`) {
			it.Scope = "user"
		}
		prog, red := redact.Secrets(col(row, 8))
		it.Program = prog
		notes := []string{"来源是 schtasks /query /fo csv；这一趟没读触发器（CSV 不带触发信息），调度细节未知"}
		if red {
			notes = append(notes, "命令行里有凭证类参数（token / password / secret 那一类），值已隐去")
		}
		if len(row) < 9 {
			notes = append(notes, fmt.Sprintf("这一行只有 %d 列（正常 9 列），要运行的命令这一格读不到", len(row)))
		}
		if st := col(row, 3); st != "" {
			notes = append(notes, "任务计划程序报的状态："+st)
		}
		it.Note = strings.Join(notes, "；")
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf(
			"schtasks 的 CSV 里除表头外没认出一条任务（%d 行）——按读不到处理，不是「没有计划任务」", len(rows)-1)
	}
	return items, nil
}

// afterColon 取 `SERVICE_NAME: Spooler` / `STATE              : 4  RUNNING`
// 冒号后面的内容（sc 的列名与冒号之间空格数不定，先吃列名再吃冒号）。
func afterColon(ln string) string {
	s := strings.TrimSpace(ln)
	if i := strings.IndexByte(s, ':'); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return ""
}

func col(row []string, i int) string {
	if i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}

// ParseScQuery 解析 `sc query type= own state= all` 的输出：一块一个服务，
// 以空行分隔，认得 SERVICE_NAME / DISPLAY_NAME / STATE 三行就够。
//
// STATE 的数字含义（WinSvc 常量）：1 STOPPED、2 START_PENDING、3 STOP_PENDING、
// 4 RUNNING、7 PAUSED。RUNNING/STOPPED 能给出「在不在跑」的定论；
// 过渡态（PENDING）与 PAUSED 谁都说不准它下一秒是起是停，Loaded 留 nil + Note，
// 不许把过渡态塌成「没在跑」。
func ParseScQuery(out string) ([]Item, error) {
	var items []Item
	for _, block := range strings.Split(out, "\n\n") {
		name, display, state := "", "", ""
		for _, ln := range strings.Split(block, "\n") {
			ln = strings.TrimSpace(ln)
			switch {
			case strings.HasPrefix(ln, "SERVICE_NAME"):
				name = afterColon(ln)
			case strings.HasPrefix(ln, "DISPLAY_NAME"):
				display = afterColon(ln)
			case strings.HasPrefix(ln, "STATE"):
				state = afterColon(ln)
			}
		}
		if name == "" {
			continue
		}
		it := Item{
			Kind:     "service",
			Scope:    "system", // Windows 服务全部挂 SCM（系统服务控制管理器）名下，写它要管理员
			Label:    name,
			Writable: false,
		}
		if display != "" && display != name {
			it.Note = appendWinNote(it.Note, "显示名："+display)
		}
		num, word, ok := parseSvcState(state)
		switch {
		case !ok:
			it.Loaded = nil
			it.Note = appendWinNote(it.Note,
				fmt.Sprintf("STATE 读成 %q，在不在跑这一趟判定不了", state))
		case word == "RUNNING":
			t := true
			it.Loaded = &t
		case word == "STOPPED":
			f := false
			it.Loaded = &f
		case word == "PAUSED":
			t := true
			it.Loaded = &t
			it.Note = appendWinNote(it.Note, "服务在 PAUSED（暂停），不是没在跑")
		default: // START_PENDING / STOP_PENDING 等过渡态
			it.Loaded = nil
			it.Note = appendWinNote(it.Note,
				fmt.Sprintf("服务处于过渡态 %s（state=%d），起没起这一趟说不准", word, num))
		}
		it.Note = appendWinNote(it.Note,
			"来源是 sc query type= own state= all（只列独占进程型服务）；服务命令行这一趟没读；"+
				"服务的启停要管理员，本产品只报告")
		items = append(items, it)
	}
	if len(items) == 0 {
		return nil, errors.New(
			"sc query 认不出任何一个服务（SERVICE_NAME 一条都没有）——按读不到处理，不是「没有服务」")
	}
	return items, nil
}

// parseSvcState 拆 `4  RUNNING` 这种「数字 + 词」的 STATE 值。
// 有的系统 STOPPED 只给数字不给词，按 1=STOPPED 补上。
func parseSvcState(s string) (num int, word string, ok bool) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, "", false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, "", false
	}
	w := ""
	if len(f) > 1 {
		w = strings.Trim(f[1], "()")
	} else if n == 1 {
		w = "STOPPED"
	} else {
		return n, "", false
	}
	return n, w, true
}

// BuildRunItems 由一个 Run/RunOnce 键里读出的值名→命令文本造条目。
// values 的每个值都进清单：读得动的键里的一条值就是一条「登录时会自己起」的事实。
// keyPath 是给界面看的完整路径（HKCU\... / HKLM\...），scope 只认 "user"/"system"。
func BuildRunItems(keyPath, scope string, values map[string]string) []Item {
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Strings(names)
	var items []Item
	for _, name := range names {
		prog, red := redact.Secrets(values[name])
		notes := []string{
			"来源是注册表 Run 键：登录时就起，是否真的在跑这一趟判定不了（Run 键只管「起」，不跟踪进程）",
		}
		if strings.Contains(keyPath, "\\RunOnce") {
			notes = append(notes, "RunOnce 只在下次登录跑一次，跑完系统自己删")
		}
		if red {
			notes = append(notes, "命令行里有凭证类参数（token / password / secret 那一类），值已隐去")
		}
		if values[name] == "" {
			notes = append(notes, "这条的值是空的：键值存在但没写命令，它启动什么说不清")
		}
		items = append(items, Item{
			Kind:      "runKey",
			Scope:     scope,
			Label:     name,
			Path:      keyPath + `\` + name,
			Program:   prog,
			RunAtLoad: true,
			// Loaded nil：Run 键没有「现在在不在跑」的回读路，nil 才是实话。
			Loaded:   nil,
			Writable: scope == "user",
			Note:     strings.Join(notes, "；"),
		})
	}
	return items
}

// ---- 台账备份的编码与反查 ----

// runBackupText 把一条键值编码成台账 Before 里的一行。
// name/data 走 strconv.Quote（任何字节都能无损往返），type 用文本名。
func runBackupText(key, name string, v backedValue) string {
	return fmt.Sprintf("%skey=%s name=%s type=%s data=%s",
		runBackupPrefix, key, strconv.Quote(name), typeText(v.typ), strconv.Quote(string(v.data)))
}

type runBackupRecord struct {
	key, name string
	val       backedValue
}

// parseRunBackup 是 runBackupText 的逆。形状固定，逐段找定界，
// 解不出来 ok=false —— 调用方必须拿一句「解不出」拒掉，不拿半个猜测写注册表。
func parseRunBackup(s string) (runBackupRecord, bool) {
	s = strings.TrimPrefix(strings.TrimPrefix(s, runBackupPrefix), "key=")
	const (
		nameMark = ` name="`
		typeMark = ` type=`
		dataMark = ` data="`
	)
	i := strings.Index(s, nameMark)
	if i < 0 {
		return runBackupRecord{}, false
	}
	key := s[:i]
	name, j, ok := unquoteAt(s, i+len(nameMark)-1)
	if !ok {
		return runBackupRecord{}, false
	}
	t := strings.Index(s[j:], typeMark)
	if t < 0 {
		return runBackupRecord{}, false
	}
	rest := s[j+t+len(typeMark):]
	d := strings.Index(rest, dataMark)
	if d < 0 {
		return runBackupRecord{}, false
	}
	typ, ok := typeOf(strings.TrimSpace(rest[:d]))
	if !ok {
		return runBackupRecord{}, false
	}
	raw, _, ok := unquoteAt(rest, d+len(dataMark)-1)
	if !ok {
		return runBackupRecord{}, false
	}
	return runBackupRecord{key: key, name: name, val: backedValue{typ: typ, data: []byte(raw)}}, true
}

// unquoteAt 从 s[start]=='"' 起读出一个 Go 引号串，返回（值, 结束位置, 成功否）。
func unquoteAt(s string, start int) (string, int, bool) {
	if start >= len(s) || s[start] != '"' {
		return "", 0, false
	}
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++ // 跳过转义后的那个字符
		case '"':
			v, err := strconv.Unquote(s[start : i+1])
			return v, i + 1, err == nil
		}
	}
	return "", 0, false
}

func typeText(t uint32) string {
	switch t {
	case regSz:
		return "REG_SZ"
	case regExpandSz:
		return "REG_EXPAND_SZ"
	case regBinary:
		return "REG_BINARY"
	case regDword:
		return "REG_DWORD"
	case regQword:
		return "REG_QWORD"
	default:
		return fmt.Sprintf("REG_%d", t)
	}
}

func typeOf(s string) (uint32, bool) {
	switch s {
	case "REG_SZ":
		return regSz, true
	case "REG_EXPAND_SZ":
		return regExpandSz, true
	case "REG_BINARY":
		return regBinary, true
	case "REG_DWORD":
		return regDword, true
	case "REG_QWORD":
		return regQword, true
	default:
		return 0, false
	}
}
