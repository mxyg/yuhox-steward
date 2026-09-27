package hardware

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// DiskRef 是 `diskutil list` 里一个盘头（/dev/diskN (internal, physical):）。
type DiskRef struct {
	ID       string `json:"id"`   // disk0
	Kind     string `json:"kind"` // 括号里原样带出来："internal, physical" / "disk image" / "synthesized"
	Physical bool   `json:"physical"`
}

var reDiskHead = regexp.MustCompile(`(?m)^/dev/(disk\d+)\s*\(([^)]*)\):`)

// ParseDiskutilList 只挑整盘（whole disk）那一行，分区与快照不作为盘——
// 客户问"这机器上有几块盘"，答成 6 块（其实是 1 块盘 + 一堆 APFS 卷）就是假话。
//
// 一行都没认出来 ⇒ error：diskutil list 挂了和"这台机器没有盘"在界面上不能长一样。
func ParseDiskutilList(out string) ([]DiskRef, error) {
	if strings.TrimSpace(out) == "" {
		return nil, errors.New("diskutil list 没有任何输出——盘的清单读不到（不是「这台机器没有盘」）")
	}
	var refs []DiskRef
	seen := map[string]bool{}
	for _, m := range reDiskHead.FindAllStringSubmatch(out, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		kind := strings.TrimSpace(m[2])
		refs = append(refs, DiskRef{
			ID:       m[1],
			Kind:     kind,
			Physical: strings.Contains(kind, "physical"),
		})
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("diskutil list 里没认出任何一块盘（原文首行 %q）——按读不到处理", firstLine(out))
	}
	return refs, nil
}

// diskFields 是 diskutil info 里我们要的字段：原样键名 → (Fact 键, 中文标签)。
// 顺序即界面顺序；不在这个表里的键（比如一长串快照 UUID）不收，免得 JSON 里塞满没人看的行。
var diskFields = []struct {
	field string
	key   string
	label string
}{
	{"Device Identifier", "device", "设备标识"},
	{"Device / Media Name", "media", "盘名（介质）"},
	{"Volume Name", "volume", "卷名"},
	{"Mount Point", "mount", "挂载点"},
	{"File System Personality", "fs", "文件系统"},
	{"Disk Size", "size", "容量"},
	{"Container Free Space", "free", "容器剩余空间"},
	{"Volume Available Space", "avail", "卷可用空间"},
	{"Protocol", "protocol", "接口协议"},
	{"Device Location", "location", "位置（内置/外置）"},
	{"Solid State", "ssd", "是否固态"},
	{"Virtual", "virtual", "是否虚拟盘"},
	{"SMART Status", "smart", "SMART 状态"},
	{"Part of Whole", "whole", "所属整盘"},
	{"APFS Container", "container", "APFS 容器"},
	{"APFS Physical Store", "store", "APFS 物理存储"},
	{"FileVault", "filevault", "FileVault 加密"},
	{"Locked", "locked", "是否被锁"},
	{"Media Read-Only", "readonly", "介质只读"},
}

// 苹果在这些值上明确回答"我没法告诉你"，不是我们没读到。
// 分开写是因为界面那句话不一样：前者是「苹果不给」，后者才是「我们读不到」。
var notGiven = []string{"Not Supported", "Info not available", "Not Available", "Unavailable"}

// ParseDiskutilInfo 把一份 `diskutil info <盘>` 的输出摊成 Fact 列表。
//
// 契约：只认表里的字段，认不到就不产出那条 Fact（返回的切片可能很短甚至为空）；
// "是否读到"由每条 Fact 自己的 Measured 说：
//   - SMART Status: Verified/Failing ⇒ 读到了（苹果只给这两级，明细属性表它不给，写在 Note 里）
//   - SMART Status: Not Supported   ⇒ Measured=false + 读不到（这个盘/这个接口苹果不给）
//   - 输出是 `Could not find disk: X` ⇒ 返回空切片，调用方负责落一条读不到
func ParseDiskutilInfo(out string) []Fact {
	if strings.TrimSpace(out) == "" {
		return nil
	}
	// 键值表：后出现的同名键覆盖前者（diskutil 一份输出里不会重名，简单处理）。
	vals := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		if e, ok := splitKVLine(ln); ok {
			vals[e.key] = e.val
		}
	}
	if len(vals) == 0 {
		return nil
	}
	var facts []Fact
	for _, f := range diskFields {
		raw, ok := vals[f.field]
		if !ok {
			continue // 这份输出里压根没有这一行：不是这块盘没有这个属性，是 diskutil 没印。
		}
		key, label := f.key, f.label
		switch {
		case containsAnyFold(raw, notGiven):
			facts = append(facts, unread(key, label, sourceDiskutil,
				fmt.Sprintf("这个盘/这个接口苹果不给（diskutil 原话：%s）", raw)))
		case strings.HasPrefix(raw, "Not applicable"):
			// 例如整盘没有文件系统时印 "Not applicable (no file system)"：这是明确答复，
			// 但它不是我们要给客户的那个属性值，所以按"没有这个属性"处理，值留空并说明。
			facts = append(facts, Fact{Key: key, Label: label, Measured: true,
				Source: sourceDiskutil, Value: "不适用（" + strings.TrimSpace(strings.TrimPrefix(raw, "Not applicable")) + "）",
				Note: "diskutil 原话：Not applicable——这一层本来就没有这个属性"})
		case f.field == "SMART Status":
			facts = append(facts, smartFact(raw))
		default:
			val := raw
			if f.field == "Disk Size" || strings.HasSuffix(f.field, "Space") {
				val = humanBytesLine(raw)
			}
			facts = append(facts, measuredFact(key, label, val, sourceDiskutil))
		}
	}
	return facts
}

