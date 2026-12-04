package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/yuhox/steward/internal/action"
	"github.com/yuhox/steward/internal/move"
)

// moveActionID 与废纸篓回收那边的 id 同构：前缀 + 时间戳 + 随机尾，
// 只要不撞就行，不许因为拿不到随机数就不记账。
func moveActionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "cmove-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	return "cmove-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

// 「C 盘搬家」的出口（Windows 能力；界面侧这一页只在 win32 出现）。
//
// status 是只读盘点：用户文件夹、聊天数据、AppData 下的大头，量体积带预算，
// 没量完的如实写。run 是动手：先过守卫（家目录之内、不是根、不是链接、
// 写得动、目标不在源里头），再走「复制→验数→留备份→建链接→删备份」，
// 台账先落 intent、收尾闭合 —— 与废纸篓回收同一套规矩。

func (c *core) moveCmd(ctx context.Context, argv []string) error {
	switch subArg(argv) {
	case "run":
		return c.moveRun(ctx, argv)
	case "", "status", "list", "scan":
		budget := 60 * time.Second
		if vals := flagVals(argv, "--budget"); len(vals) > 0 {
			if n, err := strconv.Atoi(vals[0]); err == nil && n > 0 {
				budget = time.Duration(n) * time.Second
			}
		}
		rep, err := move.Scan(ctx, c.home, budget)
		if err != nil {
			return err
		}
		if hasFlag(argv, "--json") {
			return outJSON(rep)
		}
		fmt.Println(rep.Line)
		for _, d := range rep.Drives {
			sys := ""
			if d.System {
				sys = "（系统盘）"
			}
			fmt.Printf("  盘 %-3s 剩 %6.1f GB / 共 %6.1f GB%s\n", d.Letter+":", d.FreeGB, d.TotalGB, sys)
		}
		fmt.Println()
		for _, it := range rep.Candidates {
			fmt.Printf("  %-10s %-46s %10s  %s\n", it.Kind, scrub(it.Path), sizeCell(it), it.Movable)
			if it.Note != "" {
				fmt.Printf("       %s\n", it.Note)
			}
		}
		fmt.Println(rep.Scope)
		for _, e := range rep.Errors {
			fmt.Println("少了一处：" + e)
		}
		fmt.Printf("这一趟用了 %d ms\n", rep.TookMs)
		return nil
	default:
		return fmt.Errorf("move 不认这个子命令：%s（可用：status / run --path --to）", subArg(argv))
	}
}

func sizeCell(it move.Candidate) string {
	if it.Link {
		return "链接"
	}
	if !it.Measured {
		return "没量完"
	}
	return move.HumanBytes(it.Bytes)
}

// scrub 与包内 scrubHome 同一事：报告不抄用户名。
// （move 包没导出那一个；出口这里再折一次，保持两边口径一致。）
func scrub(s string) string { return move.ScrubHome(s) }

func (c *core) moveRun(ctx context.Context, argv []string) error {
	paths := flagVals(argv, "--path")
	tos := flagVals(argv, "--to")
	if len(paths) != 1 || len(tos) != 1 {
		return errors.New("一次搬一家：--path 一个、--to 一个；不给就一条都不动")
	}
	src, target := paths[0], tos[0]

	// 守卫先过：没过的一律没动手。
	if err := move.Plan(src, target, c.home); err != nil {
		return fmt.Errorf("没动手：%v", err)
	}

	// Before 动手前先量一次：台账要能说清「改前什么样」。
	pre, err := move.Scan(ctx, c.home, 120*time.Second)
	if err != nil {
		return fmt.Errorf("动手前的盘点没跑成，没动手：%v", err)
	}
	var bytes uint64
	for _, it := range pre.Candidates {
		if it.Path == src && it.Measured {
			bytes = it.Bytes
		}
	}

	id := moveActionID()
	rec := action.Record{
		ID:         id,
		Capability: "存储与清理 / C 盘搬家",
		Intent:     fmt.Sprintf("把 %s 搬到 %s（先复制验数，原位建链接，确认后才删备份）", move.ScrubHome(src), move.ScrubHome(target)),
		Before:     fmt.Sprintf("动手前实测 %s", move.HumanBytes(bytes)),
		Cmd:        fmt.Sprintf("robocopy /E + mklink /J：src=%s target=%s", move.ScrubHome(src), move.ScrubHome(target)),
		Verify:     "回读：链接位在、穿过链接 Stat 读得通、两边文件数与字节数一致",
		Rollback:   "拆链接 + 把 *.steward-bak 改回原名 + 清目标盘半成品",
		State:      action.Intent,
	}
	if err := c.store.Append(rec); err != nil {
		return fmt.Errorf("台账没写进去，因此一律没动手：%v", err)
	}

	rep, _ := move.RunMove(ctx, src, target)
	if rep == nil {
		return errors.New("搬家没跑成，没拿到交代（这一句本身就是异常，台账已按放弃闭合）")
	}
	rec.State = action.Abandoned
	rec.Verify = "动手失败：" + rep.Error
	if rep.Ok {
		rec.State = action.Verified
		rec.Verify = "回读通过：" + fmt.Sprintf("%d 步全过，备份已清", len(rep.Steps))
	} else if rep.RolledBack {
		rec.State = action.RolledBack
		rec.Verify = "出问题已自动还原：" + rep.Error
	}
	if err := c.store.Append(rec); err != nil {
		return fmt.Errorf("台账收尾没写进去（搬动本身已完成）：记录=%s 结果=%s", rec.Verify, rep.Error)
	}
	if hasFlag(argv, "--json") {
		return outJSON(rep)
	}
	for _, s := range rep.Steps {
		fmt.Println("  ✓ " + s)
	}
	if rep.Ok {
		fmt.Printf("搬成了：%s → %s（%s，用时 %d ms）\n",
			move.ScrubHome(rep.Path), move.ScrubHome(rep.Target), move.HumanBytes(rep.Bytes), rep.TookMs)
		if rep.Error != "" {
			fmt.Println("但有交代：" + rep.Error)
		}
	} else {
		fmt.Println("没搬成：" + rep.Error)
	}
	return nil
}
