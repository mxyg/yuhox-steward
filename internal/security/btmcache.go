package security

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 苹果那本常驻账（sfltool dumpbtm）落盘的那一份。
//
// 为什么要落盘而不是每进这一页现读一次，是本机实测逼出来的（2026-09-29 凌晨，同一台机器）：
// 白天同一一条命令 3.2~23.7 秒能回来，到了这一趟 **五分钟 0 字节** 还不退。
// 拿 sample 抓它的栈，停在
// -[SFAuthorization obtainWithRights:] → AuthorizationCopyRights → xpc 同步等回复 ——
// 也就是它要的是**一次系统授权**：launchd 会为此拉起 SecurityAgent 弹一层密码框。
// 人在终端前会看见、会点；界面在背后调它就只能一直等，等到我们把这一路掐掉。
// 更坏的是掐掉之后那层弹窗并不会跟着消失（实测：客户端被杀，SecurityAgent 还在屏幕上），
// 于是每一页刷新都往用户的屏幕上叠一层没人点的密码框。
//
// 所以这一路改成和 C/D 页那两趟贵扫描同一个口径（见 internal/junk/scanstore.go 的理由）：
// **进页只读这一份，活读是一次显式动作**（命令行 steward security btm --refresh、界面那颗按钮）。
// 没活读过的那一格直说"还没采过"，不拿 0 条冒充"这台机器没有常驻项"。
type btmCacheShape struct {
	Version  int       `json:"version"`
	TakenAt  time.Time `json:"takenAt"`
	Source   string    `json:"source"` // 是哪个命令给的，写死一句人话，界面上不另编
	Raw      string    `json:"raw"`
	RawBytes int       `json:"rawBytes"`
}

// btmCacheVersion 与 junk.scanVersion 同一件事：形状变了旧的按"没采过"处理，
// 不拿半截结构去喂判据 —— 那样判出来的条数是假的。
const btmCacheVersion = 1

// BTMCache 是这一路的材料加上它是什么时候取的。
type BTMCache struct {
	TakenAt time.Time
	Raw     string
}

// SaveBTM 把一趟活读的结果盖在缓存上。
//
// 先写临时文件再改名：这一份有 93 KB，写一半被打断（拔电、杀进程）会留下一份
// 截断的账，下一次进页拿到的就是"形状对但条数少一半"的那种假数。
// 权限钉 0600：里面是这台机器装了什么的完整清单。
func SaveBTM(path string, c BTMCache) error {
	body, err := json.Marshal(btmCacheShape{
		Version: btmCacheVersion, TakenAt: c.TakenAt,
		Source:   "/usr/bin/sfltool dumpbtm（要一次系统授权，只在显式重读时跑）",
		Raw:      c.Raw,
		RawBytes: len(c.Raw),
	})
	if err != nil {
		return fmt.Errorf("这份常驻账编不成 JSON：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("建缓存所在的目录失败：%w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".security-btm-*")
	if err != nil {
		return fmt.Errorf("临时文件开不出来：%w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 改名成功后这一句就是空操作；失败时它负责收尾
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return fmt.Errorf("临时文件没写完：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("临时文件关不上：%w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("缓存权限改不成 0600：%w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("缓存盖不回原位：%w", err)
	}
	return nil
}

// LoadBTM 读那一份缓存。三个返回值与 junk.LoadScan 一一对应：
// 材料、能不能用、不能用是因为什么。
//
// "读不出来"与"一条都没读到"必须分开：塌了的缓存如果当成空的能用，
// 屏幕上就是"这台机器 0 条常驻登记"——那是把我们的文件读不动说成机器干净。
func LoadBTM(path string) (BTMCache, bool, string) {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return BTMCache{}, false, "这台机器上我们还没活读过这一路（跑 steward security --refresh，" +
				"或点界面上那颗「重新读苹果那本账」——它会弹一次系统授权，要您点允许）"
		}
		return BTMCache{}, false, "缓存文件读不出来：" + err.Error()
	}
	var shape btmCacheShape
	if err := json.Unmarshal(body, &shape); err != nil {
		return BTMCache{}, false, "缓存文件不像一份常驻账（多半是上一次写到最后被打断了）：" + err.Error()
	}
	if shape.Version != btmCacheVersion {
		return BTMCache{}, false, fmt.Sprintf(
			"这份缓存是第 %d 版形状写的，现在的程序认第 %d 版——按没活读过处理", shape.Version, btmCacheVersion)
	}
	if shape.TakenAt.IsZero() {
		return BTMCache{}, false, "缓存里没有取值时间，这份账不知道是什么时候的——按没活读过处理"
	}
	if shape.RawBytes != len(shape.Raw) {
		return BTMCache{}, false, fmt.Sprintf(
			"缓存里记的字节数是 %d，实际内容 %d 字节——这份账被改过或写坏，按没活读过处理",
			shape.RawBytes, len(shape.Raw))
	}
	return BTMCache{TakenAt: shape.TakenAt, Raw: shape.Raw}, true, ""
}

// btmProvenance 是那一格后面跟的一句"这数是哪来的"。
//
// 这句必须由采集层给：界面只会把 Value 印出来，自己数不出"这是缓存还是现读"，
// 而没有这句，读者就会把二十分钟前那份账当成现状。
func btmProvenance(live bool, takenAt time.Time, now time.Time) string {
	if takenAt.IsZero() {
		return ""
	}
	age := now.Sub(takenAt)
	if age < 0 {
		// 机器时钟往回跳过（改时区、NTP 回拨都会）：负数那句是怪话，说清不可信就行。
		return fmt.Sprintf("（取值时间 %s 比现在还新，这台机器的时钟对不上，这一格按不可信读）",
			takenAt.Format("2006-01-02 15:04"))
	}
	src := "缓存"
	if live {
		src = "这一趟现读"
	}
	return fmt.Sprintf("（%s，采于 %s，距今 %s）", src, takenAt.Format("2006-01-02 15:04"), humanAge(age))
}

// humanAge 只到"天"：这一路的鲜度以小时计，印 "86400 秒" 没人读得动。
func humanAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时 %d 分钟", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%d 天", int(d.Hours())/24)
	}
}
