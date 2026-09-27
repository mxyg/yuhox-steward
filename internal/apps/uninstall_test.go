package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/execx"
)

// mkSrcApp 造一个待卸载的假 bundle——只在 t.TempDir() 里，绝不碰真机。
func mkSrcApp(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Join(p, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "Contents", "Info.plist"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func openLedger(t *testing.T) *action.Store {
	t.Helper()
	led, err := action.Open(filepath.Join(t.TempDir(), "actions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { led.Close() })
	return led
}

func TestUninstall_RefusesProtectedPaths(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{}}
	trash := t.TempDir()
	paths := []string{
		"/System/Applications/Calculator.app",
		"/Library/LaunchDaemons/com.example.agent.plist",
		"/private/var/folders/zz/com.example.foo",
	}
	results, line := Uninstall(context.Background(), fake, nil, "/Users/tester", trash, paths)
	if len(results) != 3 {
		t.Fatalf("每项都要有结果：%+v", results)
	}
	for i, res := range results {
		if res.Verified || !strings.Contains(res.Error, "拒绝") {
			t.Errorf("第 %d 项该被拒绝并写明原因：%+v", i, res)
		}
	}
	// 最关键的一条：被拒的路径连 du 都不许跑——Runner 一次都没被调用。
	if len(fake.Calls) != 0 {
		t.Errorf("拒绝必须在任何命令发出之前，Calls=%v", fake.Calls)
	}
	if !strings.Contains(line, "0 项已移到废纸篓") || !strings.Contains(line, "3 项没动") {
		t.Errorf("Line 要数得清：%q", line)
	}
	if !strings.Contains(line, "机器未被改动") {
		t.Errorf("一项没动时要明说机器未被改动：%q", line)
	}
}

func TestUninstall_MovesVerifiesAndRecordsRollback(t *testing.T) {
	src := mkSrcApp(t, t.TempDir(), "Foo.app")
	trash := filepath.Join(t.TempDir(), "Trash")
	led := openLedger(t)
	fake := &execx.Fake{Results: map[string]execx.Result{
		"/usr/bin/du -sk " + src: {Stdout: fmt.Sprintf("4096\t%s\n", src)},
	}}
	results, line := Uninstall(context.Background(), fake, led, "", trash, []string{src})
	res := results[0]
	dst := filepath.Join(trash, "Foo.app")
	if res.Error != "" || !res.Verified || res.MovedTo != dst || res.Bytes != 4096*1024 {
		t.Fatalf("没走通：%+v", res)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Error("回读：源路径必须真的没了")
	}
	if _, err := os.Stat(dst); err != nil {
		t.Error("回读：废纸篓里必须真的有")
	}
	if !strings.Contains(line, "1 项已移到废纸篓") || !strings.Contains(line, "4.0 MB") {
		t.Errorf("Line=%q", line)
	}
	// 台账：一条、闭合、回滚命令写的是移回的确切路径。
	recs, err := led.Recent(0)
	if err != nil || len(recs) != 1 {
		t.Fatalf("台账条数不对：%d %v", len(recs), err)
	}
	r := recs[0]
	if r.State != action.Verified {
		t.Errorf("回读成功后状态要闭合为 verified，got %s", r.State)
	}
	if !strings.Contains(r.Rollback, dst) || !strings.Contains(r.Rollback, src) {
		t.Errorf("Rollback 必须是「把 %s 移回 %s」的确切命令：%q", dst, src, r.Rollback)
	}
	if !strings.Contains(r.Before, "4096 KB") {
		t.Errorf("Before 要留动手前的实测：%q", r.Before)
	}
	if r.Capability != "uninstall" || r.ID == "" {
		t.Errorf("台账骨架字段：%+v", r)
	}
}

func TestUninstall_CollisionGetsSuffixAndRealName(t *testing.T) {
	src := mkSrcApp(t, t.TempDir(), "Foo.app")
	trash := t.TempDir()
	// 废纸篓里已经有一个同名的（可能是上周卸载的另一份）。
	if err := os.MkdirAll(filepath.Join(trash, "Foo.app"), 0o755); err != nil {
		t.Fatal(err)
	}
	results, _ := Uninstall(context.Background(), &execx.Fake{Results: map[string]execx.Result{}}, nil, "", trash, []string{src})
	res := results[0]
	if !res.Verified {
		t.Fatalf("撞名不是失败的理由：%+v", res)
	}
	if res.MovedTo != filepath.Join(trash, "Foo-1.app") {
		t.Errorf("MovedTo 要记实际落的名字：%q", res.MovedTo)
	}
	if _, err := os.Stat(filepath.Join(trash, "Foo-1.app")); err != nil {
		t.Error("Foo-1.app 必须真的在那")
	}
	if _, err := os.Stat(filepath.Join(trash, "Foo.app")); err != nil {
		t.Error("原先那份不许被覆盖")
	}
}

func TestUninstall_BatchContinuesAfterFailure(t *testing.T) {
	a := mkSrcApp(t, t.TempDir(), "A.app")
	b := mkSrcApp(t, t.TempDir(), "B.app")
	trash := t.TempDir()
	led := openLedger(t)
	fake := &execx.Fake{Results: map[string]execx.Result{}}
	paths := []string{a, "/tmp/Qoder-不存在/Nope.app", "/System/Applications/Calc.app", b}
	results, line := Uninstall(context.Background(), fake, led, "", trash, paths)
	if len(results) != 4 {
		t.Fatalf("每项都要有交代：%+v", results)
	}
	if !results[0].Verified || !results[3].Verified {
		t.Error("第 1、4 项必须在第 2、3 项失败后照样完成")
	}
	if !strings.Contains(results[1].Error, "读不到") {
		t.Errorf("不存在要写明： %+v", results[1])
	}
	if !strings.Contains(line, "共 4 项：2 项已移到废纸篓") || !strings.Contains(line, "2 项没动") {
		t.Errorf("Line 不许笼统说成功，要分项数清楚：%q", line)
	}
	// 失败的两项没资格留在未闭合台账里（Abandoned 是闭合态），移走的两条是 verified。
	states := map[action.State]int{}
	for _, r := range led.Latest() {
		states[r.State]++
		// 未动过的项压根不该有记录：Nope.app 在 Stat 阶段就死了，不该落账。
		if strings.Contains(r.Intent, "Nope.app") {
			t.Error("没动手的项不该写台账")
		}
	}
	if states[action.Verified] != 2 {
		t.Errorf("该有 2 条 verified：%+v", states)
	}
}

func TestUninstall_EmptySelection(t *testing.T) {
	_, line := Uninstall(context.Background(), &execx.Fake{}, nil, "", t.TempDir(), nil)
	if !strings.Contains(line, "没有选中任何一项") {
		t.Errorf("Line=%q", line)
	}
}

func TestUninstall_DotDotRejected(t *testing.T) {
	fake := &execx.Fake{Results: map[string]execx.Result{}}
	results, _ := Uninstall(context.Background(), fake, nil, "", t.TempDir(), []string{"/Applications/../../etc/passwd"})
	if !strings.Contains(results[0].Error, "..") || len(fake.Calls) != 0 {
		t.Errorf("带 .. 的路径要在任何动作之前拒掉：%+v calls=%v", results[0], fake.Calls)
	}
}

func TestResultJSONShape(t *testing.T) {
	// CLI --json 直接印给顾客：字段名冻结在这。
	b, _ := json.Marshal(App{Note: "x"})
	for _, k := range []string{`"name"`, `"bundleId"`, `"path"`, `"version"`, `"bytes"`, `"measured"`, `"system"`, `"signed"`, `"arch"`, `"modified"`, `"removable"`, `"note"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("App JSON 缺字段 %s：%s", k, b)
		}
	}
	b2, _ := json.Marshal(Residue{Key: "k", Why: "w"})
	for _, k := range []string{`"key"`, `"path"`, `"exists"`, `"bytes"`, `"measured"`, `"why"`, `"reclaim"`} {
		if !strings.Contains(string(b2), k) {
			t.Errorf("Residue JSON 缺字段 %s：%s", k, b2)
		}
	}
}
