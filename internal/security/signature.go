package security

import (
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/healthcheck"
)

// 这一节判的是"这个包到底是谁封的、封完之后有没有被动过"。
//
// 只用 spctl 那一道 assess，不再另跑 codesign：两个命令报的是同一件事（谁签的、
// 封得对不对），跑两遍就是同一个事实的第二副本，而 assess 恰好像是苹果
// 自己放行时走的那一条 —— 我们报的口径要和系统实际用的口径一致。
//
// 也不用批量 assess。本机实测（2026-09-29 同一台机器，多次）：一次给多个路径时，
// 批会停在**第一家印出来的不是「路径: accepted / rejected」那句形状**的包上，
// 后面的家一个字都不印（12 家那一批只出 9 家判词，停在
// `/Applications/Blender.app: a sealed resource is missing or invalid` 那一家）；
// 而只报 rejected 的那几家并不会断批（实测把 ad-hoc 包放第一位，后面的 Chrome 照样判）。
// 断批那一家自己的退出码是 1，rejected 是 3，accepted 是 0 —— 一批给的是第一家不通过
// 那一路的码，从不是"办砸了还退 0"，但同样当不了判据：它说不了"几家没查到"。
// 批量看着省几倍时间，实际会把"没查到的那几家"说成"查过了"，那一句话是假话。
// 所以一家一次，数量靠预算卡，几家没查到由 Checked/Skipped 那两个数留底。
type Assess struct {
	Path   string
	Phrase string // 冒号后面那一句，苹果原话
	Source string // source= 那一行
	Origin string // origin=  那一行
}

// SigRaw 是这一格要的全部材料。
//
// Skipped 是"预算用尽没来得及查的家数"：截断必须留话，默默少一半
// 和"这台机器就这几家"在屏幕上长得一模一样。
type SigRaw struct {
	Out     string
	Err     string
	Checked int
	Skipped int
}

var assessSkipPrefixes = []string{"source=", "origin=", "notary=", "real ", "user ", "sys "}

// ParseAssess 把一家（或几家串在一起）的 assess 原话拆成结构。
//
// 拆法只认"不是 source=/origin= 那一族"的行为新一家的开头：
// origin= 那句里就有 ": "（"Developer ID Application: 某公司 (TEAMID)"），
// 拿冒号当分隔符会把第三方的公司名当成包路径。
func ParseAssess(out string) ([]Assess, error) {
	var recs []Assess
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		if hasAnyPrefix(trimmed, assessSkipPrefixes) {
			if len(recs) == 0 {
				// 一开头就是附属行：那说明我们连哪一家都不知道了，报错走 unread。
				return nil, fmt.Errorf("这份输出的第一行不是「路径: 结论」那一句：%q", first60(trimmed))
			}
			last := &recs[len(recs)-1]
			switch {
			case strings.HasPrefix(trimmed, "source="):
				last.Source = strings.TrimSpace(strings.TrimPrefix(trimmed, "source="))
			case strings.HasPrefix(trimmed, "origin="):
				last.Origin = strings.TrimSpace(strings.TrimPrefix(trimmed, "origin="))
			}
			continue
		}
		i := strings.Index(line, ": ")
		if i <= 0 {
			// 这一行既不是附属行，也没有「路径: 结论」那个冒号：
			// 苹果换了排版，或者我们给的参数串了行。跳过会悄悄少一家，所以报错。
			return nil, fmt.Errorf("这一行不像 assess 的形状：%q", first60(line))
		}
		recs = append(recs, Assess{
			Path:   strings.TrimSpace(line[:i]),
			Phrase: strings.TrimSpace(line[i+2:]),
		})
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("这份输出里一家都没有（前 60 字：%q）", first60(out))
	}
	return recs, nil
}

