package health

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
)

func newCoverageServer() *HealthServer {
	return NewHealthServerWithClock(config.HealthCheck{}, clock.RealClock{})
}

func TestCoverageIsAbsentBeforePublication(t *testing.T) {
	if got := newCoverageServer().Coverage(); got != nil {
		t.Fatalf("coverage = %+v, want nil", got)
	}
}

func TestCoverageBoundsKindsAndReasons(t *testing.T) {
	server := newCoverageServer()
	var kinds []CoverageKind
	for i := 0; i < MaxCoverageKinds+10; i++ {
		kinds = append(kinds, CoverageKind{
			Kind: fmt.Sprintf("k%03d.example", i), Reason: "raw: secret",
		})
	}
	server.SetCoverage(CoverageSummary{
		Watched: map[string]int{"full": 3}, Unavailable: len(kinds),
		UnavailableKinds: kinds, Complete: true,
	})

	got := server.Coverage()
	if len(got.UnavailableKinds) != MaxCoverageKinds || !got.Truncated {
		t.Fatalf("kinds = %d truncated = %v", len(got.UnavailableKinds),
			got.Truncated)
	}
	if got.Unavailable != MaxCoverageKinds+10 {
		t.Fatalf("total unavailable = %d", got.Unavailable)
	}
	for _, kind := range got.UnavailableKinds {
		if kind.Reason != CoverageUnknown {
			t.Fatalf("reason %q not bounded", kind.Reason)
		}
	}
	got.Watched["full"] = 99
	if server.Coverage().Watched["full"] != 3 {
		t.Fatal("coverage is not detached")
	}
}

func TestHealthEndpointServesCoverageWithoutAffectingReadiness(t *testing.T) {
	server := newCoverageServer()
	server.SetCoverage(CoverageSummary{
		Skipped: 2, Unavailable: 1, Complete: false,
		UnavailableKinds: []CoverageKind{{
			Kind:   "leases.coordination.k8s.io",
			Reason: CoveragePermissionDenied,
		}},
	})
	recorder := httptest.NewRecorder()
	server.healthHandler(recorder,
		httptest.NewRequest(http.MethodGet, "/health", nil))

	var body HealthResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Coverage == nil || body.Coverage.Skipped != 2 ||
		body.Coverage.UnavailableKinds[0].Reason != "permission_denied" {
		t.Fatalf("coverage = %+v", body.Coverage)
	}
	if body.Status != "ok" || server.Ready() {
		t.Fatalf("coverage changed status %q or readiness", body.Status)
	}
}

func TestCoverageReasonCountsStayInVocabulary(t *testing.T) {
	server := newCoverageServer()
	server.SetCoverage(CoverageSummary{Reasons: map[string]int{
		CoverageObjectCapReached: 2, CoverageBudgetExceeded: 3,
		"raw: secret": 1, CoverageAPIUnavailable: 1,
	}})

	got := server.Coverage().Reasons
	want := map[string]int{
		CoverageObjectCapReached: 2, CoverageBudgetExceeded: 3,
		CoverageAPIUnavailable: 1, CoverageUnknown: 1,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("reasons = %v, want %v", got, want)
	}
	got[CoverageBudgetExceeded] = 99
	if server.Coverage().Reasons[CoverageBudgetExceeded] != 3 {
		t.Fatal("reasons are not detached")
	}
}

// The older /health names still read, written in the source's codes.
func TestCoverageReadsLegacyReasonNames(t *testing.T) {
	server := newCoverageServer()
	server.SetCoverage(CoverageSummary{
		Reasons: map[string]int{"sync_timeout": 1, "budget_exceeded": 2},
		UnavailableKinds: []CoverageKind{
			{Kind: "a", Reason: "sync_timeout"},
			{Kind: "b", Reason: CoverageSyncFailed},
		},
	})

	got := server.Coverage()
	if got.Reasons[CoverageSyncTimeout] != 1 ||
		got.Reasons[CoverageBudgetExceeded] != 2 {
		t.Fatalf("reasons = %v", got.Reasons)
	}
	if got.UnavailableKinds[0].Reason != CoverageSyncTimeout ||
		got.UnavailableKinds[1].Reason != CoverageSyncFailed {
		t.Fatalf("kinds = %v", got.UnavailableKinds)
	}
}

// /health keeps which refused kinds are optional and how many, so only
// the needed ones read as a gap kwatch should not have.
func TestCoverageKeepsTheOptionalRefusals(t *testing.T) {
	server := newCoverageServer()
	server.SetCoverage(CoverageSummary{Optional: 2,
		Reasons: map[string]int{CoveragePermissionDenied: 3},
		UnavailableKinds: []CoverageKind{
			{Kind: "widgets.example.com", Reason: CoveragePermissionDenied,
				Optional: true},
			{Kind: "pods", Reason: CoveragePermissionDenied},
		}})

	got := server.Coverage()
	if got.Optional != 2 || got.NeededDenied() != 1 {
		t.Fatalf("optional = %d needed = %d", got.Optional,
			got.NeededDenied())
	}
	if got.UnavailableKinds[0].Optional ||
		!got.UnavailableKinds[1].Optional {
		t.Fatalf("kinds = %+v", got.UnavailableKinds)
	}
}

// The installed tools are published as given, and a reader's copy is
// its own.
func TestCoveragePublishesTools(t *testing.T) {
	server := newCoverageServer()
	server.SetCoverage(CoverageSummary{Complete: true, Tools: []CoverageTool{
		{Name: "cert-manager", State: "read"}}})

	got := server.Coverage()
	if len(got.Tools) != 1 || got.Tools[0] != (CoverageTool{
		Name: "cert-manager", State: "read"}) {
		t.Fatalf("tools = %+v", got.Tools)
	}
	got.Tools[0].State = "changed"
	if server.Coverage().Tools[0].State != "read" {
		t.Fatal("tools are not detached")
	}
}
