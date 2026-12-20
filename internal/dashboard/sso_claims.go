package dashboard

import (
	"errors"
	"slices"
	"strings"
)

// claimNames are the claims an Identity is read from.
type claimNames struct {
	email, name, groups string
}

func (c claimNames) withDefaults() claimNames {
	if c.email == "" {
		c.email = "email"
	}
	if c.name == "" {
		c.name = "name"
	}
	if c.groups == "" {
		c.groups = "groups"
	}
	return c
}

// identityFromClaims reads who the claims name. The email must be
// present; an email_verified claim that is false refuses it (a provider
// that lets people claim any address), whichever claim holds the
// address. The groups are unknown when the
// provider points at them instead of sending them (Entra's
// _claim_names, or hasgroups).
func identityFromClaims(
	claims map[string]any, names claimNames, method string,
) (Identity, error) {
	names = names.withDefaults()
	email := cleanEmail(claimString(claims, names.email))
	if email == "" {
		return Identity{}, errors.New("the token has no " + names.email +
			" claim that holds an email address")
	}
	if emailUnverified(claims) {
		return Identity{}, errors.New("the provider says the email " +
			"address is not verified")
	}
	id := Identity{
		Email:  email,
		Name:   cleanText(claimString(claims, names.name), 128),
		Method: method,
	}
	id.Groups = claimList(claims, names.groups)
	id.GroupsUnknown = groupsOverage(claims, names.groups)
	return id, nil
}

// emailUnverified reports an email_verified claim that says no: false
// as the JSON boolean, "false" or "0" as the text some providers send
// (Cognito), or the number 0. A token with no such claim is not
// refused: Entra omits it.
func emailUnverified(claims map[string]any) bool {
	switch v := claims["email_verified"].(type) {
	case bool:
		return !v
	case float64:
		return v == 0
	case string:
		v = strings.TrimSpace(v)
		return strings.EqualFold(v, "false") || v == "0"
	}
	return false
}

// groupsOverage reports a token that says groups exist elsewhere.
func groupsOverage(claims map[string]any, groupsClaim string) bool {
	if names, ok := claims["_claim_names"].(map[string]any); ok {
		if _, has := names[groupsClaim]; has {
			return true
		}
	}
	hasGroups, _ := claims["hasgroups"].(bool)
	return hasGroups && groupsClaim == "groups"
}

func claimString(claims map[string]any, key string) string {
	s, _ := claims[key].(string)
	return s
}

// claimList reads a list of strings; a single string is a list of one.
func claimList(claims map[string]any, key string) []string {
	switch v := claims[key].(type) {
	case string:
		return trimAll([]string{v})
	case []any:
		var out []string
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return trimAll(out)
	}
	return nil
}

// cleanEmail lower-cases an address and refuses one with more than one
// "@", spaces, control characters or any character outside ASCII, so a
// log line or a rule compares something plain. Unicode case folding
// would turn the Kelvin sign into a "k" and match an address nobody
// wrote in a rule.
func cleanEmail(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > maxEmailLength || strings.Count(s, "@") != 1 ||
		strings.HasPrefix(s, "@") || strings.HasSuffix(s, "@") {
		return ""
	}
	// Checked before lower-casing, which would fold such a character
	// into an ASCII letter.
	if strings.IndexFunc(s, func(r rune) bool {
		return r <= ' ' || r >= 0x7f
	}) >= 0 {
		return ""
	}
	return strings.ToLower(s)
}

// cleanText drops control characters and cuts s to max bytes.
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) > max {
		s = strings.ToValidUTF8(s[:max], "")
	}
	return s
}

// boundGroups keeps at most maxStoredGroups groups of at most
// maxGroupLength bytes, those an allow rule names first, so a person
// with hundreds of groups is still let in by the one that counts.
func boundGroups(groups, ruleGroups []string) []string {
	var first, rest []string
	for _, g := range groups {
		if len(g) > maxGroupLength {
			continue
		}
		if containsString(ruleGroups, g) {
			first = append(first, g)
		} else {
			rest = append(rest, g)
		}
	}
	out := slices.Concat(first, rest)
	if len(out) > maxStoredGroups {
		out = out[:maxStoredGroups]
	}
	return out
}
