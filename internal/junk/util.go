package junk

import (
	"fmt"
	"strings"
)

// 这一组是编目/测量共用的文字与切片小工具。
//
// 它们放在无 build tag 的文件里是有原因的：catalog.go 在所有平台都要编译，
// 而这些工具被它引用。把它们写进 specs_darwin.go 的话，
// Linux/Windows 那份编目（specs_other.go）就会因为缺函数而编译不过。

func uniq(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func dedupStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

func firstLine(s, fallback string) string {
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return fallback
}

// firstOnlyLine 取命令输出的第一行（brew --cache / npm config get cache 都只答一行）。
func firstOnlyLine(out string) string {
	return firstLine(out, "")
}

// shorten 把 note 掐到能看的长度。
//
// 被挡的目录一多，du 的 stderr 原文能到几 KB；直接塞进 JSON 会把界面顶成一堵字。
// 掐掉的是重复的路径本身，不是「读不到」这个事实（条数在前面已经说了）。
func shorten(s string) string {
	r := []rune(s)
	if len(r) <= 220 {
		return s
	}
	return string(r[:220]) + "…"
}

// humanBytes 用 1024 进制 + 明确的单位名。
//
// 不用 1000 进制：厂商拿 1000 进制能把 500G 的盘说成 1TB，
// 我们报的是能腾出来的空间，必须和用户在看板上看到的对得上。
//
// 导出（HumanBytes）是给 CLI 与界面用的同一条口径：进制与单位名只能有一处说了算，
// 两处各写各的迟早出现「界面说 500 MB、台账说 524 MB」那种对不上号的画面。
var HumanBytes = humanBytes

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	f, i := float64(b), -1
	for f >= float64(unit) && i < len(bytesUnits)-1 {
		f /= float64(unit)
		i++
	}
	return fmt.Sprintf("%.1f %s", f, bytesUnits[i])
}

var bytesUnits = []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
