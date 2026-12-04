package kube

import (
	"strings"
	"sync"
)

// roleKinds are the kinds the chart's least-privilege role grants list
// and watch on: every kind in SourceAccess. The Gateway API and volume
// snapshot groups (preferredGroups) are in that role too.
var roleKinds = sync.OnceValue(func() map[Resource]bool {
	out := map[Resource]bool{}
	for _, a := range SourceAccess() {
		if a.Verb == "list" && a.NonResourceURL == "" {
			out[a.Resource] = true
		}
	}
	return out
})

// optionalKind reports whether a kind, named by its resource key
// ("pods", "widgets.example.com"), is outside the role kwatch's checks
// need: a custom resource or a built-in kind no check reads. The default
// least-privilege role leaves such kinds out on purpose, so a refusal
// of one is expected; allowing it only adds the generic check of its
// status conditions.
func optionalKind(key string) bool {
	resource, group := splitResourceKey(key)
	if preferredGroups[group] {
		return false
	}
	return !roleKinds()[Resource{Group: group, Name: resource}]
}

// credentialKindWords name resources whose objects are credentials,
// such as OAuth codes, tokens and signing keys. "secret" is left out on
// purpose: kinds such as an ExternalSecret or a SecretStore hold only
// references and report status conditions worth checking.
var credentialKindWords = []string{
	"token", "password", "passwd", "passphrase", "credential",
	"authcode", "authrequest", "apikey", "accesskey", "privatekey",
	"signingkey",
}

// credentialKind reports whether a resource (its plural name) is named
// like a credential. kwatch watches such kinds for metadata only, so
// their objects' contents never reach it, and never suggests a role
// rule for them.
func credentialKind(resource string) bool {
	compact := strings.NewReplacer("_", "", "-", "").
		Replace(strings.ToLower(resource))
	for _, word := range credentialKindWords {
		if strings.Contains(compact, word) {
			return true
		}
	}
	return false
}
