// 这一文件只有"还有一个管家活着"这一个问题。
//
// 不限时长这一档撤掉了时长上限，而那上限原本防的是"开了忘了关、跑到没电"。
// 撤了它就得换一个真顶得上的东西：root 半边每轮去看一眼这份凭据的时间戳，
// 心一跳断了（界面退了、常驻核心也退了）就自己把标志归零。
package lid

import (
	"errors"
	"os"
	"path/filepath"
	"time"
)

// DefaultClaimWindow 是"多久没人心跳就当管家没了"。
// 摸这份凭据的两路都远快过它；而它比人手能反应过来的时间短，
// 真出事不必等到小时级才发现没人认领。
const DefaultClaimWindow = 2 * time.Minute

var ErrNoClaimPath = errors.New("没给凭据文件路径")

// TouchClaim 落一次心跳。every 是"最快多久真写一次"：常驻核心一秒一趟巡检，
// 不该为此每秒把磁盘从睡眠里叫醒一次 —— 那正好是这台机器要省的事。
// 判据只看 mtime，不看内容：界面的 Swift 那半边因此不必解析一份 Go 的私有格式，
// 两边各自"把文件摸一下"就够了（一份格式配两套解析器，迟早对不上）。
func TouchClaim(path string, every time.Duration) error {
	if path == "" {
		return ErrNoClaimPath
	}
	now := time.Now()
	if every > 0 {
		if fi, err := os.Stat(path); err == nil && now.Sub(fi.ModTime()) < every {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte("claim "+now.Format(time.RFC3339)+"\n"), 0o600)
}

// claimFresh 只回答"这份凭据在 now 这一刻算不算新"。文件不在＝不算新。
//
// 时间戳在未来也算新：笔记本睡醒对时、时区/NTP 校正都会让墙上时钟往回跳，
// 那一刻"刚摸过"的心跳会算成负数。把它判成过期，等于让不限时长在没人喊停的
// 情况下自己收手 —— 而用户看到的只是一句"未生效"。宁可漏判一次过期（人还能点停止，
// 低电量与热告警那两把闸照旧），也不要因为对时就打断保护。
func claimFresh(path string, now time.Time, within time.Duration) bool {
	if path == "" || within <= 0 {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	return now.Sub(fi.ModTime()) <= within
}
