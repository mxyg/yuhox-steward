package junk

// du 和 find 的绝对路径：macOS 与 Linux 都在这两个位置，写死是为了不给
// PATH 一个机会（提权起来的那一半进程 PATH 只有 /bin:/sbin:/usr/bin:/usr/sbin，
// 见 internal/sysinfo/power.go 的同一处理）。
//
// 非类 Unix 平台上这两条命令本来就不存在，跑到它们上面时错误会从 exec 里
// 原样冒出来，被 parseFind 之外的调用方当成「读不到」处理——见 catalog_other.go。
const (
	duBin   = "/usr/bin/du"
	findBin = "/usr/bin/find"
)
