package tray

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// HiddenItem 是用户要藏起来的那一家。Key 与 ItemKey 同一把尺子。
type HiddenItem struct {
	Key string `json:"key"`
	// Label 是藏的时候辅助功能里读到的短名（「音频和视频控制」这类）。
	// 没有它，名单里这条只有坐标和归属，人看不出藏的是什么。
	Label  string `json:"label,omitempty"`
	Owner  string `json:"owner"`
	Exe    string `json:"exe,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	W      int    `json:"w"`
	H      int    `json:"h"`
	Hidden string `json:"hiddenAt,omitempty"`
	// Route 是这条隐藏走的路线（RouteStash=收进收纳区 / RouteCover=盖板兜底）。
	// 旧名单没有这一格：盖板时代的条目按 cover 读，壳照旧盖板；重新藏一次会补上。
	Route string `json:"route,omitempty"`
}

// RouteOf 对旧名单兜底：没有路线标记的条目按盖板读（那时只有盖板一条路）。
func (hi HiddenItem) RouteOf() string {
	if hi.Route == RouteStash || hi.Route == RouteCover {
		return hi.Route
	}
	return RouteCover
}

// HiddenListVersion 是这一版隐藏名单的格式。
// 更早的名单是按辅助功能挪位置记下的，菜单栏上其实没拿走；启动时要清掉，不能按新办法自动再藏一遍。
const HiddenListVersion = 2

type HiddenList struct {
	Version int          `json:"version,omitempty"`
	Items   []HiddenItem `json:"items"`
}

func LoadHidden(path string) (HiddenList, error) {
	out := HiddenList{Items: []HiddenItem{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	if json.Unmarshal(b, &out) != nil || out.Items == nil {
		return HiddenList{Items: []HiddenItem{}}, nil
	}
	return out, nil
}

func (h HiddenList) Set() map[string]bool {
	m := map[string]bool{}
	for _, it := range h.Items {
		if it.Key != "" {
			m[it.Key] = true
		}
	}
	return m
}

func (h HiddenList) Lookup(key string) (HiddenItem, bool) {
	for _, it := range h.Items {
		if it.Key == key {
			return it, true
		}
	}
	return HiddenItem{}, false
}

func (h *HiddenList) Put(it HiddenItem) {
	if it.Hidden == "" {
		it.Hidden = time.Now().Format(time.RFC3339)
	}
	for i, old := range h.Items {
		if old.Key == it.Key {
			h.Items[i] = it
			return
		}
	}
	h.Items = append(h.Items, it)
}

func (h *HiddenList) Remove(key string) {
	out := h.Items[:0]
	for _, it := range h.Items {
		if it.Key != key {
			out = append(out, it)
		}
	}
	h.Items = out
}

func SaveHidden(path string, h HiddenList) error {
	if h.Items == nil {
		h.Items = []HiddenItem{}
	}
	if h.Version < HiddenListVersion {
		h.Version = HiddenListVersion
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
