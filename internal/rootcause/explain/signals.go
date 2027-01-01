package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Signal names a class of error text. Rows use signals where only the
// words of an error connect the effect to the cause, such as a pod that
// crashes because a name does not resolve.
type Signal string

// Signals recognised in error text.
const (
	SignalDNS Signal = "dns-error"
	// SignalWebhook is the API server's own words for an admission
	// webhook it failed to call or that answered, or for a conversion
	// or authorization webhook that failed: a name that holds the
	// word, such as a pod's, says nothing.
	SignalWebhook Signal = "webhook-error"
	SignalQuota   Signal = "quota-error"
	// SignalClaimWait is a pod waiting for the claim of its generic
	// ephemeral volume, which only a full storage quota holds back.
	SignalClaimWait Signal = "claim-wait"
	// SignalUnauthorized is a call the API server refuses because the
	// caller's identity is not accepted (401), not for lack of rights.
	SignalUnauthorized Signal = "unauthorized-error"
	// SignalMetricsAPI is an autoscaler that cannot read the metrics
	// API: the APIService is failing even before its own status says.
	SignalMetricsAPI Signal = "metrics-api-error"
	// SignalForbidden is the API server refusing a request for lack
	// of permission (RBAC), not for a quota or an admission policy.
	SignalForbidden Signal = "forbidden-error"
	// SignalTLS is a TLS handshake refusing a certificate: expired,
	// not yet valid or signed by an unknown authority.
	SignalTLS Signal = "tls-error"
	// SignalCertExpired is SignalTLS for a certificate refused for its
	// dates alone: expired or not yet valid.
	SignalCertExpired Signal = "cert-expired-error"
	// SignalUnanswered is a call the workload made that got no answer:
	// a connect that timed out or found no route, or a lookup no DNS
	// server answered. It is what a NetworkPolicy drop leaves; the
	// kubelet's own probes do not count (withoutKubeletCalls).
	SignalUnanswered Signal = "unanswered-error"
	// SignalConnection is a call over the network that failed:
	// refused, reset, timed out, unresolved or a failed handshake.
	SignalConnection Signal = "connection-error"
	// SignalOwnCall is SignalConnection for a call the workload made: the
	// kubelet's own probe of it does not count (withoutKubeletCalls).
	SignalOwnCall Signal = "own-call-error"
	// SignalPodSecurity is Pod Security Admission refusing a pod.
	SignalPodSecurity Signal = "pod-security-error"
	// SignalLimitRange is a LimitRange refusing a pod or claim.
	SignalLimitRange Signal = "limit-range-error"
	// SignalAdmissionPolicy is a ValidatingAdmissionPolicy, or the
	// policy engine of an admission webhook, denying a request.
	SignalAdmissionPolicy Signal = "admission-policy-error"
	// SignalNodeAgent is an error naming what a node agent does: the
	// network plugin (CNI) or a storage driver (CSI) not ready.
	SignalNodeAgent Signal = "node-agent-error"
	// SignalSpread is a pod the scheduler cannot place because of the
	// spread its own template asks for: required anti-affinity.
	SignalSpread Signal = "spread-error"
	// SignalAllocation is a process the kernel refused memory to.
	SignalAllocation Signal = "allocation-error"
)

// lookupTimeout is a lookup the Go resolver gave up on, in its words:
// "lookup db on 10.96.0.10:53: read udp 10.244.1.5:4321->10.96.0.10:53:
// i/o timeout" (resolverDeadline reads "lookup db: i/o timeout").
// Only the name comes between "lookup" and the colon, and only the
// DNS server's socket call before the timeout. A program's own "user
// lookup failed: read tcp ...: i/o timeout" is a call it made.
const lookupTimeout = `lookup [^\s:]+ on \S+:53: (?:(?:read|dial|write) ` +
	`(?:udp|tcp)[46]?(?: \S+)?: )?i/o timeout`

