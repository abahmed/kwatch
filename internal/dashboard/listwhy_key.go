package dashboard

import (
	"hash/fnv"
	"strconv"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// whyKey fingerprints everything listWhy reads of p beyond its list
// row (rev): the whole title, the captured log lines, the cause's
// root, mode and change, and each member's finding with the workload
// it belongs to. Two incidents with the same key get the same why, so
// a cached why is never stale and never depends on who read it first.
// It hashes the raw texts (no redaction), once per row and poll.
func whyKey(p incident.Incident, rev string) string {
	h := fnv.New64a()
	add := func(parts ...string) {
		for _, s := range parts {
			_, _ = h.Write([]byte(s))
			_, _ = h.Write([]byte{0})
		}
	}
	add(rev, p.ID, p.Root.String(), p.Title(), p.FullTitle(),
		stamp(p.Opened))
	add(p.Facts...)
	if c := p.Cause; c != nil {
		add(c.Root.String(), string(c.Mode), c.Summary)
		if ch := c.Change; ch != nil {
			add(ch.Entity.String(), stamp(ch.At),
				strconv.FormatBool(ch.Created))
		}
	}
	// Members are a map: their hashes are summed, so the order they
	// come in does not matter.
	var members uint64
	for _, f := range p.Members {
		members += memberHash(f, p.Belongs[f.Entity].String())
	}
	add(strconv.FormatUint(members, 36), strconv.Itoa(len(p.Members)))
	return hex16(h.Sum64())
}

// memberHash fingerprints what the why reads of one member: what and
// where it is, when it started, what it says and its evidence.
func memberHash(f detection.Finding, owner string) uint64 {
	h := fnv.New64a()
	for _, s := range []string{f.Entity.String(), f.Reason, owner,
		strconv.FormatBool(f.Advisory), stamp(f.Since), f.Summary} {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	for _, e := range f.Evidence {
		_, _ = h.Write([]byte(e.Label + "\x00" + e.Value + "\x00"))
	}
	return h.Sum64()
}
