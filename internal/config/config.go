// Package config 存的是「用户想要什么」，不是「机器现在是什么」。
//
// 这条线是产品红线：开关意图（Enabled/Until）与系统瞬时值（SleepDisabled）分开存、
// 每次实时对账，绝不缓存"我开过"。所以这个包里没有任何 pmset 读数。
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const BundleID = "com.yuhox.steward"

type Paths struct {
	Dir     string
	Config  string
	Actions string
	Run     string
	Procs   string
	// DiskScan 是 C 组那一趟扫描的实测落点。它不是配置，是带时间戳的读数：
	// 本机满载实测一趟 disk 要 230 秒，而界面等不起的那条线是 25 秒，
	// 所以进页读这一份、扫盘只跟显式那颗按钮走。
	DiskScan string
	// AppSizes 是 D 组每个应用包体积的实测落点。和 DiskScan 同一个理由：
	// 一趟 du 在本机值 14.7 秒（见 internal/apps/sizes.go），界面等不起那条 25 秒的线。
	// 命中的条件是"那个包没动过"（指纹对得上），不是"缓存还没过期"。
	AppSizes string
	// SecurityBTM 是 J 组那一本"苹果常驻账"的落点。理由与上面两份不同一层：
	// 不是慢，是**要授权**——sfltool dumpbtm 本机实测停在 AuthorizationCopyRights，
	// 会替用户弹一层密码框，没人点就永不返回（实测五分钟 0 字节），而客户端被杀掉
	// 那层弹窗还在屏幕上。所以进页只读这一份，活读只跟着显式那颗按钮走。
	SecurityBTM string
	// TrayHidden 是菜单栏隐藏名单。它不是配置开关，是用户点过「隐藏」的那几家。
	// Pid 与窗口号都会变，这里只存 ItemKey（盘上的路径）。
	TrayHidden string
}

// DataDir：~/Library/Application Support/com.yuhox.steward
// run/ 是给 root 半边写的唯一子目录——目录属用户，root 写出来的文件用户才读得到、删得掉。
func DataDir() Paths {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = filepath.Join(os.Getenv("HOME"), "Library", "Application Support")
	}
	dir := filepath.Join(base, BundleID)
	return Paths{
		Dir:     dir,
		Config:  filepath.Join(dir, "config.json"),
		Actions: filepath.Join(dir, "actions.jsonl"),
		Run:     filepath.Join(dir, "run"),
		// 进程登记处：只有我们亲手拉起来/看着退场的进程才进这张表，
		// B 组的「回收残留」红线靠它区分「我们放下的」与「别人家的」。
		Procs: filepath.Join(dir, "procs-registry.jsonl"),
		// 这份东西里全是这台机器的路径，所在目录与文件本身的权限由 junk.SaveScan 钉。
		DiskScan: filepath.Join(dir, "disk-scan.json"),
		AppSizes: filepath.Join(dir, "app-sizes.json"),
		// 这一份里是这台机器装了什么的完整清单，权限由 security.SaveBTM 钉 0600。
		SecurityBTM: filepath.Join(dir, "security-btm.json"),
		TrayHidden:  filepath.Join(dir, "tray-hidden.json"),
	}
}

type Switch struct {
	Enabled     bool      `json:"enabled"`
	Until       time.Time `json:"until,omitempty"`
	KeepDisplay bool      `json:"keepDisplay,omitempty"`
}

// WantOn 只回答"用户还想不想开着"。到期算关，且不改系统值——还原是 root 半边的活。
func (s Switch) WantOn(now time.Time) bool {
	if !s.Enabled {
		return false
	}
	if s.Until.IsZero() {
		return true
	}
	return now.Before(s.Until)
}

// Thresholds 是 §2.2 三重守卫的取值。
// LowBatteryPct：未接电且低于此值就无条件还原。
// MaxDuration：一次授权的最长持有。
// MaxDurationBlind：读不到热压力（本机 pmset -g therm 就是读不到）时压到的上限。
type Thresholds struct {
	LowBatteryPct    int           `json:"lowBatteryPct"`
	MaxDuration      time.Duration `json:"maxDuration"`
	MaxDurationBlind time.Duration `json:"maxDurationBlind"`
}

func (g Thresholds) Valid() bool {
	return g.LowBatteryPct > 0 && g.LowBatteryPct < 100 &&
		g.MaxDuration > 0 && g.MaxDurationBlind > 0 &&
		g.MaxDurationBlind <= g.MaxDuration
}

type Config struct {
	Lid       Switch     `json:"lid"`
	KeepAwake Switch     `json:"keepAwake"`
	Guards    Thresholds `json:"guards"`
}

// Default 保守：合盖保护最长 8 小时；读不到热压力压到 2 小时；20% 电量还原。
func Default() Config {
	return Config{Guards: Thresholds{
		LowBatteryPct:    20,
		MaxDuration:      8 * time.Hour,
		MaxDurationBlind: 2 * time.Hour,
	}}
}

func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}
	var onDisk Config
	if json.Unmarshal(b, &onDisk) != nil {
		return c, nil // 坏文件：退回默认，不让守护进程起不来
	}
	c = onDisk
	if !c.Guards.Valid() {
		c.Guards = Default().Guards
	}
	return c, nil
}

// Save 走 tmp + rename：宁可留一个 .tmp 也不留一份半写的 config.json。
func Save(path string, c Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