// signalPatterns match each signal in lower-case text.
var signalPatterns = map[Signal]*regexp.Regexp{
	SignalDNS: regexp.MustCompile(failtext.NoSuchName + `|` + failtext.NoAnswer +
		`|` + failtext.LookupFailed + `|` + lookupTimeout),
	SignalWebhook: regexp.MustCompile(`failed calling (?:admission )?` +
		`webhook \\?"|admission webhook \\?"|failed to call webhook|` +
		conversionWebhookFailed + `|` + authorizerWebhookFailed),
	SignalTimeout: regexp.MustCompile(`timeout|` + failtext.Timeout),
	SignalDiskFull: regexp.MustCompile(`no space left on device|enospc|` +
		`disk quota exceeded|file system is full|filesystem is full`),
	SignalQuota:          regexp.MustCompile(`exceeded quota|failed quota`),
	SignalLeadershipLost: regexp.MustCompile(kube.LeadershipLost),
	SignalAPIThrottled: regexp.MustCompile(`the server has received ` +
		`too many requests and has asked us to try again later`),
	SignalUnauthorized: regexp.MustCompile(`must be logged in to the ` +
		`server|\(unauthorized\)|401 unauthorized|status code 401: ` +
		`unauthorized`),
	SignalClaimWait: regexp.MustCompile(`waiting for ephemeral volume ` +
		`controller to create the persistentvolumeclaim`),
	SignalPodSecurity: regexp.MustCompile(`violates podsecurity`),
	SignalLimitRange: regexp.MustCompile(`(maximum|minimum) [a-z./-]+ ` +
		`usage per (container|pod|persistentvolumeclaim)|max limit to ` +
		`request ratio per|must be less than or equal to (cpu|memory) ` +
		`limit`),
	SignalAdmissionPolicy: regexp.MustCompile(`admissionpolicy '[^']+' ` +
		`with binding '[^']*' denied request|admission webhook "[^"]+" ` +
		`denied the request`),
	SignalMetricsAPI: regexp.MustCompile(`unable to fetch metrics from|` +
		`unable to handle the request \(get [a-z.]*metrics\.k8s\.io`),
	SignalForbidden: regexp.MustCompile(`cannot (get|list|watch|create|` +
		`update|patch|delete|deletecollection) resource`),
	SignalNoAccount: regexp.MustCompile(`serviceaccount "[^"]+" not ` +
		`found|error looking up service account`),
	SignalNodeAgent: regexp.MustCompile(`network plugin is not ready|` +
		`networkpluginnotready|cni plugin not initialized|` +
		`failed to set ?up (pod )?network for sandbox|` +
		`failed to set ?up sandbox container .*network|` +
		`driver name \S+ not found in the list of registered csi|` +
		`csinode \S+ does not contain driver`),
	SignalSpread: regexp.MustCompile(`didn't match pod anti-affinity ` +
		`rules`),
	SignalAllocation: regexp.MustCompile(`cannot allocate memory|` +
		`\benomem\b|std::bad_alloc|memory allocation failed|` +
		`failed to allocate memory`),
	SignalTLS:         regexp.MustCompile(failtext.Untrusted),
	SignalCertExpired: regexp.MustCompile(failtext.CertExpired),
	SignalUnanswered: regexp.MustCompile(failtext.Dropped + `|` +
		plainCallTimeout),
	SignalRuntime: runtimeWords,
	SignalConnection: regexp.MustCompile(failtext.Untrusted + `|` +
		failtext.Refused + `|` +
		failtext.Reset + `|` + failtext.Unreachable + `|` + failtext.NoSuchName),
}

// hasSignal reports whether text shows the signal. The empty signal is
// always present.
func hasSignal(signal Signal, text string) bool {
	if signal == "" {
		return true
	}
	return signalsRead.of(signalIn{signal, text}, readSignal)
}

// signalIn asks whether text shows signal.
type signalIn struct {
	signal Signal
	text   string
}

var signalsRead textMemo[signalIn, bool]

func readSignal(q signalIn) bool {
	lower := strings.ToLower(q.text)
	switch q.signal {
	case SignalOwnCall:
		q.signal, lower = SignalConnection, withoutKubeletCalls(lower)
	case SignalUnanswered:
		lower = withoutKubeletCalls(lower)
	case SignalDiskFull:
		lower = withoutWatchLimits(lower)
	}
	pattern, ok := signalPatterns[q.signal]
	if q.signal == SignalForbidden && authorizerFailed(lower) {
		return false
	}
	if q.signal == SignalDNS && resolverDeadline(lower) {
		return true
	}
	return ok && pattern.MatchString(lower)
}

// authorizerFailed reports a refusal the API server made because what
// decides on access did not answer. No permission is missing.
func authorizerFailed(lower string) bool {
	return strings.Contains(lower, "is forbidden") &&
		strings.Contains(lower, "internal error occurred")
}

