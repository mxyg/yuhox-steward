package security

// Windows 侧 J 组「安全」的判据层。纯函数：吃命令/注册表/文件吐回来的文本，
// 不碰系统 —— 在 darwin 开发机上拿真机夹具（testdata/netsh_fw_*.txt、
// defender_win.json）直接测，与 hosts.go / defense.go 的纯函数同一个待遇。
//
// 五道防线的 Windows 语义映射（与 macOS 那五道一一对照，不是照抄）：
//
//	macOS SIP / Gatekeeper / FileVault      → Windows 没有同名物；对应防线是
//	                                          Defender（实时防护）与 UAC（EnableLUA），
//	                                          各自单独一格，口径写在自己的判词里。
//	macOS 应用防火墙（全局 + 全丢）          → 三档配置文件（域/专用/公用），
//	                                          netsh advfirewall show allprofiles 一次问全。
//	macOS 监听口（netstat）                  → 本版没接（netstat -ano 的 Windows 形状
//	                                          另有解析面），在 Scope 里说，不假装有这一格。
//	macOS 常驻账（sfltool dumpbtm）          → internal/bootitem 三路扫描（Run 键/
//	                                          计划任务/服务），与 B 组同一趟口径。
//	                                          Windows Defender 是微软系统防线，不按
//	                                          「说不出来历的常驻」报。
//	macOS hosts / Chromium 主页劫持          → 同一套判据，文件与目录路径换 Windows 的。
//
// 铁律不变：只摊开、不动手，一颗 Windows 开关都不实现；病毒查杀不做（能力矩阵 J 组）。

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuhox/steward/internal/bootitem"
	"github.com/yuhox/steward/internal/healthcheck"
)

// Windows 出厂 hosts（Win10/11）整份都是注释（连 localhost 都注明"由 DNS 自己解"），
// 活动映射 0 条。基线就是空表：多一条活动映射就是有人动过。
var windowsDefaultHosts = []HostLine{}

// winScopeNote 是 Windows 侧这一格故意没做的事。由核心说，界面不另起一套说法。
const winScopeNote = "这一版只摊开、不动手：不改任何防线开关、不停服务、不改浏览器设置。" +
	"病毒查杀不做（没有特征库，也不打算联网上报；Windows 上的 Defender 是微软系统防线，" +
	"我们不查杀也不替它做判定）；" +
	"常驻账走 bootitem 三路扫描（Run 键/计划任务/服务），Defender 本身不按「说不出来历的常驻」报；" +
	"对外监听口与签名异常（Get-AuthenticodeSignature）这两路 Windows 没接，见对应格的说明"

// ---------------------------------------------------------------- Defender

// winDefenderScript 是 Defender 那一路的 PowerShell 脚本本体（与出处同源，测试钉着）。
// 一次调用问全：状态（AntivirusEnabled/RealTimeProtectionEnabled/AMServiceEnabled）、
// 引擎与病毒码版本、病毒码天数、威胁记录（Get-MpThreat 的条数与前 5 个名字）。
// Get-MpComputerStatus 在装了第三方杀软的机器上常见报错——那不是我们读不到系统，
// 是 Defender 本身没在管这台机器，原话如实带出。
const winDefenderScript = `[Console]::OutputEncoding=[System.Text.Encoding]::UTF8; ` +
	`$ProgressPreference='SilentlyContinue'; $ErrorActionPreference='Stop'; ` +
	`$s=Get-MpComputerStatus; $t=@(Get-MpThreat -ErrorAction SilentlyContinue); ` +
	`[pscustomobject]@{av=[bool]$s.AntivirusEnabled; rt=[bool]$s.RealTimeProtectionEnabled; ` +
	`svc=[bool]$s.AMServiceEnabled; engine=$s.AMEngineVersion; sig=$s.AntivirusSignatureVersion; ` +
	`sigAge=$s.AntivirusSignatureAge; threatCount=$t.Count; ` +
	`threats=@($t | Select-Object -First 5 -ExpandProperty ThreatName)} | ConvertTo-Json -Compress`

// defenderSrc 是 Defender 格的出处（与 winDefenderScript 同源）。
const defenderSrc = "powershell -NoProfile -NonInteractive（Get-MpComputerStatus + Get-MpThreat）"

