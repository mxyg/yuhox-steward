package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yuhox/steward/internal/action"
)

// readAll 把响应体读成字符串（测试里到处要用）。
func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noFollow 不跟随重定向：登录的 302 与 Set-Cookie 要在原始响应上看。
func noFollow() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// newTestCore 起一个带台账、动作出口可观察的服务。
func newTestCore(t *testing.T, code string) (*Server, *[]string) {
	t.Helper()
	store, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	var mu sync.Mutex
	calls := []string{}
	s, err := New(Deps{
		Code:  code,
		Store: store,
		Status: func(ctx context.Context) (any, error) {
			return map[string]any{"cpu": 12.5, "memPct": 34, "guard": "没在守护"}, nil
		},
		Action: func(ctx context.Context, name string) (string, error) {
			mu.Lock()
			calls = append(calls, name)
			mu.Unlock()
			return "办好了：" + name, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, &calls
}

// httptestCore：handler 走 httptest（配对流程/台账/越权这些不用真端口）。
func httptestCore(t *testing.T, code string) (*Server, *[]string, *httptest.Server) {
	t.Helper()
	s, calls := newTestCore(t, code)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, calls, ts
}

// login 向 base 提交配对码，返回原始响应（不跟随重定向）。
func login(t *testing.T, base, code string) *http.Response {
	t.Helper()
	resp, err := noFollow().PostForm(base+"/api/login", url.Values{"code": {code}})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// loginClient 配对成功后返回一个自带 cookie jar 的客户端（模拟一台手机）。
func loginClient(t *testing.T, base, code string) *http.Client {
	t.Helper()
	resp := login(t, base, code)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("配对应 302，得到 %d", resp.StatusCode)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(base + "/")
	jar.SetCookies(u, resp.Cookies())
	return &http.Client{Jar: jar}
}

// 1) 配对流程：配对页 → 错码 401 → 对码 302 + cookie → 带 cookie 才能看状态。
func TestPairingFlow(t *testing.T) {
	s, _, ts := httptestCore(t, "246810")

	// 未配对：首页是配对页，没有状态。
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body := readAll(t, resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(body, "配对码") {
		t.Fatalf("首页应是配对页，得到 %d", resp.StatusCode)
	}
	if !strings.Contains(body, "000000") {
		t.Fatal("配对页缺输入框")
	}

	// 错码：401 + 提示。
	resp = login(t, ts.URL, "111111")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("错码应 401，得到 %d", resp.StatusCode)
	}
	if got := readAll(t, resp.Body); !strings.Contains(got, "配对码不对") {
		t.Fatalf("错码提示缺失：%q", got)
	}

	// 状态接口未配对：401。
	resp, err = http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("未配对读状态应 401，得到 %d", resp.StatusCode)
	}

	// 对码：302 + Set-Cookie，随后带 cookie 能读状态。
	resp = login(t, ts.URL, "246810")
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("对码应 302，得到 %d", resp.StatusCode)
	}
	var cookies []*http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "sc" && c.Value != "" {
			cookies = append(cookies, c)
		}
	}
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("登录后应有 HttpOnly 的 sc cookie")
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("配对后读状态应 200，得到 %d", resp.StatusCode)
	}
	if got := readAll(t, resp.Body); !strings.Contains(got, `"cpu":12.5`) {
		t.Fatalf("状态内容不对：%q", got)
	}
	// 对码成功应清连错计数。
	if st := s.State(); st.Fails != 0 || st.Sessions != 1 {
		t.Fatalf("登录后 fails=0 sessions=1 才对，得到 %+v", st)
	}
	// 自动生成的配对码必须是 6 位数字。
	got2, err := New(Deps{})
	if err != nil {
		t.Fatal(err)
	}
	c := got2.Code()
	if len(c) != 6 {
		t.Fatalf("自动配对码应 6 位，得到 %q", c)
	}
	for _, ch := range c {
		if ch < '0' || ch > '9' {
			t.Fatalf("配对码应全数字，得到 %q", c)
		}
	}
}

