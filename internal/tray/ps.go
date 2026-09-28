package tray

import (
	"fmt"
	"strconv"
	"strings"
)

// ParsePsComm 把 `/bin/ps -axww -o pid=,comm=` 那份输出算成 pid→盘上位置，
// 顺带报出「有几行形状不认识」。
//
// 为什么不能只回一张 map：这张表是"归属"那条路的唯一材料，
// 表里没有的格子会被 Build 判成「读不到归属」。如果这里把读不懂的行**默默跳过**，
// 「ps 换格式了」和「这家我们认不出」在屏幕上就是同一句话 —— 前者是我们坏了，
// 后者是别人的常态。所以跳过几行必须作为一个数出来，由采集层写成一句原话。
//
// 本机 2026-09-28 实测这份输出 896 行有 pid、没有空 comm 的行；形状是
// 「若干个空格 + pid + 一个空格 + comm」，而 comm 本身可以带空格
// （`/Library/Input Methods/BaiduIM.app/Contents/MacOS/BaiduIM`），
// 所以只能按**第一个**空白切，剩下的整段当路径。
//
// 为什么这一格用 comm= 而不是 internal/procs 那一路的 args 派生：B 组明确避开了 comm=
// （它在那里被当成歧源），改从 args 取第一个词当 argv[0]。本机把两路对了一遍（896 行里 89 行不一致），
// 不一致的几乎全是**路径本身带空格**那批 —— args 按空格切第一个词，
// "/System/Library/CoreServices/Software Update.app/…/softwareupdated" 就成了 "/System/Library/CoreServices/Software"。
// 对判「前缀是 /System/ 还是 /Applications/」来说，切一半和切全是一个结果，
// 但 comm= 给的本来就是完整路径，没必要再绕 args（绕过去还会把命令行里可能存在的凭证读进来）。
// 真正不是路径的那些行（本机 pid 305 的 `Core Audio Driver (FilmageAudioDevice.driver)`）照样进表，
// 由 Classify 落到「读不到归属」那一态 —— 在这里当坏行丢掉，屏幕上就少一格且不说为什么。
//
// 非 ASCII 的路径 ps 会打成 `M-eM^HM^X` 那种八进制转义（本机实测 2 行，含我们自己的
// "/Users/<用户名>/<中文目录>/…"）。这里不还原：Kind 判的是 ASCII 前缀（/System/、/Applications/），
// 转义只发生在路径中段，不影响前缀；拿它去印给人看才是噪声（见 Item.Exe 那条注释）。
func ParsePsComm(out string) (map[int]string, int, error) {
	exe := map[int]string{}
	skipped := 0
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		pidStr, path, ok := strings.Cut(ln, " ")
		if !ok {
			skipped++
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pidStr))
		if err != nil || pid <= 0 {
			skipped++
			continue
		}
		path = strings.TrimSpace(path)
		if path == "" {
			skipped++
			continue
		}
		exe[pid] = path
	}
	if len(exe) == 0 {
		// 一条都没有：这一路整个塌了。返回错误而不是空 map，
		// 空 map 会让 19 格全落到「读不到归属」，那是把"我们的命令没跑成"
		// 说成"这些家我们都不认识"。
		return exe, skipped, fmt.Errorf(
			"ps 一份都没答出来（跑了 %d 行形状不认识的也跳过了）：归属这一路没有材料", skipped)
	}
	return exe, skipped, nil
}
