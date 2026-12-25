package livemsg

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/notification"
)

// Bounds of a kept announcement, so a conversation stays a few KB.
const (
	maxKeptText   = 3000
	maxKeptOutput = 1500
)

// conversation is the message that carries one incident. The JSON form
// is what survives a restart.
type conversation struct {
	ID   string               `json:"id"`
	Root notification.Message `json:"root"`
	// OldID and OldRoot are the message ID took over from when the
	// incident became urgent.
	OldID   string                `json:"oldId,omitempty"`
	OldRoot *notification.Message `json:"oldRoot,omitempty"`
	// ReopenUntil is set after a resolve that may reopen.
	ReopenUntil time.Time `json:"reopenUntil,omitzero"`
}

func (c conversation) expired(now time.Time) bool {
	return !c.ReopenUntil.IsZero() && now.After(c.ReopenUntil)
}

// kept is the part of m needed to show it again.
func kept(m notification.Message) notification.Message {
	out := notification.Message{Marker: m.Marker, Status: m.Status,
		Short: notification.Truncate(m.ShortText(), maxKeptText),
		Note:  notification.Truncate(m.NoteText(), maxKeptText)}
	size := 0
	for _, b := range m.Doc {
		size += len(b.Text())
	}
	if size <= maxKeptText {
		out.Doc = m.Doc
	}
	if len(m.Output) > 0 {
		out.Output = []string{notification.Truncate(
			strings.Join(m.Output, "\n"), maxKeptOutput)}
	}
	return out
}

func (b *Book) get(key string) (conversation, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, ok := b.items[key]
	if ok && c.expired(b.clock.Now()) {
		b.removeLocked(key)
		return conversation{}, false
	}
	return c, ok
}

func (b *Book) save(key string, c conversation) {
	c.Root = kept(c.Root)
	if c.OldRoot != nil {
		old := kept(*c.OldRoot)
		c.OldRoot = &old
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock.Now()
	for k, item := range b.items {
		if item.expired(now) {
			b.removeLocked(k)
		}
	}
	if _, ok := b.items[key]; !ok {
		b.order = append(b.order, key)
	}
	b.items[key] = c
	for len(b.items) > maxConversations {
		b.removeLocked(b.order[0])
	}
}

func (b *Book) forget(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.removeLocked(key)
}

func (b *Book) removeLocked(key string) {
	delete(b.items, key)
	if i := slices.Index(b.order, key); i >= 0 {
		b.order = slices.Delete(b.order, i, i+1)
	}
}

// Snapshot is the state to keep over a restart, by incident key.
func (b *Book) Snapshot() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.clock.Now()
	var out map[string]string
	for key, c := range b.items {
		if c.expired(now) {
			continue
		}
		data, err := json.Marshal(c)
		if err != nil {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[key] = string(data)
	}
	return out
}

// Restore adopts a saved state. A message posted by this run wins, and
// an entry that cannot be read is dropped: its incident's next update is
// a new message.
func (b *Book) Restore(saved map[string]string) {
	keys := make([]string, 0, len(saved))
	for key := range saved {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		var c conversation
		if json.Unmarshal([]byte(saved[key]), &c) != nil || c.ID == "" {
			continue
		}
		if _, live := b.get(key); !live {
			b.save(key, c)
		}
	}
}
