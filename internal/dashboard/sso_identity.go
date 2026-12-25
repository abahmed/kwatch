package dashboard

import (
	"strings"
)

// Sign-in methods an Identity can carry. They are logged and shown, and
// never decide access by themselves.
const (
	MethodPassword = "password"
	MethodToken    = "token"
	MethodOIDC     = "oidc"
	MethodGitHub   = "github"
	MethodProxy    = "proxy"
)

// Identity is who a signed-in person is, as far as kwatch knows: what
// the provider or proxy said, and nothing else. It is kept in the
// session record (the state file), so it never holds a token or a
// credential. Its JSON shape is persisted.
type Identity struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
	// Groups are the provider's groups for this person, at most
	// maxStoredGroups, those that match an allow rule first.
	Groups []string `json:"groups,omitempty"`
	// GroupsUnknown is set when the provider said the groups exist but
	// did not send them (Entra's overage). A group rule never matches
	// then.
	GroupsUnknown bool   `json:"groupsUnknown,omitempty"`
	Method        string `json:"method"`
	// Roles is reserved for a later release that maps groups to roles
	// (viewer, responder). Nothing reads or sets it yet.
	Roles []string `json:"roles,omitempty"`
}

const (
	maxStoredGroups = 64
	maxGroupLength  = 128
	maxEmailLength  = 254
)

// AllowRules say which signed-in people may see the dashboard. A person
// is allowed when any rule matches; with no rule nobody is.
type AllowRules struct {
	Emails  []string
	Domains []string
	Groups  []string
}

// normalized lower-cases emails and domains and drops a leading "@" and
// blanks; groups are kept as written, because providers treat them as
// case sensitive. An email or domain outside ASCII is dropped: no
// address of a sign-in is such (cleanEmail), and lower-casing it could
// fold it into a plain one (a domain in punycode is plain).
func (r AllowRules) normalized() AllowRules {
	return AllowRules{
		Emails:  lowerAll(r.Emails, ""),
		Domains: lowerAll(r.Domains, "@"),
		Groups:  trimAll(r.Groups),
	}
}

func lowerAll(in []string, prefix string) []string {
	var out []string
	for _, v := range in {
		if !isASCII(v) {
			continue
		}
		v = strings.ToLower(strings.TrimSpace(v))
		if prefix != "" {
			v = strings.TrimPrefix(v, prefix)
		}
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// isASCII reports a string of ASCII characters only.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func trimAll(in []string) []string {
	var out []string
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Empty reports whether no rule is set.
func (r AllowRules) Empty() bool {
	return len(r.Emails)+len(r.Domains)+len(r.Groups) == 0
}

// Why a person was refused. They are logged, never sent to the browser.
const (
	denyNoRules      = "no allow rule is configured"
	denyNoMatch      = "no allow rule matches"
	denyGroupsUnsent = "the provider did not send groups (overage), so " +
		"the group rule cannot be checked"
)

// Check applies the rules to id (whose email is already lower-case) and
// returns the reason when it is refused. The rules must be normalized.
func (r AllowRules) Check(id Identity) (bool, string) {
	if r.Empty() {
		return false, denyNoRules
	}
	if id.Email == "" {
		return false, "the sign-in carries no email address"
	}
	if containsString(r.Emails, id.Email) {
		return true, ""
	}
	if at := strings.LastIndex(id.Email, "@"); at > 0 &&
		containsString(r.Domains, id.Email[at+1:]) {
		return true, ""
	}
	for _, g := range id.Groups {
		if containsString(r.Groups, g) {
			return true, ""
		}
	}
	if id.GroupsUnknown && len(r.Groups) > 0 {
		return false, denyGroupsUnsent
	}
	return false, denyNoMatch
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
