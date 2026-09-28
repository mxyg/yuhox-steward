package junk

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// 这一趟扫描的实测结果为什么要落到磁盘上：
//
// 2026-09-28 本机实测 `steward disk` 一趟 230 秒，其中 ~/Library/Containers 单独一条
// du 在机器忙时要 5 分钟以上；而界面等不起的那条线是 25 秒。把预算调小不是解法——
// 那只会把大半张表读成"没量到"，用户看到的是空白而不是数字。
// 所以：扫描照原样慢慢跑（跑完存下来），页面读的是上一趟的实测，
// 并把"这份数是几点扫的、是不是往深里扫的"一起印出来。缓存不是缓存，是带时间戳的读数。
const scanVersion = 1

// ScanResult 是一趟完整扫描要存下来的全部东西。
//
// DupRan/Dupes 必须一起存：默认档和查过重复的那一档出来的表不一样长。
// 少了这两个字段，界面读缓存时就会把「这一趟没查重复」印成上一趟的「0 组」，
// 而 0 组在客户眼里等于「这台机器没有重复文件」。
type ScanResult struct {
	Version    int              `json:"version"`
	FinishedAt time.Time        `json:"finishedAt"`
	TookMs     int64            `json:"tookMs"`
	DupRan     bool             `json:"dupRan"`
	Dupes      [][]DupCandidate `json:"dupes"`
	DupNote    string           `json:"dupNote,omitempty"`
	Map        Map              `json:"map"`
	Large      []LargeFile      `json:"large"`
	LargeNote  string           `json:"largeNote,omitempty"`
	Snapshots  []string         `json:"snapshots"`
	SnapNote   string           `json:"snapNote,omitempty"`
}

// SaveScan 原子地写这份结果：先写同目录的临时文件，再改名盖过去。
//
// 不原子会怎样：界面随时可能在读，而写的人正写到一半——读回来的是半截 JSON，
// 那就是"这台机器一点垃圾都没有"的来路。
func SaveScan(path string, res ScanResult) error {
	res.Version = scanVersion
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("建缓存所在的目录失败：%w", err)
	}
	body, err := json.Marshal(res)
	if err != nil {
		return fmt.Errorf("这份扫描结果编不成 JSON：%w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".disk-scan-*")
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
	// CreateTemp 给的是 0600，但改名不改权限这件事必须钉住而不是指望：
	// 这份东西里有这台机器的全部路径。
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("缓存权限改不成 0600：%w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("缓存盖不回原位：%w", err)
	}
	return nil
}

// LoadScan 读回上一趟的实测。第二个返回值才是问题：这一页到底有没有一份能用的数。
//
// why 是给人看的那句话：没有（还没扫过）、文件在但读不回来（半截/被人改坏/版本不对）
// 是两种下场，界面要印的话也不一样。读到坏缓存绝不允许当成"扫过了、表是空的"——
// 那是这份存最坏的错法：一个看起来像结论的谎。
func LoadScan(path string) (ScanResult, bool, string) {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ScanResult{}, false, "这台机器上我们还没扫过（点「扫一趟」才会有数）"
		}
		return ScanResult{}, false, "缓存文件读不出来：" + err.Error()
	}
	var res ScanResult
	if err := json.Unmarshal(body, &res); err != nil {
		return ScanResult{}, false, "缓存文件不像一份扫描结果（多半是上一次写到最后被打断了）：" + err.Error()
	}
	if res.Version != scanVersion {
		return ScanResult{}, false, fmt.Sprintf("这份缓存是第 %d 版形状写的，现在的程序认第 %d 版——按没扫过处理", res.Version, scanVersion)
	}
	if res.FinishedAt.IsZero() {
		return ScanResult{}, false, "缓存里没有扫描时间，这份数不知道是什么时候的——按没扫过处理"
	}
	// 条目一条都没有、又没带任何"读不到"的话：这是形状对上了但内容是空的，
	// 与"塌了"不同，它可以用（那台机器确实可能一条都没量到），但必须让调用方看得见。
	return res, true, ""
}

// InvalidateScan 作废这份结果：用户刚动过盘（回收、清空），那份数就不再是这台机器的现状。
//
// 对着没有的缓存作废不是错误——"没有"本来就是这一页的一个合法状态。
func InvalidateScan(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("旧缓存删不掉：%w", err)
	}
	return nil
}
