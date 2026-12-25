package failtext

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErringAndDeniedReadWhatTheOtherSideAnswered(t *testing.T) {
	says := func(pattern string) func(string) bool {
		return func(line string) bool {
			return regexp.MustCompile(pattern).MatchString(
				strings.ToLower(line))
		}
	}
	erring, denied := says(Erring), says(Denied)
	assert.True(t, erring("POST https://pay.example.com/v1: status 503"))
	assert.False(t, erring("GET https://pay.example.com/v1: status 200"))
	for _, line := range []string{
		"The MySQL server is running with the --read-only option so it " +
			"cannot execute this statement",
		"ERROR: cannot execute INSERT in a read-only transaction",
		"READONLY You can't write against a read only replica.",
		"SQLNonTransientConnectionException: Too many connections",
		"FATAL: sorry, too many clients already",
		"IllegalArgumentException: Service Instance cannot be null",
		"No servers available for service: orders",
		"Load balancer does not contain an instance for the service orders",
		"ClientException: Load balancer does not have available server " +
			"for client: orders",
		"503 no healthy upstream",
	} {
		assert.True(t, erring(line), line)
	}
	assert.False(t, erring("opened a read-only file system"))
	assert.True(t, denied("NOAUTH Authentication required"))
	assert.False(t, denied("connection refused"))
}
