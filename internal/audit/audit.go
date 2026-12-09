package audit

import (
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"

	"k8s.io/klog/v2"
)

// Action is what a decision did to an incident's conversation.
type Action string

// Actions. The strings are stable: people grep audit logs for them.
const (
	ActionCreate   Action = "create"
	ActionUpdate   Action = "update"
	ActionResolved Action = "resolved"
	// ActionSummary is a message about several incidents at once, such
	// as a roll-up, a startup summary or a digest. It has no incident
	// and no root; DecisionReason says which kind it is.
	ActionSummary Action = "summary"
)

// Cause states.
const (
	// CauseKnown names a root cause other than the failing object.
	CauseKnown = "known"
	// CauseSelf blames the failing object itself, which tells the reader
	// nothing new.
	CauseSelf = "self"
	// CauseUnknown has no explanation.
	CauseUnknown = "unknown"
)

// Entry is one audit line.
type Entry struct {
	Timestamp time.Time `json:"ts"`
	Action    Action    `json:"action"`
	Incident  string    `json:"incident"`
	Namespace string    `json:"namespace,omitempty"`
	// Reason lists the reasons of the failures that hold when the
	// message was written (a resolve: those it resolved).
	Reason string `json:"reason,omitempty"`
	// RoutedReasons lists the reasons the message was routed with, when
	// they are more than Reason: an update keeps routing on what earlier
	// messages named, so it reaches the same providers.
	RoutedReasons string `json:"routedReasons,omitempty"`
	Severity      string `json:"severity,omitempty"`
	Root          string `json:"root,omitempty"`
	// Subject is what people were told the incident is about, when it
	// is not the root: a root that moved since the announcement keeps
	// Root as it is now, and Subject says what the messages name.
	Subject string `json:"subject,omitempty"`
	// Tier is how loudly the message was delivered: page, notify or
	// digest.
	Tier          string `json:"tier,omitempty"`
	Revision      int    `json:"revision,omitempty"`
	AffectedCount int    `json:"affectedCount,omitempty"`
	CauseState    string `json:"causeState,omitempty"`
	RootCause     string `json:"rootCause,omitempty"`
	Confidence    string `json:"confidence,omitempty"`
	// Evidence lists the checks the investigation ran as "check:status"
	// (Pro), and ReadSteps counts the message's read-only commands, so a
	// reader can see that kwatch ran a read instead of asking for it.
	Evidence  []string `json:"evidence,omitempty"`
	ReadSteps int      `json:"readSteps,omitempty"`
	// Steps are the steps the message suggested, redacted and bounded
	// (StepRecord), so a reader can see later what people were told to
	// run. StepsMore counts those left out of Steps by its bound.
	Steps     []StepRecord `json:"steps,omitempty"`
	StepsMore int          `json:"stepsMore,omitempty"`
	// DecisionReason explains why the manager sent this message.
	DecisionReason string `json:"decisionReason,omitempty"`
	// ContentHash fingerprints the announced content; an update with the
	// same hash as the previous message repeated it.
	ContentHash string `json:"contentHash,omitempty"`
	// Previous is the resolved incident this one repeats, when linked.
	Previous string `json:"previous,omitempty"`
	// Into is the incident a resolved one moved into: superseded by
	// it, handed over to it or merged into it. Additive.
	Into string `json:"into,omitempty"`
	// Considered lists the other causes the solver weighed, best first,
	// as "root (row, confidence)", so a reader can see what was ruled
	// out without the solver's full trace.
	Considered []string `json:"considered,omitempty"`
	// Delivery says how the decision reaches people when not as a message
	// of its own: "digest", "roll-up", "startup summary" or "joint recovery"
	// when that message carries it, "unannounced" when nobody receives it (a
	// resolve of an incident that never paged or spoke, a close or reopen
	// without a decision, the daily open list), "dropped" when
	// the digest took it in and left it out, "paging" when only
	// alert-tracking providers receive it, "chat" for a resolve the
	// paging providers skip. Empty for an ordinary message.
	Delivery string `json:"delivery,omitempty"`
	// DeliveryNote says why a decision was dropped: the rule of the
	// digest tier that left it out.
	DeliveryNote string `json:"deliveryNote,omitempty"`
	// Opened, Ongoing, Resolved and Risks count what a digest listed:
	// incidents that opened in its window, problems told before that
	// are still failing, earlier ones that resolved, and configuration
	// risks.
	Opened   int `json:"opened,omitempty"`
	Ongoing  int `json:"ongoing,omitempty"`
	Resolved int `json:"resolved,omitempty"`
	Risks    int `json:"risks,omitempty"`
	// Items names the first incidents a digest listed as "id: title",
	// bounded; the counts above say how many there were in all.
	Items []string `json:"items,omitempty"`
	// Lines is how many lines the digest rendered; Summaries are its
	// grouped, unchanged and wake-up lines, bounded.
	Lines     int      `json:"lines,omitempty"`
	Summaries []string `json:"summaries,omitempty"`
	// Open lists the IDs of every open incident that has audit lines,
	// sorted and bounded, on the daily "open incidents" line; OpenCount
	// says how many there are in all. Additive.
	Open      []string `json:"open,omitempty"`
	OpenCount int      `json:"openCount,omitempty"`
	// Level and Message make the line readable in log tools: Level is
	// info, warning or error by the tier, Message one short sentence
	// built from the fields above. Both are additive; readers of older
	// lines see them empty.
	Level   string `json:"level,omitempty"`
	Message string `json:"message,omitempty"`
}

