//go:build !darwin

package junk

// 非 macOS 没有 Time Machine。空字符串不是「命令找不到」而是「这件事在这个平台上
// 还没有对应的读法」——TmSnapshots 据此返回错误，绝不返回空列表：
// 空列表在界面上会被印成「这台机器没有本地快照」，那是我们没问过系统的话。
const tmutilBin = ""
