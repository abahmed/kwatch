package redact

import (
	"strings"
	"testing"
)

func join(parts ...string) string { return strings.Join(parts, "") }

// Fabricated, non-live values, joined so scanners do not flag the file.
var (
	tokAlnum32 = join("a8Xk29sL", "pQ0zVn47", "RtYh1BcD", "e3FgHj56")
	tokB64URL  = join("q3Vn_8kLz2", "XcP0wR7yTb", "M5dHs-4JfA",
		"u9GeN1oKiQ", "6Zx")
	tokHex64 = join("9f86d081884c7d65", "9a2feaa0c55ad015",
		"a3bf4f1b2b0b822c", "d15d6c15b0f00a08")
	tokHex32  = "9f86d081884c7d659a2feaa0c55ad015"
	tokB64Pad = join("dGhpcy1pcy1h", "LXNlY3JldC1r", "ZXktYnl0ZXM",
		"wMTIzNDU2Nz=")
	awsSecret = join("wJalrXUtnFEMI/", "K7MDENG/bPxRfiCY", "EXAMPLEKEY")
	azureAD   = "abc" + "8Q~" + "Zx9kQ2mPa7Lw4Rt5Yh6Bc1De2Fg3Hj4"
	googleRef = "1//" + "0gXk29sLpQ0zVn47RtYh1BcDe3FgHj56KlMn"
	azureKey  = strings.Repeat("Ab3dEf+h", 10) + "Xy9kLm" + "=="
)

type pair struct{ name, in, want string }

func TestEntropyRedactsUnusualSecrets(t *testing.T) {
	for _, tc := range []pair{
		{"alnum 32", "Unable to authenticate: token " + tokAlnum32 +
			" invalid", "Unable to authenticate: token [redacted] invalid"},
		{"base64url", "got " + tokB64URL + " from vendor",
			"got [redacted] from vendor"},
		{"hex 64", "session " + tokHex64, "session [redacted]"},
		{"hex 32 unkeyed", "session " + tokHex32, "session [redacted]"},
		{"base64 padded", "blob=" + tokB64Pad, "blob=[redacted]"},
		{"aws secret alone", "credential used " + awsSecret + " today",
			"credential used [redacted] today"},
		{"quoted", `("` + tokAlnum32 + `")`, `("[redacted]")`},
		{"angle", "<" + tokAlnum32 + ">", "<[redacted]>"},
		{"url encoded", "v " + strings.ReplaceAll(awsSecret, "/", "%2F"),
			"v [redacted]"},
		{"path segment", "GET /v1/orders/" + tokAlnum32 + "/items",
			"GET /v1/orders/[redacted]/items"},
		{"azure ad", "client " + azureAD + " failed",
			"client [redacted] failed"},
		{"google refresh", "refresh " + googleRef, "refresh [redacted]"},
		{"azure storage", "key " + azureKey, "key [redacted]"},
		{"multi line body", "x\n" + tokB64URL + "\ny", "x\n[redacted]\ny"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Credentials(tc.in); got != tc.want {
				t.Errorf("Credentials(%q)\n got %q\nwant %q",
					tc.in, got, tc.want)
			}
		})
	}
}

func keepLines() []string {
	return []string{
		"dial tcp 10.0.3.14:5432: connect: connection refused",
		`Back-off pulling image "ghcr.io/org/app:v1.4.2"`,
		"image nginx@sha256:" + tokHex64,
		`Get "https://registry-1.docker.io/v2/library/nginx/manifests/` +
			`sha256:` + tokHex64 + `": 401`,
		"OOMKilled containerd://" + tokHex64,
		"containerID: docker://" + tokHex64,
		"pod checkout-api-7d9f8b6c5-kq2xz restarted",
		"/var/lib/kubelet/pods/6f5b1c2d-3e4f-4a5b-8c9d-0e1f2a3b4c5d/" +
			"volumes/kubernetes.io~secret/tls",
		"uid 6f5b1c2d-3e4f-4a5b-8c9d-0e1f2a3b4c5d",
		"java.lang.NullPointerException at " +
			"com.acme.payment.PaymentProcessorServiceImpl.processTransaction",
		"at com.acme.payment.PaymentProcessorServiceImpl$InnerHandlerFactory",
		"AccessDenied: User arn:aws:iam::123456789012:user/ci is not " +
			"authorized",
		`x509: certificate signed by unknown authority (possibly because ` +
			`of "crypto/rsa: verification error")`,
		"request_id=" + tokHex32,
		"trace_id: " + tokHex32,
		"traceparent: 00-" + tokHex32 + "-00f067aa0ba902b7-01",
		"commit 3f786850e387550fdab836ed7e6dc881de23001b",
		"etag=" + tokHex32,
		`expr: sum(rate(http_requests_total{job="api"}[5m]))`,
		"very-long-service-name-production-eu-west-1-internal",
		"ERROR: S3 bucket my-company-prod-backups-2024-eu-west-1 not found",
		"sh.helm.release.v1.myapp.v12",
		"image repo/app:1.27.3-alpine3.18-perl-extras-buildx",
		"KUBERNETES_SERVICE_PORT_443_TCP_ADDR_HOSTNAME",
		"kafka-0.kafka-headless.prod.svc.cluster.local:9092",
		"PATCH /api/now/table/incident/9d385017c611228701d22104cc95c371",
		"2026-11-30T10:11:12.123456789Z",
		`"uid":"2d5f789668f35338-ClusterRole"`,
		"env[0].valueFrom.configMapKeyRef",
		"yaml.NewYAMLOrJSONDecoder(reader)",
		"https://github.com/o/r/commit/" +
			"4f9c2a1b7d3e5f60718293a4b5c6d7e8f9012345",
		"data: LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUJrVENDQVRlZ0F3" +
			"SUJBZ0lVQ2VydGlmaWNhdGU=",
	}
}

func TestEntropyKeepsEvidence(t *testing.T) {
	for _, line := range keepLines() {
		if got := Credentials(line); got != line {
			t.Errorf("changed %q to %q", line, got)
		}
	}
}

func TestEntropyPrivateKeyInBase64IsRedacted(t *testing.T) {
	in := join("LS0tLS1CRUdJTiBQUklWQVRFIEtFWS0tLS0tCk1JSUV2Z0lCQURBTkJna3",
		"Foa2lHOXcwQkFRRUZBQVNDQktnd2dnU2tBZ0VBQW9JQkFRRHg=")
	got := Credentials("k: " + in)
	if strings.Contains(got, "LS0tLS1C") {
		t.Errorf("private key survived: %q", got)
	}
}

func TestEntropyOffKeepsToken(t *testing.T) {
	if err := Configure(Options{Entropy: false}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Configure(DefaultOptions()) })
	in := "tok " + tokAlnum32
	if got := Credentials(in); got != in {
		t.Errorf("entropy off changed %q to %q", in, got)
	}
}

func TestNewKeyNamesAreRedacted(t *testing.T) {
	for _, in := range []string{
		"jwt=abc12345xyz", "otp=123456", "salt: s3cretv4lue",
		"connection_string=Server=x;Pwd=y",
		"X-Auth: abcdef123456", "mnemonic=word1 word2",
	} {
		got := Credentials(in)
		if !strings.Contains(got, "[redacted]") {
			t.Errorf("not redacted: %q -> %q", in, got)
		}
	}
}
