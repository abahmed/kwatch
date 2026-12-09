package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/status"
)

func mcpServer(on bool, items ...incident.Incident) *Server {
	s := NewServer(Options{Token: testToken, Password: testPassword,
		Edition: "Pro", MCP: on},
		clock.Func(func() time.Time { return testEpoch }))
	s.SetIncidents(&fakeIncidents{items: items})
	s.SetStatus(func() status.Report { return status.Report{At: testEpoch} })
	return s
}

func postMCP(s *Server, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

const listCall = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestMCPNeedsTheDashboardToken(t *testing.T) {
	s := mcpServer(true)
	assert.Equal(t, http.StatusUnauthorized, postMCP(s, "", listCall).Code)
	assert.Equal(t, http.StatusUnauthorized,
		postMCP(s, "wrong", listCall).Code)
	w := postMCP(s, testToken, listCall)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "list_incidents")
}

func TestMCPIsNotServedWithoutTheFeature(t *testing.T) {
	w := postMCP(mcpServer(false), testToken, listCall)
	assert.NotContains(t, w.Body.String(), "list_incidents")
}

func TestMCPListFiltersByNamespaceAndWorkload(t *testing.T) {
	a := testIncident("a", "shop", 0)
	b := testIncident("b", "shop", time.Minute)
	c := testIncident("c", "other", 2*time.Minute)
	s := mcpServer(true, a, b, c)

	w := postMCP(s, testToken, `{"jsonrpc":"2.0","id":1,`+
		`"method":"tools/call","params":{"name":"list_incidents",`+
		`"arguments":{"namespace":"shop","workload":"app-b"}}}`)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `app-b`)
	assert.NotContains(t, w.Body.String(), `app-a`)
	assert.NotContains(t, w.Body.String(), `app-c`)
}

func TestAPIListFiltersByWorkload(t *testing.T) {
	s := filterFixture()
	got := listIDs(decodeList(t, get(t, s,
		"/api/incidents?workload=app-n").Body.String()))
	assert.Equal(t, "n", got)
	got = listIDs(decodeList(t, get(t, s,
		"/api/incidents?workload=app-n&workload=app-l").Body.String()))
	assert.Equal(t, "n,l", got)
}

func TestDetailCarriesTheRecurrence(t *testing.T) {
	p := testIncident("r", "shop", 0)
	p.Mode = detection.ModeCrashLoop
	p.History = []incident.Occurrence{{Heard: true,
		Mode: detection.ModeCrashLoop, Fix: incident.FixRollback,
		FixWhat: "rollback to revision 13", FixBy: "alice",
		Opened:   testEpoch.Add(-50 * time.Hour),
		Resolved: testEpoch.Add(-48 * time.Hour)}}
	s := newTestServer(p)

	body := get(t, s, "/api/incidents/r").Body.String()

	assert.Contains(t, body, `"count30d":1`)
	assert.Contains(t, body, `rollback to revision 13`)
	assert.Contains(t, body, "Seen once in the last 30 days. Last fixed "+
		"by alice, rollback to revision 13 (2d ago).")
}
