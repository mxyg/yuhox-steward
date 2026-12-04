package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuhox/steward/internal/action"
)

// Deps 是远程服务与核心的接缝：internal/remote 不 import 任何平台包，
// 状态怎么读、动作怎么执行都由接线方（cmd/steward）注入 —— 注入的全是
// 本地已经存在的能力，远程模块不新造动作。
type Deps struct {
	// Code 是 6 位配对码；空则自动生成（crypto/rand，不带前导零歧义）。
	Code string
	// Store 是 actions 台账。每一次远程动作（含被拒的越权尝试）都先落盘：
	// intent 落不进去就不动手 —— 与 procs dispose 同一条红线。
	// nil 时服务仍可跑（自测用），但每个动作都会在响应里带 auditWarn。
	Store *action.Store
	// Status 读一份手机页要看的实时状态（接线方用 stats/lid 现有出口拼）。
	Status func(ctx context.Context) (any, error)
	// Action 执行一个白名单动作，返回给人看的一句话。越权已在服务端被 Guard 拦下，
	// 这里只会收到白名单内的名字。
	Action func(ctx context.Context, name string) (string, error)
	// OnStop 是服务真停下来的通知口（连错 MaxFails 次自动停服、serve 收尾都走这里）。
	// 接线方用它摘 run/remote.json 定态 —— 服务真停了，定态不许还亮着「在跑」，
	// 否则 status 只看定态就会说谎（2026-12-04 验收 §1 抓到的 P2）。
	OnStop func()
	Log    *log.Logger
}

// State 是服务定态的快照：CLI --json、状态文件、Electron IPC 三处同吃这一份。
type State struct {
	Running   bool      `json:"running"`
	PID       int       `json:"pid"`
	Port      int       `json:"port"`
	Code      string    `json:"code"`
	Addr      string    `json:"addr"`
	StartedAt time.Time `json:"startedAt"`
	Sessions  int       `json:"sessions"`
	Fails     int       `json:"fails"`
}

// Server 是局域网小服务本体。一个进程同一时刻至多一个实例（CLI serve 保证）。
type Server struct {
	deps Deps

	mu        sync.Mutex
	code      string
	sessions  map[string]time.Time // token → 最近活跃时间（顺手做会话过期）
	fails     int
	started   bool
	stopped   bool // 连错 MaxFails 次后置位：不再接任何请求
	startedAt time.Time
	ln        net.Listener
	srv       *http.Server
}

func New(d Deps) (*Server, error) {
	if d.Log == nil {
		d.Log = log.New(log.Writer(), "remote ", log.LstdFlags)
	}
	if d.Code == "" {
		c, err := NewCode()
		if err != nil {
			return nil, fmt.Errorf("配对码生成失败：%w", err)
		}
		d.Code = c
	}
	return &Server{deps: d, code: d.Code, sessions: map[string]time.Time{}}, nil
}

// Code 返回当前配对码（锁内读，给状态出口用）。
func (s *Server) Code() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.code
}

// State 是服务定态快照（并发安全）。
func (s *Server) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{
		Code: s.code, Sessions: len(s.sessions), Fails: s.fails,
		StartedAt: s.startedAt,
	}
	if s.started && !s.stopped {
		st.Running = true
		if a, ok := s.ln.Addr().(*net.TCPAddr); ok {
			st.Port = a.Port
			st.Addr = a.IP.String()
		}
	}
	return st
}

// Start 在 addr:port 上起服务并立即返回（后台 goroutine 承接请求）。
// addr 必须过 CheckBind —— 这是「局域网优先」守卫的执行点，不是建议。
func (s *Server) Start(addr string, port int) error {
	if err := CheckBind(addr); err != nil {
		return err
	}
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return fmt.Errorf("远程服务已在跑")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(addr, strconv.Itoa(port)))
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.ln = ln
	s.started = true
	s.stopped = false
	s.startedAt = time.Now()
	s.mu.Unlock()

	s.srv = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.deps.Log.Printf("服务异常退出：%v", err)
		}
	}()
	s.deps.Log.Printf("远程助手已在 %s:%d 起来（配对码 %s）", addr, s.State().Port, s.State().Code)
	return nil
}

