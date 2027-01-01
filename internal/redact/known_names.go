package redact

import (
	"strings"
	"sync/atomic"
)

// knownNames reports whether a token is the name of an object kwatch
// knows from the cluster (KeepKnownNames); nil when none is installed.
var knownNames atomic.Pointer[func(string) bool]

// KeepKnownNames has the entropy rule keep every token known reports:
// the names of the objects kwatch knows from the cluster, at every
// entry point. A generated name (a VolumeAttachment is "csi-" and a
// SHA-256) can look random, yet it is no secret, and evidence names
// such objects beside the incident's own: a volume's attachment, the
// node a pod ran on. Key and format rules still apply, as they do to
// the names EvidenceKeepingNames keeps. known must be safe for
// concurrent use and cheap: it runs only for a token that already
// looks random. A nil known keeps no names.
func KeepKnownNames(known func(string) bool) {
	if known == nil {
		knownNames.Store(nil)
		return
	}
	knownNames.Store(&known)
}

// isKnownName reports a token KeepKnownNames keeps.
func isKnownName(token string) bool {
	known := knownNames.Load()
	return known != nil && (*known)(token)
}

// LooksRandom reports whether the entropy rule masks token when it
// stands alone, whatever redact.allow and the kept names say. A model
// of the cluster indexes only such names for KeepKnownNames: the rule
// keeps every other name anyway. A path ("pod/container") is judged
// segment by segment, never as one token, so it is never one.
func LooksRandom(token string) bool {
	if len(token) < minCandidate ||
		strings.IndexByte(token, '/') >= 0 && pathLike(token) {
		return false
	}
	p := profileOf(token)
	return !keepToken(token, 0, token, &p) && looksRandom(&p)
}
