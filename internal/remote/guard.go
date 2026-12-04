// Package remote 是「远程助手」的 Go 核心（M3 远程 K，产品设计文档 §5）。
//
// 口径（继承 desktop/src/main/main.js 里 node:http 那一版，全部保留、一样不放宽）：
//   - 局域网优先、零账号：只监听本机私有网段地址，不穿透、不上云、不中转；
//   - 手机必须拿到这台电脑上显示的 6 位配对码才能进，连错 5 次自动停服；
//   - 手机能做的只有：看实时状态 + 白名单四个安全动作（一键加速/合盖不断网/常亮/撤销）；
//   - 每一次远程动作（包括被拒的越权尝试）都落 actions 台账（internal/action）。
//
// 永不做清单不是注释，是守卫代码（guard.go）：远程关机/重启/改系统项/跨网免配对
// 在服务端直接拒绝，并有测试钉住 —— 界面就算画出控件也过不了这一闸。
package remote

import "errors"

// MaxFails 是配对码连错几次自动停服。写死成常量：它是安全边界，不是可调参数。
const MaxFails = 5

// ErrForbidden：不在白名单里的动作，手机端一律不给。
var ErrForbidden = errors.New("手机端不给这个动作")

// ErrNeverDo：永不做清单被点名命中。与"不在白名单"分开报，
// 是为了让审计与测试能分清"漏了"与"明令禁止"——后者出现一次都是事故。
var ErrNeverDo = errors.New("永不做清单：远程关机/重启/改系统项在服务端直接拒绝")

// ErrRelayForbidden：跨网中继/公网暴露。v1 只留设计位置，不落地，
// 谁想在配置里打开"免配对直连/云中转"都在这里被拒。
var ErrRelayForbidden = errors.New("跨网中继与免配对直连不做：远程助手只在局域网内，配对码是唯一入口")

// ErrNotLAN：通配绑定（0.0.0.0/::）被拒。远程服务永远只绑一个实测到的本机地址，
// 不许"一把绑全部"；安全边界是配对码，具体绑哪个地址由 serve 挑（私网优先）。
var ErrNotLAN = errors.New("只能绑定一个具体的本机地址，拒绝通配绑定（0.0.0.0/::）")

// neverDo 是永不做清单的显式点名表（产品设计文档 §5 + 能力矩阵红线）。
// 白名单缺省拒绝已经兜底，但这里逐个点名是有意为之：测试按这张表逐项钉住，
// 将来有人改白名单时，这张表会在测试里当场拦住"顺手把 shutdown 放进来"。
var neverDo = map[string]string{
	"shutdown":     "远程关机（能力矩阵红线）",
	"reboot":       "远程重启（能力矩阵红线）",
	"restart":      "远程重启（能力矩阵红线）",
	"poweroff":     "远程关机（能力矩阵红线）",
	"halt":         "远程关机（能力矩阵红线）",
	"sleep":        "远程睡眠：人在外面按不了唤醒，代价说不清",
	"system":       "远程改系统项（永不做清单）",
	"system-set":   "远程改系统项（永不做清单）",
	"boot":         "远程改启动项/常驻（永不做清单）",
	"boot-disable": "远程改启动项/常驻（永不做清单）",
	"boot-enable":  "远程改启动项/常驻（永不做清单）",
	"pmset":        "远程改电源管理底层（永不做清单）",
	"file":         "远程文件操作不在能力阶梯第一级（后置）",
	"terminal":     "远程终端是高危档，默认关闭，v1 不落地",
	"shell":        "远程终端是高危档，默认关闭，v1 不落地",
	"exec":         "远程执行任意命令：永不做",
	"camera":       "摄像头后置（能力阶梯）",
	"relay":        "跨网中继不做（v1 只留设计位置）",
	"wan":          "跨网暴露不做（局域网优先）",
	"cloud":        "云端中转数据不做",
}

// allowed 是白名单（能力矩阵口径：状态查看之外的四个安全动作，一个不加）。
// "boost" 复用 procs 残留回收，"lid-on"/"keep-on"/"all-off" 复用 lid/keepawake
// 现有核心能力 —— 远程模块不新造动作，只把本地已有的那几件搬到局域网页面上。
var allowed = map[string]bool{
	"boost":   true,
	"lid-on":  true,
	"keep-on": true,
	"all-off": true,
}

// Allowed 报告动作名是否在白名单里。
func Allowed(name string) bool { return allowed[name] }

// AllowedNames 返回白名单动作名（稳定排序交给调用方；这里数量固定为 4）。
func AllowedNames() []string {
	return []string{"boost", "lid-on", "keep-on", "all-off"}
}

// Guard 是动作入口的唯一闸门：先对永不做清单点名，再对白名单放行。
// 其它任何名字都拒绝。服务端拒绝意味着：就算手机网页上画出了越权控件，
// 请求到不了执行层，也落不了一条"已执行"的台账。
func Guard(name string) error {
	if why, hit := neverDo[name]; hit {
		return &NeverDoError{Action: name, Why: why}
	}
	if !allowed[name] {
		return ErrForbidden
	}
	return nil
}

// NeverDoError 让拒绝的原因能带上"为什么"：审计台账里要写清楚撞了哪条红线。
type NeverDoError struct {
	Action string
	Why    string
}

func (e *NeverDoError) Error() string { return e.Why }

// NeverDoNames 返回永不做清单的点名（测试用它逐项钉住）。
func NeverDoNames() []string {
	out := make([]string, 0, len(neverDo))
	for k := range neverDo {
		out = append(out, k)
	}
	return out
}

// WhyNeverDo 报告某动作是否在永不做清单上及原因（写审计用）。
func WhyNeverDo(name string) (string, bool) {
	why, ok := neverDo[name]
	return why, ok
}
