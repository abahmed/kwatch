package delivery

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

// failingThenOKProvider fails its first failures sends, then succeeds.
type failingThenOKProvider struct {
	failures int
	calls    int
	err      error
}

func (p *failingThenOKProvider) Name() string { return "scripted" }

func (p *failingThenOKProvider) SendMessage(context.Context, string) error {
	return p.next()
}

func (p *failingThenOKProvider) SendIncident(
	context.Context, notification.Message,
) error {
	return p.next()
}

func (p *failingThenOKProvider) next() error {
	p.calls++
	if p.calls <= p.failures {
		return p.err
	}
	return nil
}

// captureKlog returns what klog writes until the test ends.
func captureKlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&out)
	t.Cleanup(func() {
		klog.Flush()
		klog.SetOutput(nil)
		klog.LogToStderr(true)
	})
	return &out
}

// sendLine is the provider send line of captured log output.
func sendLine(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, `"provider send"`) {
			return line
		}
	}
	return ""
}

func dispatchOnce(
	p *failingThenOKProvider, job deliverJob, attempts int,
) error {
	manager := newTestManager()
	entry := &providerEntry{provider: p}
	opts := deliverOpts{retry: retryConfig{maxAttempts: attempts}}
	return manager.dispatch(context.Background(), entry, job, opts)
}

func TestDispatchLogsSuccessfulSendWithItsFields(t *testing.T) {
	out := captureKlog(t)
	job := deliverJob{kind: jobIncident, incident: &notification.Message{
		Key: "deploy/shop/api", Revision: 1, Note: "secret body text"}}

	assert.NoError(t, dispatchOnce(&failingThenOKProvider{}, job, 1))
	klog.Flush()

	line := sendLine(out.String())
	assert.Contains(t, line, `"provider send"`)
	assert.Contains(t, line, `provider="scripted"`)
	assert.Contains(t, line, `key="deploy/shop/api"`)
	assert.Contains(t, line, `kind="incident"`)
	assert.Contains(t, line, `placement="root"`)
	assert.Contains(t, line, `result="ok"`)
	assert.Contains(t, line, "retries=0")
	assert.NotContains(t, line, "secret body text")
}

func TestDispatchLogsFailureWithRetriesAndNoURL(t *testing.T) {
	out := captureKlog(t)
	failure := errors.New(
		"post https://hooks.example.com/services/T0/B0/token: refused")
	provider := &failingThenOKProvider{failures: 5, err: failure}
	job := deliverJob{kind: jobIncident, incident: &notification.Message{
		Key: "k", Revision: 3, Status: notification.StatusResolved}}

	assert.Error(t, dispatchOnce(provider, job, 2))
	klog.Flush()

	line := sendLine(out.String())
	assert.Contains(t, line, `kind="resolve"`)
	assert.Contains(t, line, `placement="edit"`)
	assert.Contains(t, line, `result="error"`)
	assert.Contains(t, line, "retries=1")
	assert.Contains(t, line, "refused")
	assert.NotContains(t, line, "hooks.example.com")
	assert.NotContains(t, line, "token")
}

func TestDispatchLogsThreadReplyAndPlainMessage(t *testing.T) {
	out := captureKlog(t)
	update := deliverJob{kind: jobIncident,
		incident: &notification.Message{Key: "k", Revision: 2}}
	plain := deliverJob{kind: jobMessage, msg: "hello"}

	assert.NoError(t, dispatchOnce(&failingThenOKProvider{}, update, 1))
	assert.NoError(t, dispatchOnce(&failingThenOKProvider{}, plain, 1))
	klog.Flush()

	assert.Contains(t, out.String(), `placement="thread"`)
	assert.Contains(t, out.String(), `key="message"`)
}

func TestLoggedErrorCutsOnACharacterBoundary(t *testing.T) {
	text := strings.Repeat("é", maxLoggedError)
	got := loggedError(errors.New(text))
	assert.True(t, utf8.ValidString(got), "cut mid-character")
	assert.True(t, strings.HasSuffix(got, "..."))
	assert.LessOrEqual(t, len(got), maxLoggedError+3)
}

