package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/yuhox/steward/internal/execx"
	"github.com/yuhox/steward/internal/healthcheck"
)

// 三态翻译表：这一格错了，就等于把"没判成"印成"没事"。
// 认不出的状态必须落到「读不到」那一边 —— 宁可少说一句好话，不多说一句假话。
func TestStatusWord_认不出的状态不许当好话(t *testing.T) {
	cases := []struct{ status, want string }{
		{healthcheck.StatusOK, "没事"},
		{healthcheck.StatusWarn, "要紧"},
		{healthcheck.StatusUnread, "读不到"},
		{"", "读不到"},
		{"healthy", "读不到"},
	}
	for _, c := range cases {
		if got := statusWord(c.status); got != c.want {
			t.Errorf("statusWord(%q)=%q，期望 %q", c.status, got, c.want)
		}
	}
}

// 真跑一趟（命令全给空回话）之后把报告塞进 JSON 出口：钉的是**生产者**的形状。
// 界面上 items 是 null 还是 []，对 Swift 那侧是两回事 —— 解码拿到 null 时
// 它照样画得出一张空页，看上去像"这台机器一条都没查出来"，而真相是命令挂了。
func TestCheck_JSON出口里数组不许是null(t *testing.T) {
	r := &execx.Fake{Results: map[string]execx.Result{}}
	rep := healthcheck.Audit(context.Background(), r, healthcheck.Deps{
		Home: "/nonexistent-for-test", UID: os.Getuid(),
	})
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"items", "errors"} {
		if doc[k] == nil {
			t.Errorf("%s 是 null：一趟读不到的体检也要能给出空数组", k)
		}
	}
	if n, _ := doc["total"].(float64); int(n) != len(rep.Items) {
		t.Errorf("total=%v 与 items 的 %d 条对不上：界面数出来不一样就该怀疑这份 JSON 塌了",
			doc["total"], len(rep.Items))
	}
}
