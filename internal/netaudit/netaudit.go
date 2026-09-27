// Package netaudit 是能力矩阵 E 组「网络」在 macOS 上的只读体检：谁连到哪、哪个端口被谁占着、
// 哪个进程在用网络、DNS 与代理到底是怎么配上的。
//
// 三条立身规矩（沿 internal/stats、internal/procs 的口径）：
//
//  1. 只读。这个包不碰任何设置：不调 `networksetup -set*`、不写文件、不提权。
//     界面上那一句话是结论，不是操作。
//  2. 网卡 aggregate 收发**不在这里重新实现**：那是 internal/stats 已经在做的事（netstat -ib、
//     排除 lo0、隧道口退回物理口）。本包只管它管不到的那一层：每连接、每端口、每进程，加配置审计。
//     两边确实要一起显示时用 AggregateThroughput —— 它只是转手调 stats 的导出函数，
//     同一份 netstat 输出、同一个选口口径，界面上才会只有一种"网速"。
//  3. 读不到就说读不到。lsof 拒绝、nettop 交不出我们要的那两列、命令退出 0 却什么都没干
//     （这台机器上天天发生，见 audit_darwin.go 里 nettop -k 那条实测记录），一律返回 error 或在
//     Errors 里留话。空表 + 无说明会被界面读成「没有进程在用网络」「没有代理」，那是假话。
//
// 命令一律绝对路径：将来本体被 launchd 或提权脚本起来时，PATH 里只有 /bin:/sbin:/usr/bin:/usr/sbin。
package netaudit

// 命令路径本机实测（macOS 15.6 / arm64）：lsof、netstat、scutil、networksetup 在 /usr/sbin，
// nettop 在 /usr/bin，route 只在 /sbin（/usr/sbin/route 不存在，与 stats/parse.go 里那条记录一致）。
const (
	CmdLsof         = "/usr/sbin/lsof"
	CmdNetstat      = "/usr/sbin/netstat"
	CmdNettop       = "/usr/bin/nettop"
	CmdScutil       = "/usr/sbin/scutil"
	CmdNetworksetup = "/usr/sbin/networksetup"
	CmdRoute        = "/sbin/route"
)

// Conn 是一条连接实采（lsof `-nP -i` 的那一行）。
//
// Proto 把地址族并进协议里（tcp4/tcp6/udp4/udp46）：macOS 的族信息在 lsof 的 TYPE 列，
// 丢掉的话 [::1]:5432 与 127.0.0.1:5432 会变成两条看起来一样的行，端口是否真冲突就判不准。
//
// State 为空是"这一路确实没有状态"（UDP、或 lsof 没给括号），不是没读到；
// 真读不出来的整行进 Skipped 计数，不会以半条记录的形式混进表里。
type Conn struct {
	Proto   string `json:"proto"`
	User    string `json:"user"`
	Command string `json:"command"` // lsof 的 COMMAND 列被截到 9 字符（本机实测 identitys=identityservicesd、ControlCe=ControlCenter）
	Pid     int    `json:"pid"`
	Local   string `json:"local"`
	Remote  string `json:"remote"`
	State   string `json:"state"`
}

// ConnTable 是「谁连到哪」这一张表。Source 必填：同一张表可能来自 lsof，也可能来自
// netstat -an 的退路（后者压根没有 pid/用户两列），来源不同，能说的话就不同。
type ConnTable struct {
	Rows    []Conn   `json:"rows"`
	Skipped int      `json:"skipped"`
	Source  string   `json:"source"`
	Errors  []string `json:"errors"`
	Line    string   `json:"line"`
}

// Listen 是一个监听端口的归并结果。
//
// Conflict 只看"是不是有**两个不同进程**声称同一个端口"：同一进程同时绑 IPv4 与 IPv6
// （本机 rapportd 在 *:62567 上就是两条）是正常双栈，报成冲突会把客户吓一跳。
// Binds/Note 是给人看的：绑 `*` 意味着局域网里别的主机连得进来，绑 127.0.0.1 只在本机。
type Listen struct {
	Port     int      `json:"port"`
	Proto    string   `json:"proto"`
	Pids     []int    `json:"pids"`
	Commands []string `json:"commands"`
	Family   string   `json:"family"`
	Conflict bool     `json:"conflict"`
	Note     string   `json:"note"`
	Binds    []string `json:"binds"` // 这一端口上出现过的本地地址（*:7000、127.0.0.1:8440…）
}

// PortReport 是端口体检的全部结论。Conflicts == 上面 Conflict==true 的条数。
type PortReport struct {
	Listeners []Listen `json:"listeners"`
	Conflicts int      `json:"conflicts"`
	Errors    []string `json:"errors"`
	Line      string   `json:"line"`
}

// PerProc 是一个进程的流量。Iface 在 nettop 的 -P（按进程汇总）模式下**实测是空的**——
// 那是工具的口径不是我们的缺失，note 里必须说明。In/Out 是累计字节，不是每秒速率（同样写在 note 里）。
type PerProc struct {
	Name  string `json:"name"`
	Pid   int    `json:"pid"`
	Iface string `json:"iface"`
	In    uint64 `json:"in"`
	Out   uint64 `json:"out"`
}

// Proxy 是一条代理配置。Enabled==false 且 Server 非空是常见形状（本机实测：HTTP 代理配着
// 127.0.0.1:3213 但没开），照原样报出去——"配过但没启用"本身就是客户要的事实。
type Proxy struct {
	Kind    string `json:"kind"`    // 界面直接印：HTTP 网页代理 / HTTPS 网页代理 / PAC 自动代理 / SOCKS 代理
	Enabled bool   `json:"enabled"` // 只认 networksetup 自己写的 Enabled: Yes/No，不猜
	Server  string `json:"server"`
	Port    string `json:"port"`
	Pac     string `json:"pac"`
	Service string `json:"service"` // 查的是哪个网络服务（本机 "Wi-Fi"），不是网卡名
}

// DNSReport 是 DNS 与代理体检的结论。
//
// ManualDNS 是这个功能的重点，语义要说死：true = DNS 是**写死在网络服务上**的
// （networksetup -getdnsservers 报出了具体地址）；false = 那一格回的是
// "There aren't any DNS Servers set on …"，即走 DHCP/路由器下发。
// 这一路读失败时 false 是无效的，必须同时留在 Errors 里写明"没读到"，
// 否则 false 会被读成"没写死"这句没发生过的好话。
type DNSReport struct {
	Resolvers     int      `json:"resolvers"`
	Nameservers   []string `json:"nameservers"`
	SearchDomains []string `json:"searchDomains"`
	Interface     string   `json:"interface"`
	ManualDNS     bool     `json:"manualDns"`
	Proxies       []Proxy  `json:"proxies"`
	Gateway       string   `json:"gateway"`
	Sources       []string `json:"sources"`
	Errors        []string `json:"errors"`
	Line          string   `json:"line"`
}

// Aggregate 是网卡累计收发的旁注，字段全部来自 internal/stats。
type Aggregate struct {
	Ifaces []string `json:"ifaces"`
	In     uint64   `json:"in"`
	Out    uint64   `json:"out"`
	Line   string   `json:"line"`
}
