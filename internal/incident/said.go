package incident

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// said is what the last message of an incident stated: its fingerprint,
// and whether it named the cause or only listed possibilities. In memory
// only: after a restart an owed revision is sent as before.
type said struct {
	digest    string
	confirmed bool
}

func saidNow(p *Incident) said {
	return said{digest: p.Digest, confirmed: confirms(p)}
}

// stillHolds reports that a message sent now would repeat the last one:
// the incident moved to another root and back. Digest cannot tell, since
// a revision that is not sent moves it too.
func (s said) stillHolds(p *Incident) bool {
	return s.digest != "" && p.Cause != nil &&
		s.confirmed == confirms(p) && s.digest == fingerprint(p)
}

// repeats reports that an update sent now would say what the last
// message said: the incident changed without a message, such as a fall
// to the digest its thread was not told of (toldAsIs), and came back.
// Its thread heard none of it, so the way back is no news either.
func (s said) repeats(p *Incident) bool {
	return s.digest != "" && s.digest == fingerprint(p)
}

// toldAsIs reports that the last message said all a message about p
// would say now: the cause it stated, or that it stated none, and every
// failure p still has. A failure that left since is no news it would
// tell. How sure the cause was counts once this run sent a message
// (said is in memory only).
func toldAsIs(p *Incident) bool {
	if !p.causes.known || causeIdentity(p) != p.causes.last {
		return false
	}
	if p.causes.said.digest != "" && p.causes.last != "" &&
		p.causes.said.confirmed != confirms(p) {
		return false
	}
	failing := failingKeys(p)
	for key := range failing {
		if !toldKey(p, key) {
			return false
		}
	}
	return len(failing) > 0
}

// toldKey reports a failing member of p the last message told: one
// failing at the latest decision of this run, or, before this run
// decided anything for a restored incident, one people heard of before
// the restart (toldMember).
func toldKey(p *Incident, key detection.Key) bool {
	if p.decided != nil {
		_, told := p.decided[key]
		return told
	}
	return p.restored && toldMember(p, key, p.Members[key])
}

func confirms(p *Incident) bool {
	return p.Cause != nil && rootcause.Confirmed(p.Cause)
}
