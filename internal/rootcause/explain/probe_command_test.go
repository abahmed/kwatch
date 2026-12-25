package explain

import "testing"

func TestProbeCommandWords(t *testing.T) {
	for text, want := range map[string]string{
		`Readiness probe failed: command timed out: "wget http://db:8080/"` +
			` timed out after 1s`: `command timed out: "wget ` +
			`http://db:8080/" timed out after 1s`,
		`Readiness probe failed: Get "http://10.244.0.9:8080/": EOF`: "",
		`Liveness probe failed: dial tcp 10.244.0.9:80: refused`:     "",
		`Readiness probe failed: HTTP probe failed with statuscode: ` +
			`500`: "",
		`error: cannot connect to db:8080`: "",
	} {
		if got := probeCommandWords(text); got != want {
			t.Errorf("probeCommandWords(%q) = %q, want %q", text, got, want)
		}
	}
}
