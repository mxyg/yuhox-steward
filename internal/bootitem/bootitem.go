// Package bootitem 回答「这台机器一开机/一登录就会自己动起来的东西有哪些」。
//
// 它是能力矩阵 B 组（开机启动项 / 后台常驻 / 计划任务）的只读审计 + 最小改动面：
// 只有用户自己域里的 plist 改得动，系统域（/Library/LaunchAgents、/Library/LaunchDaemons）
// 的写入需要管理员授权，而本产品拿不到授权（sudo 要输密码，界面上没有那个框）。
//
// 这个包最要紧的一条和 stats 一样：**没读到的东西不许说成"没有"**。
// 一个打不开的分类目录、一份 plutil 转不动的 plist、一条退 1 却写着"no crontab"的命令——
// 三者是三种事实，必须分别落成 Unread / 带 Note 的 Item / 空的 cron 列表，
// 而不是被压成同一个「0 条」。所以 Item.Loaded 是 *bool：nil 表示这一趟真判定不了。
package bootitem

// Item 是一条开机启动/常驻/计划任务的事实。界面按字段直读，不再自己判断。
type Item struct {
	Kind       string `json:"kind"` // "launchAgent" | "launchDaemon" | "loginItem" | "cron" | "calendar"
	Scope      string `json:"scope"`
	Label      string `json:"label"`   // plist 的 Label / 登录项名字 / cron 行的摘要
	Path       string `json:"path"`    // plist 路径；没有就是 ""
	Program    string `json:"program"` // ProgramArguments 拼起来，或 cron 那一行的命令体
	Owner      string `json:"owner"`   // 文件属主（uid=xx, user=yy），读不到留空
	RunAtLoad  bool   `json:"runAtLoad"`
	KeepAlive  bool   `json:"keepAlive"`
	Loaded     *bool  `json:"loaded"` // nil = 这一趟没法判定（系统域在用户 launchctl list 里根本没有这一行）
	Pid        int    `json:"pid,omitempty"`
	LastStatus string `json:"lastStatus,omitempty"` // 原样带出 launchctl 那一列："-"/"0"/"-9" 都是有意义的
	Writable   bool   `json:"writable"`             // 我们改得动吗：只有 scope=="user" 的 plist 才许 true
	Schedule   string `json:"schedule,omitempty"`   // cron 表达式或 StartCalendarInterval 的人读摘要
	Note       string `json:"note,omitempty"`       // 为什么这一条是半截信息
}

// RunState 是 launchctl list 某一行的运行时事实。
type RunState struct {
	Pid    int
	Status string
	HasPid bool
}

// Report 是一次审计的全部内容。Source 要被界面印出来——客户有权知道这些结论是从哪来的。
type Report struct {
	Items  []Item   `json:"items"`
	Unread []string `json:"unread"` // 每个读不到的来源一条："目录 X 读不到（permission）"
	Errors []string `json:"errors"`
	Source string   `json:"source"`
}

// Change 是一次开关动作的结论。State 只会从回读里来，不会从退出码里来。
type Change struct {
	Label  string `json:"label"`
	Path   string `json:"path"`
	State  string `json:"state"`
	Cmd    string `json:"cmd"`
	Verify string `json:"verify"`
	Error  string `json:"error,omitempty"`
}

// 回读不出结果时的那句话——它不是"失败"，是"我们不知道"，界面必须原样显示。
const stateUnconfirmed = "未确认（回读里看不见它）"

const sourceTag = "launchctl list + LaunchAgents/LaunchDaemons plist(plutil) + System Events 登录项 + crontab"
