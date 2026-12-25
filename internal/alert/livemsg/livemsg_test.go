package livemsg

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

var epoch = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

// fakeChat records each request as a short line.
type fakeChat struct {
	calls   []string
	editErr error
	views   []View
}

func (f *fakeChat) Post(
	_ context.Context, v View, replyTo string,
) (string, error) {
	f.calls = append(f.calls, "post "+v.Root.Short+" re:"+replyTo)
	f.views = append(f.views, v)
	return fmt.Sprintf("m%d", len(f.calls)), nil
}

func (f *fakeChat) Edit(_ context.Context, id string, v View) error {
	f.calls = append(f.calls, "edit "+id+" "+v.Latest.Short)
	f.views = append(f.views, v)
	return f.editErr
}

func (f *fakeChat) want(t *testing.T, calls ...string) {
	t.Helper()
	if !slices.Equal(f.calls, calls) {
		t.Fatalf("calls = %q\nwant %q", f.calls, calls)
	}
}

func message(short string, status notification.Status) notification.Message {
	return notification.Message{Key: "k", Short: short, Note: short,
		Status: status}
}

var (
	opening = message("🔴 api fails", notification.StatusCritical)
	update  = message("🔴 api still fails", notification.StatusCritical)
	resolve = message("✅ api is back", notification.StatusResolved)
)

func deliver(
	t *testing.T, b *Book, ch Channel, all ...notification.Message,
) {
	t.Helper()
	for _, m := range all {
		if err := b.Deliver(context.Background(), ch, m); err != nil {
			t.Fatalf("%s: %v", m.Short, err)
		}
	}
}

func bookAt(now *time.Time) *Book {
	return NewBook(clock.Func(func() time.Time { return *now }))
}

func TestAnIncidentIsOneMessage(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	deliver(t, b, chat, opening, update, resolve)
	chat.want(t, "post 🔴 api fails re:", "edit m1 🔴 api still fails",
		"edit m1 ✅ api is back")
	last := chat.views[2].Root
	if last.Status != notification.StatusResolved ||
		last.Short != "✅ api fails" {
		t.Errorf("the announcement shows %q", last.Short)
	}
	if b.Snapshot() != nil {
		t.Error("a closed incident is still kept")
	}
}

func TestAnUrgentUpdateIsANewMessageAndBothClose(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	urgent := update
	urgent.RaisesPage = true
	deliver(t, b, chat, opening, urgent, resolve)
	chat.want(t, "post 🔴 api fails re:", "post 🔴 api still fails re:m1",
		"edit m2 ✅ api is back", "edit m1 ✅ api is back")
}

func TestAFailureWithinTheReopenWindowIsANewMessage(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	held := resolve
	held.ReopenWithin = time.Hour
	deliver(t, b, chat, opening, held)
	now = now.Add(time.Minute)
	deliver(t, b, chat, update, resolve)
	chat.want(t, "post 🔴 api fails re:", "edit m1 ✅ api is back",
		"post 🔴 api still fails re:m1", "edit m3 ✅ api is back")
}

func TestAfterTheReopenWindowTheIncidentIsNew(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	held := resolve
	held.ReopenWithin = time.Hour
	deliver(t, b, chat, opening, held)
	now = now.Add(2 * time.Hour)
	deliver(t, b, chat, opening)
	chat.want(t, "post 🔴 api fails re:", "edit m1 ✅ api is back",
		"post 🔴 api fails re:")
}

func TestADeletedMessageIsReplaced(t *testing.T) {
	now := epoch
	chat := &fakeChat{editErr: transport.Permanent(errors.New("gone"))}
	b := bookAt(&now)
	deliver(t, b, chat, opening, update)
	chat.want(t, "post 🔴 api fails re:", "edit m1 🔴 api still fails",
		"post 🔴 api still fails re:")
	chat.editErr = nil
	deliver(t, b, chat, resolve)
	if got := chat.calls[3]; got != "edit m3 ✅ api is back" {
		t.Errorf("the resolve went to %q", got)
	}
}

func TestAFailedEditIsRetriedAsAnEdit(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	deliver(t, b, chat, opening)
	chat.editErr = errors.New("timeout")
	if b.Deliver(context.Background(), chat, update) == nil {
		t.Fatal("the failure was hidden from the retry")
	}
	chat.editErr = nil
	deliver(t, b, chat, update)
	chat.want(t, "post 🔴 api fails re:", "edit m1 🔴 api still fails",
		"edit m1 🔴 api still fails")
}

func TestARestartKeepsTheMessage(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	deliver(t, b, chat, opening)
	next := bookAt(&now)
	next.Restore(b.Snapshot())
	next.Restore(map[string]string{"broken": "{"})
	deliver(t, next, chat, resolve)
	chat.want(t, "post 🔴 api fails re:", "edit m1 ✅ api is back")
}

func TestDisabledEveryMessageIsItsOwn(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	b.Disable()
	deliver(t, b, chat, opening, resolve)
	chat.want(t, "post 🔴 api fails re:", "post ✅ api is back re:")
}

func TestKeptIncidentsAreBounded(t *testing.T) {
	now, chat := epoch, &fakeChat{}
	b := bookAt(&now)
	for i := range maxConversations + 5 {
		m := opening
		m.Key = fmt.Sprint(i)
		deliver(t, b, chat, m)
	}
	if n := len(b.Snapshot()); n != maxConversations {
		t.Errorf("%d incidents kept", n)
	}
}
