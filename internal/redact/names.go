package redact

// Placeholder stands in for a value redaction removed.
const Placeholder = redacted

// EvidenceKeepingNames is Evidence for kwatch's own words about some
// objects, such as a title or a fix command: the entropy rule keeps a
// token that is one of names, the objects' names as the API gives
// them. A generated name ("csi-" and a SHA-256) can look random, yet
// it is no secret: kwatch shows it in the object's own field. Key and
// format rules still apply, as they do to the tokens redact.allow
// keeps.
func EvidenceKeepingNames(value string, names []string) string {
	return evidenceKeeping(value, false, names)
}

// CredentialsKeepingNames is Credentials keeping names the same way.
func CredentialsKeepingNames(value string, names []string) string {
	return evidenceKeeping(value, true, names)
}

// keeping is s with names kept by the entropy rule, for one call; s
// itself when there are none.
func (s *settings) keeping(names []string) *settings {
	if len(names) == 0 {
		return s
	}
	out := *s
	out.names = names
	return &out
}
