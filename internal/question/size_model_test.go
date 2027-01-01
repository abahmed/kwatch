package question

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestReaderSize prints what the reader costs; it needs the model file.
func TestReaderSize(t *testing.T) {
	path := os.Getenv("KWATCH_QUESTION_MODEL")
	if path == "" {
		t.Skip("KWATCH_QUESTION_MODEL is not set")
	}
	start := time.Now()
	r, err := Open(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("open %v", time.Since(start))
	name := func(w string) string {
		if w == "payments" {
			return NameService
		}
		return ""
	}
	for _, q := range []string{"is payments down?", "whats brokn in payments",
		"did payments fail last night"} {
		start = time.Now()
		c := r.Clean(q, name)
		t.Logf("%s: %+v in %v", c, r.Kind(c), time.Since(start))
	}
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("go heap %d MB", m.HeapAlloc>>20)
	b, _ := os.ReadFile("/proc/self/status")
	for l := range strings.Lines(string(b)) {
		if strings.HasPrefix(l, "Rss") || strings.HasPrefix(l, "VmHWM") {
			t.Log(strings.TrimSpace(l))
		}
	}
	runtime.KeepAlive(r)
}