// Pull error classes: the registry-level class of a failed pull, which
// is also the pseudo mode of a registry candidate. pullImage is an error
// of one image (a typo, a missing tag) and never blames the registry.
const (
	pullImage     detection.Mode = ""
	pullAuth      detection.Mode = "Auth"
	pullRateLimit detection.Mode = "RateLimit"
	pullServer    detection.Mode = "Server"
	pullTLS       detection.Mode = "TLS"
	pullNetwork   detection.Mode = "Unreachable"
	// pullStatus is a registry that answered a pull with an error
	// status whose code was cut from the message. Image-level answers
	// say "not found", so what is left is the registry refusing.
	pullStatus detection.Mode = "Status"
	// pullUnexplained is a pull that keeps failing with no text naming
	// why: kubelet event dedup and the back-off message drop the dial or
	// status error. It is no evidence against a registry: a missing
	// tag looks the same until the kubelet's NotFound arrives. No row
	// blames a registry on it; see pullSilent.
	pullUnexplained detection.Mode = "Failing"
	// pullSilent is a pullUnexplained that has outlasted PullReasonWait
	// at a registry none of whose pulls shows an image-level error: the
	// reason is not coming, and the registry is blamed like one that
	// answered with an error status.
	pullSilent detection.Mode = "Silent"
	// pullNodeThrottled is the kubelet holding a pull back under its
	// own pull rate limit (registryPullQPS, registryBurst): the request
	// never reached the registry, and the kubelet retries it.
	pullNodeThrottled detection.Mode = "NodeThrottled"
)

// nodeThrottlePattern is the kubelet's answer when its own pull rate
// limit holds a pull back ("pull QPS exceeded").
var nodeThrottlePattern = regexp.MustCompile(`pull qps exceeded`)

// imageErrorPattern marks an error of one image, never of its registry.
var imageErrorPattern = regexp.MustCompile(`not found|manifest unknown|` +
	`name unknown|does not exist|invalid reference`)

// pullFailingPattern is a pull that failed or backs off without a cause.
var pullFailingPattern = regexp.MustCompile(`back-off pulling image|` +
	`errimagepull|imagepullbackoff`)

// pullPatterns classify pull errors, first match wins. Image-level
// markers come first: Docker Hub answers "pull access denied,
// repository does not exist or may require authorization" for a typo.
var pullPatterns = []struct {
	class   detection.Mode
	pattern *regexp.Regexp
}{
	{pullNodeThrottled, nodeThrottlePattern},
	{pullImage, imageErrorPattern},
	{pullRateLimit, regexp.MustCompile(`toomanyrequests|too many ` +
		`requests|rate limit|` + statusCode(`429`))},
	{pullAuth, regexp.MustCompile(`unauthorized|authentication ` +
		`required|no basic auth|failed to authorize|` +
		statusCode(`40[13]`) + `|forbidden`)},
	{pullServer, regexp.MustCompile(statusCode(`50[0234]`) +
		`|internal server error|bad gateway|service unavailable|` +
		`gateway timeout`)},
	{pullTLS, regexp.MustCompile(`x509|tls:|certificate`)},
	{pullNetwork, regexp.MustCompile(`timeout|dial tcp|` + failtext.Unmet)},
	{pullStatus, regexp.MustCompile(`pulling from host \S+ failed ` +
		`with status code`)},
}

// statusCode matches an HTTP status among codes only where the error
// states one ("status code 503", "HTTP/1.1 429", ": 401"), so a
// number in an image tag ("app:1.503") is not read as an answer.
func statusCode(codes string) string {
	return `(?:status(?: code)?:? |http/[0-9.]+ |: )(?:` + codes + `)\b`
}

// classifyPull returns the registry-level class of a pull error.
func classifyPull(text string) detection.Mode {
	text = strings.ToLower(text)
	for _, p := range pullPatterns {
		if p.pattern.MatchString(text) {
			return p.class
		}
	}
	return pullImage
}

// classifyRegistryPull is classifyPull for blaming a registry: a pull
// that fails without any cause text becomes pullUnexplained, which
// registryClass lets through only once the pull has waited long enough
// for its reason (PullReasonWait).
func classifyRegistryPull(text string) detection.Mode {
	class := classifyPull(text)
	lower := strings.ToLower(text)
	if class == pullImage && !imageErrorPattern.MatchString(lower) &&
		pullFailingPattern.MatchString(lower) {
		return pullUnexplained
	}
	return class
}

// certErrorPattern anchors the certificate errors a client prints when
// it refuses a peer's certificate. The text is quoted, never read for
// dates.
var certErrorPattern = regexp.MustCompile(`(?i)x509: certificate (has ` +
	`expired or is not yet valid|is not yet valid|has expired|signed by ` +
	`unknown authority|is expired)[^"]*`)

// CertificateError is the quoted x509 error inside text, from "x509:"
// to the end of the error, or "" when text holds none.
func CertificateError(text string) string {
	return strings.TrimSpace(certErrorPattern.FindString(text))
}
