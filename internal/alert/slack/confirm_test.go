package slack

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
	"github.com/abahmed/kwatch/internal/notification"
)

const confirmLine = "✅ Fix confirmed: healthy for 30 minutes. " +
	"Rollback to revision 13 held."

// confirmation is the follow-up of the resolve providertest sends.
func confirmation() notification.Message {
	m := providertest.Resolve()
	m.Status = notification.StatusLow
	m.Confirmation, m.SkipPaging = true, true
	m.Short, m.Note = confirmLine, confirmLine
	m.Doc = nil
	return m
}

// resolveKept is the resolve that keeps its thread for a reopen.
func resolveKept() notification.Message {
	m := providertest.Resolve()
	m.ReopenWithin = time.Hour
	return m
}

// numberedSlack answers each post with its own timestamp, so the root and
// the reply of the resolve differ.
func numberedSlack(t *testing.T) (*Slack, *providertest.Recorder) {
	t.Helper()
	var n atomic.Int64
	s, rec := namedChannelSlack(t, func(string) string {
		return fmt.Sprintf(`{"ok":true,"channel":"C42","ts":"%d.1"}`,
			n.Add(1))
	})
	return s, rec
}

func pathsOf(rec *providertest.Recorder) []string {
	var out []string
	for _, r := range rec.Requests() {
		out = append(out, r.Path)
	}
	return out
}

// The confirmation is added to the resolve reply, which is edited in
// place: nobody is notified and nothing new is posted.
func TestSlackConfirmationEditsTheResolveReply(t *testing.T) {
	s, rec := numberedSlack(t)
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	before := len(rec.Requests())

	require.NoError(t, s.SendIncident(ctx, confirmation()))

	requests := rec.Requests()
	require.Len(t, requests, before+1)
	edit := requests[before]
	require.Equal(t, "/chat.update", edit.Path)
	require.Equal(t, "2.1", formOf(t, edit).Get("ts"),
		"the reply of the resolve, not the root")
	require.Contains(t, string(edit.Body), "Fix+confirmed")
	require.Contains(t, string(edit.Body), "healthy+again",
		"the resolve text stays")
}

// With no resolve reply known (state saved before it was kept) the
// confirmation is one reply in the thread.
func TestSlackConfirmationRepliesWhenTheResolveIsNotKnown(t *testing.T) {
	s, rec := numberedSlack(t)
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	s.mu.Lock()
	state := s.conversations[providertest.Announce().Key]
	state.ResolveTS, state.Resolve = "", nil
	s.conversations[providertest.Announce().Key] = state
	s.mu.Unlock()
	before := len(rec.Requests())

	require.NoError(t, s.SendIncident(ctx, confirmation()))

	requests := rec.Requests()
	require.Len(t, requests, before+1)
	require.Equal(t, "/chat.postMessage", requests[before].Path)
	require.Equal(t, "1.1", formOf(t, requests[before]).Get("thread_ts"))
}

// A confirmation never opens a conversation: with no thread it posts
// nothing, whether the incident never had one or its window ended.
func TestSlackConfirmationWithoutAThreadPostsNothing(t *testing.T) {
	s, rec := numberedSlack(t)
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, confirmation()))
	require.Empty(t, rec.Requests(), "no conversation")

	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, providertest.Resolve()))
	before := len(rec.Requests())
	require.NoError(t, s.SendIncident(ctx, confirmation()))
	require.Len(t, rec.Requests(), before, "the resolve forgot the thread")
}

// An incident that failed again after the resolve has a new story: the
// old resolve reply is no longer the thread's last word.
func TestSlackFailingAgainForgetsTheResolveReply(t *testing.T) {
	s, _ := numberedSlack(t)
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	require.NoError(t, s.SendIncident(ctx, providertest.Update()))

	s.mu.Lock()
	state := s.conversations[providertest.Announce().Key]
	s.mu.Unlock()
	require.Empty(t, state.ResolveTS)
	require.Nil(t, state.Resolve)
}

// The resolve reply survives a restart with the thread, so the
// confirmation still edits it.
func TestSlackConfirmationEditsTheResolveAfterARestart(t *testing.T) {
	s, _ := numberedSlack(t)
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	saved := s.SnapshotThreads()

	fresh, rec := numberedSlack(t)
	fresh.RestoreThreads(saved)
	require.NoError(t, fresh.SendIncident(ctx, confirmation()))

	require.Equal(t, []string{"/chat.update"}, pathsOf(rec))
}

// A reply into a thread that is gone is dropped, not posted at top
// level; a refused edit falls back to the reply.
func TestSlackConfirmationNeverGoesToTheChannel(t *testing.T) {
	var failEdit, failReply atomic.Bool
	s, rec := namedChannelSlack(t, func(path string) string {
		switch {
		case path == "/chat.update" && failEdit.Load():
			return `{"ok":false,"error":"message_not_found"}`
		case path == "/chat.postMessage" && failReply.Load():
			return `{"ok":false,"error":"thread_not_found"}`
		}
		return okPost
	})
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	before := len(rec.Requests())
	failEdit.Store(true)
	failReply.Store(true)

	require.NoError(t, s.SendIncident(ctx, confirmation()))

	paths := pathsOf(rec)[before:]
	require.Equal(t, []string{"/chat.update", "/chat.postMessage"}, paths,
		"the edit was refused, the reply was refused, nothing more")
}

// Providers that cannot thread take no confirmation.
func TestSlackTakesConfirmationsOnlyWithThreads(t *testing.T) {
	s, rec := numberedSlack(t)
	require.True(t, s.TakesConfirmations())
	ctx := context.Background()
	require.NoError(t, s.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, s.SendIncident(ctx, resolveKept()))
	before := len(rec.Requests())
	s.DisableThreads()
	require.False(t, s.TakesConfirmations())
	require.NoError(t, s.SendIncident(ctx, confirmation()))
	require.Len(t, rec.Requests(), before, "a thread exists but is off")

	compact := newTestSlack(map[string]interface{}{
		"token": "xoxb-test", "channel": "#alerts", "compact": true}, "dev")
	require.False(t, compact.TakesConfirmations())
	hook := newTestSlack(map[string]interface{}{
		"webhook": "https://hooks.example.com/x"}, "dev")
	require.False(t, hook.TakesConfirmations())
}
