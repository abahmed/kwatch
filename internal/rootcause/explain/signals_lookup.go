package explain

import "regexp"

// lookupDeadline is the Go resolver's timeout once its deadline passed
// and no server is named: "dial tcp: lookup db: i/o timeout". Only the
// host comes between "lookup" and the colon: letters, digits, '_', '-'
// and dots. The state's text joins its lines with spaces, so what comes
// before "lookup" says nothing.
var lookupDeadline = regexp.MustCompile(`\blookup ` +
	`([a-z0-9_](?:[a-z0-9_.-]*[a-z0-9_])?\.?): i/o timeout`)

// notHosts are the words a program's own "lookup" goes on with: "session
// lookup failed: i/o timeout" names no host, it is a call that timed
// out.
var notHosts = map[string]bool{
	"failed": true, "failure": true, "error": true, "timeout": true,
	"timed": true,
}

// resolverDeadline reports the resolver's timeout without a server in
// lower-case text (lookupDeadline).
func resolverDeadline(lower string) bool {
	for _, m := range lookupDeadline.FindAllStringSubmatch(lower, -1) {
		if !notHosts[m[1]] {
			return true
		}
	}
	return false
}
