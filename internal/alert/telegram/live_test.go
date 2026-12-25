package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/alert/livemsg"
	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

// fakeAPI answers as Telegram does and keeps the last request of each
// method.
func fakeAPI(t *testing.T, edit string) (*Telegram, map[string]map[string]any) {
	t.Helper()
	got := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			body := map[string]any{}
			_ = json.Unmarshal(raw, &body)
			method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
			got[method] = body
			if method == "edit" && edit != "" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, edit)
				return
			}
			_, _ = io.WriteString(w,
				`{"ok":true,"result":{"message_id":77}}`)
		}))
	t.Cleanup(srv.Close)
	c := NewTelegram(map[string]interface{}{
		"token": "t", "chatId": "c"}, "dev", testDeps)
	c.url, c.editURL = srv.URL+"/bot%s/send", srv.URL+"/bot%s/edit"
	return c, got
}

func TestTelegramEditsTheIncidentsMessage(t *testing.T) {
	c, got := fakeAPI(t, "")
	ctx := context.Background()
	require.NoError(t, c.SendIncident(ctx, providertest.Announce()))
	require.NoError(t, c.SendIncident(ctx, providertest.Resolve()))
	require.EqualValues(t, 77, got["edit"]["message_id"])
	require.Equal(t, "HTML", got["edit"]["parse_mode"])
	require.Contains(t, got["edit"]["text"],
		providertest.Resolve().ShortText())
}

func TestTelegramAnUnchangedEditIsDelivered(t *testing.T) {
	c, got := fakeAPI(t, `{"ok":false,"error_code":400,"description":`+
		`"Bad Request: message is not modified"}`)
	ctx := context.Background()
	require.NoError(t, c.SendIncident(ctx, providertest.Announce()))
	delete(got, "send")
	require.NoError(t, c.SendIncident(ctx, providertest.Resolve()))
	require.NotContains(t, got, "send", "a second message was sent")
}

func TestTelegramEditedTextStaysWithinTheLimit(t *testing.T) {
	root, latest := providertest.Announce(), providertest.Resolve()
	root.Note = "🔴 " + strings.Repeat("a line of text\n", 600)
	latest.Note = "✅ " + strings.Repeat("a line of text\n", 600)
	root.Doc, latest.Doc = nil, nil
	text := viewText(livemsg.View{Root: root, Latest: &latest})
	require.LessOrEqual(t, len(text), telegramTextLimit)
	require.Contains(t, text, "✅")
}
