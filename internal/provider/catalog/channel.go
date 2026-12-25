package catalog

import (
	"regexp"
	"strings"
)

// A configured channel is named after its provider ("slack"), or after
// its provider and a label of its own when one provider has several
// ("slack/customer-a"). The name alone says which provider it is, so
// everything that looks a provider up reads TypeOf the name.

// channelLabel is what may follow the provider's name.
var channelLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)

// TypeOf is the provider key of a channel name, in lower case.
func TypeOf(channel string) string {
	provider, _, _ := strings.Cut(channel, "/")
	return strings.ToLower(strings.TrimSpace(provider))
}

// LabelOf is the label of a channel name, or "" when it has none.
func LabelOf(channel string) string {
	_, label, _ := strings.Cut(channel, "/")
	return label
}

// ValidChannel reports a name with no label, or with one of at most 40
// lower-case letters, digits and dashes.
func ValidChannel(channel string) bool {
	_, label, labelled := strings.Cut(channel, "/")
	return !labelled || channelLabel.MatchString(label)
}
