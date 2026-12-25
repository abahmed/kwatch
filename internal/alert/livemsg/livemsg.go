package livemsg

import (
	"context"
	"hash/fnv"
	"sync"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

const (
	lockStripes = 64
	// maxConversations bounds the kept incidents; past it the oldest
	// goes, and its next update is a message of its own.
	maxConversations = 1000
)

// View is what an incident's message shows: the announcement under the
// current status, and the latest update once there is one.
type View struct {
	Root   notification.Message
	Latest *notification.Message
}

// Channel posts and edits the messages of one chat.
type Channel interface {
	// Post sends a new message and returns its ID; replyTo names the
	// incident's earlier message, empty when there is none.
	Post(ctx context.Context, v View, replyTo string) (string, error)
	// Edit rewrites a message in place, which notifies nobody.
	Edit(ctx context.Context, id string, v View) error
}

// Book remembers the message of each open incident.
type Book struct {
	clock clock.Clock
	locks [lockStripes]sync.Mutex

	mu    sync.Mutex
	off   bool
	items map[string]conversation
	order []string
}

// NewBook returns an empty Book.
func NewBook(now clock.Clock) *Book {
	return &Book{clock: clock.Require(now), items: map[string]conversation{}}
}

// Disable makes every message a new one, and keeps nothing.
func (b *Book) Disable() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.off = true
}

func (b *Book) disabled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.off
}

// Deliver shows m in the chat. The first message of an incident is
// posted; an update or a resolve edits it. Two updates are worth a
// notification and are posted as new messages that take over from the
// first: the incident became urgent, or failed again after its resolve.
// Each step is one request, or repeats safely, so a retry of a failed
// delivery never posts twice.
func (b *Book) Deliver(
	ctx context.Context, ch Channel, m notification.Message,
) error {
	if b == nil || m.Key == "" || m.IsInformational() ||
		m.IsSummary() || b.disabled() {
		_, err := ch.Post(ctx, View{Root: m}, "")
		return err
	}
	lock := &b.locks[stripe(m.Key)]
	lock.Lock()
	defer lock.Unlock()
	c, known := b.get(m.Key)
	if !known {
		return b.open(ctx, ch, m, conversation{})
	}
	if !m.Resolved() && (m.RaisesPage || !c.ReopenUntil.IsZero()) {
		return b.open(ctx, ch, m, c)
	}
	return b.update(ctx, ch, m, c)
}

// open posts m as the incident's message, following the one before.
func (b *Book) open(
	ctx context.Context, ch Channel, m notification.Message,
	before conversation,
) error {
	id, err := ch.Post(ctx, View{Root: m}, before.ID)
	if err != nil {
		return err
	}
	if m.Resolved() || id == "" {
		b.forget(m.Key)
		return nil
	}
	next := conversation{ID: id, Root: m,
		OldID: before.OldID, OldRoot: before.OldRoot}
	if before.ReopenUntil.IsZero() && before.ID != "" {
		// The earlier message still says the incident is open: the
		// resolve closes both.
		next.OldID, next.OldRoot = before.ID, &before.Root
	}
	b.save(m.Key, next)
	return nil
}

// update edits the incident's message. A message that is gone, or can no
// longer be edited, is replaced by a new one, so nothing is lost.
func (b *Book) update(
	ctx context.Context, ch Channel, m notification.Message,
	c conversation,
) error {
	root := c.Root.WithStatus(m)
	err := ch.Edit(ctx, c.ID, View{Root: root, Latest: &m})
	switch {
	case err == nil:
	case transport.IsPermanent(err):
		klog.InfoS("chat message edit refused; posting a new one",
			"component", "delivery", "operation", "edit_message",
			"key", m.Key, "error", transport.RedactURLError(err))
		c.ID, c.Root = "", m
		return b.open(ctx, ch, m, c)
	default:
		return err
	}
	if m.Resolved() {
		if err := closeOld(ctx, ch, m, c); err != nil {
			return err
		}
	}
	c.Root = root
	b.keep(m, c)
	return nil
}

// closeOld marks the message an urgent one took over from as resolved.
func closeOld(
	ctx context.Context, ch Channel, m notification.Message,
	c conversation,
) error {
	if c.OldID == "" || c.OldRoot == nil {
		return nil
	}
	err := ch.Edit(ctx, c.OldID,
		View{Root: c.OldRoot.WithStatus(m), Latest: &m})
	if err != nil && !transport.IsPermanent(err) {
		return err
	}
	return nil
}

// keep saves the conversation after an edit; a resolve that may reopen
// keeps it until then, any other forgets it.
func (b *Book) keep(m notification.Message, c conversation) {
	c.ReopenUntil = time.Time{}
	if m.Resolved() {
		if m.ReopenWithin <= 0 {
			b.forget(m.Key)
			return
		}
		c.OldID, c.OldRoot = "", nil
		c.ReopenUntil = b.clock.Now().Add(m.ReopenWithin)
	}
	b.save(m.Key, c)
}

func stripe(key string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return h.Sum32() % lockStripes
}
