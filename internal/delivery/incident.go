package delivery

import (
	"context"
	"text/template"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/notification"
)

// NotifyIncident queues one incident message for every provider. It never
// performs provider I/O on the caller's goroutine.
func (m *Manager) NotifyIncident(msg notification.Message) {
	if msg.Carrier != "" {
		// Recorded for the audit log; the digest or summary carries it.
		// A bulk carrier gets no log line per decision, but the trail
		// (bounded) still says who told people about the incident.
		job := deliverJob{kind: jobIncident, incident: &msg}
		if bulkCarrier(msg.Carrier) {
			m.trailUnsent(job, "carried", msg.Carrier)
		} else {
			m.noteUnsent(job, "carried", msg.Carrier)
		}
		return
	}
	klog.V(2).InfoS("queue incident", "component", "delivery",
		"conversation", msg.Key, "revision", msg.Revision)
	incident := msg
	m.enqueue(deliverJob{kind: jobIncident, incident: &incident,
		target: msg.Target})
}

// bulkCarrier reports a carrier that takes in hundreds of decisions at
// once (a cold start, a storm): its own message lists them, so logging a
// line for each would not stay bounded.
func bulkCarrier(carrier string) bool {
	return carrier == "startup summary" || carrier == "roll-up"
}

// dispatchIncident hands the message to the provider's own renderer. The
// manager only prepares the text every renderer shares: a user template,
// the fallback prefix and the provider's payload limit.
func (m *Manager) dispatchIncident(
	ctx context.Context,
	entry *providerEntry,
	job deliverJob,
	opts deliverOpts,
) error {
	p := entry.provider
	templates := entry.templates
	if len(templates) == 0 {
		templates = m.globalTemplates()
	}
	msg := m.makeUpForLostOpen(entry, *job.incident)
	msg = prepareIncident(msg, templates, opts.fallbackFrom, entry.maxBytes)
	if opts.sent != nil {
		*opts.sent = sentTextOf(msg)
	}
	return sendWithRetry(ctx, opts.counted(func() error {
		requestCtx, done := m.beginSend(ctx)
		defer done()
		return p.SendIncident(requestCtx, msg)
	}), opts.retry, entry.label())
}

// prepareIncident applies the user template and the fallback notice to
// the narrative, then cuts Note and Short to the provider's byte limit.
// The notice goes last so the status marker stays the first character.
// The cut is deterministic, so a retry sends the same payload.
func prepareIncident(
	m notification.Message,
	templates map[string]*template.Template,
	fallbackFrom string,
	maxBytes int,
) notification.Message {
	text := incidentNote(m, templates)
	if len(m.Doc) == 0 || text != m.NoteText() {
		// No blocks, or a user template wrote the narrative: it
		// replaces them.
		m.Note, m.Doc = text, nil
	}
	if fallbackFrom != "" {
		m.AppendNote("\n", "(Sent through the fallback because "+
			fallbackFrom+" failed.)")
	}
	if buildNotice != "" {
		m.AppendNotice(buildNotice)
	}
	if maxBytes > 0 {
		if flat := m.NoteText(); len(flat) > maxBytes {
			// A cut would land inside markup: send the plain lines.
			m.Note, m.Doc = notification.Truncate(flat, maxBytes), nil
		}
		m.Short = notification.Truncate(m.ShortText(), maxBytes)
	}
	return m
}
