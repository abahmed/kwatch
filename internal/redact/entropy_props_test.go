package redact

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

var entropyCorpus = []string{
	"token " + tokAlnum32, tokB64URL, "s " + tokHex64, awsSecret,
	"GET /v1/orders/" + tokAlnum32 + "/items", "x " + azureAD,
	"image a@sha256:" + tokHex64, "id " + tokHex32,
	"pod checkout-api-7d9f8b6c5-kq2xz", "Authorization: Bearer " + tokB64URL,
	"password=" + tokAlnum32, "plain text only",
}

func TestEntropyIsIdempotent(t *testing.T) {
	for _, in := range entropyCorpus {
		once := Credentials(in)
		if twice := Credentials(once); twice != once {
			t.Errorf("not idempotent: %q -> %q -> %q", in, once, twice)
		}
	}
}

func FuzzEntropy(f *testing.F) {
	for _, in := range entropyCorpus {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := Credentials(in)
		if utf8.ValidString(in) && !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 out for %q", in)
		}
		if twice := Credentials(out); twice != out {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, out, twice)
		}
		if len(out) > len(StripControl(in))*2+64 {
			t.Fatalf("output grew: %d -> %d", len(in), len(out))
		}
	})
}

// cleanLogLines builds ordinary log lines that hold no secret.
func cleanLogLines(n int) []string {
	lines := make([]string, 0, n)
	for i := 0; i < n; i++ {
		switch i % 5 {
		case 0:
			lines = append(lines, fmt.Sprintf(
				"2026-11-30T10:%02d:%02dZ level=info msg=\"request handled\" "+
					"path=/api/v1/orders/%d status=200 took=%dms", i%60, i%59, i, i%900))
		case 1:
			lines = append(lines, fmt.Sprintf(
				"dial tcp 10.0.%d.%d:5432: connect: connection refused", i%255, i%250))
		case 2:
			lines = append(lines, fmt.Sprintf(
				"pod checkout-api-7d9f8b6c5-k%dxz restarted, image ghcr.io/org/"+
					"app:v1.%d.2", i%9, i%40))
		case 3:
			lines = append(lines, fmt.Sprintf(
				"java.lang.IllegalStateException at "+
					"com.acme.payment.PaymentProcessorServiceImpl.run(%d)", i))
		default:
			lines = append(lines, fmt.Sprintf(
				"trace_id=%s span=%016x container containerd://%s", tokHex32, i, tokHex64))
		}
	}
	return lines
}

// The gate: entropy must not touch ordinary lines.
func TestEntropyFalsePositiveRate(t *testing.T) {
	lines := cleanLogLines(10000)
	hits := 0
	for _, l := range lines {
		if redactEntropy(l, defaultSettings) != l {
			hits++
		}
	}
	if rate := float64(hits) / float64(len(lines)); rate >= 0.002 {
		t.Fatalf("entropy hit %d of %d clean lines", hits, len(lines))
	}
}

func TestEntropyAllocatesNothingOnCleanText(t *testing.T) {
	text := strings.Join(cleanLogLines(50), "\n")
	if n := testing.AllocsPerRun(50, func() {
		_ = redactEntropy(text, defaultSettings)
	}); n != 0 {
		t.Fatalf("clean text allocated %v times", n)
	}
}
