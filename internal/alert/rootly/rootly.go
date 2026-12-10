package rootly

import (
	"context"
	"encoding/json"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alert/safetext"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

// defaultURL is Rootly's generic webhook alert source endpoint.
const defaultURL = "https://webhooks.rootly.com/webhooks/incoming/" +
	"generic_webhooks"

// titleLimit bounds the alert title Rootly shows in lists.
const titleLimit = 250

// rootlyPayload uses the field names Rootly's docs show for a generic
// webhook. The alert source maps alert_title, alert_description,
// external_id and state to the Rootly fields of the same meaning.
type rootlyPayload struct {
	Title       string                 `json:"alert_title"`
	Description string                 `json:"alert_description,omitempty"`
	ExternalID  string                 `json:"external_id"`
	State       string                 `json:"state"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// Rootly sends events to a Rootly generic webhook alert source.
type Rootly struct {
	sender transport.Sender
	url    string
	token  string

	clusterName string
}

// NewRootly returns a new Rootly provider, or nil when the token is
// missing or the url is invalid.
func NewRootly(
	config map[string]interface{},
	clusterName string,
	dependencies transport.Dependencies,
) *Rootly {
	token, _ := config["token"].(string)
	if len(token) == 0 {
		klog.InfoS("initializing rootly with empty token")
		return nil
	}
	url, _ := config["url"].(string)
	if len(url) == 0 {
		url = defaultURL
	}
	if !transport.ValidEndpoint(url) {
		klog.InfoS("initializing rootly with an invalid url",
			"setting", "url")
		return nil
	}
	klog.InfoS("initializing rootly")
	return &Rootly{
		sender:      transport.NewSender(dependencies),
		url:         url,
		token:       token,
		clusterName: clusterName,
	}
}

// Name returns name of the provider.
func (r *Rootly) Name() string {
	return "Rootly"
}

// SendIncident fires, updates or resolves one Rootly alert per kwatch
// incident, keyed by external_id.
func (r *Rootly) SendIncident(
	ctx context.Context, m notification.Message,
) error {
	// A plain notice or the startup summary is not an incident; paging
	// for it would open an alert nothing resolves.
	if m.IsInformational() {
		klog.V(4).InfoS("skipping informational message",
			"component", "delivery", "provider", r.Name())
		return nil
	}
	state := "triggered"
	if m.Resolved() {
		state = "resolved"
	}
	description := safetext.PlainWithOutput(
		m.NoteText(), m.Output, "\n\n", safetext.DetailsLimit)
	body, err := json.Marshal(rootlyPayload{
		Title:       notification.Truncate(m.ShortText(), titleLimit),
		Description: description,
		ExternalID:  m.AlertKey(r.clusterName),
		State:       state,
		Metadata: map[string]interface{}{
			"cluster":    r.clusterName,
			"namespaces": m.Route.Namespaces,
			"reasons":    m.Route.ShownReasons(),
			"severity":   m.Route.Severity,
		},
	})
	if err != nil {
		return err
	}
	_, err = r.sender.Send(ctx, transport.Request{
		Provider: r.Name(), URL: r.url, Body: body,
		ContentType: "application/json",
		Headers:     map[string]string{"Authorization": "Bearer " + r.token},
	})
	return err
}

// SendMessage skips plain notices: on a paging service they would open an
// alert that nothing resolves.
func (r *Rootly) SendMessage(ctx context.Context, msg string) error {
	return r.SendIncident(ctx, notification.Notice(msg))
}

// SkipsPlainMessages implements api.PlainMessageSkipper: plain messages
// become notices, which SendIncident skips.
func (r *Rootly) SkipsPlainMessages() bool { return true }
