package redact

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCredentialsHidesPairsAsProgramsPrintThem(t *testing.T) {
	const secret = "Zx81Qw9Lm2Rt7Yv3"
	for _, in := range []string{
		"{'user': 'app', 'password': '" + secret + "'}",
		`{'db_password': "` + secret + `"}`,
		"{'password': '" + secret,
		`{"password"=>"` + secret + `"}`, `{:password=>"` + secret + `"}`,
		"password => " + secret, "['password' => '" + secret + "']",
		"password: |\n  " + secret + "\n  " + secret + "\nuser: x",
		"login failed using password '" + secret + "'",
		"api key: " + secret, "Access Token: \"" + secret + "\"",
		"cn=app pw=" + secret,
		"https://hooks.slack.com/workflows/T1/A1/1/" + secret,
		"https://hooks.slack.com/triggers/T1/1/" + secret,
	} {
		assert.NotContains(t, Credentials(in), secret, in)
	}
}

func TestCredentialsKeepsWordsAroundQuotedPairs(t *testing.T) {
	for _, in := range []string{
		"{'password': None}", "{'user': 'app', 'host': 'db-1'}",
		"{'token_ttl': 30}", "password 'field' is missing",
		"api key: missing", "access token: expired",
		"{'secret_name': 'db-creds-1'}", "map => list",
	} {
		assert.Equal(t, in, Credentials(in))
	}
	assert.Equal(t, "{'password': '[redacted]', 'host': 'db-1'}",
		Credentials("{'password': 'Zx81Qw9Lm2', 'host': 'db-1'}"))
}
