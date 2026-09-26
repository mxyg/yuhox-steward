package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/yuhox/steward/internal/stats"
)

// sampleer 是 Watch 需要的最小接口：一个能反复出点的采集器。基线在实现里面，
// 所以这里必须反复用**同一个实例**——每次新建就等于永远只有第一个点。
type sampleer interface {
	Sample(context.Context) (stats.Stats, error)
}

// Watch 把实采按行推给唯一的消费者（界面壳）。
// 为什么走 stdio 而不是端口：规格写死了"不监听端口"。界面 exec 我们、读 stdout，
// 界面一退出这条子进程跟着收 —— 不留一个没人看的常驻采集器。
func Watch(ctx context.Context, col sampleer, every time.Duration, w io.Writer) error {
	if every <= 0 {
		return fmt.Errorf("--every 得是正数，给了 %v", every)
	}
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
