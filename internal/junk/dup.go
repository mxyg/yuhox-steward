package junk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 重复文件扫描的界：深度 + 候选数。
//
// 先按大小分组、只对同大小的文件做哈希，是为了让「找重复」这件事的成本
// 和文件大小而不是文件个数挂钩；maxCandidates 是**要哈希的份数**上限，
// 到点就停并把「还有多少组没验」写进 note——绝不返回一个看起来完整的列表。
const (
	dupMaxDepth   = 8
	dupHashBuffer = 1 << 20
)

// FindDuplicates 在 root 内找内容相同的文件，只报候选，不替用户决定删哪一份。
//
// 为什么坚决不自动删：两份同内容文件的「哪一份是原件」是人的判断——
// 备份目录里那份、还是工程里正在被引用的那份。猜错的代价是丢数据，
// 而省下的只是一次点击。所以这个函数到此为止，动手的部分在 Reclaim，
// 而 Reclaim 只接受编目里明确标成 trash 的 key。
func FindDuplicates(ctx context.Context, root string, minBytes, maxCandidates uint64) (groups [][]DupCandidate, note string, err error) {
	if root == "" {
		return nil, "", errors.New("没给要扫的目录")
	}
	if maxCandidates < 2 {
		return nil, "", fmt.Errorf("要哈希的份数上限是 %d，连一对都凑不出来，这个数没意义", maxCandidates)
	}
	if _, err := os.Stat(root); err != nil {
		return nil, "", fmt.Errorf("要扫的位置打不开：%w", err)
	}

	bySize, denied, walked, werr := scanSizes(root, minBytes)
	if werr != nil {
		return nil, "", fmt.Errorf("这一趟没量成：%w", werr)
	}
	var notes []string
	if denied > 0 {
		notes = append(notes, fmt.Sprintf("%d 个位置读不到（权限或已消失），没算进来", denied))
	}
	if walked == 0 {
		return nil, strings.Join(notes, "；"), nil
	}

	var total int
	for _, ps := range bySize {
		if len(ps) >= 2 {
			total += len(ps)
		}
	}
	if total == 0 {
		notes = append(notes, fmt.Sprintf("扫到 %d 个不小于阈值的常规文件，但没有一个大小撞车", walked))
		return nil, strings.Join(notes, "；"), nil
	}

	// 从最大的那档开始哈希：同样是「只看了一部分」，看到的必须是占空间最多的那部分。
	sizes := make([]int64, 0, len(bySize))
	for s, ps := range bySize {
		if len(ps) >= 2 {
			sizes = append(sizes, s)
		}
	}
	sort.Slice(sizes, func(i, j int) bool { return sizes[i] > sizes[j] })

	hashed := 0
	byHash := map[string][]DupCandidate{}
	for _, s := range sizes {
		if uint64(hashed) >= maxCandidates {
			notes = append(notes, fmt.Sprintf("同大小候选共 %d 份，只哈希了前 %d 份（按大小从大到小取），剩下的没验", total, hashed))
			break
		}
		for _, p := range bySize[s] {
			if uint64(hashed) >= maxCandidates {
				break
			}
			if ctx.Err() != nil {
				notes = append(notes, "这趟被叫停了（"+ctx.Err().Error()+"），结果是半截的")
				break
			}
			sum, herr := hashFile(p)
			if herr != nil {
				notes = append(notes, fmt.Sprintf("%s 打不开，没哈希：%s", filepath.Base(p), herr.Error()))
				continue
			}
			hashed++
			k := fmt.Sprintf("%d:%s", s, sum)
			byHash[k] = append(byHash[k], DupCandidate{Path: p, Bytes: uint64(s), Sha256: sum})
		}
	}

	for _, cs := range byHash {
		if len(cs) >= 2 {
			sort.Slice(cs, func(i, j int) bool { return cs[i].Path < cs[j].Path })
			groups = append(groups, cs)
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		bi := groups[i][0].Bytes * uint64(len(groups[i]))
		bj := groups[j][0].Bytes * uint64(len(groups[j]))
		if bi != bj {
			return bi > bj
		}
		return groups[i][0].Path < groups[j][0].Path
	})
	if len(groups) == 0 {
		notes = append(notes, fmt.Sprintf("哈希了 %d 份，没有一份内容真的相同（大小相同不等于内容相同）", hashed))
	}
	return groups, strings.Join(notes, "；"), nil
}

// scanSizes 走一遍目录，只按「表观大小」分组，不开哈希。
//
// 用 WalkDir 而不是 find：这一趟要的是「每个文件多大」，find 给不了大小排序，
// 而起进程再 stat 一遍等于把同一批 inode 摸两次。
// 符号链接一律不跟（Lstat 判 IsSymlink 后跳过目录项），否则两个链接会「互相重复」，
// 而删掉其中一份其实什么都没省。
// scanSizes 走一遍目录，只按「表观大小」分组，不开哈希。
//
// 用 WalkDir 而不是 find：这一趟要的是「每个文件多大」，find 给不了大小排序，
// 而起进程再 stat 一遍等于把同一批 inode 摸两次。
//
// 三个取舍写在代码里：
//   - 根目录本身读不了 → 返回错误（这趟没量，不是「没有重复」）；
//   - 子目录读不了（TCC 挡的、权限改过的）→ 计数进 denied，note 里说，不中断；
//   - 符号链接一律不跟 → 两条指向同一文件的链接会「互相重复」，而删掉其中一份什么都没省。
func scanSizes(root string, minBytes uint64) (bySize map[int64][]string, denied int, walked int, err error) {
	bySize = map[int64][]string{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			denied++
			if p == root {
				return werr // 根都进不去：整趟作废，别让调用方以为「扫完了，没有重复」
			}
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr == nil && rel != "." && d.IsDir() && strings.Count(rel, string(filepath.Separator)) >= dupMaxDepth {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			denied++
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() <= 0 || uint64(info.Size()) < minBytes {
			return nil // 0 字节文件互相「重复」是必然的，报出去只会淹掉真正的重复
		}
		bySize[info.Size()] = append(bySize[info.Size()], p)
		walked++
		return nil
	})
	return bySize, denied, walked, err
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, dupHashBuffer)
	// 自带 1M 缓冲：这一趟可能连着哈希几十个大文件，显式给一块缓冲区
	// 让峰值内存是个能算出来的数，而不是每次交给 io.Copy 现造。
	if _, err := io.CopyBuffer(h, f, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
