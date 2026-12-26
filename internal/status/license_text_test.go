package status

import (
	"strings"
	"testing"
	"time"
)

func TestTextKeepsTheSelfCheckAndUnexplained(t *testing.T) {
	r := sampleReport()
	r.CauseChecks = []CauseCheck{{Rule: "r", Text: "confirmed"}}
	text := r.Text()
	for _, want := range []string{"Cause self-check", "Unexplained"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
}

func TestLicenseSectionShowsEverythingButTheKey(t *testing.T) {
	at := time.Date(2026, 10, 1, 8, 30, 0, 0, time.UTC)
	days := 12
	r := sampleReport()
	r.License = &License{
		State: "grace", LID: "lic_…abcd",
		DaysLeft: &days, StopsAt: &at, GraceUntil: &at, LastRenew: &at,
		NextAttempt: &at, Reason: "lease expired; renew soon",
	}

	text := r.Text()

	for _, want := range []string{
		"\nLicense\n", "  State: grace\n",
		"  License ID: lic_…abcd\n", "  Days left: 12\n",
		"  Watching until: 2026-10-01 08:30 UTC\n",
		"  Grace until: 2026-10-01 08:30 UTC\n",
		"  Last renewed: 2026-10-01 08:30 UTC\n",
		"  Next attempt: 2026-10-01 08:30 UTC\n",
		"  Reason: lease expired; renew soon\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
}

func TestReportWithoutALicenseHasNoLicenseSection(t *testing.T) {
	if strings.Contains(sampleReport().Text(), "License") {
		t.Fatal("no license information, no section")
	}
}
