//go:build darwin

package junk

// tmutil 是 macOS 独有；非 darwin 那份把路径留空，调用处据此返回错误而不是空列表
// （空列表在界面上等于「这台机器没有本地快照」，那是没读过的机器不许说的话）。
const tmutilBin = "/usr/bin/tmutil"
