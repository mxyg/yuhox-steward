// Package junk 是能力矩阵 C 组「存储与清理」的核心：谁占了空间、哪些是垃圾、
// 以及唯一允许的动手动作——把东西**移到废纸篓**。
//
// 这个包立身的三条规矩，跟 internal/stats 同源：
//
//  1. 没量到的不许报 0。du 在本机被 TCC 挡住的那些目录（~/Library/Caches/com.apple.HomeKit、
//     CloudKit、com.apple.Safari、~/.Trash 本身）会往 stderr 打 "Operation not permitted"，
//     却照样给部分目录吐数字、照样退 0。所以 measured=false + note 里带上原文，
//     界面必须印「读不到（权限）」，绝不允许印一个数或一个 0。
//  2. 「这个位置是空的」和「这个位置读不到」是两句不同的话。路径不存在是我们**确实看清了**
//     这件事，measured=true、bytes=0；读不到才是 measured=false。
//  3. 动手只有一次机会解释，所以先写台账再动：每条回收在移动之前必须已经在
//     internal/action 的追加式 JSONL 里留下一条 intent，带着能原样跑回去的回滚命令；
//     动完必须回读目标位置确认真的落在那儿，才把这条闭合。
//
// 另外，本包**不做**清空废纸篓：产品只负责把东西放到还能反悔的地方，
// 反悔的按钮留给用户自己按。
package junk

// 回收策略：界面据此决定要不要给「移到废纸篓」这个按钮。
const (
	// ReclaimTrash 表示这一项我们敢动手：内容是可再生的（缓存、构建中间产物）。
	ReclaimTrash = "trash"
	// ReclaimReportOnly 表示只报数不动手：里面有用户/机器要的东西，
	// 或者动它得靠对应应用自己的清理入口（Docker、Xcode Archives）。
	ReclaimReportOnly = "report-only"
	// ReclaimNeedsAdmin 表示命令本身要 root（Time Machine 快照在本机连删都要 sudo 输密码，
	// 而我们没法 supply 密码），所以永远只报告。
	ReclaimNeedsAdmin = "needs-admin"
)

// Entry 是一条编目：一个稳定的 key、一句人话、实测的字节数、以及敢不敢动。
//
// Why 这一栏不许留空：它是「删了会少什么」的一句话说明，是挡在客户
// 一键清空他不需要的东西前面的唯一一道文字。宁可写长，不许空着。
type Entry struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"` // 中文名，界面直接印
	Paths    []string `json:"paths"`
	Bytes    uint64   `json:"bytes"`
	Measured bool     `json:"measured"` // false 时 Bytes 无意义，界面必须印「读不到」
	Why      string   `json:"why"`      // 这是什么、删了会少什么
	Reclaim  string   `json:"reclaim"`  // "trash" | "report-only" | "needs-admin"
	Note     string   `json:"note,omitempty"`
}

// Map 是 1（磁盘空间地图）+ 2（开发垃圾编目）的合并输出。
type Map struct {
	Entries []Entry `json:"entries"`
	Volume  struct {
		Total    uint64 `json:"total"`
		Free     uint64 `json:"free"`
		Measured bool   `json:"measured"`
		Err      string `json:"err"`
	} `json:"volume"`
	Errors []string `json:"errors"`
	TookMs int64    `json:"tookMs"`
}

// LargeFile 是一条大文件读数。
type LargeFile struct {
	Path    string `json:"path"`
	Bytes   uint64 `json:"bytes"`
	ModTime string `json:"modTime"`
}

// DupCandidate 是一组里的一个文件。注意：整组都只是**候选**，
// 本包不会替用户挑「留哪一个」——两份都摆出来，人来看。
type DupCandidate struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	Sha256 string `json:"sha256"`
}

// ReclaimResult 是一次动手的结果，一条 key 至少对应一条。
//
// MovedTo 是**实际**落地的位置（废纸篓里撞名会带后缀），不是我们计划去的位置。
// Verified=false 时 Error 必须有内容：没验证过的手等于没动过的手，也等于可能动坏了的手。
type ReclaimResult struct {
	Key      string `json:"key"`
	Path     string `json:"path"`
	Bytes    uint64 `json:"bytes"`
	MovedTo  string `json:"movedTo"`
	Verified bool   `json:"verified"`
	Error    string `json:"error,omitempty"`
}