// DefenderStatus 是 Defender 那份 JSON 解出来的形状。
type DefenderStatus struct {
	AVEnabled   *bool    `json:"av"`
	RTEnabled   *bool    `json:"rt"`
	SvcEnabled  *bool    `json:"svc"`
	EngineVer   string   `json:"engine"`
	SigVersion  string   `json:"sig"`
	SigAgeDays  *int64   `json:"sigAge"`
	ThreatCount int      `json:"threatCount"`
	Threats     []string `json:"threats"`
}

// ParseDefenderJSON 解 Get-MpComputerStatus 那一路的 JSON 输出。
// 输出为空 / 不是 JSON 都报错——Defender 服务被停（第三方杀软接管）时
// PowerShell 直接抛错，走的是调用方的 Err 那条路，不进这里。
func ParseDefenderJSON(text string) (DefenderStatus, error) {
	var out DefenderStatus
	t := strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if t == "" {
		return out, fmt.Errorf("PowerShell 一个字都没输出——Defender 这一路读不到")
	}
	if err := json.Unmarshal([]byte(t), &out); err != nil {
		return out, fmt.Errorf("输出不是认得形状的 JSON（判据要更新）：%v —— 原文前 60 字 %q",
			err, first60(t))
	}
	return out, nil
}

// judgeDefender 出 Defender 两格：状态（实时防护/服务/引擎版本）与威胁记录。
//
// 分两格的理由与 darwin 的 btm 两格同族：状态那一格永远回答「微软的防线还在不在」，
// 威胁那一格回答「它记过什么」。混一格，「引擎没跑」和「有威胁记录」是两种要紧程度。
func judgeDefender(raw Cmd) []healthcheck.Item {
	state := healthcheck.Item{
		Key: "defender", Title: "Windows Defender 实时防护",
		Source: defenderSrc + "（av=AntivirusEnabled，rt=RealTimeProtectionEnabled，svc=AMServiceEnabled）",
	}
	threats := healthcheck.Item{
		Key: "defender-threats", Title: "Defender 的威胁记录",
		Source: defenderSrc + "（Get-MpThreat：历史检测记录，不是当前活跃判定）",
	}
	if raw.Err != "" {
		state.Status, state.Value = healthcheck.StatusUnread, "读不到："+raw.Err+
			"——常见于第三方杀软接管后 Defender 服务停答：这本身就是一句话，但那句话在这里印不出来，得靠下一条来源"
		threats.Status, threats.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{state, threats}
	}
	st, err := ParseDefenderJSON(raw.Out)
	if err != nil {
		state.Status = healthcheck.StatusUnread
		state.Value = "读不到：" + err.Error()
		threats.Status, threats.Value = healthcheck.StatusUnread, "同上一格：这一路没读到"
		return []healthcheck.Item{state, threats}
	}
	switch {
	case st.RTEnabled != nil && *st.RTEnabled && st.AVEnabled != nil && *st.AVEnabled:
		state.Status = healthcheck.StatusOK
		state.Value = "实时防护开着"
	case st.AVEnabled != nil && !*st.AVEnabled:
		state.Status = healthcheck.StatusWarn
		state.Value = "Defender 的杀毒组件被关了（AntivirusEnabled=false）：这台机器当前可能由第三方杀软接管，也可能没人管"
		state.Fix = "这一页只摊开：开回 Defender 要在 Windows 安全中心动手，我们不碰"
	case st.RTEnabled != nil && !*st.RTEnabled:
		state.Status = healthcheck.StatusWarn
		state.Value = "实时防护关着（RealTimeProtectionEnabled=false）：新文件落地没人盯"
		state.Fix = "这一页只摊开：开回实时防护要在 Windows 安全中心动手，我们不碰"
	default:
		state.Status = healthcheck.StatusUnread
		state.Value = "读不到：返回里 av/rt 两把键都没给出（Defender 接口的形状变了，判据要更新）"
	}
	if st.SvcEnabled != nil && !*st.SvcEnabled && state.Status == healthcheck.StatusOK {
		state.Value += "；但服务那一档（AMServiceEnabled）是 false，Defender 本体没在好好跑"
	}
	detail := []string{}
	if st.EngineVer != "" {
		detail = append(detail, "引擎 "+st.EngineVer)
	}
	if st.SigVersion != "" {
		detail = append(detail, "病毒码 "+st.SigVersion)
	}
	if st.SigAgeDays != nil && *st.SigAgeDays >= 0 {
		d := strconv.FormatInt(*st.SigAgeDays, 10)
		line := "病毒码已有 " + d + " 天没更新"
		if *st.SigAgeDays == 0 {
			line = "病毒码是今天刚更新的"
		} else if *st.SigAgeDays > 14 {
			state.Status = healthcheck.StatusWarn
			state.Value += "；病毒码 " + d + " 天没更新"
			state.Fix = "这一页只摊开：更新要在 Windows 安全中心动手"
		}
		detail = append(detail, line)
	}
	if len(detail) > 0 {
		state.Value += "（" + strings.Join(detail, "，") + "）"
	}
	switch {
	case st.ThreatCount > 0:
		threats.Status = healthcheck.StatusWarn
		names := st.Threats
		if len(names) > 5 {
			names = names[:5]
		}
		threats.Value = fmt.Sprintf("威胁记录里有 %d 条（Defender 检测过的，处理没处理要看记录状态）：%s",
			st.ThreatCount, strings.Join(names, "、"))
		threats.Fix = "这一页只摊开：看与处理都在 Windows 安全中心 → 保护历史，我们不动手"
	case st.ThreatCount == 0:
		threats.Status = healthcheck.StatusOK
		threats.Value = "威胁记录 0 条（Get-MpThreat 跑完了，就是没有记录）"
	default:
		threats.Status = healthcheck.StatusUnread
		threats.Value = "读不到：threatCount 没给出"
	}
	return []healthcheck.Item{state, threats}
}

