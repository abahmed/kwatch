package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/health"
)

type fakeOptional struct {
	kinds []string
	shed  bool
}

func (f *fakeOptional) Shed() []string {
	f.shed = true
	return f.kinds
}
func (f *fakeOptional) Resume() []string { f.shed = false; return f.kinds }
func (f *fakeOptional) ShedKinds() []string {
	if f.shed {
		return f.kinds
	}
	return nil
}

type fakeHeapSink struct {
	fakeStatusSink
	kinds []string
}

func (f *fakeHeapSink) SetHeapShed(k []string) { f.kinds = k }

func TestHeapPressureShedsOnceReportsAndResumes(t *testing.T) {
	source := &fakeOptional{kinds: []string{"configmaps", "secrets"}}
	sink := &fakeHeapSink{}
	var heap int64
	var events [][]string
	h := &heapPressure{
		source: source, sink: sink,
		heap:  func() int64 { return heap },
		limit: func() int64 { return 1000 },
		event: func(_ context.Context, k []string) {
			events = append(events, k)
		},
	}
	ctx := context.Background()

	heap = 900
	h.sample(ctx)
	h.sample(ctx)
	require.True(t, source.shed)
	require.Equal(t, [][]string{{"configmaps", "secrets"}}, events,
		"one event per shed, not per sample")
	require.Equal(t, []string{"configmaps", "secrets"}, sink.kinds)
	require.Equal(t, recordedStatus{"degraded", "heap_pressure", false},
		sink.statuses[health.HeapPressureComponent])

	heap = 750
	h.sample(ctx)
	require.True(t, source.shed, "still shed between the thresholds")

	heap = 600
	h.sample(ctx)
	require.False(t, source.shed)
	require.Nil(t, sink.kinds)
	require.Equal(t, recordedStatus{"running", "", true},
		sink.statuses[health.HeapPressureComponent])
	require.Len(t, events, 1)
}
