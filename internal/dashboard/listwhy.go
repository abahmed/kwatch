package dashboard

import (
	"sync"

	"github.com/abahmed/kwatch/internal/incident"
)

// maxListWhy bounds the why a list row or an Overview row carries: one
// short muted line under the title. The issue page says it whole.
const maxListWhy = 140

// whyCache remembers the short why of each issue by the fingerprint
// of what it is worked out from (whyKey), so a poll of an unchanged
// page works nothing out again. The list's why has one source,
// listWhy: the issue page never replaces it, so opening a page changes
// no row and no list ETag. Two generations, like textCache.
type whyCache struct {
	mu   sync.Mutex
	cur  map[string]whyEntry
	prev map[string]whyEntry
}

// whyEntry is the why of one issue at one whyKey.
type whyEntry struct {
	key  string
	text string
}

// get is the why held for id at key.
func (c *whyCache) get(id, key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.cur[id]
	if !ok {
		if e, ok = c.prev[id]; ok {
			c.store(id, e)
		}
	}
	return e.text, ok && e.key == key
}

// put keeps e for id.
func (c *whyCache) put(id string, e whyEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store(id, e)
}

// store puts e in the current generation, starting a new one when it
// is full. The caller holds mu.
func (c *whyCache) store(id string, e whyEntry) {
	if c.cur == nil || len(c.cur) >= maxCachedTexts {
		c.prev = c.cur
		c.cur = make(map[string]whyEntry)
	}
	c.cur[id] = e
}

// listWhy is the short why of p for a list row: the issue page's Why?
// sentence (whyText, the same source) worked out from the incident
// alone, cut to one line. "" while kwatch knows no cause: a row then
// says nothing rather than kwatch's own internal wording.
func listWhy(p incident.Incident, red func(string) string) string {
	if p.Cause == nil {
		return ""
	}
	item := toListItemWith(p, red)
	item.RootCause = namedText(p, causeText(p), red)
	d := IncidentDetail{IncidentListItem: item,
		FullTitle:        namedText(p, groupTitle(p, p.FullTitle()), red),
		CapturedLogLines: mapTexts(p.Facts, red), memoryKill: memoryKillOf(p)}
	return shortWhy(whyText(&d, p).Text, item.Title)
}

// shortWhy cuts a why to one line; "" when it only says the title.
func shortWhy(why, title string) string {
	if why == "" || why == title {
		return ""
	}
	out, _ := shortText(why, maxListWhy)
	return out
}

func mapTexts(lines []string, red func(string) string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, red(l))
	}
	return out
}

// rowWords fills the words of the list row item.
func (s *Server) rowWords(v *incident.View, item *IncidentListItem) {
	rev := item.Rev
	item.Why = s.whyFor(v, item.ID, rev)
	line := s.lineFor(v, item.ID, item.Why, rev)
	item.Line, item.LogLine = line.text, line.log
}

// whyFor is the short why of the issue id whose list row has the
// fingerprint rev: the cached one while nothing listWhy reads changed
// (whyKey), else worked out again from the view's incident.
func (s *Server) whyFor(v *incident.View, id, rev string) string {
	p := v.Incident(id)
	if p == nil || p.Cause == nil {
		return ""
	}
	key := whyKey(*p, rev)
	if text, ok := s.whys.get(id, key); ok {
		return text
	}
	text := listWhy(*p, s.texts.redact)
	s.whys.put(id, whyEntry{key: key, text: text})
	return text
}

// addLookWhys gives each Overview row the words its list row shows.
func (s *Server) addLookWhys(v *incident.View, list []OverviewIssue) {
	for i := range list {
		p := v.Incident(list[i].ID)
		if p == nil {
			continue
		}
		rev := listItem(*p, s.texts.redact).Rev
		list[i].Why = s.whyFor(v, list[i].ID, rev)
		line := s.lineFor(v, list[i].ID, list[i].Why, rev)
		list[i].Line, list[i].LogLine = line.text, line.log
	}
}
