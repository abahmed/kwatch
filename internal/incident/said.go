package incident

import "github.com/abahmed/kwatch/internal/rootcause"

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

func confirms(p *Incident) bool {
	return p.Cause != nil && rootcause.Confirmed(p.Cause)
}
