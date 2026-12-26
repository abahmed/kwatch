package license

import (
	"context"
	"testing"
	"time"
)

func TestManagerInitialSyncActivatesBeforeStartReturns(t *testing.T) {
	h := newHarness(t)
	m := NewManager(Config{
		Key: h.key, Verifier: h.m.cfg.Verifier, Client: h.m.cfg.Client,
		InstanceStore: h.inst, LeaseStore: h.leases,
		ClusterUUID: "uuid-1", KubeSystemUID: h.m.cfg.KubeSystemUID,
		Version: "v1.2.3", Now: h.clock.Now, Sleep: h.m.cfg.Sleep,
		Jitter:             func(time.Duration) time.Duration { return 0 },
		InitialSyncTimeout: 5 * time.Second,
	})
	ctx, cancel := context.WithCancel(context.Background())
	m.Start(ctx)
	// No waiting: the first activation already happened.
	if st := m.Status(); st.State != StateActive {
		t.Fatalf("state = %v, want active from Start", st.State)
	}
	if n := h.worker.count("/license/activate"); n != 1 {
		t.Fatalf("activations = %d, want 1", n)
	}
	cancel()
	m.Wait()
	if n := h.worker.count("/license/activate"); n != 1 {
		t.Fatalf("the loop repeated the activation: %d", n)
	}
}

func TestManagerInitialSyncGivesUpAtItsTimeout(t *testing.T) {
	h := newHarness(t)
	h.worker.set(func(string) (int, map[string]any, map[string]string) {
		time.Sleep(300 * time.Millisecond)
		return 500, map[string]any{}, nil
	})
	m := NewManager(Config{
		Key: h.key, Verifier: h.m.cfg.Verifier,
		Client: &Client{
			Endpoint: h.worker.srv.URL, HTTP: h.worker.srv.Client(),
		},
		InstanceStore: h.inst, LeaseStore: h.leases,
		ClusterUUID: "uuid-1", KubeSystemUID: h.m.cfg.KubeSystemUID,
		Now: h.clock.Now, Sleep: h.m.cfg.Sleep,
		Jitter:             func(time.Duration) time.Duration { return 0 },
		InitialSyncTimeout: 50 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	m.Start(ctx)
	if time.Since(start) > 250*time.Millisecond {
		t.Fatalf("Start blocked past its timeout: %v", time.Since(start))
	}
	if st := m.Status(); st.State.Watching() {
		t.Fatalf("state = %v without a lease", st.State)
	}
	cancel()
	m.Wait()
}
