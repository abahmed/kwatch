package delivery

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/delivery/providertest"
)

// A message too long for a provider whose fix is pinned keeps the fix
// through delivery's cut: whole blocks before it go, the fix stays, and
// the blocks are kept, so the provider still writes it in its own
// markup and fits it again (safetext.FitPinned). The plain text stays
// within the provider's limit.
func TestDeliveryCutKeepsThePinnedFix(t *testing.T) {
	for _, p := range []string{"telegram", "googlechat", "rocketchat",
		"ntfy", "wecom", "threema", "discord", "webex"} {
		limit := defaultMaxBytes(p)
		for _, level := range []int{2, 3} {
			m := providertest.CutLevel(level, limit)
			if len(m.NoteText()) <= limit {
				t.Fatalf("%s level %d: the message fits; nothing is cut",
					p, level)
			}
			out := prepareIncident(m, nil, "", limit)
			text := out.NoteText()
			if !strings.Contains(text, providertest.FixCommand) {
				t.Errorf("%s level %d: delivery cut the pinned fix",
					p, level)
			}
			if len(text) > limit {
				t.Errorf("%s level %d: %d bytes over the limit %d", p,
					level, len(text), limit)
			}
			if len(out.Doc) == 0 || !out.Doc[len(out.Doc)-1].Pinned {
				t.Errorf("%s level %d: the blocks were dropped", p, level)
			}
		}
	}
}

// When the headline and the fix alone do not fit, the plain text is cut
// with the fix kept, and the headline is what gives way.
func TestDeliveryCutKeepsTheFixWhenTheHeadlineIsLong(t *testing.T) {
	limit := defaultMaxBytes("telegram")
	m := providertest.CutLevel(5, limit)
	out := prepareIncident(m, nil, "", limit)
	if !strings.Contains(out.NoteText(), providertest.FixCommand) {
		t.Errorf("the fix was cut:\n%s", out.NoteText())
	}
	if len(out.NoteText()) > limit {
		t.Errorf("%d bytes over the limit %d", len(out.NoteText()), limit)
	}
}

// A message whose fix is not pinned is cut as plain lines, as before.
func TestDeliveryCutOfAnUnpinnedMessageSendsPlainLines(t *testing.T) {
	m := providertest.CutLevel(3, 600)
	for i := range m.Doc {
		m.Doc[i].Pinned = false
	}
	out := prepareIncident(m, nil, "", 600)
	if out.Doc != nil {
		t.Errorf("the blocks of an unpinned cut were kept")
	}
	if len(out.NoteText()) > 600 {
		t.Errorf("%d bytes over the limit", len(out.NoteText()))
	}
}

// A message sent through the fallback ends with a notice after its fix.
// Cut to fit, it still keeps the fix whole and last, so the provider can
// fit it again, and the notice stays, before the fix.
func TestDeliveryCutKeepsThePinnedFixThroughAFallback(t *testing.T) {
	for _, p := range []string{"telegram", "threema", "discord"} {
		limit := defaultMaxBytes(p)
		out := prepareIncident(providertest.CutLevel(2, limit), nil,
			"service-a", limit)
		text := out.NoteText()
		if !strings.Contains(text, providertest.FixCommand) {
			t.Errorf("%s: the fallback notice cost the fix", p)
		}
		if len(text) > limit {
			t.Errorf("%s: %d bytes over the limit %d", p, len(text), limit)
		}
		if !strings.Contains(text, "fallback because service-a failed") {
			t.Errorf("%s: the fallback notice was dropped", p)
		}
		if len(out.Doc) == 0 || !out.Doc[len(out.Doc)-1].Pinned {
			t.Errorf("%s: the fix is not last", p)
		}
	}
}