// ---------------------------------------------------------------- 防火墙三档

// FirewallProfile 是 netsh 一份输出里的一个配置文件档。
// State 只有 enabled / disabled 两档；判不出形状的档整体报错（见 ParseNetshFirewall）。
type FirewallProfile struct {
	Name  string // 域 / 专用 / 公用（英文系统给 Domain/Private/Public，按关键词归堆）
	State string
}

// ParseNetshFirewall 解 `netsh advfirewall show allprofiles` 的输出。
//
// netsh 的输出跟着系统 UI 语言走（zh-CN 给「操作模式 启用」，en 给
// "Operational mode  Enabled"），解析认两种形状：三档标题按
// 域/Domain、专用/Private、公用/Public 关键词归堆；开关按
// 启用/Enabled、禁用/Disabled 关键词判。两种都对不上就报错走 unread——
// 绝不把认不出的档当「关着」报，那是安全判词里最危险的一种编造。
func ParseNetshFirewall(out string) ([]FirewallProfile, error) {
	type block struct{ name, body string }
	var blocks []block
	var cur *block
	for _, raw := range strings.Split(out, "\n") {
		ln := strings.TrimSpace(raw)
		if ln == "" || strings.HasPrefix(ln, "---") {
			continue
		}
		// 标题行 = 以冒号收尾且不带开关关键词（netsh 的正文行不收冒号；
		// 中英文都按这个形状切，档名再按关键词归堆）。
		isHead := strings.HasSuffix(ln, ":") &&
			!strings.Contains(ln, "操作模式") &&
			!strings.Contains(strings.ToLower(ln), "operational mode")
		if isHead {
			blocks = append(blocks, block{name: strings.TrimSuffix(ln, ":"), body: ""})
			cur = &blocks[len(blocks)-1]
			continue
		}
		if cur != nil {
			cur.body += "\n" + ln
		}
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("这份输出里认不出任何配置文件标题（前 60 字 %q）", first60(out))
	}
	var outProfiles []FirewallProfile
	for _, b := range blocks {
		name := ""
		switch {
		case strings.Contains(b.name, "域") || strings.Contains(b.name, "Domain"):
			name = "域"
		case strings.Contains(b.name, "专用") || strings.Contains(b.name, "Private"):
			name = "专用"
		case strings.Contains(b.name, "公用") || strings.Contains(b.name, "Public"):
			name = "公用"
		default:
			name = b.name
		}
		// 操作模式那一行是判据所在；防火墙策略/日志那几行与开关无关。
		var state string
		for _, ln := range strings.Split(b.body, "\n") {
			low := strings.ToLower(ln)
			modeLine := strings.Contains(low, "操作模式") || strings.Contains(low, "operational mode")
			if !modeLine {
				continue
			}
			switch {
			case strings.Contains(ln, "禁用") || strings.Contains(low, "disable"):
				state = "disabled"
			case strings.Contains(ln, "启用") || strings.Contains(low, "enable"):
				state = "enabled"
			}
			break
		}
		if state == "" {
			return nil, fmt.Errorf("%s 配置文件里认不出操作模式的开关（标题 %q，正文前 60 字 %q）",
				name, b.name, first60(b.body))
		}
		outProfiles = append(outProfiles, FirewallProfile{Name: name, State: state})
	}
	if len(outProfiles) < 3 {
		return nil, fmt.Errorf("三档只认出 %d 档（域/专用/公用少档了）——按读不到处理", len(outProfiles))
	}
	return outProfiles, nil
}

