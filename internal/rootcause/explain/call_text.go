package explain

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/format"
)

// Endpoint classes: how a call to an endpoint failed. They are also the
// finer modes of a blamed endpoint ("EndpointFailing.Refused").
const (
	endpointRefused     detection.Mode = "Refused"
	endpointUnresolved  detection.Mode = "Unresolved"
	endpointTLS         detection.Mode = "TLS"
	endpointUnreachable detection.Mode = "Unreachable"
	endpointErring      detection.Mode = "Erring"
)

// endpointDenied is a called Service that does not accept the caller's
// credentials. It is no class of an outside endpoint: there the caller's
// own Secret is as likely at fault.
const endpointDenied detection.Mode = "Denied"

var callDenied = regexp.MustCompile(failtext.Denied)

// endpointClasses classify a failed call, first match wins.
var endpointClasses = []struct {
	class   detection.Mode
	pattern *regexp.Regexp
}{
	{endpointTLS, regexp.MustCompile(failtext.Untrusted)},
	{endpointUnresolved, regexp.MustCompile(failtext.NoSuchName)},
	{endpointRefused, regexp.MustCompile(failtext.Refused + `|` +
		failtext.Reset)},
	{endpointUnreachable, regexp.MustCompile(failtext.Unreachable)},
	{endpointErring, regexp.MustCompile(failtext.Erring)},
}

// endpointPattern finds the endpoint a failed call was made to, in
// lower-case text. Group 1 is the host, group 2 the port when the
// pattern has one.
type endpointPattern struct {
	pattern *regexp.Regexp
	// bare marks a host:port with no words around it that say it is a
	// call. Stack frames read the same ("server.go:123"), so its host
	// must look like a domain name or an address.
	bare bool
}

// poolHost is a host and port a client names apart, as Python's
// requests and urllib3 do: "HTTPConnectionPool(host='redis',
// port=6379)". Group 1 is the host, group 2 the port.
var poolHost = regexp.MustCompile(`\bhost=['"]` +
	`([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)['"], ?port=(\d{1,5})\b`)

// endpointPatterns are tried most precise first.
var endpointPatterns = []endpointPattern{
	// "dial tcp db.example.com:5432: connect: connection refused"
	{pattern: regexp.MustCompile(`dial (?:tcp|udp)[46]? ` +
		`(\[[0-9a-f:]+\]|[a-z0-9][a-z0-9.-]*):(\d{1,5})`)},
	{pattern: poolHost},
	// "lookup db.example.com on 10.96.0.10:53: no such host"
	{pattern: regexp.MustCompile(`lookup ([a-z0-9][a-z0-9.-]*[a-z0-9])()` +
		`(?: on \S+)?: no such host`)},
	// `Get "https://api.example.com/v1": x509: certificate …`
	{pattern: regexp.MustCompile(`[a-z][a-z0-9+]*://` +
		`([a-z0-9][a-z0-9.-]*[a-z0-9])(?::(\d{1,5}))?`)},
	// "could not connect to redis.example.com:6379"
	{pattern: regexp.MustCompile(
		`\b((?:[a-z0-9-]+\.)+[a-z0-9-]+):(\d{2,5})\b`), bare: true},
}

// sourceExtensions end source file names, which stack frames print
// before a line number.
var sourceExtensions = map[string]bool{
	"go": true, "java": true, "py": true, "js": true, "ts": true,
	"rb": true, "rs": true, "cs": true, "kt": true, "php": true,
	"c": true, "cc": true, "cpp": true, "h": true, "scala": true,
	"swift": true, "yaml": true, "yml": true, "json": true, "conf": true,
	"log": true, "txt": true,
}

// ipv4 is a dotted IPv4 address.
var ipv4 = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,3}){3}$`)

// hostLike reports whether host is an IPv4 address or a domain name
// whose last label is a top-level domain: letters only, at least two,
// and not a source file extension.
func hostLike(host string) bool {
	if ipv4.MatchString(host) {
		return true
	}
	tld := host[strings.LastIndex(host, ".")+1:]
	if len(tld) < 2 || sourceExtensions[tld] {
		return false
	}
	for _, r := range tld {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// endpointMatch returns the host and port of the first endpoint text
// names, trying the patterns in order.
func endpointMatch(text string) (host, port string, ok bool) {
	for _, p := range endpointPatterns {
		for _, m := range p.pattern.FindAllStringSubmatch(text, -1) {
			host := strings.TrimSuffix(m[1], ".")
			if !p.bare || hostLike(host) {
				return host, m[2], true
			}
		}
	}
	return "", "", false
}

// schemeUserinfo is the "user:password@" after a URL's scheme, and
// bareUserinfo one with no scheme ("admin:s3cret@db:5432"). Neither is
// a host: "admin:12345" is a name and a password, not a port. A
// password may hold "@" itself ("Pa@55word"), so both run greedily to
// the last "@" before the host.
var (
	schemeUserinfo = regexp.MustCompile(
		`([a-z][a-z0-9+.-]*://)[^\s/?#]*@`)
	bareUserinfo = regexp.MustCompile(
		`(^|[\s"'(=,\[])[^\s"'/?#@:]+:[^\s"'/?#]*@`)
)

