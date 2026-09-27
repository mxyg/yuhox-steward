package junk

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yuhox/steward/internal/execx"
)

// snapshotsEmptyMarker 是 tmutil 在「真一个都没有」时打的那句话的开头。
//
// 只认前缀，整句不匹配：认死了整句的话，苹果改一个字我们就会把「没有快照」当成
// 「解析失败」；反过来如果我们对认不出来的输出返回空列表，那才是说谎。
// 本机一直有 3 个 os.update 快照，这条文案是文档口径而不是本机实测（见测试里的说明），
// 所以匹配失败时我们报错而不是返回空。
const snapshotsEmptyMarker = "no local snapshots"

// SnapshotsNeedAdminNote 是本机的事实，不是免责声明：
// `tmutil deletelocalsnapshots` 要 root，而这台机器上 sudo 会停下来要密码，
// 我们的进程没法 supply 它。所以这一项在任何版本里都只报数，不动手。
const SnapshotsNeedAdminNote = "删除这些快照需要管理员权限；本机 sudo 会要求输入密码，这个程序不会替你输，所以只报告不动手。"

// ParseTmutilSnapshots 只认 stdout，不认行号。
//
// tmutil 的头一行是 `Snapshots for volume group containing disk /:`，快照名一行一个
// （`com.apple.os.update-<64位以上十六进制>` 或 `localhost-<时间戳>`）。
// 一行都没认出来时返回错误而不是空列表——空列表在界面上会被印成「没有本地快照」，
// 那是「我读到了零个」的意思，只有 tmutil 真的这么说了才允许这么说。
func ParseTmutilSnapshots(out string) (names []string, err error) {
	var lines []string
	for _, ln := range strings.Split(out, "\n") {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		switch {
		case strings.HasPrefix(low, "snapshots for volume"):
			continue
		case strings.Contains(low, "is not a valid disk"), strings.Contains(low, "not mounted"):
			return nil, fmt.Errorf("tmutil 说这个卷读不到：%s", s)
		}
		if strings.HasPrefix(low, snapshotsEmptyMarker) {
			return nil, nil // tmutil 明确说了：一个都没有。这是读数，不是失败。
		}
		lines = append(lines, s)
	}
	if len(lines) == 0 {
		return nil, errors.New("tmutil 输出里没认出快照条目，也没听到它说「一个都没有」——按读不到处理")
	}
	for _, s := range lines {
		if strings.ContainsAny(s, " \t") {
			continue // 别的工具混进来的话（tmutil 出错时会往 stdout 打整句）
		}
		names = append(names, s)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("认到 %d 行但不是快照名的形状：%s", len(lines), lines[0])
	}
	return names, nil
}

// snapshotEntry 把本地快照摊成编目里的一行。
//
// 注意 Bytes 一律是 0 且 Measured=false：`tmutil listlocalsnapshots` 只给名字，
// 不给每个快照占多少（要算得 diskutil apfs listSnapshots 或对比 df，那是另一趟测量）。
// 与其猜一个数字或把 0 报成「没占空间」，不如 measured=false 让界面印「读不到」，
// 同时把**读到的东西**（几个、叫什么）原样放进 Note。
func snapshotEntry(ctx context.Context, r execx.Runner) Entry {
	e := Entry{
		Key:     "tm.snapshots",
		Name:    "Time Machine 本地快照",
		Reclaim: ReclaimNeedsAdmin,
		Why:     "这些是系统为本机回滚留下的卷级快照：删掉不影响已装软件，但会让这台机器少一层「系统更新出问题能退回去」的保障，而且删它要管理员权限。",
	}
	names, note, err := TmSnapshots(ctx, r)
	if err != nil {
		e.Measured = false
		e.Note = "快照清单没读到：" + note
		return e
	}
	e.Measured = false // 个数读到了，字节数没读到——见函数注释
	if len(names) == 0 {
		e.Note = note
		return e
	}
	e.Note = fmt.Sprintf("读到 %d 个（个数是实测，字节数 macOS 不在这个命令里给，没有量）：%s。%s",
		len(names), strings.Join(names, "、"), note)
	return e
}

// TmSnapshots 列本机 Time Machine 本地快照。
//
// 返回的 note 里一定带着 SnapshotsNeedAdminNote：这一项的价值是「告诉你有这些」，
// 不是给你一个按下去会要密码的按钮。
func TmSnapshots(ctx context.Context, r execx.Runner) (names []string, note string, err error) {
	if tmutilBin == "" {
		return nil, "", errors.New("这个平台的本地快照读取还没做")
	}
	out, errOut, err := r.Run(ctx, tmutilBin, "listlocalsnapshots", "/")
	if err != nil {
		note = strings.TrimSpace(errOut)
		if note == "" {
			note = err.Error()
		}
		return nil, fmt.Sprintf("快照列表没读到：%s", note), err
	}
	names, perr := ParseTmutilSnapshots(out)
	if perr != nil {
		return nil, perr.Error(), perr
	}
	if len(names) == 0 {
		return names, "这台机器当前没有本地快照（tmutil 原话），无需处理", nil
	}
	return names, fmt.Sprintf("共 %d 个本地快照。"+SnapshotsNeedAdminNote, len(names)), nil
}