// smartFact 单独处理 SMART：这是这块矩阵里最容易被吹牛的一格。
//
// 苹果在 diskutil 上只给一个两级结论（Verified / Failing），没有厂商属性表
// （通电时长、重映射扇区、温度、写入量都拿不到）；外接盘走很多桥接芯片时连这两级都不给。
func smartFact(raw string) Fact {
	const label = "SMART 状态"
	switch {
	case strings.EqualFold(raw, "Verified"):
		return Fact{Key: "smart", Label: label, Measured: true, Source: sourceDiskutil,
			Value: "Verified（苹果口径：已验证）",
			Note:  "苹果只给 Verified/Failing 两级；通电时长、重映射扇区、盘温这些厂商属性读不到（苹果不给公开接口）"}
	case strings.EqualFold(raw, "Failing"):
		return Fact{Key: "smart", Label: label, Measured: true, Source: sourceDiskutil,
			Value: "Failing（苹果口径：SMART 已判定该失败）",
			Note:  "这是系统自己的判定，不是我们的推测：尽快备份并更换"}
	default:
		return unread("smart", label, sourceDiskutil,
			fmt.Sprintf("这个盘/这个接口苹果不给 SMART 数据（diskutil 原话：%s）", raw))
	}
}

const sourceDiskutil = "diskutil info"

var reBytes = regexp.MustCompile(`^([\d.,]+\s*[KMGT]?B)\s*\((\d+) Bytes\)`)

// humanBytesLine 把 "2.0 TB (1995218165760 Bytes) (exactly ...)" 收成
// "2.0 TB（1995218165760 字节）"：苹果的十进制 TB 和客户理解的 GiB 差得远，
// 所以两串都给，让客户自己对。认不出形状就原样返回，不猜。
func humanBytesLine(raw string) string {
	m := reBytes.FindStringSubmatch(raw)
	if m == nil {
		return raw
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[2], ",", ""), 10, 64)
	if err != nil {
		return raw
	}
	return fmt.Sprintf("%s（%s / %s）", strings.TrimSpace(m[1]), humanBytes(n), m[2]+" 字节")
}

// humanBytes 用 1024 进制（GiB/TiB）——界面上"还剩 848 GiB"要和客户在访达里看到的量级对得上，
// 但单位名必须写对：苹果的 TB 是十进制，这里给的是二进制，所以两个都印。
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// MemSizeHuman 把 hw.memsize（字节）翻成 "64 GB（68719476736 字节）"。
// 苹果自己按 1024 算却写成 GB，这里跟着它的口径印，同时把字节原值带上，不做二次猜。
func MemSizeHuman(raw string) (string, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n <= 0 {
		return "", fmt.Errorf("hw.memsize 的值 %q 不是正的字节数——内存大小读不到", raw)
	}
	gib := n / (1024 * 1024 * 1024)
	if gib <= 0 {
		return fmt.Sprintf("%d 字节（不足 1 GiB，异常）", n), nil
	}
	return fmt.Sprintf("%d GB（%d 字节）", gib, n), nil
}

// 卷下面的这些"小节标题"不是卷名，别把它们当成一个卷收进来。
var storageSubHeads = map[string]bool{"Physical Drive": true, "Media Smart Status": true}