// Stop 停服：关监听、清会话、清计数。连错 5 次自动停服也走这里。
// 停完顺手通知 OnStop（接线方摘定态）：监听关了就是真停，磁盘上不许再留「在跑」的旧账。
func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.ln = nil
	s.sessions = map[string]time.Time{}
	s.fails = 0
	s.stopped = true
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	if s.deps.OnStop != nil {
		s.deps.OnStop()
	}
}

// authed 校验 cookie 里的会话 token；顺手做 24 小时过期清理。
func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie("sc")
	if err != nil || c.Value == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.sessions[c.Value]
	if ok {
		s.sessions[c.Value] = time.Now()
		if len(s.sessions) > 1 {
			for t, at := range s.sessions {
				if time.Since(at) > 24*time.Hour {
					delete(s.sessions, t)
				}
			}
		}
	}
	return ok
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.serveHTTP)
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	stopped := s.stopped
	s.mu.Unlock()
	if stopped {
		http.Error(w, "远程服务已停。回电脑上重新打开远程助手。", http.StatusForbidden)
		return
	}
	// 手机网页不进任何缓存：状态是实测，缓存一份就是给人看旧账。
	w.Header().Set("Cache-Control", "no-store")

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/":
		s.writePage(w, http.StatusOK, s.authed(r), "")
	case r.Method == http.MethodPost && r.URL.Path == "/api/login":
		s.handleLogin(w, r)
	case r.URL.Path == "/api/status":
		if !s.authed(r) {
			s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "没配对"})
			return
		}
		if s.deps.Status == nil {
			s.writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "状态出口没接线"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		d, err := s.deps.Status(ctx)
		if err != nil {
			// 读不到就直说读不到（口径：判词只来自核心，读不到写读不到）。
			s.writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusOK, d)
	case r.Method == http.MethodPost && r.URL.Path == "/api/action":
		if !s.authed(r) {
			s.writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "没配对"})
			return
		}
		s.handleAction(w, r)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

// handleLogin：6 位配对码。对 → 发 cookie 会话、清连错计数；
// 错 → 计数 +1，攒满 MaxFails 次自动停服（与 node:http 那一版同一条红线）。
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	// 表单很小，读超 1KB 直接掐：这口子只服务配对码，不是上传通道。
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil {
		s.failLogin(w, "配对码没读出来")
		return
	}
	code := strings.TrimSpace(r.PostFormValue("code"))
	s.mu.Lock()
	ok := code != "" && code == s.code
	s.mu.Unlock()
	if ok {
		tok, err := newToken()
		if err != nil {
			http.Error(w, "会话令牌生成失败", http.StatusInternalServerError)
			return
		}
		s.mu.Lock()
		s.sessions[tok] = time.Now()
		s.fails = 0
		s.mu.Unlock()
		http.SetCookie(w, &http.Cookie{
			Name: "sc", Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	s.failLogin(w, "配对码不对，再试一次。")
}

// failLogin 记一次连错；攒满 MaxFails 直接停服并回一句人话。
func (s *Server) failLogin(w http.ResponseWriter, hint string) {
	s.mu.Lock()
	s.fails++
	fails := s.fails
	stop := fails >= MaxFails
	s.mu.Unlock()
	if stop {
		s.deps.Log.Printf("配对码连错 %d 次，自动停服", MaxFails)
		s.Stop()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<h3>配对码连错 5 次，已自动停服。回电脑上重新开一次。</h3>"))
		return
	}
	s.writePage(w, http.StatusUnauthorized, false, hint+"（已连错 "+strconv.Itoa(fails)+" 次）")
}

// handleAction：白名单闸门 → 台账先落盘 → 执行 → 回一句话。
// 越权（白名单外 + 永不做清单）在这里被拒，执行层根本见不到这个请求；
// 被拒的尝试也落一条 abandoned 台账 —— 手机上做了什么、想做什么，电脑上都数得清。
func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("do"))
	if err := Guard(name); err != nil {
		s.auditRejected(name, err)
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "line": "手机端不给这个动作", "reason": err.Error(),
		})
		return
	}
	if s.deps.Action == nil {
		s.writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "line": "动作出口没接线"})
		return
	}
	// 台账红线：intent 落不进去就不动手。
	id, err := s.auditIntent(name)
	if err != nil {
		s.writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok": false, "line": "台账写不进去，这次不动手：" + err.Error(),
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()
	line, err := s.deps.Action(ctx, name)
	state := action.Applied
	if err != nil {
		state = action.Abandoned
		if line == "" {
			line = "没办成：" + err.Error()
		}
	}
	s.auditSettle(id, name, state)
	s.writeJSON(w, http.StatusOK, map[string]any{"ok": err == nil, "action": name, "line": line})
}

