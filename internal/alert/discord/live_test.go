package discord

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/alert/livemsg"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/providertest"
	"github.com/abahmed/kwatch/internal/delivery/transport"
)

func TestDiscordEditsTheIncidentsMessage(t *testing.T) {
	var calls []string
	var last string
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			last = string(body)
			calls = append(calls, r.Method+" "+r.URL.String()[strings.Index(
				r.URL.String(), "/webhooks"):])
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"id":"55"}`)
		}))
	defer srv.Close()
	d := NewDiscord(map[string]interface{}{
		"webhook": srv.URL + "/api/webhooks/1/tok?thread_id=9",
	}, "dev", transport.Dependencies{
		HTTPClient: srv.Client(), Clock: clock.RealClock{}})
	ctx := context.Background()
	require.NoError(t, d.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, d.SendIncident(ctx, providertest.Resolve()))
	require.Equal(t, []string{
		"POST /webhooks/1/tok?thread_id=9&wait=true",
		"PATCH /webhooks/1/tok/messages/55?thread_id=9",
	}, calls)
	require.Contains(t, last, `"allowed_mentions":{"parse":[]`)
	require.Contains(t, last, providertest.Resolve().ShortText())
}

func TestDiscordEditedEmbedsStayWithinTheLimit(t *testing.T) {
	d := capturingDiscord(nil)
	root, latest := providertest.Announce(), providertest.Resolve()
	root.Note = "🔴 " + strings.Repeat("a line of text\n", 600)
	latest.Note = "✅ " + strings.Repeat("a line of text\n", 600)
	root.Doc, latest.Doc = nil, nil
	embeds := d.viewEmbeds(livemsg.View{Root: root, Latest: &latest})
	require.Len(t, embeds, 2)
	require.LessOrEqual(t, embedSize(embeds[0])+embedSize(embeds[1]),
		maxEmbedTotal)
}

// A relay that ignores wait answers without the message. It was sent:
// failing would make delivery post it again.
func TestDiscordASendWithoutAMessageBodyIsDelivered(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			calls++
			w.WriteHeader(http.StatusNoContent)
		}))
	defer srv.Close()
	d := NewDiscord(map[string]interface{}{
		"webhook": srv.URL + "/api/webhooks/1/tok",
	}, "dev", transport.Dependencies{
		HTTPClient: srv.Client(), Clock: clock.RealClock{}})
	require.NoError(t, d.SendIncident(
		context.Background(), providertest.Announce()))
	require.Equal(t, 1, calls)
}