// 2) 限次停服：走真实 Start（带监听），连错 5 次自动停服，之后连接被拒。
func TestFailLimitStopsServer(t *testing.T) {
	s, calls := newTestCore(t, "999999")
	if err := s.Start("127.0.0.1", 0); err != nil {
		t.Fatal(err)
	}
	port := s.State().Port
	if port == 0 || !s.State().Running {
		t.Fatal("Start 后必须在跑")
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	for i := 0; i < MaxFails-1; i++ {
		if resp := login(t, base, "000001"); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错码应 401，得到 %d", i+1, resp.StatusCode)
		}
	}
	// 第 5 次：403 + 停服话术，服务随即真停。
	resp := login(t, base, "000001")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("第 5 次错码应 403 停服，得到 %d", resp.StatusCode)
	}
	if got := readAll(t, resp.Body); !strings.Contains(got, "停服") {
		t.Fatalf("停服话术缺失：%q", got)
	}
	if s.State().Running {
		t.Fatal("连错 5 次必须停服")
	}
	// 停服后：新连接直接被拒（监听已关）。
	if _, err := noFollow().PostForm(base+"/api/login", url.Values{"code": {"999999"}}); err == nil {
		t.Fatal("停服后连接应被拒（监听已关）")
	}
	if len(*calls) != 0 {
		t.Fatal("全程不应有任何动作被执行")
	}
	// 绑址守卫：通配地址不许绑（Stop 后可以再次 Start 尝试）。
	if err := s.Start("0.0.0.0", 0); !errors.Is(err, ErrNotLAN) {
		t.Fatalf("0.0.0.0 必须被绑址守卫拒绝，得到 %v", err)
	}
}

