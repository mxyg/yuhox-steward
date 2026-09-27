package redact

import (
	"strings"
	"testing"
)

// 脱敏是 B 组最容易出事的一环：这一栏本来就要把「它到底跑了什么命令」摊给人看，
// 而有些启动项的命令行里就写着能直接接管账号的密钥。
// 所以这里既测「遮住了」，也测「不该遮的没被遮」——
// 只测前者会得到一个把整列都变成〈凭证已隐去〉的废物界面。

func TestRedactSecrets(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		want     string
		changed  bool
		mustNot  []string
		mustKeep []string
	}{
		{
			// 本机真实存在过的那条形状：cloudflared 把隧道令牌直接写在 ProgramArguments 里。
			name:     "长开关 --token 后面的值",
			in:       "/usr/local/bin/cloudflared tunnel --no-autoupdate --token eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c.run",
			want:     "/usr/local/bin/cloudflared tunnel --no-autoupdate --token 〈凭证已隐去〉",
			changed:  true,
			mustNot:  []string{"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9", "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV"},
			mustKeep: []string{"cloudflared", "tunnel", "--no-autoupdate"},
		},
		{
			name:     "等号写法 --password=",
			in:       "/usr/bin/mysqldump --password=Sup3rS3cret mydb",
			want:     "/usr/bin/mysqldump --password=〈凭证已隐去〉 mydb",
			changed:  true,
			mustNot:  []string{"Sup3rS3cret"},
			mustKeep: []string{"mysqldump", "mydb"},
		},
		{
			name:     "URL 里嵌的用户名密码：用户名留下，密码换掉",
			in:       "/usr/bin/curl https://deploy:s3cr3t-pa55@repo.example.com/a.tar.gz -o /tmp/a",
			want:     "/usr/bin/curl https://deploy:〈凭证已隐去〉@repo.example.com/a.tar.gz -o /tmp/a",
			changed:  true,
			mustNot:  []string{"s3cr3t-pa55"},
			mustKeep: []string{"deploy", "repo.example.com"},
		},
		{
			name:     "URL 里只有一段令牌：整段换掉",
			in:       "/usr/bin/git clone https://ghp_16C7e42F292c6912E7710c838347Ae178B4a@github.com/x/y.git",
			changed:  true,
			mustNot:  []string{"ghp_16C7e42F292c6912E7710c838347Ae178B4a"},
			mustKeep: []string{"git", "clone"},
		},
		{
			name:     "端口号不许被误伤",
			in:       "/usr/local/bin/node server.js -p 8443 --port 9000",
			want:     "/usr/local/bin/node server.js -p 8443 --port 9000",
			changed:  false,
			mustKeep: []string{"8443", "9000", "server.js"},
		},
		{
			name:     "干净的命令行一个字都不许动",
			in:       "/usr/bin/open -a Calculator",
			want:     "/usr/bin/open -a Calculator",
			changed:  false,
			mustKeep: []string{"open", "Calculator"},
		},
		{
			name:     "开关在行尾、值没跟上：也要留一个记号",
			in:       "/usr/bin/tool --api-key",
			want:     "/usr/bin/tool --api-key 〈凭证已隐去〉",
			changed:  true,
			mustKeep: []string{"--api-key"},
		},
		{
			name:     "单字母开关后面跟 JWT：按值的形状遮",
			in:       "/usr/bin/tool -t eyJhbGciOiJIUzI1NiJ9.abcdefghijk",
			changed:  true,
			mustNot:  []string{"eyJhbGciOiJIUzI1NiJ9"},
			mustKeep: []string{"-t"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, changed := Secrets(c.in)
			if c.want != "" && got != c.want {
				t.Fatalf("得到\n%q\n想要\n%q", got, c.want)
			}
			if changed != c.changed {
				t.Fatalf("changed=%v，想要 %v（得到 %q）", changed, c.changed, got)
			}
			for _, bad := range c.mustNot {
				if strings.Contains(got, bad) {
					t.Fatalf("凭证 %q 还留在输出里：%q", bad, got)
				}
			}
			for _, good := range c.mustKeep {
				if !strings.Contains(got, good) {
					t.Fatalf("把 %q 一起弄丢了：%q", good, got)
				}
			}
		})
	}
}

// 幂等：已经遮过的一行再过一次，不许变成「〈凭证已隐去〉〈凭证已隐去〉」或者把上一条的记号当值再遮一遍。
func TestRedactSecrets_重复跑不变形(t *testing.T) {
	once, _ := Secrets("/usr/bin/tool --token eyJhbGciOiJIUzI1NiJ9.abcdefghijklmnop")
	twice, changed := Secrets(once)
	if twice != once {
		t.Fatalf("第二遍把它改了：\n第一遍 %q\n第二遍 %q", once, twice)
	}
	if changed {
		t.Fatalf("第二遍不该报告「又遮了一次」：%q", twice)
	}
}
