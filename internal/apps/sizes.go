package apps

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// 体积实测的存档（du 那一趟的结果）。
//
// 为什么要有这一份：du 是这一路唯一按包体积走的命令。本机 2026-09-28 实测：
// 153 个应用一趟 `steward apps` 25.5 秒，把 measure() 里那句 du 短路掉（只量的那一趟不跑）
// 同一份清单 10.8 秒就回来了 —— 也就是说 14.7 秒花在"把每个包的文件树走一遍"上。
// 而界面等不起的那条线是 25 秒，一台装得多一点的机器就过去了。
//
// 命中的条件不是"缓存还没过期"，是"这个包自上次量过之后没动过"：
// Info.plist 与包内可执行文件的 mtime+size 都原样对上，才算同一个包（装一次更新必然重写这两个文件）。
// 任一个指纹 stat 不到就不许命中，老老实实当场量一次——宁可慢这一下，也不报一个来路不明的旧数。

// sizesVersion 变了就把旧存档当"读不出来"处理：字段含义换过的存档不是存档，是猜。
const sizesVersion = 1

type sizeStamp struct {
	Bytes    uint64 `json:"bytes"`
	PlistSig string `json:"plistSig"` // <mtime 纳秒>:<字节数>，空 = 当时没 stat 到
	ExeSig   string `json:"exeSig"`
}

type sizesFile struct {
	Version int                  `json:"version"`
	SavedAt time.Time            `json:"savedAt"`
	ByApp   map[string]sizeStamp `json:"byApp"` // 键 = .app 的绝对路径
}

// sizeStore 是一次扫描期间的那份存档。
//
// 三种下场必须分开说：这台机器还没量过（第一趟，正常）、存档读不出来（塌了，要原话）、
// 没给存档位置（卸载前那趟重扫与测试走这一档，每次都当场量）。
// 把它们混成"没有缓存"就会让界面少一句话可说，而那句话正是"这些字节数是几点的"。
type sizeStore struct {
	mu     sync.Mutex
	path   string
	known  map[string]sizeStamp // 进扫描前一次性读进来，扫描期间只读
	kept   map[string]sizeStamp // 这一趟留下的（量到的 + 命中的），收尾时整份写盘
	fresh  int
	reused int
	note   string
}

func newSizeStore(path string) *sizeStore {
	s := &sizeStore{path: path, known: map[string]sizeStamp{}, kept: map[string]sizeStamp{}}
	if path == "" {
		s.note = "没给存档位置，这一趟的体积全部当场量"
		return s
	}
	s.note = s.read()
	return s
}

// read 把存档读进来。返回的是"没用上"的原话（空串 = 读到了可命中的内容）。
func (s *sizeStore) read() string {
	b, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return "" // 这台机器还没量过：第一趟全当场量，那不是事故
	}
	if err != nil {
		return "体积存档读不出来（" + oneLine(err.Error()) + "），这一趟全部当场量"
	}
	var f sizesFile
	if err := json.Unmarshal(b, &f); err != nil {
		return "体积存档不是能认的 JSON（" + oneLine(err.Error()) + "），这一趟全部当场量"
	}
	if f.Version != sizesVersion {
		return fmt.Sprintf("体积存档是第 %d 版写的（这一版认第 %d 版），这一趟全部当场量", f.Version, sizesVersion)
	}
	if f.ByApp == nil {
		return ""
	}
	s.known = f.ByApp
	return ""
}

// hit 问的是"这个包没动过吧"：两个指纹都要和存档里那一条一模一样才算没动过。
//
// 这里不另判"查询用的指纹是不是空串"——空串对上存档里的空串才是问题，而那种记录
// 根本进不了存档（record 在那一头就拒了）。一条规矩放在一处判，两头都判就等于
// 给"存档里可能有空指纹"这个我们自己不制造的状态发执照。
func (s *sizeStore) hit(path, plistSig, exeSig string) (uint64, bool) {
	if s == nil || s.path == "" {
		return 0, false
	}
	st, ok := s.known[path]
	if !ok || st.Bytes == 0 || st.PlistSig != plistSig || st.ExeSig != exeSig {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reused++
	s.kept[path] = st
	return st.Bytes, true
}

// record 报上"这一趟真量了这个包"。两件事分开记：
//   - fresh 数的是真走了一遍文件树的次数——它和能不能存档无关，总结句里那句
//     "N 个当场量"要的就是这个数（把建不起指纹的那些漏掉，用户看到的就是个小了的数）。
//   - 存档只收有两个真指纹的那几条。量不到的（bytes=0）绝不进：存一个 0 进去，
//     下一趟就会把它读成"这个应用是空的"。
func (s *sizeStore) record(path, plistSig, exeSig string, bytes uint64) {
	if s == nil {
		return
	}
	if bytes == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fresh++
	if s.path == "" || plistSig == "" || exeSig == "" {
		return // 没给位置，或这个包压根建不起指纹：量过了是真的，但没有可复用的凭据
	}
	s.kept[path] = sizeStamp{Bytes: bytes, PlistSig: plistSig, ExeSig: exeSig}
}

// save 把这一趟的存档写回去。写不回去不是失败，但必须说一句：
// 下一趟进页还是全当场量，那句话是给"为什么每次都这么慢"的答复。
func (s *sizeStore) save() string {
	if s == nil || s.path == "" {
		return ""
	}
	f := sizesFile{Version: sizesVersion, SavedAt: time.Now(), ByApp: s.kept}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return "体积存档没能编码（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return "体积存档的目录建不起来（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".app-sizes-*")
	if err != nil {
		return "体积存档写不进去（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return "体积存档写不进去（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	if err := tmp.Close(); err != nil {
		return "体积存档没写完（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		tmp.Close()
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return "体积存档放不到位（" + oneLine(err.Error()) + "），下次进页还要重走一遍"
	}
	return ""
}

// tally 是收尾时报给界面的那两个数。空串 note 表示存档正常，那两个数才配被读成
// 「N 个是这一趟真量的、M 个是包没动过的上次实测」；note 非空时界面要说的是那句原话。
func (s *sizeStore) tally() (fresh, reused int, note string) {
	if s == nil {
		return 0, 0, "没给存档位置，这一趟的体积全部当场量"
	}
	return s.fresh, s.reused, s.note
}

// bundleSigs 是"这个包动过没有"的两份指纹。可执行文件名没从 plist 读到时给空串——
// 空串在 hit 那里就是不许命中，而不是"那就用目录的 mtime 凑一下"（目录 mtime 反映不了包内文件被换）。
func bundleSigs(path, exeName string) (string, string) {
	plist := fileSig(filepath.Join(path, "Contents", "Info.plist"))
	if exeName == "" {
		return plist, ""
	}
	return plist, fileSig(filepath.Join(path, "Contents", "MacOS", exeName))
}

func fileSig(p string) string {
	fi, err := os.Lstat(p)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", fi.ModTime().UnixNano(), fi.Size())
}
