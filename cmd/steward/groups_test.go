package main

import "testing"

// subArg 判错一次就能把一次只读扫描变成一次动手，或反过来：
// `net --json --budget 15` 里的 15 上一版被当成子命令名（本轮实测踩过），
// 于是界面拿到的是"不认这个子命令：15"，而这不是它要的那句话。
// 另一头，`--json status` 里的 status 不能被当成 --json 的值吃掉——
// 所以只吃白名单里那些"带值的选项"的下一个参数。
func TestSubArg_带值选项的值不算子命令(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		want string
	}{
		{"子命令在最前", []string{"status", "--json"}, "status"},
		{"--json 在前", []string{"--json", "status"}, "status"},
		{"budget 的值不是子命令", []string{"--json", "--budget", "15"}, ""},
		{"给值时不换行也算", []string{"net", "--budget", "20"}, "net"},
		{"布尔选项不吃后面的子命令", []string{"--json", "--dupes", "trash"}, "trash"},
		{"key 吃一个，下一个才是子命令", []string{"--key", "/tmp/a", "trash"}, "trash"},
		{"pid 的值不是子命令", []string{"--pid", "4243", "kill"}, "kill"},
		{"纯布尔", []string{"--json"}, ""},
		{"空", []string{}, ""},
		{"不认的选项按布尔处理（宁可大声报错）", []string{"--unknown", "list"}, "list"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := subArg(c.argv); got != c.want {
				t.Fatalf("subArg(%q)=%q，期望 %q", c.argv, got, c.want)
			}
		})
	}
}
