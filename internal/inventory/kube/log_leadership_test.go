package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFirstErrorLineReadsTheProgramsOwnLevels(t *testing.T) {
	const (
		info = `2026-01-01T00:16:31.174Z	INFO	webhook	tls error handler set`
		warn = `W0101 11:06:55.265237       1 logging.go:55] grpc: failed ` +
			`to connect to {Addr: "127.0.0.1:2379"}`
		lived = `E0101 00:15:14.948565       1 options.go:205] "failed to ` +
			`read manifest" err="file is empty"`
		lost = `E0101 00:49:02.368350       1 server.go:337] ` +
			`"Leaderelection lost"`
	)
	const springPort = `2026-01-01 00:00:01.000  WARN 1 --- [main] ` +
		`Context : refresh cancelled; PortInUseException: Port 18888 ` +
		`is already in use`
	for name, tc := range map[string]struct {
		lines []string
		want  string
	}{
		"the exit, not an error it lived through": {
			[]string{info, warn, lived, lost}, `"Leaderelection lost"`},
		"an error over a warning": {[]string{warn, lived},
			`"failed to read manifest" err="file is empty"`},
		"a warning alone": {[]string{info, warn},
			`grpc: failed to connect to {Addr: "127.0.0.1:2379"}`},
		"a warning that names the fault over what follows it": {
			[]string{springPort, "Error starting ApplicationContext."},
			springPort[len("2026-01-01 00:00:01.000  WARN 1 --- [main] "+
				"Context : "):]},
		"info is no failure": {[]string{info}, ""},
	} {
		assert.Equal(t, tc.want, FirstErrorLine(tc.lines), name)
	}
}
