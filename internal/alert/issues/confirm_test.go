package issues

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
	"github.com/abahmed/kwatch/internal/notification"
)

func confirmation() notification.Message {
	m := providertest.Resolve()
	m.Status = notification.StatusLow
	m.Confirmation = true
	return m
}

func calls(tr *reopenTracker) string { return strings.Join(tr.calls, ",") }

// A recovered incident's closed issue gets one comment: it stays
// closed, and a second delivery adds nothing.
func TestConfirmationCommentsOnTheClosedIssueOnce(t *testing.T) {
	m := NewMap(time.Now)
	tr := &reopenTracker{}
	deliver(t, m, tr, providertest.Announce())
	deliver(t, m, tr, resolveWithWindow(time.Hour))
	deliver(t, m, tr, confirmation())
	deliver(t, m, tr, confirmation())

	want := "create:t,close:42,comment:42"
	if got := calls(tr); got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

// With no issue known for the incident nothing is created or posted.
func TestConfirmationWithoutAnIssueDoesNothing(t *testing.T) {
	m := NewMap(time.Now)
	tr := &reopenTracker{}
	deliver(t, m, tr, confirmation())
	if got := calls(tr); got != "" {
		t.Fatalf("calls = %s, want none", got)
	}
	// Nor is an issue created by a later update on the same key.
	deliver(t, m, tr, providertest.Update())
	if got := calls(tr); got != "create:t" {
		t.Fatalf("calls = %s, want create:t", got)
	}
}

// An issue whose reference was unreadable cannot be addressed.
func TestConfirmationSkipsAnUntrackedIssue(t *testing.T) {
	m := NewMap(time.Now)
	tr := &reopenTracker{fakeTracker{unreadable: true}}
	deliver(t, m, tr, providertest.Announce())
	deliver(t, m, tr, confirmation())
	if got := calls(tr); got != "create:t" {
		t.Fatalf("calls = %s, want create:t", got)
	}
}

// After a restart the saved map still knows the issue, so the
// confirmation comments on it.
func TestConfirmationUsesTheRestoredIssue(t *testing.T) {
	m := NewMap(time.Now)
	m.RestoreThreads(map[string]string{
		providertest.Announce().ThreadKey(): "42",
	})
	tr := &reopenTracker{}
	deliver(t, m, tr, confirmation())
	if got := calls(tr); got != "comment:42" {
		t.Fatalf("calls = %s, want comment:42", got)
	}
}

// If the incident fails again and recovers, its next confirmation is
// posted: the once-only memory ends with the resolve.
func TestConfirmationIsPostedAgainForTheNextRecovery(t *testing.T) {
	m := NewMap(time.Now)
	tr := &reopenTracker{}
	deliver(t, m, tr, providertest.Announce())
	deliver(t, m, tr, resolveWithWindow(time.Hour))
	deliver(t, m, tr, confirmation())
	deliver(t, m, tr, providertest.Update())
	deliver(t, m, tr, resolveWithWindow(time.Hour))
	deliver(t, m, tr, confirmation())

	want := "create:t,close:42,comment:42,reopen:42,comment:42," +
		"close:42,comment:42"
	if got := calls(tr); got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

type failingComment struct{ reopenTracker }

func (f *failingComment) Comment(context.Context, string, string) error {
	return errors.New("down")
}

// A failed comment is an error the delivery retries, and is not
// counted as posted.
func TestConfirmationRetriesAFailedComment(t *testing.T) {
	m := NewMap(time.Now)
	tr := &failingComment{}
	deliver(t, m, &tr.reopenTracker, providertest.Announce())
	err := m.Deliver(
		t.Context(), tr, confirmation(), "t", "b")
	if err == nil {
		t.Fatal("want the comment error")
	}
	if m.hasConfirmed(providertest.Announce().ThreadKey()) {
		t.Fatal("a failed comment must not count as posted")
	}
}
