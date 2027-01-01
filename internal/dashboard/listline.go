package dashboard

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
)

// rowLine is what an active issue's row says under its title: what is
// wrong, and the log line the issue page proves it with.
type rowLine struct{ text, log string }

// lineFor is the row line of the issue id whose row has the why and
// the fingerprint rev. The text is the why, else the issue page's
// "What's wrong?" sentence; both are the server's own words. A resolved
// issue has none. Cached like the why.
func (s *Server) lineFor(v *incident.View, id, why, rev string) rowLine {
	p := v.Incident(id)
	if p == nil || p.State == incident.Resolved {
		return rowLine{}
	}
	key := whyKey(*p, rev) + "\x00" + why
	text, ok := s.lines.get(id, key)
	if !ok {
		line := s.workOutLine(v, *p, why)
		text = line.text + "\x00" + line.log
		s.lines.put(id, whyEntry{key: key, text: text})
	}
	what, log, _ := strings.Cut(text, "\x00")
	return rowLine{text: what, log: log}
}

func (s *Server) workOutLine(
	v *incident.View, p incident.Incident, why string,
) rowLine {
	c := detailContext{now: s.now.Now(), lookup: v.Incident}
	if m := s.sources.model.Load(); m != nil {
		c.model = *m
	}
	d := buildDetail(p, c)
	out := rowLine{text: why}
	for _, proof := range d.Summary.Proof {
		// A line of another workload's logs does not speak for the
		// row's issue without its source.
		if proof.Kind == "log" && proof.Of == "" {
			out.log, _ = shortText(proof.Detail, maxListWhy)
			break
		}
	}
	if out.text == "" {
		// The row says where on its own line.
		what := strings.ReplaceAll(d.Summary.What,
			" in "+p.Root.Namespace+" ", " ")
		if bare(what) != bare(d.Title) {
			out.text, _ = shortText(what, maxListWhy)
		}
	}
	return out
}
