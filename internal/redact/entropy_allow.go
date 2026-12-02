package redact

import (
	"encoding/base64"
	"strings"
)

// certPrefix is base64 of "-----BEGIN": a PEM block that was encoded
// again, as Kubernetes does for certificates in Secrets and configs.
const certPrefix = "LS0tLS1CRUdJTi"

// holdsPrivateKey decodes the start of such a block and reports whether
// it is a private key. Certificates are public and stay readable.
func holdsPrivateKey(tok string) bool {
	head := strings.TrimRight(tok, "=")
	if len(head) > 400 {
		head = head[:400]
	}
	head = head[:len(head)/4*4]
	raw, err := base64.StdEncoding.DecodeString(head)
	return err != nil || strings.Contains(string(raw), "PRIVATE KEY")
}

var digestContexts = []string{"sha256:", "sha512:", "sha384:", "sha1:"}

var runtimeContexts = []string{
	"docker://", "containerd://", "cri-o://", "crio://",
}

// keyedHexWords are key words whose value is a public identifier or
// hash, not a credential. They apply to hex tokens only.
var keyedHexWords = []string{
	"trace", "span", "request", "req", "correlation", "commit", "sha",
	"rev", "git", "ref", "etag", "checksum", "md5", "container", "digest",
}

// keepToken reports tokens that are evidence, not secrets: image digests,
// UUIDs, container IDs and keyed trace, request, commit and hash IDs.
func keepToken(s string, start int, tok string, p *profile) bool {
	before := s[:start]
	if hasAnySuffix(before, digestContexts) {
		return p.hexOnly
	}
	if isUUID(tok) || isKindUID(tok) {
		return true
	}
	if hasAnySuffix(before, runtimeContexts) {
		return p.hexOnly
	}
	if !p.hexDash {
		return false
	}
	if p.hexOnly && start > 0 && s[start-1] == '/' && inAPIPath(before) {
		return true
	}
	if start > 0 && s[start-1] == '@' && p.hexOnly {
		return true
	}
	return keyedHex(before)
}

func hasAnySuffix(s string, list []string) bool {
	for _, c := range list {
		if strings.HasSuffix(s, c) {
			return true
		}
	}
	return false
}

func isUUID(t string) bool {
	if len(t) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (t[i] == '-') || !dash && !isHexByte(t[i]) {
			return false
		}
	}
	return true
}

// keyedHex reports whether the word before a value names an identifier
// that is safe to keep: "trace_id=", "commit ", "etag: ".
func keyedHex(before string) bool {
	i := len(before)
	for i > 0 && strings.IndexByte(" \t:=\"'\\([{,/", before[i-1]) >= 0 {
		i--
	}
	k := i
	for k > 0 && i-k < 32 && keyByte(before[k-1]) {
		k--
	}
	word := before[k:i]
	for _, w := range keyedHexWords {
		if containsFold(word, w) {
			return true
		}
	}
	return false
}

func keyByte(c byte) bool {
	return classTab[c]&(fLower|fUpper|fDigit) != 0 || c == '_' || c == '-' ||
		c == '.'
}

// containsFold reports whether lower-case sub is in s, ignoring the case
// of ASCII letters, without allocating.
func containsFold(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		j := 0
		for j < len(sub) && (s[i+j]|0x20) == sub[j] {
			j++
		}
		if j == len(sub) {
			return true
		}
	}
	return false
}

// inAPIPath reports a REST path ("/api/now/table/incident/<id>"), whose
// last segment is a record identifier.
func inAPIPath(before string) bool {
	if len(before) > 160 {
		before = before[len(before)-160:]
	}
	return strings.Contains(before, "/api/")
}

// isKindUID reports kwatch's own object identity, "<hex>-<Kind>", such as
// 2d5f789668f35338-ClusterRole.
func isKindUID(t string) bool {
	i := strings.LastIndexByte(t, '-')
	if i < 8 || len(t)-i < 5 || classTab[t[i+1]]&fUpper == 0 {
		return false
	}
	for k := 0; k < i; k++ {
		if !isHexByte(t[k]) {
			return false
		}
	}
	for k := i + 1; k < len(t); k++ {
		if classTab[t[k]]&(fLower|fUpper) == 0 {
			return false
		}
	}
	return true
}
