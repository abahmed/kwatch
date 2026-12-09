package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeAPI records every request and answers like the dashboard API.
type fakeAPI struct{ seen []*http.Request }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.seen = append(f.seen, r)
	switch {
	case r.URL.Path == "/api/incidents":
		_, _ = w.Write([]byte(`{"total":3,"incidents":[` +
			`{"id":"inc-3","title":"api is down","state":"open",` +
			`"namespace":"shop","workload":"api","rootCause":"x"},` +
			`{"id":"inc-2","title":"b"},{"id":"inc-1","title":"c"}]}`))
	case r.URL.Path == "/api/incidents/inc-1":
		_, _ = w.Write([]byte(`{"id":"inc-1","recurrence":{"count30d":2}}`))
	case r.URL.Path == "/api/status":
		_, _ = w.Write([]byte(`{"version":"1","edition":"pro",` +
			`"secret":"no","watchedNamespaces":["shop"]}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func rpc(t *testing.T, h http.Handler, body string,
	hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "http://kwatch/mcp",
		strings.NewReader(body))
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func call(t *testing.T, h http.Handler, name, args string) toolResult {
	t.Helper()
	w := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call",`+
		`"params":{"name":"`+name+`","arguments":`+args+`}}`)
	var out struct{ Result toolResult }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out.Result
}

func TestToolsAreExactlyTheThreeReadOnlyOnes(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	w := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var out struct {
		Result struct{ Tools []tool }
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	var names []string
	for _, tl := range out.Result.Tools {
		names = append(names, tl.Name)
		assert.Equal(t, true, tl.Annotations["readOnlyHint"], tl.Name)
	}
	assert.Equal(t, []string{"list_incidents", "get_incident",
		"cluster_status"}, names)
}

func TestInitializeAnswersAKnownProtocol(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{Version: "1.2"})
	w := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"initialize",`+
		`"params":{"protocolVersion":"2025-03-26"}}`)
	assert.Contains(t, w.Body.String(), `"protocolVersion":"2025-03-26"`)
	assert.Contains(t, w.Body.String(), `"name":"kwatch"`)
}

func TestToolsOnlyEverGet(t *testing.T) {
	api := &fakeAPI{}
	h := Handler(api, Info{})
	call(t, h, "list_incidents", `{"namespace":"shop","workload":"api"}`)
	call(t, h, "get_incident", `{"id":"inc-1"}`)
	call(t, h, "cluster_status", `{}`)
	require.Len(t, api.seen, 3)
	for _, r := range api.seen {
		assert.Equal(t, http.MethodGet, r.Method)
	}
	q := api.seen[0].URL.Query()
	assert.Equal(t, "shop", q.Get("namespace"))
	assert.Equal(t, "api", q.Get("workload"))
	assert.Equal(t, "active", q.Get("status"))
}

func TestListIsCappedAndSaysItWasTruncated(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	res := call(t, h, "list_incidents", `{"limit":1}`)
	var out struct {
		Total     int
		Truncated bool
		Incidents []listItem
	}
	require.NoError(t, json.Unmarshal([]byte(res.Content[0].Text), &out))
	assert.Equal(t, 3, out.Total)
	assert.True(t, out.Truncated)
	require.Len(t, out.Incidents, 1)
	assert.Equal(t, "api is down", out.Incidents[0].Summary)
}

func TestUnknownIncidentIsAToolError(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	res := call(t, h, "get_incident", `{"id":"nope"}`)
	assert.True(t, res.IsError)
	assert.Equal(t, "no incident with that id", res.Content[0].Text)
}

func TestGetIncidentReturnsTheDashboardJSON(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	res := call(t, h, "get_incident", `{"id":"inc-1"}`)
	assert.False(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, `"count30d":2`)
}

func TestStatusKeepsOnlyItsFields(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	res := call(t, h, "cluster_status", `{}`)
	assert.Contains(t, res.Content[0].Text, "watchedNamespaces")
	assert.NotContains(t, res.Content[0].Text, "secret")
}

func TestTransportRules(t *testing.T) {
	h := Handler(&fakeAPI{}, Info{})
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, get.Code)

	note := rpc(t, h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	assert.Equal(t, http.StatusAccepted, note.Code)

	foreign := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		"Origin", "https://evil.example")
	assert.Equal(t, http.StatusForbidden, foreign.Code)

	bad := rpc(t, h, `{`)
	assert.Contains(t, bad.Body.String(), "-32700")
	unknown := rpc(t, h, `{"jsonrpc":"2.0","id":1,"method":"x"}`)
	assert.Contains(t, unknown.Body.String(), "-32601")
}
