package storage

import (
	"strconv"
	"testing"
)

// BenchmarkUpdatePath measures one small write transaction with no
// standby configured. fsync is off so the CPU and memory cost of the
// path shows instead of the disk.
func BenchmarkUpdatePath(b *testing.B) {
	s := openStoreAt(&testing.T{}, b.TempDir()+"/state.db")
	defer func() { _ = s.Close() }()
	if _, err := s.Claim(); err != nil {
		b.Fatal(err)
	}
	s.bolt().NoSync = true
	values := state(s)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := values.Put(strconv.Itoa(i%256), "value"); err != nil {
			b.Fatal(err)
		}
	}
}
