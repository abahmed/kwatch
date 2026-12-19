//go:build unix

package scenarios

import (
	"syscall"
	"time"
)

// processCPU is the CPU time this process has used, user and system,
// from every goroutine. Unlike wall time it does not grow when other
// processes compete for the machine, so budgets on it hold on a busy CI
// runner.
func processCPU() time.Duration {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}