// judgeFirewallWin 出防火墙一格：三档并一条，哪档关着点名哪档。
func judgeFirewallWin(raw Cmd) healthcheck.Item {
	it := healthcheck.Item{
		Key: "firewall", Title: "防火墙（域/专用/公用 三档）",
		Source: "netsh advfirewall show allprofiles（操作模式：域/专用/公用各一档）",
	}
	if raw.Err != "" {
		it.Status, it.Value = healthcheck.StatusUnread, "读不到："+raw.Err
		return it
	}
	profs, err := ParseNetshFirewall(raw.Out)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：这份 netsh 的形状认不出（判据要更新）：" + err.Error()
		return it
	}
	var off, on []string
	for _, p := range profs {
		if p.State == "enabled" {
			on = append(on, p.Name)
		} else {
			off = append(off, p.Name)
		}
	}
	switch {
	case len(off) == 0:
		it.Status = healthcheck.StatusOK
		it.Value = fmt.Sprintf("%d 档全开着：%s", len(on), strings.Join(on, "、"))
	default:
		it.Status = healthcheck.StatusWarn
		it.Value = fmt.Sprintf("%d 档关着（线 = 三档全要开着）：%s；开着的有 %s",
			len(off), strings.Join(off, "、"), strings.Join(on, "、"))
		it.Fix = "这一页只摊开：开防火墙要在 Windows 安全中心动手，我们不碰"
	}
	return it
}

// ---------------------------------------------------------------- UAC

// judgeUAC 出 UAC 一格。value 从注册表 EnableLUA 现读（采集层读，这里只判）。
// ok=false 时带 readErr——「键读不到」和「UAC 关着」是两句话，绝不许塌成一句。
func judgeUAC(value uint64, ok bool, readErr string) healthcheck.Item {
	it := healthcheck.Item{
		Key: "uac", Title: "UAC（用户账户控制）",
		Source: `registry HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System 的 EnableLUA`,
	}
	if !ok {
		it.Status, it.Value = healthcheck.StatusUnread, "读不到："+readErr+
			"——这不等于「UAC 关着」"
		return it
	}
	switch value {
	case 1:
		it.Status = healthcheck.StatusOK
		it.Value = "开着（EnableLUA=1）：装东西、改系统设置要过同意框"
	case 0:
		it.Status = healthcheck.StatusWarn
		it.Value = "关着（EnableLUA=0）：程序改系统不问任何人——静默装驱动、写计划任务全畅通"
		it.Fix = "这一页只摊开：开回 UAC 要在控制面板动手，我们不碰（改完还要重启才生效，也不做）"
	default:
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：EnableLUA=" + strconv.FormatUint(value, 10) +
			"（不是 0/1 的值没见过，原样带上不判）"
	}
	return it
}

// ---------------------------------------------------------------- 开机自启账