func hasAnyPrefix(s string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// 每一类的名字就是给客户看的那一句。
// 归类只按本机实测到的形状，一条一条对上（sig-*.txt 那五份夹具就是当场抓的）：
//
//	accepted + source=Notarized Developer ID   → 已签名并已公证
//	accepted + source=Developer ID            → 有签名但没公证（手写的另一档，这台机器没有）
//	"a sealed resource is missing or invalid"  → 封好之后被动过（ToDesk 本机实测）
//	"code has no resources but signature…"     → 签名声明的资源不在（我们自己那包实测）
//	"No such file or directory"                → 登记里还在，盘上已经不在了
//	rejected                                   → 苹果不放行，这是另一件事，不算签名异常
const (
	sigOK         = "已签名并已公证"
	sigNoNotary   = "有签名但没公证"
	sigTampered   = "封好之后被动过"
	sigNoResource = "签名声明的资源不在包里"
	sigGone       = "登记里还在，盘上已经不在了"
	sigBlocked    = "苹果不放行"
	sigUnknown    = "没有可用签名"
)

// classifyAssess 给一家定类。认不出来的形状返回 ok=false —— 那种一家
// 由调用方写成"这句话我们没归类"，不硬挑一类。
func classifyAssess(a Assess) (string, bool) {
	low := strings.ToLower(a.Phrase)
	switch {
	case low == "accepted":
		src := strings.ToLower(a.Source)
		switch {
		case strings.Contains(src, "notarized"):
			return sigOK, true
		case a.Source == "":
			return "", false
		default:
			return sigNoNotary, true
		}
	case strings.Contains(low, "sealed resource is missing or invalid"):
		return sigTampered, true
	case strings.Contains(low, "code has no resources"):
		return sigNoResource, true
	case strings.Contains(low, "no usable signature"):
		return sigUnknown, true
	case strings.Contains(low, "no such file or directory"):
		return sigGone, true
	case low == "rejected":
		return sigBlocked, true
	default:
		return "", false
	}
}

// isAnomaly 判这一类要不要算"签名异常"。
//
// rejected 不在其中：本机实测 /System/Applications/Calculator.app 在 -t install
// 这个口径下也是 rejected（系统包的签名口径本来就不同）。把它报成异常，
// 第一屏就会对客户说一句假话，而这颗灯一旦假过就再没人信了。
func isAnomaly(cat string) bool {
	switch cat {
	case sigTampered, sigNoResource, sigUnknown, sigNoNotary:
		return true
	default:
		return false
	}
}

// JudgeSignatures 出这一格。
//
// 线写死在句子里：常驻项所在的包要"已签名且已公证"。为什么这条线能写死 ——
// 公证是苹果那道免费的手续，正经厂商都过；没过的那一半在装机现场
// 要么是绿色软件要么是被人改过，两种都要人过目。
func JudgeSignatures(raw SigRaw) healthcheck.Item {
	it := healthcheck.Item{
		Key:   "signature",
		Title: "常驻项所在包的签名与公证",
		Source: "/usr/sbin/spctl -a -vv -t install（一家一次，只查常驻项所在的包）" +
			"—— 判词在 stderr，stdout 恒为空；多家一起给会在第一家印不出 accepted/rejected " +
			"那句形状的包那儿停住，后面的家一个字不印（本机实测 12 家只出 9 家）。" +
			"这一趟查了几家、还有几家没查到，看 Checked 与 Skipped 那两个数",
	}
	if raw.Err != "" {
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：" + raw.Err
		return it
	}
	if strings.TrimSpace(raw.Out) == "" {
		// 两种"空"分开说：一家都没给（我们那批路径是空的）与命令跑成却没印字，
		// 该去查的地方完全不同。
		if raw.Checked == 0 {
			it.Status = healthcheck.StatusUnread
			it.Value = "一家都没查到（按没判处理，不是「全都签得好」）：这一趟没给出要查的包"
			return it
		}
		it.Status = healthcheck.StatusUnread
		it.Value = "读不到：这一路一个字都没印（按没判处理）"
		return it
	}
	recs, err := ParseAssess(raw.Out)
	if err != nil {
		it.Status = healthcheck.StatusUnread
		it.Value = fmt.Sprintf("读不到：这份 assess 的形状认不出（判据要更新）：%v —— 原文前 60 字 %q",
			err, first60(raw.Out))
		return it
	}
	var bad, unclassified, blocked, gone []string
	okCount := 0
	for _, r := range recs {
		cat, known := classifyAssess(r)
		name := baseName(r.Path)
		switch {
		case !known:
			unclassified = append(unclassified, fmt.Sprintf("%s：%s（这句话我们没归类）", name, r.Phrase))
		case cat == sigBlocked:
			blocked = append(blocked, name)
		case cat == sigGone:
			// 这一族既不是签名好也不是签名坏：包压根不在了，苹果没话可说。
			// 让它落到 default 里就会被数进"全都已签名并已公证"，那是当场一句假话。
			// 这是卸载残留，归 C 组那一份管，这一格只说明白有多少家。
			gone = append(gone, name)
		case isAnomaly(cat):
			bad = append(bad, fmt.Sprintf("%s %s", name, cat))
		default:
			okCount++
		}
	}
	tail := ""
	if len(blocked) > 0 {
		tail += fmt.Sprintf("；另有 %d 家苹果不放行，那是另一件事（系统包在这个口径下也不放行）：%s",
			len(blocked), strings.Join(blocked, "、"))
	}
	if len(gone) > 0 {
		tail += fmt.Sprintf("；另有 %d 家登记里还在、盘上已经不在了（卸载残留归 C 组那一份）：%s",
			len(gone), strings.Join(gone, "、"))
	}
	if raw.Skipped > 0 {
		tail += fmt.Sprintf("；预算用尽，另有 %d 家没查", raw.Skipped)
	}
	// tail 在两档里都要挂上：先前只挂在正常那一档，于是"有一家被动过 + 有一家系统包不放行"
	// 混在一起时，那家系统包就从报告里消失了 —— 少了一处和少了一处不说，是两回事。
	if len(bad) > 0 || len(unclassified) > 0 {
		it.Status = healthcheck.StatusWarn
		it.Value = fmt.Sprintf("查了 %d 家，%d 家在线外（线 = 常驻项所在的包要已签名且已公证）：%s%s",
			raw.Checked, len(bad)+len(unclassified),
			strings.Join(append(bad, unclassified...), "；"), tail)
		it.Fix = "这一页只摊开：动别人的包（重下、删除、改签名）都不在这一页做；想知道它是谁装的，看 B 组那一份自启来源"
		return it
	}
	it.Status = healthcheck.StatusOK
	it.Value = fmt.Sprintf("查了 %d 家，%d 家已签名并已公证（线 = 常驻项所在的包要已签名且已公证）%s",
		raw.Checked, okCount, tail)
	return it
}

func baseName(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
