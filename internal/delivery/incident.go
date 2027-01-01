package delivery

import (
	"context"
	"slices"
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
	fix, blocks := pinnedRun(m.Doc), len(m.Doc)
	if fallbackFrom != "" {
		m.AppendNote("\n", "(Sent through the fallback because "+
			fallbackFrom+" failed.)")
	}
	if buildNotice != "" {
		m.AppendNotice(buildNotice)
	}
	if maxBytes > 0 {
		if flat := m.NoteText(); len(flat) > maxBytes {
			m = cutNote(m, flat, maxBytes,
				pinnedTail{fix: fix, notices: len(m.Doc) - blocks})
		}
		m.Short = notification.Truncate(m.ShortText(), maxBytes)
	}
	return m
}

// pinnedTail is how the blocks of a message end: fix pinned blocks
// (the fix), then notices blocks that delivery added after them (the
// fallback and test build notices).
type pinnedTail struct{ fix, notices int }

// cutNote fits the narrative into maxBytes of plain text. A pinned fix
// stays, last: the notices added after it move before it, whole blocks
// before them go, and the blocks are kept, so each provider still
// writes the fix in its own markup and fits it again
// (safetext.FitPinned). When the headline and the fix alone do not
// fit, the plain lines are cut with the fix kept. Any other cut would
// land inside markup: the plain lines are sent.
func cutNote(
	m notification.Message, flat string, maxBytes int, tail pinnedTail,
) notification.Message {
	if tail.fix == 0 {
		m.Note, m.Doc = notification.Truncate(flat, maxBytes), nil
		return m
	}
	doc := fixLast(m.Doc, tail)
	plain := notification.PlainDialect()
	if cut, ok := keepPinned(doc, tail.fix+tail.notices,
		maxBytes); ok {
		m.Doc = cut
		m.Note = notification.RenderBlocks(cut, plain)
		return m
	}
	m.Note = notification.RenderBlocksWithin(doc, plain, maxBytes)
	m.Doc = nil
	return m
}

// pinnedRun counts the pinned blocks doc ends with: its fix.
func pinnedRun(doc []notification.Block) int {
	n := 0
	for n < len(doc) && doc[len(doc)-1-n].Pinned {
		n++
	}
	return n
}

// fixLast is doc with the notices of tail moved before its fix, so the
// pinned fix ends the blocks again.
func fixLast(
	doc []notification.Block, tail pinnedTail,
) []notification.Block {
	notes := len(doc) - tail.notices
	pin := notes - tail.fix
	out := slices.Clone(doc[:pin])
	out = append(out, doc[notes:]...)
	return append(out, doc[pin:notes]...)
}

// keepPinned is doc within limit bytes of plain text: its last tail
// blocks whole (the notices and the pinned fix), and as many of the
// blocks before them as fit, from the top, an ellipsis line marking the
// cut. ok is false when not even the first block fits next to them.
func keepPinned(
	doc []notification.Block, tail, limit int,
) ([]notification.Block, bool) {
	at := len(doc) - tail
	plain := notification.PlainDialect()
	more := notification.Block{Kind: notification.Para,
		Spans: []notification.Span{{Text: "…"}}}
	for keep := at - 1; keep > 0; keep-- {
		cut := append(slices.Clone(doc[:keep]), more)
		cut = append(cut, doc[at:]...)
		if len(notification.RenderBlocks(cut, plain)) <= limit {
			return cut, true
		}
	}
	return nil, false
}
