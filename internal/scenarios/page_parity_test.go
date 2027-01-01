package scenarios

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/pipeline"
)

const parityToken = "parity-token"

type oneIncident struct{ view *incident.View }

func (o oneIncident) View() *incident.View { return o.view }

// pageServers are reused: building one compresses every asset, which
// is slow under the race detector.
var pageServers = sync.Pool{New: func() any {
	return dashboard.NewServer(dashboard.Options{Token: parityToken},
		clock.Func(func() time.Time { return parityNow }))
}}

var parityNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// issuePage is the issue page of p as the API serves it.
func issuePage(
	t *testing.T, s *dashboard.Server, p incident.Incident,
) dashboard.IncidentDetail {
	s.SetIncidents(oneIncident{incident.NewView(1,
		[]incident.Incident{p}, nil, 0)})
	req := httptest.NewRequest(http.MethodGet,
		"/api/incidents/"+url.PathEscape(p.ID), nil)
	req.Header.Set("Authorization", "Bearer "+parityToken)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	var out dashboard.IncidentDetail
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Errorf("page of %s: %d %v", p.ID, w.Code, err)
	}
	return out
}

// plainWords is s as lower-case letters and digits only, so quoting and
// line breaks do not count.
func plainWords(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// missingFromPage lists the sentences and commands of the announcement
// m that the page does not carry.
func missingFromPage(
	m notification.Message, page dashboard.IncidentDetail,
) []string {
	if m.Opening != nil {
		m = *m.Opening
	}
	var said, commands strings.Builder
	if page.Summary != nil && page.Summary.Said != nil {
		for _, l := range page.Summary.Said.Lines {
			said.WriteString(l.Text + " ")
			commands.WriteString(l.Text + "\n")
		}
	}
	for _, s := range page.FixSteps {
		commands.WriteString(s.Command + "\n")
	}
	have := plainWords(said.String())
	var out []string
	note := strings.TrimPrefix(m.Note, m.Marker)
	for _, line := range strings.Split(note, "\n") {
		for _, part := range strings.SplitAfter(line, ". ") {
			if w := plainWords(part); !strings.Contains(have, w) {
				out = append(out, part)
			}
		}
	}
	for _, s := range m.Steps {
		if s.Command != "" &&
			!strings.Contains(commands.String(), s.Command) {
			out = append(out, s.Command)
		}
	}
	return out
}

// pageParity compares, at every message of a scenario's replay that
// says what is wrong, the issue page with that message.
func pageParity(t *testing.T, dir, name string) {
	_, _, result := replayScenario(t, dir, name)
	server := pageServers.Get().(*dashboard.Server)
	defer pageServers.Put(server)
	for i, m := range result.Messages {
		d := result.Decisions[i]
		// A resolve keeps the account of what failed; its own words
		// (recovery, how long) are the page's timeline and end.
		// A summary lists several issues and has a page of its own for
		// none.
		if d.Action == incident.Resolve || m.IsSummary() {
			continue
		}
		// What the pipeline stores on the incident for this message.
		p := d.Incident
		p.Steps = pipeline.FixSteps(m, p)
		p.Said = incident.Account{Lines: pipeline.Said(m, p)}
		if gone := missingFromPage(m, issuePage(t, server, p)); len(
			gone) > 0 {
			t.Errorf("%s: the page lacks %q", d.Reason, gone)
		}
	}
}

// The issue page carries every fact its alert carries: cause, change
// and author, quoted error, fix, command and proof.
func TestScenarioIssuePageCarriesTheMessage(t *testing.T) {
	t.Parallel()
	for dir, list := range map[string][]scenario{
		labelledDir: library(), heldoutDir: heldoutLibrary(),
	} {
		for _, s := range list {
			name := s.expect.Name
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				pageParity(t, dir, name)
			})
		}
	}
}