// audit* 三件套：远程动作在 actions 台账里的形状。
// Capability 固定 "remote"，手机端与电脑端都能按这个口径数出"远程做了什么"。
// 执行层的细节台账（procs/lid 各自的记录）仍由被复用的核心自己写，两层各有各的账。
func (s *Server) rec(id, name, intent string, state action.State) action.Record {
	return action.Record{
		ID:         id,
		Capability: "remote",
		Intent:     intent,
		Before:     "来源：局域网手机网页（已配对会话）",
		Cmd:        "POST /api/action?do=" + name,
		Verify:     "以动作返回的 line 与台账里被复用核心的记录为准",
		Rollback:   "all-off（合盖/常亮可撤销；进程优雅退出不可回滚，与本地一键加速同一口径）",
		State:      state,
		TS:         time.Now(),
	}
}

func (s *Server) auditIntent(name string) (string, error) {
	if s.deps.Store == nil {
		return "", fmt.Errorf("台账没接线")
	}
	id := fmt.Sprintf("remote-%s-%d", name, time.Now().UnixNano())
	intent := "远程动作（手机网页）：" + name
	if err := s.deps.Store.Append(s.rec(id, name, intent, action.Intent)); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Server) auditSettle(id, name string, state action.State) {
	if s.deps.Store == nil {
		return
	}
	intent := "远程动作（手机网页）：" + name + "（收尾）"
	_ = s.deps.Store.Append(s.rec(id, name, intent, state))
}

func (s *Server) auditRejected(name string, err error) {
	if s.deps.Store == nil {
		return
	}
	intent := "远程动作（手机网页）：" + name + " —— 服务端拒绝：" + err.Error()
	id := fmt.Sprintf("remote-reject-%s-%d", name, time.Now().UnixNano())
	_ = s.deps.Store.Append(s.rec(id, name, intent, action.Abandoned))
}

func (s *Server) writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write(b)
}

func (s *Server) writePage(w http.ResponseWriter, code int, authed bool, hint string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(Page(authed, hint)))
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// NewCode 生成 6 位配对码（100000–999999）：crypto/rand，不落在 0 开头的歧义上。
func NewCode() (string, error) {
	n, err := cryptoRandomInt(100000, 1000000)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(n), nil
}

func cryptoRandomInt(min, max int) (int, error) {
	// 在 [min, max) 里无偏取整：一次随机 8 字节，按范围取模前先裁到 2 的倍区间。
	span := uint64(max - min)
	limit := (^uint64(0) / span) * span
	for {
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return 0, err
		}
		v := binaryBigEndianUint64(b[:])
		if v < limit {
			return min + int(v%span), nil
		}
	}
}

func binaryBigEndianUint64(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = v<<8 | uint64(x)
	}
	return v
}
