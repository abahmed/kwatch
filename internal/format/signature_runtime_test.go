package format

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The notices a runtime prints when any program runs out of memory or
// crashes natively say nothing of which program it was.
func TestRuntimeNoticesAreTold(t *testing.T) {
	for _, line := range []string{
		"FATAL ERROR: Reached heap limit Allocation failed - " +
			"JavaScript heap out of memory",
		"FATAL ERROR: Ineffective mark-compacts near heap limit " +
			"Allocation failed - JavaScript heap out of memory",
		`Exception in thread "main" java.lang.OutOfMemoryError: ` +
			"Java heap space",
		`Exception in thread "pool-3-thread-7" ` +
			"java.lang.OutOfMemoryError: Java heap space",
		"java.lang.OutOfMemoryError: Java heap space",
		"fatal error: runtime: out of memory",
		"Segmentation fault (core dumped)",
		"Segmentation fault",
	} {
		if s := Signature(line); !IsRuntimeNotice(s) {
			t.Errorf("%q (signature %q) is not a runtime notice", line, s)
		}
	}
	for _, line := range []string{
		"java.lang.OutOfMemoryError: Java heap space in thread pool-7",
		"panic: runtime error: index out of range [3] with length 3",
	} {
		if s := Signature(line); IsRuntimeNotice(s) {
			t.Errorf("%q (signature %q) is a runtime notice", line, s)
		}
	}
}

// A port after a named host is still kept, however long the text
// before it.
func TestSignatureKeepsAHostPortAfterLongText(t *testing.T) {
	line := strings.Repeat("retrying ", 40) +
		"dial tcp orders.db.example.com:5432 refused"
	if got := Signature(line); !strings.HasSuffix(got,
		"orders.db.example.com:5432 refused") {
		t.Errorf("signature %q lost the port", got)
	}
}

// Every number is judged on the text just before it, never on all of
// it: a summary that lists hundreds of pods signs in linear time.
func TestSignatureOfALongListIsQuick(t *testing.T) {
	var names []string
	for i := 0; i < 1600; i++ {
		names = append(names, fmt.Sprintf("train-job-2891%04d-x7k2p", i))
	}
	summary := "No device has been allocated for 12m; pod " +
		strings.Join(names, ", ") + " cannot start"
	start := time.Now()
	Signature(summary)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("signing %d characters took %v", len(summary), took)
	}
}
