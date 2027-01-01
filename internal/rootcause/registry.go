package rootcause

import (
	"regexp"
	"strings"
)

// RegistryHost returns the registry of an image reference; references
// without a host come from Docker Hub.
func RegistryHost(image string) string {
	first, _, found := strings.Cut(image, "/")
	if !found || (!strings.ContainsAny(first, ".:") && first != "localhost") {
		return "docker.io"
	}
	return first
}

// missingImage matches a registry answering that it has no such image or
// tag. A refused login can answer the same for a private repository, so
// an answer that also speaks of access is left to its own words.
var missingImage = regexp.MustCompile(`(?:failed to resolve ` +
	`reference|failed to pull image|manifest for) "?([^\s"]+)"?` +
	`(?:: | )[^"]*?(?:not found|manifest unknown)`)

// MissingImage is the image a pull error says its registry does not
// have ("failed to resolve reference "x:1": x:1: not found"), "" when
// the error says something else.
func MissingImage(said string) string {
	if m := missingImage.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	return ""
}