// withoutUserinfo drops the user and password of every address in
// text, so only the host and port that follow are read as the address.
func withoutUserinfo(text string) string {
	text = schemeUserinfo.ReplaceAllString(text, "$1")
	return bareUserinfo.ReplaceAllString(text, "$1")
}

// dnsServerFailure matches a lookup the DNS server could not answer.
// That is a cluster DNS problem, not one of the name looked up.
var dnsServerFailure = regexp.MustCompile(`lookup \S+ on \S+: ` +
	`(read udp|dial udp|i/o timeout|server misbehaving|` +
	`connection refused)`)

// endpointCall is the endpoint one failed call named and how it failed.
type endpointCall struct {
	endpoint string
	class    detection.Mode
}

// endpointIn finds the endpoint a connection, DNS or TLS error names:
// "db.example.com:5432", or a bare host when the error has no port.
// It reports false when the text shows no failed call, or when the
// failure is the cluster DNS server's rather than the endpoint's.
func endpointIn(text string) (endpointCall, bool) {
	text = withoutUserinfo(strings.ToLower(text))
	class := endpointClass(text)
	if class == "" || dnsServerFailure.MatchString(text) {
		return endpointCall{}, false
	}
	host, port, ok := endpointMatch(text)
	// A call to port 53 is a DNS query: the cluster DNS rows own it.
	if !ok || port == "53" {
		return endpointCall{}, false
	}
	endpoint := host
	if port != "" {
		endpoint += ":" + port
	}
	return endpointCall{endpoint: endpoint, class: class}, true
}

func endpointClass(text string) detection.Mode {
	return classesRead.of(text, readEndpointClass)
}

var classesRead textMemo[string, detection.Mode]

func readEndpointClass(text string) detection.Mode {
	for _, c := range endpointClasses {
		if c.pattern.MatchString(text) {
			return c.class
		}
	}
	return ""
}

// endpointHost is the host part of an endpoint name.
func endpointHost(endpoint string) string {
	if strings.HasPrefix(endpoint, "[") {
		host, _, _ := strings.Cut(strings.TrimPrefix(endpoint, "["), "]")
		return host
	}
	host, _, _ := strings.Cut(endpoint, ":")
	return host
}

// localHosts never leave the pod.
var localHosts = map[string]bool{
	"localhost": true, "127.0.0.1": true, "::1": true, "0.0.0.0": true,
}

// clusterSuffixes end the names of in-cluster Services. A failing
// Service is blamed through its own findings, not by its name in text.
var clusterSuffixes = []string{".svc", ".svc.cluster.local",
	".cluster.local"}

// clusterLocal reports whether host is the pod itself or an in-cluster
// Service name.
func clusterLocal(host string) bool {
	if localHosts[host] {
		return true
	}
	for _, suffix := range clusterSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// Signature limits: a signature must say something. Its length is
// bounded only to keep the entity's name small: errors that differ
// differ well before it. The message never quotes the signature, only
// the error as a pod wrote it (Snapshot.sharedError).
const (
	signatureMinLength = 16
	signatureMinWords  = 3
	signatureMaxLength = 512
)

// normalizeSignature returns the replica-independent form of an error
// message, or "" when what is left is too short to tell errors apart
// ("exit status 1") or is a runtime's out-of-memory or crash notice
// that any workload prints. A long class name ("io.netty.channel.Abstract
// Channel$AnnotatedConnectException: ") takes no room from the host or
// the reason that follow it.
func normalizeSignature(text string) string {
	text = format.Signature(text)
	if format.IsGenericSignature(text) || format.IsRuntimeNotice(text) ||
		len(text) < signatureMinLength ||
		len(strings.Fields(text)) < signatureMinWords ||
		onlyGeneric(text) {
		return ""
	}
	return cutRunes(text, signatureMaxLength)
}

// genericWords say how a call failed, never why. Every network failure
// shares them, so on their own they cannot tell one cause from another.
// "connection refused" is not here: a refusal from one address is a
// definite answer, and a Redis outage must be able to group by it.
var genericWords = regexp.MustCompile(`context deadline exceeded|` +
	`connection reset by peer|i/o timeout|` +
	`broken pipe|unexpected eof|<ip>|<id>|<time>|#|` +
	`\b(?:eof|read|write|dial|tcp|udp|error|err|fatal|panic)\b`)

// hasLetter matches a word that says something.
var hasLetter = regexp.MustCompile(`[a-z]`)

// onlyGeneric reports whether a normalised error says too little once
// its generic words are taken out.
func onlyGeneric(text string) bool {
	words := 0
	for _, word := range strings.Fields(
		genericWords.ReplaceAllString(text, " "),
	) {
		if hasLetter.MatchString(word) {
			words++
		}
	}
	return words < signatureMinWords
}

// cutRunes shortens text to at most n runes, never inside a rune.
func cutRunes(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:n]))
}

// signatureName names a failure-signature entity by the normalised
// error alone ("panic: license key rejected"). The mode is left out on
// purpose: every mode that may share a signature (stalledFailures) is
// a pod failing to run, and one error at start-up shows as a crash in
// one pod, a liveness kill in another and a pod never ready in a third.
// The guards against false grouping are the error's own words
// (normalizeSignature), SignatureMinWorkloads and SignatureWindow.
func signatureName(signature string) string {
	return signature
}