// Carried reports whether a Delivery value names a decision that people
// do not receive as a message of its own: a carrier message holds it, or
// nobody gets it. The carrier message is an entry of its own, so counting
// the carried ones too would count the same message again.
func Carried(delivery string) bool {
	switch delivery {
	case "digest", "roll-up", "startup summary", "restored summary",
		"joint recovery", "unannounced", "dropped":
		return true
	}
	return false
}

// Config selects where entries go.
type Config struct {
	Enabled bool
	// Output is "stdout" or a file path.
	Output string
}

// Logger writes entries as JSON lines. The zero value and a disabled
// logger discard everything.
type Logger struct {
	mu     sync.Mutex
	enc    *json.Encoder
	closer io.Closer
}

// NewLogger opens the configured output. A file that cannot be opened
// falls back to stdout so the audit trail is not silently lost.
func NewLogger(cfg Config) *Logger {
	if !cfg.Enabled {
		return &Logger{}
	}
	var writer io.Writer = os.Stdout
	l := &Logger{}
	if cfg.Output != "" && cfg.Output != "stdout" {
		f, err := openRotatingFile(cfg.Output, maxAuditFileBytes)
		if err != nil {
			klog.ErrorS(err, "failed to open audit log file, using stdout",
				"component", "audit", "path", cfg.Output)
		} else {
			writer, l.closer = f, f
		}
	}
	l.enc = json.NewEncoder(writer)
	return l
}

// Record writes one entry.
func (l *Logger) Record(entry Entry) {
	if l == nil || l.enc == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.enc.Encode(entry); err != nil {
		klog.ErrorS(err, "failed to write audit log entry",
			"component", "audit")
	}
}

// AlertLine is the audit line of one Alertmanager alert. Object and
// Incident are null when there is none.
type AlertLine struct {
	Timestamp   time.Time `json:"ts"`
	Event       string    `json:"event"`
	Fingerprint string    `json:"fingerprint"`
	Status      string    `json:"status"`
	Object      *string   `json:"object"`
	Result      string    `json:"result"`
	Incident    *string   `json:"incident"`
}

// AlertEvent is the Event of an AlertLine.
const AlertEvent = "alertmanager.alert"

// RecordAlert writes one alert line.
func (l *Logger) RecordAlert(line AlertLine) {
	if l == nil || l.enc == nil {
		return
	}
	line.Event = AlertEvent
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.enc.Encode(line); err != nil {
		klog.ErrorS(err, "failed to write audit log entry",
			"component", "audit")
	}
}

// Close releases a file output.
func (l *Logger) Close() error {
	if l == nil || l.closer == nil {
		return nil
	}
	return l.closer.Close()
}
