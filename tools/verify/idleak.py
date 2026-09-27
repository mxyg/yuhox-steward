#!/usr/bin/env python3
# 身份泄漏闸：拿这台机器**当前**的身份去扫仓库，扫着一个就报 BAD。
#
# 为什么不让脚本自己列"该防哪些串"：写死的名单会腐烂。上一批清洗防的是 MAC、
# UUID、序列号、IP、用户名这五类，下一次抓夹具又会带进来新的（磁盘卷 UUID、
# 蓝牙设备地址……）。所以反过来问系统：序列号、平台 UUID、每个网卡的 MAC、
# 每个接口的 IPv4、当前用户名 —— 系统说什么就是什么。
#
# 读不到就要说读不到：某一路命令失败，这一路就当没查过并印 SKIP，
# 绝不算"干净"。全路 SKIP 时退出码非 0，验收脚本不许把它当通过。
#
# 输出遵守 S1-c 验收脚本的协议：每行 OK / BAD / SKIP 前缀；
# 并且**不打印真值**——这份日志本身是要进 CI 的，只报类别与文件。
import os
import re
import subprocess
import sys

IOREG = "/usr/sbin/ioreg"
IFCONFIG = "/sbin/ifconfig"
RE_ETHER = re.compile(r"^\s*ether\s+([0-9a-fA-F:]{17})\s*$")
RE_INET = re.compile(r"^\s*inet\s+(\d{1,3}(?:\.\d{1,3}){3})\b")
RE_KEYVAL = re.compile(r'"(\w+)"\s*=\s*"([^"]+)"')
# 回环/链路本地/组播/全零不是身份：每台机器都长成这样，拿它去扫仓库只会自己咬自己。
# 少了这一层，判据会在 127.0.0.1 上报出一片 BAD，然后人就学会忽略这个脚本了。
NOT_IDENTITY = ("127.", "0.", "224.", "239.", "255.", "169.254.")


def is_identity(v):
    return not v.startswith(NOT_IDENTITY)


def run(label, path, args):
    """跑一条命令；失败或空输出原样报回来，由调用方决定 SKIP，不在这里猜。"""
    try:
        p = subprocess.run([path] + args, capture_output=True, text=True, timeout=20)
    except Exception as e:
        return None, "%s 起不来（%s）" % (label, e)
    if p.returncode != 0:
        return None, "%s 退 %d（%s）" % (label, p.returncode, p.stderr.strip()[:80])
    if not p.stdout.strip():
        return None, "%s 退 0 但一个字没印" % label
    return p.stdout, None


def collect():
    """返回 [(类别, 值), 错误列表]：类别是给人看的字段名，值是拿去匹配的串。"""
    out, errs = {}, []

    s, err = run("ioreg -rd1 -c IOPlatformExpertDevice", IOREG, ["-rd1", "-c", "IOPlatformExpertDevice"])
    if err:
        errs.append(err)
    else:
        for k, v in RE_KEYVAL.findall(s):
            if k in ("IOPlatformSerialNumber", "IOPlatformUUID") and len(v) >= 6:
                out.setdefault(k, set()).add(v)

    s, err = run("ifconfig -a", IFCONFIG, ["-a"])
    if err:
        errs.append(err)
    else:
        for ln in s.splitlines():
            m = RE_ETHER.match(ln) or RE_INET.match(ln)
            if m and len(m.group(1)) >= 7 and is_identity(m.group(1)):
                out.setdefault("iface-address", set()).add(m.group(1))

    user = os.path.basename(os.path.expanduser("~"))
    if user and user not in ("root",):
        out.setdefault("user", set()).add(user)
    return out, errs


def tracked_files():
    s, err = run("git ls-files", "git", ["ls-files", "-z"])
    if err:
        return None, err
    return [f for f in s.split("\0") if f], None


def main():
    root = subprocess.run(["git", "rev-parse", "--show-toplevel"],
                          capture_output=True, text=True).stdout.strip() or os.getcwd()
    ids, errs = collect()
    files, err = tracked_files()
    if err:
        print("BAD idleak 拿不到文件清单：%s（拿不到就等于没扫）" % err)
        return 1
    if not ids:
        print("BAD idleak 一条身份都没取到：%s（一条没取到就没资格说仓库干净）" % "; ".join(errs))
        return 1

    total = 0
    for kind, vals in sorted(ids.items()):
        n = 0
        for val in sorted(vals):
            for rel in files:
                p = os.path.join(root, rel)
                try:
                    with open(p, encoding="utf-8") as f:
                        text = f.read()
                except (UnicodeDecodeError, OSError):
                    continue  # 二进制与非文本不参与
                if val in text:
                    print("BAD idleak %s 的真值出现在了 %s（值按前两位掩掉：%s…）"
                          % (kind, rel, val[:2]))
                    n += 1
        print("OK idleak %s：取到 %d 个值，命中 %d 处" % (kind, len(vals), n))
        total += n
    for e in errs:
        print("SKIP idleak %s —— 这一路没查过，不算干净" % e)
    print("OK idleak 扫描面：%d 个受版本控制的文件" % len(files))
    return 1 if total else 0


if __name__ == "__main__":
    sys.exit(main())
