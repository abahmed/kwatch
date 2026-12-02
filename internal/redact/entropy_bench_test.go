package redact

import (
	"strings"
	"testing"
)

func benchLog(withSecret bool) string {
	text := strings.Join(cleanLogLines(8000), "\n")
	if withSecret {
		text += "\nsession " + tokAlnum32 + "\n" + tokB64URL
	}
	return text
}

func BenchmarkEntropyClean(b *testing.B) {
	text := benchLog(false)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = redactEntropy(text, defaultSettings)
	}
}

func BenchmarkEntropyWithSecrets(b *testing.B) {
	text := benchLog(true)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = redactEntropy(text, defaultSettings)
	}
}

func BenchmarkCredentialsWithEntropy(b *testing.B) {
	text := benchLog(true)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Credentials(text)
	}
}