// judgeBootAccounts 出常驻/自启账一格：复用 internal/bootitem 的三路扫描
// （HKCU/HKLM Run·RunOnce + schtasks + sc query），与 B 组同一趟口径。
//
// 微软自家的 Windows Defender 不在这里判「说不出来历」——它就是系统防线，
// 会在服务清单里出现（MsMpEng/WinDefend），那是正常形状，不是来源不明。
func judgeBootAccounts(rep bootitem.Report, err error) healthcheck.Item {
	it := healthcheck.Item{
		Key: "boot", Title: "开机自启账（与 B 组同源）",
		Source: bootitem.WinSourceTag() + "——与 B 组后台常驻同一趟扫描；Defender（MsMpEng/WinDefend 等）是微软系统防线，不按「说不出来历的常驻」报",
	}
	if err != nil {
		it.Status, it.Value = healthcheck.StatusUnread, "读不到：三路扫描整趟没跑成（"+err.Error()+"）"
		return it
	}
	var user, sys int
	for _, item := range rep.Items {
		if item.Scope == "user" {
			user++
		} else {
			sys++
		}
	}
	switch {
	case len(rep.Items) == 0 && len(rep.Unread) == 0 && err == nil && len(rep.Errors) > 0:
		it.Status, it.Value = healthcheck.StatusUnread, "读不到："+strings.Join(rep.Errors, "；")
		return it
	case len(rep.Items) == 0 && len(rep.Unread) > 0:
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：三路来源一条都没列出，各有原因——" + strings.Join(rep.Unread, "；")
		return it
	}
	v := fmt.Sprintf("%d 条（用户域 %d / 系统域 %d）：注册表 Run·RunOnce、计划任务、服务三路合计", len(rep.Items), user, sys)
	if len(rep.Unread) > 0 {
		it.Status = healthcheck.StatusWarn
		v += fmt.Sprintf("；%d 路读不到：%s", len(rep.Unread), strings.Join(rep.Unread, "；"))
	} else {
		it.Status = healthcheck.StatusOK
	}
	it.Value = v
	it.Fix = "这一页只摊开：逐条名单与停用/启用在 B 组那一页，安全页不摆动手"
	return it
}

// ---------------------------------------------------------------- hosts（Windows 口径）

// JudgeHostsWin 出 Windows 的 hosts 一格。口径与 darwin 的 JudgeHosts 同一套
// （出厂之外一条多一行就算有人动过，指回本机与指到别处两族分开说），
// 只是出厂基线不同：Windows 的出厂 hosts 全是注释，活动映射 0 条。
func JudgeHostsWin(text string, readErr string) healthcheck.Item {
	it := healthcheck.Item{
		Key: "hosts", Title: "hosts 文件里的域名指向",
		Source: `%SystemRoot%\System32\drivers\etc\hosts（Windows 出厂这份全是注释，活动映射 0 条）`,
	}
	if readErr != "" {
		it.Status, it.Value = healthcheck.StatusUnread, "读不到："+readErr
		return it
	}
	if strings.TrimSpace(text) == "" {
		it.Status, it.Value = healthcheck.StatusUnread, "读不到：这个文件一个字都没有（按没判处理）"
		return it
	}
	lines, err := ParseHosts(text)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：这份 hosts 的形状认不出（判据要更新）：%v —— 原文前 60 字 %q",
			err, first60(text))
		return it
	}
	extra := extraHostLinesWith(lines, windowsDefaultHosts)
	if len(extra) == 0 {
		it.Status = healthcheck.StatusOK
		it.Value = "没动过：出厂（全是注释，活动映射 0 条）之外一条活动映射都没有"
		return it
	}
	var local, away []string
	for _, l := range extra {
		s := l.Addr + " → " + strings.Join(l.Names, "、")
		if isLoopbackish(l.Addr) {
			local = append(local, s)
		} else {
			away = append(away, s)
		}
	}
	it.Status = healthcheck.StatusWarn
	it.Value = fmt.Sprintf("出厂之外多 %d 条活动映射（线 = Windows 出厂 0 条，多一条就是有人改过，改过得能说出是谁改的）",
		len(extra))
	if len(local) > 0 {
		it.Value += fmt.Sprintf("；%d 条指回本机（后果是那个域名在这台机器上查不到）：%s",
			len(local), strings.Join(local, "；"))
	}
	if len(away) > 0 {
		it.Value += fmt.Sprintf("；%d 条指到别台机器上（这一族才是域名带路的形状）：%s",
			len(away), strings.Join(away, "；"))
	}
	it.Fix = "这一页只摊开给你看，不动这个文件：改 hosts 要管理员权限，写错了整台机器上网都成问题"
	return it
}
