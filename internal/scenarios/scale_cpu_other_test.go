//go:build !unix

package scenarios

import "time"

// processCPU has no CPU clock here; wall time stands in, so budgets on a
// busy machine are looser than they look.
func processCPU() time.Duration { return time.Duration(time.Now().UnixNano()) }
