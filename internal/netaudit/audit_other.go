//go:build !darwin

package netaudit

import (
	"context"
	"errors"
	"time"

	"github.com/yuhox/steward/internal/execx"
)

// 非 darwin 的四路实采集都还没做（Linux 走 /proc/net/tcp+ss，Windows 走 GetExtendedTcpTable），
// 属跨平台批次。这里返回错误而不是空表/零值：
// 空表会被界面读成「没有进程在用网络」「没有代理」，那是这台机器上从没发生过的好话。
// 纯解析函数（ParseLsofConns/ParseLsofListen/ParseScutilDns/ParseNetworksetupProxy）不带 build tag，
// 因为它们只吃文本，跨平台都能跑、也照样有测试。

func Connections(ctx context.Context, r execx.Runner) (ConnTable, error) {
	return ConnTable{}, errors.New("这个平台的连接表采集还没做")
}

func Ports(ctx context.Context, r execx.Runner) (PortReport, error) {
	return PortReport{}, errors.New("这个平台的端口占用采集还没做")
}

func PerProcess(ctx context.Context, r execx.Runner, within time.Duration) ([]PerProc, string, error) {
	return nil, "", errors.New("这个平台的每进程流量采集还没做")
}

func Network(ctx context.Context, r execx.Runner, home string) (DNSReport, error) {
	return DNSReport{}, errors.New("这个平台的 DNS 与代理体检还没做")
}

func AggregateThroughput(ctx context.Context, r execx.Runner) (Aggregate, error) {
	return Aggregate{}, errors.New("这个平台的网卡累计收发还没做")
}
