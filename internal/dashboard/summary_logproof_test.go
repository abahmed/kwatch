package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func firstLogProof(lines ...string) string {
	d := IncidentDetail{CapturedLogLines: lines}
	got := logProof(&d)
	if len(got) == 0 {
		return ""
	}
	return got[0].Detail
}

// A wrapped .NET exception: the proof is the innermost cause, never
// the marker that ends the inner stack trace.
func TestLogProofSkipsTheDotNetTraceMarker(t *testing.T) {
	assert.Equal(t, "System.InvalidOperationException: Unable to "+
		"resolve service for type 'Foo.IBar'.", firstLogProof(
		"Unhandled exception. System.AggregateException: Some services "+
			"are not able to be constructed",
		"---> System.InvalidOperationException: Error while validating",
		"---> System.InvalidOperationException: Unable to resolve "+
			"service for type 'Foo.IBar'.",
		"--- End of inner exception stack trace ---"))
}

func TestLogProofReadsTheJavaRootCause(t *testing.T) {
	assert.Equal(t, "java.io.IOException: disk failure", firstLogProof(
		"Exception in thread \"main\" java.lang.IllegalStateException: "+
			"boot failed",
		"\tat com.example.Main.main(Main.java:10)",
		"Caused by: java.io.IOException: disk failure",
		"\tat com.example.Disk.read(Disk.java:4)",
		"... 3 more"))
}

func TestLogProofReadsThePythonException(t *testing.T) {
	assert.Equal(t, "ValueError: bad port", firstLogProof(
		"Traceback (most recent call last):",
		`  File "app.py", line 3, in <module>`,
		"ValueError: bad port"))
}

func TestLogProofReadsTheGoPanic(t *testing.T) {
	assert.Equal(t, "panic: nil map write", firstLogProof(
		"panic: nil map write",
		"goroutine 1 [running]:",
		"main.main()"))
}

func TestLogProofReadsTheNodeError(t *testing.T) {
	assert.Equal(t, "Error: connect ECONNREFUSED 10.0.0.1:5432",
		firstLogProof("Error: connect ECONNREFUSED 10.0.0.1:5432",
			"    at TCPConnectWrap.afterConnect (node:net:1:1)",
			"    at process.emit (node:events:1:1)"))
}

func TestLogProofKeepsTheNewestPlainErrorLine(t *testing.T) {
	assert.Equal(t, "FATAL could not open db", firstLogProof(
		"error: early", "listening on :80", "FATAL could not open db",
		"shutting down"))
	assert.Empty(t, firstLogProof("--- End of inner exception stack "+
		"trace ---", "   at Foo.Bar()"))
}

// An info line is never the last error, whatever its words say: a
// setting printed at start ("timeout: False") or a health check's
// own report at info level.
func TestLogProofSkipsInfoLines(t *testing.T) {
	assert.Empty(t, firstLogProof(
		"[14:38:09 INF ]     Use sliding invisibility timeout: False."))
	assert.Empty(t, firstLogProof(`{"level":"info","ts":1.5,`+
		`"logger":"controller-runtime.healthz",`+
		`"msg":"healthz check failed","statuses":[{},{}]}`))
	assert.Empty(t, firstLogProof(
		`level=info msg="request denied by policy"`))
}

func TestLogProofKeepsWarningsAndErrors(t *testing.T) {
	assert.Equal(t, "[11:31:16 WRN] Cannot calculate distance",
		firstLogProof("[11:31:16 WRN] Cannot calculate distance"))
	assert.Equal(t, "[11:31:17 ERR] Unhandled exception",
		firstLogProof("[11:31:17 ERR] Unhandled exception",
			"[11:31:18 INF] Request finished: timeout 30s"))
	assert.Equal(t, `{"level":"error","msg":"reconcile failed"}`,
		firstLogProof(`{"level":"error","msg":"reconcile failed"}`))
}

// A line without a level keeps the word test: a shell or the runtime
// says what failed in plain words.
func TestLogProofKeepsLevelLessErrors(t *testing.T) {
	assert.Equal(t, "exec /usr/bin/sh: exec format error",
		firstLogProof("exec /usr/bin/sh: exec format error"))
	assert.Equal(t, "wget: can't connect to remote host: "+
		"Connection refused", firstLogProof("wget: can't connect to "+
		"remote host: Connection refused"))
	assert.Empty(t, firstLogProof("listening on :8080"))
}

func TestLogProofOfAMemoryKillSkipsWarnings(t *testing.T) {
	d := IncidentDetail{memoryKill: true, CapturedLogLines: []string{
		"[08:07:41 WRN] Failed to determine the https port"}}
	assert.Empty(t, logProof(&d))
	d.CapturedLogLines = append(d.CapturedLogLines, "[08:07:50 ERR] boom")
	assert.Equal(t, "[08:07:50 ERR] boom", logProof(&d)[0].Detail)
}
