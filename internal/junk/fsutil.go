package junk

import (
	"fmt"
	"os"
	"path/filepath"
)

// 移动文件时的改名后缀上限：撞九百多次还没地方放，那就是这台机器的废纸篓出了问题，
// 与其继续猜名字，不如把失败如实报出去。
const maxCollisionSuffix = 999

// Exists 是「这个位置在不在」的唯一口径。
//
// 单独拎出来是因为：du 对不存在的路径会往 stderr 骂 "No such file or directory" 却照样退 0，
// 不先分清「本来就没有」和「有但读不到」，前者会被标成 measured=false，
// 界面就印出一句「读不到（权限）」——那是假话，这台机器上根本没这个东西。
func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// IsDirLike 判断一个位置是不是可以往里递归的东西。指向不存在时返回 false。
func IsDirLike(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// collisionName 在 dir 里给 base 找一个不冲突的名字。
//
// 废纸篓里同名是常事（用户上周已经扔过一个同名的）。撞了就加 ".1"、".2"……
// 并且**必须**把最终落地的名字报回调用方：台账里的回滚指令要能原样跑回去，
// 写一个没落地的路径等于给了一条假的回滚。
func collisionName(dir, base string) (path string, err error) {
	for i := 0; i <= maxCollisionSuffix; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s.%d", base, i)
		}
		cand := filepath.Join(dir, name)
		if _, e := os.Lstat(cand); e != nil {
			if os.IsNotExist(e) {
				return cand, nil
			}
			// 不是「不存在」的错误（权限、卷出问题）：别猜下一个名字，直接说清楚。
			return "", e
		}
	}
	return "", fmt.Errorf("%s 里 %s 连续 %d 个名字都被占了，没往里放", dir, base, maxCollisionSuffix)
}
