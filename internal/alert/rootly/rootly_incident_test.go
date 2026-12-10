package rootly

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

func newTestRootly(t *testing.T) (*Rootly, *providertest.Recorder) {
	t.Helper()
	rec := providertest.NewRecorder(t)
	c := NewRootly(map[string]interface{}{
		"url": rec.URL(), "token": "tok",
	}, "dev", rec.Dependencies())
	return c, rec
}

func decodePayload(t *testing.T, body []byte) rootlyPayload {
	t.Helper()
	var p rootlyPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRootlyIncidentLifecycle(t *testing.T) {
	c, rec := newTestRootly(t)
	want := map[string]string{
		"announce": "triggered", "update": "triggered",
		"resolve": "resolved",
	}
	for _, tc := range providertest.Lifecycle() {
		t.Run(tc.Name, func(t *testing.T) {
			m := tc.Message
			if err := c.SendIncident(context.Background(), m); err != nil {
				t.Fatalf("SendIncident: %v", err)
			}
			req := rec.Last(t)
			if req.Header.Get("Authorization") != "Bearer tok" {
				t.Fatal("missing bearer token")
			}
			p := decodePayload(t, req.Body)
			if p.State != want[tc.Name] ||
				p.ExternalID != "kwatch-dev-p-42" || p.Title != m.Short ||
				!strings.HasPrefix(p.Description, m.Note) ||
				p.Metadata["cluster"] != "dev" {
				t.Fatalf("payload = %+v", p)
			}
			providertest.AssertOneLeadingEmoji(t, p.Title)
		})
	}
}

func TestRootlyTitleIsTruncated(t *testing.T) {
	c, rec := newTestRootly(t)
	m := providertest.Announce()
	m.Short = "🔴 " + strings.Repeat("x", 400)
	if err := c.SendIncident(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if p := decodePayload(t, rec.Last(t).Body); len(p.Title) > titleLimit {
		t.Fatalf("title = %d bytes", len(p.Title))
	}
}

func TestRootlySkipsNotices(t *testing.T) {
	c, rec := newTestRootly(t)
	providertest.AssertNoticesSkipped(t, c, rec)
}
