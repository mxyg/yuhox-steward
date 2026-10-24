package lid

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/config"
)

var errAuth = errors.New("授权没给")

type svcFixture struct {
	s      *Service
	st     *action.Store
	cfgP   string
	dir    string
	read   *sim
	script string
}

func newSvc(t *testing.T, flag int, lidClosed bool) *svcFixture {
	t.Helper()
	dir := t.TempDir()
	cfgP := filepath.Join(dir, "config.json")
	st, err := action.Open(filepath.Join(dir, "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r := newSim()
	r.flag, r.lid = flag, lidClosed
	f := &svcFixture{st: st, cfgP: cfgP, dir: dir, read: r}
	f.s = NewService(ServiceDeps{
		Store:      st,
		ConfigPath: cfgP,
		Read:       r,
		Elevate: func(_ context.Context, s string) error {
			f.script = s
			return nil
		},
		WaitFlag: func(context.Context, int) bool { return true },
		Paths:    config.Paths{Run: filepath.Join(dir, "run")},
		BinPath:  func() string { return "/usr/local/bin/steward" },
		Now:      func() time.Time { return time.Now() },
	})
	return f
}

// 存下来的到期时间必须是"按下限之后"的那一个。
// 存原始请求会造出一个永不自愈的假状态：root 半边按上限到点归零，
// 而开关还以为自己几小时后才到期 —— 对账从此一直显示"未生效，需要重新开启"，
// 用户看到的是一句永远不许点成"保护中"、又永远等不到保护的话。
func TestEnableStoresClampedDeadline(t *testing.T) {
	cases := []struct {
		name     string
		readable bool
		request  time.Duration
		wantCap  time.Duration
	}{
		{"读得到热压力，压到 MaxDuration", true, 30 * time.Hour, 8 * time.Hour},
		{"读不到热压力，压到 MaxDurationBlind", false, 4 * time.Hour, 2 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSvc(t, 0, false)
			f.read.readable = tc.readable
			requested := time.Now().Add(tc.request)
			if _, err := f.s.Enable(context.Background(), requested); err != nil {
				t.Fatal(err)
			}
			c, err := config.Load(f.cfgP)
			if err != nil {
				t.Fatal(err)
			}
			if !c.Lid.Enabled {
				t.Fatal("开关意图该是开的")
			}
			if c.Lid.Until.After(requested) {
				t.Fatalf("存的比请求的还晚？until=%v requested=%v", c.Lid.Until, requested)
			}
			if d := time.Until(c.Lid.Until); d > tc.wantCap+time.Minute || d < tc.wantCap-time.Minute {
				t.Fatalf("到期时间没按上限 %v 收：距 now %v", tc.wantCap, d)
			}
			// 交给 root 半边的时长和存下来的窗口必须是同一件事，否则一边到点另一边以为没到。
			if !strings.Contains(f.script, "'--duration' '"+tc.wantCap.String()+"'") {
				t.Fatalf("脚本里的时长和存的到期时间不一致：%s", f.script)
			}
			// 窗口一过、值也被 root 半边归零，对账就该落回 Off。
			if st := Reconcile(config.Switch{Enabled: true, Until: time.Now().Add(-time.Minute)}, 0); st != StateOff {
				t.Fatalf("过期后该是 Off，got %s", st)
			}
		})
	}
}

// 授权没给（用户点了取消）：意图必须回滚成关，不许留下"开着而值是 0"的状态。
func TestEnableRollsBackIntentWhenAuthRefused(t *testing.T) {
	f := newSvc(t, 0, false)
	f.s.deps.Elevate = func(context.Context, string) error { return errAuth }
	if _, err := f.s.Enable(context.Background(), time.Now().Add(3*time.Minute)); err == nil {
		t.Fatal("该报错")
	}
	c, _ := config.Load(f.cfgP)
	if c.Lid.Enabled {
		t.Fatal("授权没给，开关意图必须写回 false")
	}
	if u := f.st.Unsettled(); len(u) != 0 {
		t.Fatalf("未闭合记录该为 0：%+v", u)
	}
}

// 开了但回读不是 1：报"未生效"，不许报"保护中"。这是界面的红线。
func TestNeedsActionNeverReadsAsProtecting(t *testing.T) {
	f := newSvc(t, 0, false)
	f.s.deps.WaitFlag = func(context.Context, int) bool { return false }
	f.s.deps.Elevate = func(context.Context, string) error { return nil } // 弹窗点了"好"
	st, err := f.s.Enable(context.Background(), time.Now().Add(time.Minute))
	if st != StateNeedsAction {
		t.Fatalf("got %s", st)
	}
	if !errors.Is(err, ErrNotInEffect) {
		t.Fatalf("必须带 ErrNotInEffect：%v", err)
	}
	// 值压根没进去 → 机器侧不欠还原，登记就地闭合，不许留 intent 悬着
	if u := f.st.Unsettled(); len(u) != 0 {
		t.Fatalf("%+v", u)
	}
	c, _ := config.Load(f.cfgP)
	if c.Lid.Enabled {
		t.Fatal("没开成就不该把开关留在开")
	}
}

func TestStatusReconcilesAgainstRealValue(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.read.flag = 1
	st, v := f.s.Status(context.Background())
	if st != StateProtecting || v.Flag != 1 {
		t.Fatalf("%s %+v", st, v)
	}
	// 重启之后：意图还在，实时值不在了 —— 只能显示"需要重新开启"
	f.read.flag = 0
	if st, _ := f.s.Status(context.Background()); st != StateNeedsAction {
		t.Fatalf("重启后该显示需要重新开启，got %s", st)
	}
}

// 没想开而实时是 1（别人留的、或上一轮没还原干净）：必须如实报 unknown，不许吞掉。
func TestStatusReportsForeignFlagAsUnknown(t *testing.T) {
	f := newSvc(t, 1, false)
	st, v := f.s.Status(context.Background())
	if st != StateUnknown || v.Flag != 1 {
		t.Fatalf("%s %+v", st, v)
	}
}

// root 半边写在 run/ 里的状态要能并进视图（被重置次数是给用户看的）。
func TestStatusPicksUpRootChildResets(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	f.read.flag = 1
	if err := os.MkdirAll(filepath.Dir(f.s.statusFP()), 0o700); err != nil {
		t.Fatal(err)
	}
	b := `{"phase":"holding","reason":"","flag":1,"resets":3,"pid":4242,"startedAt":"2026-09-25T22:37:37Z","until":"2026-09-26T06:37:37Z"}`
	if err := os.WriteFile(f.s.statusFP(), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	_, v := f.s.Status(context.Background())
	if v.Resets != 3 {
		t.Fatalf("resets 没并进视图：%+v", v)
	}
	if v.Until.IsZero() {
		t.Fatalf("until 该来自配置或 root 半边：%+v", v)
	}
}

// Disable 只做两件事：写取消标记 + 把开关意图关掉。绝不自己弹第二次窗。
func TestDisableUsesCancelFileOnly(t *testing.T) {
	f := newSvc(t, 1, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	called := 0
	f.s.deps.Elevate = func(context.Context, string) error { called++; return nil }
	if err := f.s.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	if called != 0 {
		t.Fatal("停止保护不许再弹一次授权窗（人可能已经合盖走开）")
	}
	c, _ := config.Load(f.cfgP)
	if c.Lid.Enabled {
		t.Fatal("意图该关掉")
	}
	if _, err := os.Stat(f.s.cancelFP); err != nil {
		t.Fatalf("取消标记必须落盘，那是 root 半边唯一的停止信号：%v", err)
	}
}

// 上一轮的取消标记如果没清掉，新一轮刚起来就看见"该停"——白弹一次窗。
func TestEnableClearsStaleCancelFile(t *testing.T) {
	f := newSvc(t, 0, false)
	if err := os.MkdirAll(filepath.Dir(f.s.cancelFP), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.s.cancelFP, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Enable(context.Background(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.s.cancelFP); !os.IsNotExist(err) {
		t.Fatalf("陈旧取消标记必须删掉：%v", err)
	}
}

// 交给 root 的那条命令：绝对路径 + 引号 + 自脱，三样都在这里过一遍。
func TestEnableBuildsRootScriptFromAbsoluteBinAndFlags(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	s := f.script
	for _, want := range []string{
		"nohup '/usr/local/bin/steward' 'lid-root'",
		"'--duration' '",
		"'--cancel' '",
		"'--status' '",
		"& exit 0",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("脚本缺 %s：\n%s", want, s)
		}
	}
	if !strings.Contains(s, f.s.cancelFP) || !strings.Contains(s, f.s.statusFP()) {
		t.Fatalf("cancel/status 路径必须传下去：\n%s", s)
	}
}

// 持有上限必须由未提权这一侧就算好：传一个负数或"一万年"进去，root 半边会
// 要么立刻到期、要么永远不到期，两个都是事故。
//
// 零值到期时间不是"一万年"，它是不限时长那一档：这里只交接管的开关，
// 时长那把闸整个换掉（见 TestEnableUnlimitedHandsOverForever）。
func TestEnableClampsDurationToThresholds(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(100*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.script, "'--duration' '8h0m0s'") {
		t.Fatalf("超上限该压到 8h：\n%s", f.script)
	}
	if strings.Contains(f.script, "--unlimited") {
		t.Fatalf("定时档不许带不限时长：\n%s", f.script)
	}
	// 已经过去的到期时间 → 直接拒绝，不许起一个立刻到期的 root 半边（白弹一次窗）
	if _, err := f.s.Enable(context.Background(), time.Now().Add(-time.Minute)); err == nil {
		t.Fatal("过去的到期时间必须拒绝")
	}
}

// 这台机器读不到热压力（本机 pmset -g therm 三行 No … recorded）——
// 那种情况下上限要压到 MaxDurationBlind，而不是等 root 半边跑两小时才发现。
func TestEnableShortensWindowWhenThermalUnreadable(t *testing.T) {
	f := newSvc(t, 0, false)
	f.read.readable = false
	if _, err := f.s.Enable(context.Background(), time.Now().Add(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.script, "'--duration' '2h0m0s'") {
		t.Fatalf("读不到温度时该压到 2h：\n%s", f.script)
	}
}

// 动作登记必须留全证据：改的是什么、回读口径、怎么还原。
func TestEnableRecordsFullEvidence(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	all := f.st.Latest()
	if len(all) != 1 {
		t.Fatalf("记录条数=%d %+v", len(all), all)
	}
	for _, r := range all {
		if r.Capability != Capability {
			t.Fatalf("capability=%s", r.Capability)
		}
		if r.Cmd != "/usr/bin/pmset -a disablesleep 1" {
			t.Fatalf("cmd=%s", r.Cmd)
		}
		if r.Before != "SleepDisabled=0" || r.Verify == "" || r.Rollback == "" {
			t.Fatalf("证据字段不全：%+v", r)
		}
		if r.State != action.Verified {
			t.Fatalf("state=%s", r.State)
		}
	}
}

// 不限时长：意图存"零到期"（WantOn 认这个值为"一直想开着"），交给 root 半边的是
// --unlimited 而不是一个很长的 --duration。后者是个假办法：传"一万年"进去，
// 进程被杀就再没人还原，而 claim 那把闸也就没机会落。
func TestEnableUnlimitedHandsOverForever(t *testing.T) {
	f := newSvc(t, 0, false)
	if _, err := f.s.Enable(context.Background(), time.Time{}); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(f.cfgP)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Lid.Enabled || !c.Lid.Until.IsZero() {
		t.Fatalf("不限时长的意图必须存成\"没有到期\"：%+v", c.Lid)
	}
	if !c.Lid.WantOn(time.Now().Add(100 * 24 * time.Hour)) {
		t.Fatal("一百天后仍然想开着，否则对账会说谎")
	}
	if !strings.Contains(f.script, "'--unlimited'") {
		t.Fatalf("脚本里没交接过去：%s", f.script)
	}
	if !strings.Contains(f.script, "'--claim'") {
		t.Fatalf("不限时长必须带凭据文件：%s", f.script)
	}
	// 摸一次凭据：root 半边起来第一眼就得看见"有人活着"，否则它会立刻收手，
	// 用户看到的是"开了又自己关了"。
	claim := claimPathIn(f.script)
	if claim == "" {
		t.Fatal("--claim 的参数读不出来")
	}
	if fi, err := os.Stat(claim); err != nil || fi.ModTime().IsZero() {
		t.Fatalf("凭据文件得在动手之前就存在（%v）", err)
	}
	// 定时档不许被牵连：给了真实到期时间就不该带 --unlimited
	g := newSvc(t, 0, false)
	if _, err := g.s.Enable(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(g.script, "--unlimited") || strings.Contains(g.script, "'--claim'") {
		t.Fatalf("定时档不该带不限时长那两个参数：%s", g.script)
	}
}

// 不限时长时界面的对账口径：值是 1 就是保护中，且没有到期时间可印。
func TestStatusReportsUnlimited(t *testing.T) {
	f := newSvc(t, 1, false)
	cfg, err := config.Load(f.cfgP)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Lid = config.Switch{Enabled: true}
	if err := config.Save(f.cfgP, cfg); err != nil {
		t.Fatal(err)
	}
	st, v := f.s.Status(context.Background())
	if st != StateProtecting {
		t.Fatalf("%s", st)
	}
	if !v.Unlimited {
		t.Fatalf("没标出不限时长：%+v", v)
	}
	if !v.Until.IsZero() {
		t.Fatalf("不限时长没有到期：%+v", v)
	}
}

// claimPathIn 从 elevate 拼出来的脚本里读 --claim 后面那一串。
// 测试不自己再拼一遍路径：那等于拿自己造的期望去比对，实现改了参数名也照样绿。
func claimPathIn(script string) string {
	q := func(s string) string { return "'" + s + "'" }
	for i, a := range strings.Fields(script) {
		if a == q("--claim") && i+1 < len(strings.Fields(script)) {
			return strings.Trim(strings.Fields(script)[i+1], "'")
		}
	}
	return ""
}

// root 半边收手的那句理由要能穿过对账到界面。原来它只在 Resets>0 时才并进来看，
// 而不限时长这一档最该说的一句话（"上次是管家退了、没人认领才归零的"）恰好
// 一路都没被系统重置过 —— 那道门槛把它正好挡掉了。
func TestStatusSurfacesEndedReasonWithoutResets(t *testing.T) {
	f := newSvc(t, 0, false)
	if err := os.MkdirAll(filepath.Dir(f.s.statusFP()), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(Status{Phase: PhaseDone, Reason: ReasonNoKeeper, Flag: 0, PID: 4321})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.s.statusFP(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	_, v := f.s.Status(context.Background())
	if v.Reason != ReasonNoKeeper {
		t.Fatalf("Resets=0 的收手理由没被并进来：%+v", v)
	}
}
