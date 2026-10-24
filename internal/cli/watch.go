package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/yuhox/steward/internal/stats"
)

// sampleer 是 Watch 需要的最小接口：一个能反复出点的采集器。基线在实现里面，
// 所以这里必须反复用**同一个实例**——每次新建就等于永远只有第一个点。
type sampleer interface {
	Sample(context.Context) (stats.Stats, error)
}

// parentGone 只认一件事：起我的那个人换了。
// 一起手 ppid 就是 1（nohup / setsid 那一类故意 detached）不算孤儿：那种用法本来就没有读者在等，
// 而 1 号进程不会死，ppid 从 1 挪不到别处，所以「换了」这一判天然放过它 ——
// 别在这儿加 "currentPPID == 1 就算孤儿" 那种看起来更严的写法，那会把故意 detached 的常驻流当场掐掉。
func parentGone(startPPID, currentPPID int) bool {
	return currentPPID != startPPID
}

// Watch 把实采按行推给唯一的消费者（界面壳）。
// 为什么走 stdio 而不是端口：规格写死了"不监听端口"。界面 exec 我们、读 stdout，
// 界面一退出这条子进程跟着收 —— 不留一个没人看的常驻采集器。
func Watch(ctx context.Context, col sampleer, every time.Duration, w io.Writer) error {
	if every <= 0 {
		return fmt.Errorf("--every 得是正数，给了 %v", every)
	}
	startPPID := os.Getppid()
	enc := json.NewEncoder(w) // Encoder 每调一次写一行，正好是 JSONL
	if err := enc.Encode(map[string]any{"kind": "hello", "everyMs": every.Milliseconds()}); err != nil {
		return err
	}
	tk := time.NewTicker(every)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
			// 读者走了有两路：正常关（ctx 取消，或管道断在写那一下），
			// 以及起我的那个人被当场干掉 —— stdout 是指向文件的，写得到处都是、谁也不报错，
			// 只能认 ppid 换了人。真机上抓到过一次没判到的：验收脚本被打断，
			// 它起的这条流又自己跑了 1 小时 8 分钟（ppid 已经是 1，临时目录早被删了）。
			if parentGone(startPPID, os.Getppid()) {
				return nil
			}
			s, err := col.Sample(ctx)
			if ctx.Err() != nil {
				// 外面已经在收摊了。取消之后那一次采出来的是整行"读不到"，
				// 没人会再看它一眼，吐出去只会让界面给一个正在关掉的窗口印一排红字。
				return nil
			}
			if errors.Is(err, stats.ErrNoWindow) {
				continue // 第一个点只是基线，往流里塞半份数据会被界面读成"占用 0"
			}
			if err != nil {
				if e := enc.Encode(map[string]any{"kind": "error", "msg": err.Error()}); e != nil {
					return e
				}
				continue
			}
			if e := enc.Encode(s); e != nil {
				return e
			}
		}
	}
}
