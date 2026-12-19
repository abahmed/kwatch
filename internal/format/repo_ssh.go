package format

import (
	"regexp"
	"strings"
)

// scpRepo is a repository address in the scp form git uses over SSH,
// "git@host:org/repo.git": user, host and path.
var scpRepo = regexp.MustCompile(
	`^[A-Za-z0-9._-]+@([A-Za-z0-9.-]+):([^/:][^:]*)$`)

// sshAsHTTPS rewrites an SSH repository address ("git@host:org/repo",
// "ssh://git@host:22/org/repo") as the https address of the same host
// and path, which is where its web pages are. Anything else is returned
// unchanged.
func sshAsHTTPS(raw string) string {
	if m := scpRepo.FindStringSubmatch(raw); m != nil {
		return "https://" + m[1] + "/" + m[2]
	}
	rest, ok := strings.CutPrefix(raw, "ssh://")
	if !ok {
		return raw
	}
	if _, after, found := strings.Cut(rest, "@"); found {
		rest = after
	}
	host, path, ok := strings.Cut(rest, "/")
	if !ok {
		return raw
	}
	host, _, _ = strings.Cut(host, ":")
	return "https://" + host + "/" + path
}
