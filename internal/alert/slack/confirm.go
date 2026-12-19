package slack

import (
	"context"
	"slices"

	slackClient "github.com/slack-go/slack"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

// The fix confirmation (notification.Message.Confirmation) is quiet: it
// never opens a conversation and never posts at top level. It is added
// to the reply that said the incident resolved, by editing that reply,
// which notifies nobody. When that reply is not known (the thread was
// saved before it was kept, or the edit is refused) it is one short reply
// in the incident's thread. With no thread, for an incident only a
// summary carried or whose reopen window ended, it is dropped.

// TakesConfirmations implements delivery's ConfirmationReceiver: only a
// bot with threads on has a thread to add to.
func (s *Slack) TakesConfirmations() bool {
	return !s.compact && !s.threadsOff() &&
		(s.apiClient != nil || s.postBlocksFn != nil)
}

// rememberingTS wraps post so the timestamp of the last message it
// posted is kept in last.
func rememberingTS(post postFunc, last *string) postFunc {
	return func(
		ctx context.Context, blocks *slackClient.Blocks, threadTS string,
	) (string, error) {
		ts, err := post(ctx, blocks, threadTS)
		if err == nil {
			*last = ts
		}
		return ts, err
	}
}

// withResolveReply keeps the reply that said m resolved, so a later
// confirmation can be added to it; any other message of the
// conversation forgets it, as the incident failed again.
func withResolveReply(
	state conversationState, m notification.Message, replyTS string,
) conversationState {
	switch {
	case !m.Resolved():
		state.ResolveTS, state.Resolve = "", nil
	case replyTS != "" && state.Rollup == "":
		state.ResolveTS, state.Resolve = replyTS, &m
	}
	return state
}

// sendConfirmation adds the confirmation m to the resolve of its
// conversation, or replies in its thread, or does nothing.
func (s *Slack) sendConfirmation(
	ctx context.Context, m notification.Message,
) error {
	if !s.TakesConfirmations() {
		return nil
	}
	lock := s.conversationLock(m.Key)
	lock.Lock()
	defer lock.Unlock()
	s.mu.Lock()
	state, ok := s.conversations[m.Key]
	s.mu.Unlock()
	if !ok || state.ThreadTS == "" || state.Rollup != "" ||
		state.expired(s.clockSource.Now()) {
		klog.V(2).InfoS("slack: fix confirmation dropped, no open thread",
			"key", m.Key)
		return nil
	}
	edited, err := s.editResolve(ctx, state, m)
	if err == nil && !edited {
		err = s.replyInThread(ctx, state, m)
	}
	if err != nil {
		return err
	}
	state.ResolveTS, state.Resolve = "", nil
	s.saveConversation(m.Key, state)
	return nil
}

// editResolve appends the confirmation to the stored resolve reply. It
// reports false, with no error, when there is nothing to edit or Slack
// refuses the edit for good, so the confirmation goes as a reply; a
// transient failure is returned so delivery retries.
func (s *Slack) editResolve(
	ctx context.Context, state conversationState, m notification.Message,
) (bool, error) {
	if s.apiClient == nil || state.ResolveTS == "" || state.Resolve == nil {
		return false, nil
	}
	blocks := slices.Concat(noteBlocks(*state.Resolve).BlockSet,
		[]slackClient.Block{textSection(m.NoteText())})
	_, _, _, err := s.apiClient.UpdateMessageContext(ctx,
		s.updateChannel(), state.ResolveTS,
		slackClient.MsgOptionBlocks(capBlocks(blocks)...),
		slackClient.MsgOptionText(escapeMrkdwn(
			fallbackText(*state.Resolve)), false))
	if err == nil {
		return true, nil
	}
	err = wrapSlackRateLimit(err)
	if !transport.IsPermanent(err) && !isStaleThreadError(err) {
		return false, err
	}
	klog.InfoS("slack resolve edit refused; the confirmation is a reply",
		"component", "delivery", "operation", "edit_resolve",
		"provider", s.Name(), "key", m.Key,
		"error", transport.RedactURLError(err))
	return false, nil
}

// replyInThread posts the confirmation into the incident's thread. A
// thread that no longer exists drops it: it never goes to the channel.
func (s *Slack) replyInThread(
	ctx context.Context, state conversationState, m notification.Message,
) error {
	_, err := s.poster(fallbackText(m))(ctx, noteBlocks(m), state.ThreadTS)
	if isStaleThreadError(err) {
		return nil
	}
	return err
}
