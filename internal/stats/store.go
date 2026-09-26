package stats

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SampleStore 是本机采样历史：一天一个 jsonl，保留期由 Prune 管。
// 它只往自己那个目录追加，目录属用户 —— root 半边从来不写这里
// （S1-a 的规矩：root 写出来的文件用户改不动、删不掉）。
type SampleStore struct {
	Dir  string
	Keep int
}

var reDayFile = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.jsonl$`)

func OpenSamples(dir string) (*SampleStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("建采样历史目录失败：%w", err)
	}
	return &SampleStore{Dir: dir, Keep: 7}, nil
}

// Write 一条一行，写入时刻由存储这边盖（调用方给的可能是几分钟前采的）。
func (s *SampleStore) Write(st Stats, now time.Time) error {
	st.GeneratedAt = now.Format(time.RFC3339)
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	p := filepath.Join(s.Dir, now.Format("2006-01-02")+".jsonl")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("打开采样历史失败：%w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("写采样历史失败：%w", err)
	}
	return nil
}

// Prune 按**文件名里的日期**删，不按 mtime：mtime 会被复制/同步动过来路，
// 按它删能把还有效的历史清掉。不像日文件的名字一律不碰。
func (s *SampleStore) Prune(now time.Time, keepDays int) (int, error) {
	if keepDays <= 0 {
		return 0, fmt.Errorf("保留天数得是正数，给了 %d", keepDays)
	}
	ents, err := os.ReadDir(s.Dir)
	if err != nil {
		return 0, err
	}
	cutoff := now.AddDate(0, 0, -keepDays)
	deleted := 0
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		m := reDayFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		d, err := time.ParseInLocation("2006-01-02", m[1], now.Location())
		if err != nil {
			continue // 名字像日期但日历上没有这天：不碰，也不当已删
		}
		if d.Before(cutoff) {
			if err := os.Remove(filepath.Join(s.Dir, e.Name())); err != nil {
				return deleted, fmt.Errorf("删 %s 失败：%w", e.Name(), err)
			}
			deleted++
		}
	}
	return deleted, nil
}

// Recent 取窗口内的历史点，时间升序。读的是日文件不是内存：界面要答的是
// "刚才那段时间的走势"，而那段时间里界面很可能根本没开着。
// 只认 YYYY-MM-DD.jsonl 这种名字（目录里的别的文件一律不碰）；坏行跳过 ——
// 少一个点是缺一段线，为一行坏字节把整条线抹掉是捡了芝麻。
func (s *SampleStore) Recent(now time.Time, window time.Duration) ([]Stats, error) {
	if window <= 0 {
		return nil, fmt.Errorf("窗口时长得是正数，给了 %v", window)
	}
	ents, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, err
	}
	from := now.Add(-window)
	var out []Stats
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		m := reDayFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", m[1], time.Local)
		if err != nil {
			continue
		}
		// 那一整天都在窗口开始之前才跳；00:05 看"过去 30 分钟"就靠这条把昨天读进来。
		if day.AddDate(0, 0, 1).Before(from) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			var st Stats
			if strings.TrimSpace(line) == "" || json.Unmarshal([]byte(line), &st) != nil {
				continue
			}
			ts, err := time.Parse(time.RFC3339, st.GeneratedAt)
			if err != nil || ts.Before(from) || ts.After(now) {
				continue
			}
			out = append(out, st)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GeneratedAt < out[j].GeneratedAt })
	return out, nil
}