// 2.5) 错码 5 次停服后定态必须摘掉：status --json 的 running 不许再报「在跑」。
// 2026-12-04 验收 §1 抓到的 P2：failLogin 只停监听不摘定态，status 照旧定态说谎。
// 这里按 remoteServe 的真实接线走一遍（SaveState + OnStop 摘定态），再走实况口径。
func TestFailLimitStopsServerClearsStateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run", "remote.json")

	store, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	s, err := New(Deps{
		Code:  "777777",
		Store: store,
		Status: func(ctx context.Context) (any, error) {
			return map[string]any{}, nil
		},
		// 与 cmd/steward remoteServe 同一条接线：服务真停就摘定态。
		OnStop: func() { RemoveState(path) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start("127.0.0.1", 0); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if err := SaveState(path, StateFile{
		PID: os.Getpid(), Port: st.Port, Addr: st.Addr, Code: st.Code, StartedAt: st.StartedAt,
	}); err != nil {
		t.Fatal(err)
	}

	base := fmt.Sprintf("http://127.0.0.1:%d", st.Port)
	for i := 0; i < MaxFails; i++ {
		if resp := login(t, base, "000001"); i < MaxFails-1 && resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错码应 401，得到 %d", i+1, resp.StatusCode)
		}
	}

	// 服务定态：必须不在跑。
	if s.State().Running {
		t.Fatal("连错 5 次必须停服（State().Running 应为 false）")
	}
	// 磁盘定态：必须已摘 —— status --json 只认这份，摘不干净就会误报在跑。
	if _, err := LoadState(path); err == nil {
		t.Fatal("停服后定态文件还在，status --json 会误报 running=true")
	}
	// 实况口径：定态地址上的监听端口必须已不接客（连接被拒）。
	if !PortRefused(st.Addr, st.Port) {
		t.Fatal("停服后监听端口应拒绝连接（实况口径 PortRefused 应为 true）")
	}
}

// 3) 白名单与永不做：越权在服务端拒绝、执行层零调用、台账落一条被拒记录。
func TestGuardRejectsOutOfWhitelist(t *testing.T) {
	s, calls, ts := httptestCore(t, "135790")
	c := loginClient(t, ts.URL, "135790")

	do := func(name string) *http.Response {
		r, err := c.Post(ts.URL+"/api/action?do="+name, "application/x-www-form-urlencoded", nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// 永不做清单逐个点名：关机/重启/改系统项在服务端直接拒绝。
	for _, name := range []string{"shutdown", "reboot", "restart", "poweroff", "system", "system-set", "boot-disable", "pmset", "terminal", "exec"} {
		r := do(name)
		if r.StatusCode != http.StatusForbidden {
			t.Fatalf("越权动作 %s 应 403，得到 %d", name, r.StatusCode)
		}
		b := readAll(t, r.Body)
		if !strings.Contains(b, "手机端不给这个动作") {
			t.Fatalf("%s 的拒绝话术缺失：%q", name, b)
		}
	}
	// 白名单外的普通名字也拒。
	if r := do("move-files"); r.StatusCode != http.StatusForbidden {
		t.Fatalf("白名单外动作应 403，得到 %d", r.StatusCode)
	}
	if len(*calls) != 0 {
		t.Fatalf("越权动作一次都不许到执行层，实际执行了 %v", *calls)
	}
	// 被拒的尝试也要落台账（abandoned），电脑端数得清手机想做什么。
	recs, err := s.deps.Store.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 11 {
		t.Fatalf("10 次永不做 + 1 次白名单外，台账应有 11 条，得到 %d", len(recs))
	}
	for _, r := range recs {
		if r.Capability != "remote" || r.State != action.Abandoned {
			t.Fatalf("被拒记录形状不对：%+v", r)
		}
	}
}

// 4) 台账落盘：白名单动作先落 intent 再落收尾，成 → applied、败 → abandoned。
func TestActionLedger(t *testing.T) {
	s, calls, ts := httptestCore(t, "246800")
	c := loginClient(t, ts.URL, "246800")

	r, err := c.Post(ts.URL+"/api/action?do=boost", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 200 {
		t.Fatalf("白名单动作应 200，得到 %d", r.StatusCode)
	}
	b := readAll(t, r.Body)
	if !strings.Contains(b, `"ok":true`) || !strings.Contains(b, "办好了：boost") {
		t.Fatalf("动作响应不对：%q", b)
	}
	if len(*calls) != 1 || (*calls)[0] != "boost" {
		t.Fatalf("执行层应收到且只收到 boost，得到 %v", *calls)
	}
	recs, err := s.deps.Store.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("同一 id 只剩权威一条，应有 1 条，得到 %d", len(recs))
	}
	rec := recs[0]
	if rec.Capability != "remote" || rec.State != action.Applied {
		t.Fatalf("成功动作应落 applied：%+v", rec)
	}
	if !strings.Contains(rec.Cmd, "do=boost") {
		t.Fatalf("台账要能回看是哪个动作：%+v", rec)
	}

	// 动作失败：收尾落 abandoned，响应仍要给人一句实话（不是"办好了"）。
	store, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	sf, err := New(Deps{
		Code:  "246800",
		Store: store,
		Status: func(ctx context.Context) (any, error) {
			return map[string]any{}, nil
		},
		Action: func(ctx context.Context, name string) (string, error) {
			return "", errors.New("实测失败：底层命令没跑成")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	tsf := httptest.NewServer(sf.Handler())
	t.Cleanup(tsf.Close)
	cf := loginClient(t, tsf.URL, "246800")
	r, err = cf.Post(tsf.URL+"/api/action?do=lid-on", "application/x-www-form-urlencoded", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 200 {
		t.Fatalf("动作失败仍是 200+ok:false（业务失败不是传输失败），得到 %d", r.StatusCode)
	}
	if b := readAll(t, r.Body); !strings.Contains(b, `"ok":false`) || !strings.Contains(b, "没办成") {
		t.Fatalf("失败响应不对：%q", b)
	}
	recs2, err := store.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs2) != 1 || recs2[0].State != action.Abandoned {
		t.Fatalf("失败动作应落 abandoned，得到 %+v", recs2)
	}
}

// 5) 并发会话：两次配对各得一个 token，互不挤掉；都能用。
func TestConcurrentSessions(t *testing.T) {
	s, _, ts := httptestCore(t, "112233")
	c1 := loginClient(t, ts.URL, "112233")
	c2 := loginClient(t, ts.URL, "112233")

	get := func(c *http.Client) int {
		r, err := c.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		readAll(t, r.Body)
		return r.StatusCode
	}
	if get(c1) != 200 || get(c2) != 200 {
		t.Fatal("两个会话都应可用")
	}
	if st := s.State(); st.Sessions != 2 {
		t.Fatalf("应有两个活跃会话，得到 %d", st.Sessions)
	}
	// 旧 token 在 Stop 后全部作废。
	s.Stop()
	if st := s.State(); st.Sessions != 0 || st.Running {
		t.Fatalf("停服后会话必须清空：%+v", st)
	}
}
