package failtext

import (
	"regexp"
	"strings"
)

// hostName is a host in lower-case text, quoted or not.
const hostName = `["'` + "`" + `]?([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)`

// lookups find the host a failed name lookup asked for, one line per
// runtime or client. Group 1 is the host.
var lookups = []*regexp.Regexp{
	// Go: "lookup db on 10.96.0.10:53: no such host"
	regexp.MustCompile(`lookup ` + hostName + `(?: on \S+)?: ` +
		`no such host`),
	// Node: "getaddrinfo ENOTFOUND db"
	regexp.MustCompile(`getaddrinfo (?:enotfound|eai_again) ` + hostName),
	// Java: "UnknownHostException: db"
	regexp.MustCompile(`unknownhostexception: ` + hostName),
	// PHP: "getaddrinfo for db failed: Name or service not known"
	regexp.MustCompile(`getaddrinfo for ` + hostName + ` failed`),
	// libpq: `could not translate host name "db" to address`
	regexp.MustCompile(`could not translate host name ` + hostName),
	// MySQL: "Unknown MySQL server host 'db' (-2)"
	regexp.MustCompile(`unknown (?:mysql|mariadb) server host ` +
		hostName),
	// curl and git: "Could not resolve host: db"
	regexp.MustCompile(`could not resolve host:? ` + hostName),
	// Python urllib3: "Failed to resolve 'db' ([Errno -2] …)"
	regexp.MustCompile(`failed to resolve ["']([a-z0-9][a-z0-9.-]*)["']`),
	// .NET: "Name or service not known (db:5432)"
	regexp.MustCompile(`name or service not known \(` + hostName +
		`(?::\d+)?\)`),
	// gRPC C core: "DNS resolution failed for db:5432: C-ares status …
	// name=db is_balancer=0: Domain name not found"
	regexp.MustCompile(`dns resolution failed for ` + hostName +
		`(?::\d+)?: .*domain name not found`),
	// redis-py: "Error -2 connecting to db:6379. Name or service not
	// known.", or "Error -3 … Temporary failure in name resolution."
	regexp.MustCompile(`error -[23] connecting to ` + hostName +
		`(?::\d+)?\. (?:name or service not known|` +
		`temporary failure in name resolution)`),
	// glibc programs: "db: Name or service not known"
	regexp.MustCompile(`(?:^|[\s"'(])([a-z0-9][a-z0-9.-]*)(?::\d+)?: ` +
		`name or service not known`),
}

// lookupHints are words every line lookups reads holds; a line without
// one is skipped before any pattern runs.
var lookupHints = []string{"no such host", "getaddrinfo", "unknownhost",
	"host name", "server host", "resolve", "not known",
	"dns resolution", "name resolution"}

// unanswered is a lookup that got no answer.
var unanswered = regexp.MustCompile(NoAnswer + `|i/o timeout`)

// Lookup is the host a failed name lookup in lower-case text asked for,
// "" when there is none. missing is whether the answer was that the name
// does not exist; without an answer nothing is known about the name.
func Lookup(lower string) (host string, missing bool) {
	hinted := false
	for _, hint := range lookupHints {
		hinted = hinted || strings.Contains(lower, hint)
	}
	if !hinted {
		return "", false
	}
	for _, pattern := range lookups {
		if m := pattern.FindStringSubmatch(lower); m != nil {
			return m[1], !unanswered.MatchString(lower)
		}
	}
	return "", false
}
