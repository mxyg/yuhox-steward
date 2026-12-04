package remote

import (
	"net"
	"strings"
)

// CheckBind 是「局域网优先」的守卫：拒绝通配绑定（0.0.0.0/::），
// 只许绑一个具体的单播地址。
//
// 为什么不学 node:http 那一版绑 0.0.0.0：通配意味着"机器上所有地址都能进来"，
// 双网卡/热点共享的机器上等于把配对面板挂到所有网络上。
// serve 永远显式绑定一个实测到的本机地址（私网优先，回环兜底）。
// 具体地址不区分公私：家里/店里的网段可能是运营商发的"公网形"地址（如 172.41.x、100.64.x），
// 那张网卡就是这台机器的局域网；安全边界始终是配对码，免配对直连/云中转
// 在 neverDo 与 ErrRelayForbidden 里钉死 —— 这里只负责"不许一把绑全部"。
func CheckBind(host string) error {
	h := strings.TrimSpace(host)
	if h == "" {
		return ErrNotLAN
	}
	if h == "0.0.0.0" || h == "::" || h == "[::]" || h == "*" || h == "0:0:0:0:0:0:0:0" {
		return ErrNotLAN
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	// 通配/未指定/组播/广播一律不绑；具体单播（含回环）才许。
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
		return ErrNotLAN
	}
	return nil
}

// IsPrivateOrLoopback：私有网段（RFC1918/RFC4193）+ 链路本地 + 回环。
// 链路本地（169.254.x）收进来是因为无路由器的直连场景也算局域网。
// 挑绑址用它做优先级，不做否决（否决看 CheckBind）。
func IsPrivateOrLoopback(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

// PickLANAddr 从本机网卡里挑一个能绑的 IPv4：私网优先，其余非回环单播次之，
// 都没有就退 127.0.0.1 并由调用方如实显示（手机连不上这一趟，不假装在局域网服务）。
// 实测来源是 net.Interfaces，不猜、不缓存 —— 网段变了下次启动重挑。
func PickLANAddr() (string, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1", err
	}
	var fallback string
	for _, iff := range ifs {
		if iff.Flags&net.FlagUp == 0 || iff.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iff.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			if ip4.IsPrivate() {
				return ip4.String(), nil
			}
			if fallback == "" {
				fallback = ip4.String()
			}
		}
	}
	if fallback != "" {
		return fallback, nil
	}
	return "127.0.0.1", nil
}

// LANAddrs 列出所有非回环 IPv4：给界面/CLI 显示"手机用哪个地址连"。
func LANAddrs() []string {
	var out []string
	ifs, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iff := range ifs {
		if iff.Flags&net.FlagUp == 0 || iff.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iff.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 != nil {
				out = append(out, ip4.String())
			}
		}
	}
	return out
}
