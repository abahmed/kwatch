package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// noIncident is the tool error for an unknown incident id.
const noIncident = "no incident with that id"

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func textResult(text string, isError bool) toolResult {
	return toolResult{Content: []content{{"text", text}}, IsError: isError}
}

func (s *server) call(
	r *http.Request, raw json.RawMessage,
) (any, *rpcError) {
	var p callParams
	if err := json.Unmarshal(raw, &p); err != nil || p.Name == "" {
		return nil, &rpcError{codeParams, "send a tool name"}
	}
	var args map[string]any
	if len(p.Arguments) > 0 {
		if err := json.Unmarshal(p.Arguments, &args); err != nil {
			return nil, &rpcError{codeParams, "arguments must be an object"}
		}
	}
	switch p.Name {
	case nameList:
		return s.list(r, args), nil
	case nameGet:
		return s.get(r, args), nil
	case nameStatus:
		return s.status(r), nil
	}
	return nil, &rpcError{codeParams, "unknown tool"}
}

// recorder is the in-memory response of a GET to the dashboard API.
type recorder struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (c *recorder) Header() http.Header         { return c.header }
func (c *recorder) Write(b []byte) (int, error) { return c.body.Write(b) }
func (c *recorder) WriteHeader(code int)        { c.code = code }

// read GETs path from the dashboard API in process. It issues no other
// method, which keeps every tool read-only.
func (s *server) read(r *http.Request, path string) ([]byte, int) {
	req, err := http.NewRequestWithContext(
		r.Context(), http.MethodGet, path, nil)
	if err != nil {
		return nil, http.StatusBadRequest
	}
	req.RemoteAddr, req.Host = r.RemoteAddr, r.Host
	rec := &recorder{header: http.Header{}, code: http.StatusOK}
	s.api.ServeHTTP(rec, req)
	return rec.body.Bytes(), rec.code
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func failure(code int) toolResult {
	if code == http.StatusServiceUnavailable {
		return textResult("kwatch is starting; try again in a few "+
			"seconds.", true)
	}
	if code == http.StatusUnauthorized {
		return textResult("kwatch refused the token. Check "+
			"KWATCH_TOKEN.", true)
	}
	return textResult("kwatch could not answer ("+
		strconv.Itoa(code)+").", true)
}

func (s *server) list(r *http.Request, args map[string]any) toolResult {
	q := url.Values{"pageSize": {strconv.Itoa(maxLimit)}}
	state := argString(args, "state")
	if state != "" && state != "active" && state != "resolved" {
		return textResult("state must be active or resolved.", true)
	}
	q.Set("status", orDefault(state, "active"))
	for _, k := range []string{"namespace", "workload", "since"} {
		if v := argString(args, k); v != "" {
			q.Set(k, v)
		}
	}
	body, code := s.read(r, "/api/incidents?"+q.Encode())
	if code == http.StatusBadRequest {
		return textResult(apiMessage(body), true)
	}
	if code != http.StatusOK {
		return failure(code)
	}
	return textResult(shapeList(body, limitOf(args)))
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func limitOf(args map[string]any) int {
	n, ok := args["limit"].(float64)
	if !ok || n < 1 {
		return defaultLimit
	}
	return min(int(n), maxLimit)
}

func (s *server) get(r *http.Request, args map[string]any) toolResult {
	id := argString(args, "id")
	if id == "" || strings.ContainsAny(id, "/?#") {
		return textResult(noIncident, true)
	}
	body, code := s.read(r, "/api/incidents/"+url.PathEscape(id))
	switch code {
	case http.StatusOK:
		return textResult(string(bytes.TrimSpace(body)), false)
	case http.StatusNotFound:
		return textResult(noIncident, true)
	}
	return failure(code)
}

func (s *server) status(r *http.Request) toolResult {
	body, code := s.read(r, "/api/status")
	if code != http.StatusOK {
		return failure(code)
	}
	return textResult(shapeStatus(body))
}

// apiMessage is the plain message of a dashboard error body.
func apiMessage(body []byte) string {
	var e struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil {
		if e.Message != "" {
			return e.Message
		}
		if e.Error != "" {
			return e.Error
		}
	}
	return "the request was refused."
}
