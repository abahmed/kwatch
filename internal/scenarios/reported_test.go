package scenarios

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// reported is one incident people heard about, in its final state. Tier
// is the loudest tier it reached, not its final one: a page that was
// later held to notify still paged.
type reported struct {
	ID    string
	Root  string
	Cause *rootcause.CauseRecord
	Tier  incident.Tier
	// First is when people first heard about it.
	First time.Time
	// Note is the last message of its own that was not a recovery;
	// empty when the incident was only listed in a digest or roll-up.
	Note string
}

// confidence is the stated confidence of the cause; zero without one.
func (r reported) confidence() float64 {
	if r.Cause == nil {
		return 0
	}
	return r.Cause.Score
}

// lastNote is the text of the last message of the incident's own
// conversation that does not report a recovery.
func lastNote(result replay.Result, id string) string {
	note := ""
	for _, m := range result.Messages {
		if m.Key == id && !m.Resolved() {
			note = m.Note
		}
	}
	return note
}

// causeNotFoundWords are the sentences that say no cause is known.
var causeNotFoundWords = []string{
	"Cause not found yet", "The cause is not clear yet",
}

// markSelf sets the scorecard's self-rooted fields on a case matched to
// the incident (see scorecard.Case.Self). A self case is one whose
// labelled root is the failing entity itself and the engine agreed: the
// root is right and no cause outside it was stated. The label is what
// says no cause outside it exists, so an outside candidate the engine
// weighed and dropped (incident.Incident.CauseUnclear) does not move
// the case to the upstream group: dropping it was right. What its own
// message says is read from the message text. Whether the cause is one
// a message words as no cause is the composer's own test.
func (r reported) markSelf(c *scorecard.Case) {
	c.ClassStated = strings.Contains(r.Note, compose.LikelyCausePrefix)
	c.SaysNoCause = compose.SaysNoCause(r.Cause)
	if r.Cause != nil || !c.Correct {
		return
	}
	c.Self = true
	if r.Note == "" {
		return
	}
	notFound := false
	for _, words := range causeNotFoundWords {
		notFound = notFound || strings.Contains(r.Note, words)
	}
	c.Concrete = !notFound || strings.Contains(r.Note, `"`)
	c.StatesState = !notFound && !c.ClassStated
}
