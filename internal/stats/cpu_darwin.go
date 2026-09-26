//go:build darwin

package stats

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <mach/mach.h>
#include <string.h>

// 一次调用把所有核心的 tick 加起来：user/system/idle/nice 四格。
// 用 host_processor_info 而不是外部命令：本机实测 `top -l1 -n0` 要 0.61 秒，
// 而 1 秒一次的悬浮球扛不住这个开销。
static int load_ticks(unsigned long long *out, int *cores) {
	processor_cpu_load_info_t info = NULL;
	mach_msg_type_number_t cnt = 0;
	natural_t ncpu = 0;
	host_t host = mach_host_self(); // 每次调用都会新建一个 send right，收尾必须放掉
	kern_return_t kr = host_processor_info(host, PROCESSOR_CPU_LOAD_INFO,
	                                       &ncpu, (processor_info_array_t *)&info, &cnt);
	if (kr != KERN_SUCCESS || info == NULL) {
		mach_port_deallocate(mach_task_self(), host);
		return (int)kr;
	}
	unsigned long long acc[CPU_STATE_MAX] = {0, 0, 0, 0};
	for (natural_t i = 0; i < ncpu; i++) {
		for (int s = 0; s < CPU_STATE_MAX; s++) acc[s] += info[i].cpu_ticks[s];
	}
	*cores = (int)ncpu;
	for (int s = 0; s < CPU_STATE_MAX; s++) out[s] = acc[s];
	vm_deallocate(mach_task_self(), (vm_address_t)info,
	              cnt * sizeof(processor_cpu_load_info_t));
	mach_port_deallocate(mach_task_self(), host);
	return 0;
}
*/
import "C"

import "fmt"

type Ticks [4]uint64

func ReadTicks() (Ticks, int, error) {
	var out [4]C.ulonglong
	var cores C.int
	if kr := C.load_ticks(&out[0], &cores); kr != 0 {
		return Ticks{}, 0, fmt.Errorf("host_processor_info 失败（kern_return=%d）", int(kr))
	}
	if cores <= 0 {
		return Ticks{}, 0, fmt.Errorf("认不到核心数（cores=%d）", int(cores))
	}
	return Ticks{uint64(out[0]), uint64(out[1]), uint64(out[2]), uint64(out[3])}, int(cores), nil
}