// ParseStorageVolumes 解析 `system_profiler SPStorageDataType`，
// 给每个 APFS 卷一条盘级证据：它落在哪个盘、是不是内置、苹果给的 SMART 结论。
//
// 这是 diskutil 之外的第二个来源：两边说法不一致时（外接硬盘盒常见），
// 界面上两条都在，客户看得见分歧，而不是被我们挑一条"看起来对"的。
//
// 缩进形状不写死行号：卷名 = 最浅那一层的标题行（本机是 4 空格），
// 卷属性 6 空格，Physical Drive 的属性 10 空格。
func ParseStorageVolumes(out string) ([]Fact, error) {
	if strings.TrimSpace(out) == "" {
		return nil, errors.New("system_profiler SPStorageDataType 没有输出——卷与 SMART 读不到（不是「这台机器没有卷」）")
	}
	head, err := profilerHeadIndent(out)
	if err != nil {
		return nil, fmt.Errorf("SPStorageDataType 里认不出卷名那一层的缩进（原文首行 %q）——整段按读不到处理", firstLine(out))
	}
	var facts []Fact
	var volName string
	cur := map[string]string{}
	volCount := 0
	flush := func() {
		if volName == "" || len(cur) == 0 {
			return
		}
		key := "storage." + slug(firstNonEmpty(cur["BSD Name"], volName))
		addStorageFact(&facts, key+".smart", volName+" 的 SMART", cur["S.M.A.R.T. Status"], true)
		addStorageFact(&facts, key+".internal", volName+" 是否内置", cur["Internal"], false)
		addStorageFact(&facts, key+".mount", volName+" 挂载点", cur["Mount Point"], false)
		addStorageFact(&facts, key+".protocol", volName+" 接口协议", cur["Protocol"], false)
		addStorageFact(&facts, key+".medium", volName+" 介质类型", cur["Medium Type"], false)
	}
	for _, ln := range strings.Split(out, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if !strings.Contains(t, ":") {
			continue
		}
		i := indentOf(ln)
		name := strings.TrimSuffix(t, ":")
		if strings.HasSuffix(t, ":") && i > 0 {
			if storageSubHeads[name] {
				continue // 小节标题：它下面的键仍然归到当前卷
			}
			if i != head {
				continue // 更深一层的标题（少见）不当卷名
			}
			flush()
			volName = strings.TrimSpace(strings.SplitN(name, "(", 2)[0])
			cur = map[string]string{}
			volCount++
			continue
		}
		if e, ok := splitKVLine(ln); ok {
			cur[e.key] = e.val
		}
	}
	flush()
	if volCount == 0 || len(facts) == 0 {
		return nil, fmt.Errorf("SPStorageDataType 里一个卷都没认出来（原文首行 %q）——按读不到处理，不报「这台机器没有卷」", firstLine(out))
	}
	return facts, nil
}

// addStorageFact 收一条卷级键值：苹果回答"不支持/无信息"的那种，落成读不到并带上原话。
func addStorageFact(dst *[]Fact, key, label, raw string, smartStyle bool) {
	switch {
	case raw == "":
		*dst = append(*dst, unread(key, label, sourceProfiler, "这一段的输出里没有对应的那一行"))
	case containsAnyFold(raw, notGiven):
		*dst = append(*dst, unread(key, label, sourceProfiler, "这个盘/这个接口苹果不给（SPStorageDataType 原话："+raw+"）"))
	case smartStyle:
		*dst = append(*dst, Fact{Key: key, Label: label, Measured: true, Source: sourceProfiler,
			Value: raw + "（苹果给的只有这一级）",
			Note:  "SPStorageDataType 与 diskutil 是两个来源；说法不一致时以本机实测为准，两条都印出来"})
	default:
		*dst = append(*dst, measuredFact(key, label, yn(raw), sourceProfiler))
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func indentOf(ln string) int {
	for i, r := range ln {
		if r != ' ' && r != '\t' {
			return i
		}
	}
	return len(ln)
}

// ParseIOPlatformSerial 从 `ioreg -rd1 -c IOPlatformExpertDevice` 里取序列号。
// 这是 system_profiler 被 TCC/权限挡住时的第二个来源；两个都不给就用它。
func ParseIOPlatformSerial(out string) (string, error) {
	m := regexp.MustCompile(`"IOPlatformSerialNumber"\s*=\s*"([^"]*)"`).FindStringSubmatch(out)
	if m == nil {
		return "", errors.New("ioreg 的输出里没有 IOPlatformSerialNumber——序列号读不到")
	}
	if strings.TrimSpace(m[1]) == "" {
		return "", errors.New("ioreg 里 IOPlatformSerialNumber 是空串——序列号读不到（系统给的就是空）")
	}
	return m[1], nil
}

func containsAnyFold(s string, list []string) bool {
	for _, v := range list {
		if strings.Contains(strings.ToLower(s), strings.ToLower(v)) {
			return true
		}
	}
	return false
}

func yn(v string) string {
	if strings.EqualFold(v, "yes") {
		return "是"
	}
	if strings.EqualFold(v, "no") {
		return "否"
	}
	return v
}

// slug 把名字压成能当 Fact 键用的片段。
func slug(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "unknown"
	}
	return out
}
