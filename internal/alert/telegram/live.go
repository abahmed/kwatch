package telegram

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/alert/livemsg"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

// An incident is one Telegram message, edited as it changes
// (livemsg.Book); an edit notifies nobody.

// updateRoom is the share of the message kept for the latest update.
const updateRoom = telegramTextLimit / 3

// Post implements livemsg.Channel.
func (t *Telegram) Post(
	ctx context.Context, v livemsg.View, replyTo string,
) (string, error) {
	payload := t.incidentPayload(v)
	if id, err := strconv.ParseInt(replyTo, 10, 64); err == nil {
		payload.Reply = &telegramReply{MessageID: id, Anyway: true}
	}
	body, err := t.call(ctx, t.url, payload)
	if err != nil {
		return "", err
	}
	var sent struct {
		Result struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if json.Unmarshal(body, &sent) != nil || sent.Result.MessageID == 0 {
		// It was sent; only its later edits are not possible.
		return "", nil
	}
	return strconv.FormatInt(sent.Result.MessageID, 10), nil
}

// Edit implements livemsg.Channel.
func (t *Telegram) Edit(
	ctx context.Context, id string, v livemsg.View,
) error {
	payload := t.incidentPayload(v)
	message, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return transport.Permanent(err)
	}
	payload.MessageID = message
	_, err = t.call(ctx, t.editURL, payload)
	if unchanged(err) {
		return nil
	}
	return err
}

// unchanged reports the refusal of an edit that changes nothing: a
// retry of one that arrived.
func unchanged(err error) bool {
	const badRequest = 400
	code, ok := transport.StatusOf(err)
	return ok && code == badRequest &&
		strings.Contains(err.Error(), "message is not modified")
}

func (t *Telegram) incidentPayload(v livemsg.View) telegramPayload {
	return telegramPayload{ChatID: t.chatId, ParseMode: "HTML",
		Text: viewText(v)}
}

// viewText is the announcement, then the latest update below it.
func viewText(v livemsg.View) string {
	if v.Latest == nil {
		return incidentText(v.Root, telegramTextLimit)
	}
	const sep = "\n\n"
	latest := incidentText(*v.Latest, updateRoom)
	return incidentText(v.Root,
		telegramTextLimit-len(latest)-len(sep)) + sep + latest
}

// DisableThreads implements api.ThreadSwitch: every update is a message
// of its own.
func (t *Telegram) DisableThreads() { t.live.Disable() }

// SnapshotThreads implements delivery.ThreadStateProvider.
func (t *Telegram) SnapshotThreads() map[string]string {
	return t.live.Snapshot()
}

// RestoreThreads implements delivery.ThreadStateProvider.
func (t *Telegram) RestoreThreads(saved map[string]string) {
	t.live.Restore(saved)
}

// incidentBody is the request that announces m.
func (t *Telegram) incidentBody(m notification.Message) string {
	body, err := json.Marshal(t.incidentPayload(livemsg.View{Root: m}))
	if err != nil {
		return ""
	}
	return string(body)
}
