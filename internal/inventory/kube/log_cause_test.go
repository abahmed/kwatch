package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFirstErrorLineQuotesWhatWentWrongInATrace(t *testing.T) {
	pool := "2026-03-12 17:17:58.934 ERROR 1 --- [           main] " +
		"com.zaxxer.hikari.pool.HikariPool        : HikariPool-1 - " +
		"Exception during pool initialization."
	cases := map[string]struct {
		lines []string
		want  string
	}{
		"innermost layer": {[]string{"info: starting", pool,
			"\tat com.example.Pool.init(Pool.java:12)",
			"Caused by: com.example.StartException: cannot start",
			"\t... 12 more",
			"Caused by: java.io.IOException: corrupted header",
			"info: bye"}, "java.io.IOException: corrupted header"},
		"layer that names the fault": {[]string{pool,
			"Caused by: com.example.LinkException: link failure",
			"Caused by: java.net.ConnectException: Connection refused",
			"Caused by: com.example.StartException: cannot start"},
			"java.net.ConnectException: Connection refused"},
		"nested in the message": {[]string{"2026-03-17 02:01:12.019  " +
			"WARN 1 --- [           main] WebServerContext : Exception " +
			"encountered; nested exception is com.example.AppException: " +
			"failed; nested exception is com.example.PortInUse" +
			"Exception: Port 12347 is already in use"},
			"com.example.PortInUseException: Port 12347 is already in use"},
		"exception under the logged message": {[]string{pool, "",
			"com.example.jdbc.LinkException: link failure",
			"Caused by: java.net.UnknownHostException: db: Temporary " +
				"failure in name resolution",
			"\tat com.example.Pool.init(Pool.java:12)",
			"com.example.jdbc.LinkException: again"},
			"java.net.UnknownHostException: db: Temporary failure in " +
				"name resolution"},
		"a setting about errors is no error": {[]string{
			"1:M 10 Jan 2026 * <bf> { bf-error-rate : 0.01 }",
			"1:M 10 Jan 2026 * <search> query timeout (ms): 500, " +
				"timeout policy: return",
			"1:M 10 Jan 2026 # Fatal error: can't open dump.rdb: " +
				"Permission denied"},
			"1:M 10 Jan 2026 # Fatal error: can't open dump.rdb: " +
				"Permission denied"},
		"an exception of another line": {[]string{
			"error: cannot read a.conf",
			"com.example.AppException: other"}, "error: cannot read a.conf"},
		"another error is not its cause": {[]string{
			"error: cannot read a.conf", "error: cannot start",
			"Caused by: java.io.IOException: other"},
			"error: cannot read a.conf"},
		"no message after the header": {[]string{"2026-03-17 " +
			"02:01:12.324 ERROR 1 --- [           main] " +
			"o.s.b.d.LoggingFailureAnalysisReporter   : "},
			"2026-03-17 02:01:12.324 ERROR 1 --- [           main] " +
				"o.s.b.d.LoggingFailureAnalysisReporter   :"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, FirstErrorLine(tc.lines))
		})
	}
}