// Every delivery log line scrubs the URLs of an error, not only the send
// log: a provider SDK error can quote a webhook URL.
func TestDeliveryLogsNeverCarryProviderURLs(t *testing.T) {
	var buf bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&buf)
	defer klog.LogToStderr(true)
	secret := errors.New(
		"Post https://hooks.example.com/services/T0/B0/s3cret: refused")

	_ = sendWithRetry(context.Background(),
		func() error { return transport.Permanent(secret) },
		retryConfig{maxAttempts: 1}, "slack")
	_ = sendWithRetry(context.Background(),
		func() error { return secret },
		retryConfig{maxAttempts: 2, delay: time.Millisecond}, "slack")
	klog.Flush()

	assert.NotEmpty(t, buf.String())
	assert.NotContains(t, buf.String(), "s3cret")
}

// A decision a digest or summary carries has a line too, so the audit log
// and the delivery log can be matched.
func TestCarriedMessageLogsItsCarrier(t *testing.T) {
	out := captureKlog(t)

	newTestManager().NotifyIncident(notification.Message{
		Key: "inc-1", Revision: 2, Carrier: "digest"})
	klog.Flush()

	line := sendLine(out.String())
	assert.Contains(t, line, `key="inc-1"`)
	assert.Contains(t, line, `placement="thread"`)
	assert.Contains(t, line, `result="carried"`)
	assert.Contains(t, line, `carrier="digest"`)
}

// A paging-only message with no paging provider is not a lost page:
// chat heard of it through its carrier (the startup summary that stands
// in for it), and the log names that carrier.
func TestUnroutedPagingOnlyMessageLogsItsChatCarrier(t *testing.T) {
	out := captureKlog(t)
	chat := providerEntry{provider: &errorRecorderProvider{name: "Chat"}}
	m := managerWithEntries([]providerEntry{chat})
	job := incidentJob("inc-2", "default")
	job.incident.PagingOnly = true
	job.incident.ChatCarrier = "startup summary"

	m.fanOut(job)
	klog.Flush()

	line := sendLine(out.String())
	assert.Contains(t, line, `key="inc-2"`)
	assert.Contains(t, line, `result="carried"`)
	assert.Contains(t, line, `carrier="startup summary"`)
	assert.Contains(t, line, `provider="none"`)
}

// What the send log says of a job no provider took: only a message
// meant for chat is "not routed".
func TestUnroutedResultNamesWhyNobodyGotIt(t *testing.T) {
	plain := incidentJob("inc-3", "default")
	result, carrier := unroutedResult(plain)
	assert.Equal(t, "not routed", result)
	assert.Empty(t, carrier)

	paging := incidentJob("inc-3", "default")
	paging.incident.PagingOnly = true
	result, carrier = unroutedResult(paging)
	assert.Equal(t, "paging only", result)
	assert.Empty(t, carrier)
}

// A resolve edits its own thread, unless only a listing announced the
// incident: a roll-up keeps a thread for it, the startup summary none.
func TestResolvePlacementFollowsWhatAnnouncedIt(t *testing.T) {
	for carrier, want := range map[string]string{
		"": "edit", "roll-up": "thread",
		"startup summary": "standalone", "restored summary": "standalone",
	} {
		m := &notification.Message{ChatCarrier: carrier}
		assert.Equal(t, want, resolvePlacement(m), carrier)
	}
	paging := &notification.Message{PagingOnly: true,
		ChatCarrier: "startup summary"}
	assert.Equal(t, "edit", resolvePlacement(paging))
}

func TestDispatchLogsAnAlertOfATestPodAsATest(t *testing.T) {
	out := captureKlog(t)
	job := deliverJob{kind: jobIncident, incident: &notification.Message{
		Key: "pod/shop/check", Revision: 1, Note: "x", Test: true}}

	assert.NoError(t, dispatchOnce(&failingThenOKProvider{}, job, 1))
	klog.Flush()

	assert.Contains(t, sendLine(out.String()), "test=true")
}
