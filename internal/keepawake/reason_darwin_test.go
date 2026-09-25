package keepawake

import "testing"

// 断言名字在系统里必须看得见。本机实测：只要含一个非 ASCII 字符，
// `pmset -g assertions` 就把它整条印成 `named: ""` —— 断言还挂着，但变成匿名，
// 客户（和我们自己排障时）分不清是哪一家 App 的。所以这两串只许可见 ASCII。
func TestAssertionReasonsAreASCIIVisible(t *testing.T) {
	for _, s := range []string{reasonSystem, reasonDisplay} {
		if s == "" {
			t.Fatal("断言说明不许为空")
		}
		for i, r := range s {
			if r < 0x20 || r > 0x7e {
				t.Fatalf("第 %d 个字符 %q 不是可见 ASCII，苹果会整条印成空串：%q", i, r, s)
			}
		}
	}
	if reasonSystem == reasonDisplay {
		t.Fatal("两种模式在系统里必须是两种说法")
	}
}
