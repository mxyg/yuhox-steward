#!/usr/bin/env python3
# 人读文案里不许出现工程内部词。
#
# 为什么单独判这一条：这些句子（line / note / why / errors / source 之外的人读字段）
# 是核心直接印到客户屏幕上的。上一批实测抓到三处漏出去的话：
# 「（见 errors）」、「口径来自 internal/stats：…」、以及 markdown 的 **加粗** 星号。
# 它们都不是读不到的谎，是**真话用错了对象** —— 客户看见的是源码包名与字段名。
#
# 判据读的是核心 --json 的**值**，不看键名：键名（errors、measured）是给程序看的，本来就该在 JSON 里。
# 判据按 S1-c 验收脚本的协议说话：每行一个 OK / BAD 前缀，s1c.sh 的 feed 数着它们算账。
import json
import re
import sys

# 每个模式配一句"为什么它是内部词"，报错时要说清楚，不要只说"命中了"。
BANNED = [
    (re.compile(r"internal/[a-z]"), "源码包名（客户机上根本没有这棵树）"),
    (re.compile(r"\.go\b"), "源文件名"),
    (re.compile(r"见\s*errors|见\s*note|见\s*line\b"), "JSON 字段名当话术"),
    (re.compile(r"\*\*|__[^_]+__"), "markdown 记号（界面按纯文本印，星号会原样出现在屏幕上）"),
    (re.compile(r"\bTODO\b|\bFIXME\b"), "没做完的记号"),
    (re.compile(r"exit status \d+"), "Go 的进程错误串（要说「命令返回 %d」这种人话）"),
]
# 这些键的值是机器口径或真实命令行，不参与判：
# args 是 ps 给的真实命令行（里面有别人的路径不是我们的错），key/source 是出处。
SKIP_KEYS = {"args", "key", "program", "path", "paths", "source", "sources", "remote", "local"}


# 说明拼接的形状缺陷：多条说明用「；」串起来时，第一条为空就会印成一句以分号开头的话，
# 界面原样摆出来像漏了半句（apps / bootitem / junk 三处都这么长出来过）。
# 这不算"内部词"，但同样是"给客户看的那句话说错了"，所以并到这一个判据里。
SHAPE = [
    (re.compile(r"^[；;]"), "以分号开头（拼接时第一条为空，界面像漏了半句）"),
    (re.compile(r"[；;]{2}"), "连着两个分号（中间那句是空的）"),
    (re.compile(r"（\s*[；;]"), "括号里以分号开头（同上）"),
]


def walk(node, path, hits):
    if isinstance(node, dict):
        for k, v in node.items():
            if k in SKIP_KEYS:
                continue
            walk(v, path + "." + k, hits)
    elif isinstance(node, list):
        for v in node:
            walk(v, path, hits)
    elif isinstance(node, str):
        for pat, why in BANNED + SHAPE:
            if pat.search(node):
                hits.append((path, why, node[:200]))


def main(paths):
    bad = 0
    for p in paths:
        try:
            with open(p, encoding="utf-8") as f:
                doc = json.load(f)
        except Exception as e:  # 读不到 JSON 本身就是这一节要拦的事
            print("BAD %s 解不出 JSON：%s（解不出就等于文案没查过）" % (p, e))
            bad += 1
            continue
        hits = []
        walk(doc, "", hits)
        if hits:
            bad += len(hits)
            for path, why, s in hits:
                print("BAD %s%s → %s：%s" % (p, path, why, s))
        else:
            print("OK %s 人读文案里没有工程内部词" % p)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
