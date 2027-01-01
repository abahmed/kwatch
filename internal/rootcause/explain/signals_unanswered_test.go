package explain

import "testing"

// A call whose only words are that it timed out, with nothing saying
// it connected, may have got no answer: Python's socket timeout and
// BusyBox wget say no more for a connect that a policy drops. A read,
// a query or a statement that timed out ran on a connection that was
// made.
func TestUnansweredSignalReadsAPlainCallTimeout(t *testing.T) {
	for _, text := range []string{
		"request failed: redis error: timed out",
		"GET ingest failed: wget: download timed out",
		"socket.timeout: timed out",
		"timed out",
	} {
		if !hasSignal(SignalUnanswered, text) {
			t.Errorf("%q must match", text)
		}
	}
	for _, text := range []string{
		"java.net.SocketTimeoutException: Read timed out",
		"redis: read timed out",
		"The read operation timed out",
		"query timed out after 30s",
		"canceling statement due to statement timeout",
		"Lock wait timeout exceeded; try restarting transaction",
		"Readiness probe failed: command timed out",
		"error: request timed out waiting for the response",
	} {
		if hasSignal(SignalUnanswered, text) {
			t.Errorf("%q must not match", text)
		}
	}
}
