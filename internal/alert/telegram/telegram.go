package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alert/livemsg"
	"github.com/abahmed/kwatch/internal/alert/safetext"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

// telegramTextLimit is Telegram's maximum message length. Escaping and the
// output block can push a delivered Note past it.
const telegramTextLimit = 4096

const (
	telegramAPIURL   = "https://api.telegram.org/bot%s/sendMessage"
	telegramEditURL  = "https://api.telegram.org/bot%s/editMessageText"
	telegramGetMeURL = "https://api.telegram.org/bot%s/getMe"
)

func maskString(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return s[:4] + strings.Repeat("*", len(s)-4)
}

type telegramPayload struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
	// MessageID is the message an edit rewrites.
	MessageID int64 `json:"message_id,omitempty"`
	// Reply names the incident's earlier message.
	Reply *telegramReply `json:"reply_parameters,omitempty"`
}

type telegramReply struct {
	MessageID int64 `json:"message_id"`
	// Anyway sends the message even when the other one was deleted.
	Anyway bool `json:"allow_sending_without_reply"`
}

type Telegram struct {
	sender transport.Sender
	token  string
	chatId string
	url    string
	// editURL is the method that rewrites a message.
	editURL string
	// live keeps one message per incident.
	live *livemsg.Book

	// reference for general app configuration
	clusterName string
	clockSource clock.Clock
}

// NewTelegram returns a new Telegram object

func NewTelegram(
	config map[string]interface{},
	clusterName string,
	dependencies transport.Dependencies,
) *Telegram {
	token, ok := config["token"].(string)
	if !ok || len(token) == 0 {
		klog.InfoS("initializing telegram with empty token")
		return nil
	}

	chatId, ok := config["chatId"].(string)
	if !ok || len(chatId) == 0 {
		klog.InfoS("initializing telegram with empty chat_id")
		return nil
	}

	klog.InfoS(
		"initializing telegram",
		"token", maskString(token),
		"chatId", maskString(chatId))

	// returns a new telegram object
	return &Telegram{
		sender:      transport.NewSender(dependencies),
		token:       token,
		chatId:      chatId,
		url:         telegramAPIURL,
		editURL:     telegramEditURL,
		live:        livemsg.NewBook(dependencies.Clock),
		clusterName: clusterName,
		clockSource: clock.Require(dependencies.Clock),
	}
}

// Name returns name of the provider
func (t *Telegram) Name() string {
	return "Telegram"
}

// Verify checks credentials via Telegram getMe API.
func (t *Telegram) Verify(ctx context.Context) error {
	url := fmt.Sprintf(telegramGetMeURL, t.token)
	_, err := t.sender.Send(ctx, transport.Request{
		Provider: "Telegram",
		Method:   "GET",
		URL:      url,
	})
	return err
}

// SendIncident sends the incident narrative in Telegram's HTML parse
// mode. Every event-derived character is HTML-escaped; the application
// output follows in a code block.
func (t *Telegram) SendIncident(
	ctx context.Context, m notification.Message,
) error {
	klog.V(4).InfoS("sending incident to telegram",
		"conversation", m.Key, "revision", m.Revision)
	return t.live.Deliver(ctx, t, m)
}

// SendMessage sends a plain operator message without a parse mode.
func (t *Telegram) SendMessage(ctx context.Context, msg string) error {
	klog.V(4).InfoS(
		"sending message to telegram",
		"messageLength", len(msg),
	)
	_, err := t.call(ctx, t.url, telegramPayload{
		ChatID: t.chatId,
		Text:   notification.Truncate(msg, telegramTextLimit),
	})
	return err
}

// incidentText is the escaped narrative followed by the output in a code
// block, within limit bytes. Each part is cut before the fences are added,
// so a long message can never lose its closing fence and break parsing.
// The output gets at most half of the limit; the narrative comes first.
func incidentText(m notification.Message, limit int) string {
	d := notification.HTMLDialect(notification.NeutralizeTelegramMentions,
		false)
	const sep = "\n\n"
	if safetext.Pinned(m.Doc) {
		return safetext.FitPinned(m, d, sep, limit)
	}
	if len(m.Output) == 0 {
		return m.RenderWithin(d, limit)
	}
	output := strings.Join(m.Output, "\n")
	// The output gets at most half of the limit; the narrative comes
	// first and is cut by whole lines, so no tag is ever cut open.
	budget := max(0, min(len(output), limit/2))
	note := m.RenderWithin(d, limit-budget-len("<pre></pre>")-len(sep))
	for {
		block := d.Fence(notification.NeutralizeTelegramMentions(
			notification.Truncate(output, budget)))
		if len(note)+len(sep)+len(block) <= limit || budget <= 0 {
			return note + sep + block
		}
		budget = budget * 3 / 4
	}
}

// call posts payload to one method of the bot API.
func (t *Telegram) call(
	ctx context.Context, method string, payload telegramPayload,
) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return t.sender.Send(ctx, transport.Request{
		Provider: "Telegram",
		URL:      fmt.Sprintf(method, t.token),
		Body:     body,
		// Telegram reports the back-off in the JSON body, not the header.
		RetryAfterFromBody: retryAfter,
	})
}

// retryAfter is the wait Telegram asks for in the body of a 429.
func retryAfter(body []byte) time.Duration {
	var p struct {
		Parameters *struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(body, &p) == nil && p.Parameters != nil &&
		p.Parameters.RetryAfter > 0 {
		return time.Duration(p.Parameters.RetryAfter) * time.Second
	}
	return 0
}
