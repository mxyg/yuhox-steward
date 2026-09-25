package execx

import (
	"context"
	"strings"
	"testing"
)

// 这台机器踩过：pmset 非 root 报错仍退 0。Runner 不许把"退 0"当成"办成了"，
// 也不许把 stderr 非空当成"失败了"——判定权在调用方的回读。
func TestFakeRecordsCallKeyAndStaysNeutral(t *testing.T) {
	f := &Fake{Results: map[string]Result{
		"/usr/bin/pmset -a disablesleep 1": {Stderr: "must be run as root"},
	}}
	out, errStr, err := f.Run(context.Background(), "/usr/bin/pmset", "-a", "disablesleep", "1")
	if err != nil {
		t.Fatalf("退 0 就该 err==nil，成功与否由回读判：%v", err)
	}
	if out != "" || !strings.Contains(errStr, "root") {
		t.Fatalf("stdout=%q stderr=%q", out, errStr)
	}
	if len(f.Calls) != 1 || f.Calls[0] != "/usr/bin/pmset -a disablesleep 1" {
		t.Fatalf("Calls=%v", f.Calls)
	}
}
