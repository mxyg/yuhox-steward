package remote

import (
	"errors"
	"net"
	"testing"

	"github.com/yuhox/steward/internal/action"
)

// 永不做清单是守卫代码，不是注释：这一组测试把它逐项钉住。
// 有人在白名单里"顺手"放进去任何一个名字，这里当场红。
func TestNeverDoGuard(t *testing.T) {
	for _, name := range NeverDoNames() {
		err := Guard(name)
		if err == nil {
			t.Fatalf("永不做动作 %s 竟然被放行", name)
		}
		var nd *NeverDoError
		if !errors.As(err, &nd) {
			t.Fatalf("%s 应命中永不做清单（NeverDoError），得到 %v", name, err)
		}
		if nd.Why == "" {
			t.Fatalf("%s 的拒绝要带原因", name)
		}
	}
	// 关机/重启这几个名字显式再钉一遍，让测试失败信息一眼看懂撞了哪条红线。
	for _, name := range []string{"shutdown", "reboot", "restart", "poweroff"} {
		if _, ok := WhyNeverDo(name); !ok {
			t.Fatalf("%s 不在永不做点名表里", name)
		}
	}
}

// 白名单口径钉死：状态查看之外只许四个安全动作，一个不多。
func TestWhitelistIsExactlyFourActions(t *testing.T) {
	want := map[string]bool{"boost": true, "lid-on": true, "keep-on": true, "all-off": true}
	got := AllowedNames()
	if len(got) != 4 {
		t.Fatalf("白名单就是四个动作，得到 %v", got)
	}
	for _, n := range got {
		if !want[n] {
			t.Fatalf("白名单出现了不该有的动作 %q", n)
		}
		if Guard(n) != nil {
			t.Fatalf("白名单动作 %s 应放行", n)
		}
	}
	// 形近的变体也不许混进来（大小写/空格/前后缀都算越权）。
	for _, n := range []string{"Boost", "boost-all", " shutdown", "shutdown ", "lid_off", "alloff", ""} {
		if Guard(n) == nil {
			t.Fatalf("变体 %q 不许放行", n)
		}
	}
}

// 跨网免配对的第一道闸：通配绑定死在这一关。serve 永远只绑一个实测到的本机地址。
func TestCheckBindRejectsWildcardAndGarbage(t *testing.T) {
	bad := []string{
		"0.0.0.0", "::", "*", "", " ", "0:0:0:0:0:0:0:0",
		"224.0.0.1",       // 组播
		"255.255.255.255", // 广播
		"not-an-ip",       // 解析不出 IP 的一律不绑
	}
	for _, h := range bad {
		if err := CheckBind(h); !errors.Is(err, ErrNotLAN) {
			t.Fatalf("绑定 %q 应被拒（ErrNotLAN），得到 %v", h, err)
		}
	}
	// 具体单播地址（含公网形网段）都许绑：家里/店里的网卡可能就是运营商发的
	// "公网形"地址（如 172.41.x、100.64.x），那张卡就是它的局域网；
	// 安全边界是配对码，不是地址段。免配对直连另有哨兵钉死。
	good := []string{"127.0.0.1", "192.168.1.10", "10.0.0.2", "172.16.5.3",
		"169.254.10.2", "172.41.74.55", "100.64.0.8", "8.8.8.8"}
	for _, h := range good {
		if err := CheckBind(h); err != nil {
			t.Fatalf("具体单播 %q 应可绑，得到 %v", h, err)
		}
	}
}

// 中继开关没有"打开"的路径：设计位置留着，代码里先钉死拒绝。
func TestRelayForbiddenSentinel(t *testing.T) {
	if ErrRelayForbidden == nil {
		t.Fatal("跨网中继的守卫哨兵必须有")
	}
	// 文档口径与哨兵同源：改口径时测试会提醒同步契约文档。
	if !Allowed("boost") || Allowed("relay") || Allowed("cloud") || Allowed("wan") {
		t.Fatal("白名单口径：中继/云端/跨网都不许在白名单里")
	}
}

func TestPickLANAddrReturnsBindableAddr(t *testing.T) {
	addr, err := PickLANAddr()
	if err != nil && addr == "" {
		t.Fatalf("挑不出地址也要给出回环，得到 %q %v", addr, err)
	}
	ip := net.ParseIP(addr)
	if ip == nil {
		t.Fatalf("挑出的地址 %q 解析不出", addr)
	}
	// 挑出的一定是"能绑的具体地址"：过得了自己的守卫。
	if err := CheckBind(addr); err != nil {
		t.Fatalf("自己挑出的地址 %q 必须过得了自己的守卫：%v", addr, err)
	}
	// 非回环地址存在时优先给非回环（手机才连得上）。
	if addrs := LANAddrs(); len(addrs) > 0 && addr == "127.0.0.1" {
		t.Fatalf("本机有非回环地址 %v 却挑了回环", addrs)
	}
}

// 台账形状（与 store 的契约对上）：remote 记录能被 action.Store 正常读写。
func TestLedgerShapeRoundtrip(t *testing.T) {
	store, err := action.Open(t.TempDir() + "/actions.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s, err := New(Deps{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.auditIntent("boost")
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("intent 要回 id")
	}
	s.auditSettle(id, "boost", action.Applied)
	recs, err := store.Recent(0)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].ID != id || recs[0].State != action.Applied {
		t.Fatalf("台账回读不对：%+v", recs)
	}
}
