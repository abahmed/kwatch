package app

import (
	"bytes"
	"runtime"

	"k8s.io/klog/v2"
)

const (
	// stallDumpBytes bounds the dump of every goroutine that is
	// searched for the stalled one.
	stallDumpBytes = 1 << 20
	// stallStackBytes bounds what is logged of it.
	stallStackBytes = 6 << 10
)

// logStall logs where the pipeline loop is when it stops making steps.
// Its restart clears the evidence, and the log line about the restart
// says only that it stalled.
func logStall(component string) {
	dump := make([]byte, stallDumpBytes)
	dump = dump[:runtime.Stack(dump, true)]
	stack := stackOf(dump, "pipeline.(*Engine).Run(")
	klog.ErrorS(errComponentStalled, "component made no progress",
		"component", component, "operation", "supervise",
		"stack", string(stack))
}

// stackOf is the stack in dump that has a frame naming fn, cut to
// stallStackBytes, or empty.
func stackOf(dump []byte, fn string) []byte {
	for _, stack := range bytes.Split(dump, []byte("\n\n")) {
		if bytes.Contains(stack, []byte(fn)) {
			return stack[:min(len(stack), stallStackBytes)]
		}
	}
	return nil
}
