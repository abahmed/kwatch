package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
)

// maxBody bounds a request: tool arguments are a few short strings.
const maxBody = 64 << 10

// latestProtocol is the protocol revision kwatch answers when the
// client asks for one it does not know.
const latestProtocol = "2025-06-18"

var protocols = []string{latestProtocol, "2025-03-26", "2024-11-05"}

// JSON-RPC error codes.
const (
	codeParse    = -32700
	codeInvalid  = -32600
	codeNoMethod = -32601
	codeParams   = -32602
)

// Info names the server in the initialize answer.
type Info struct{ Version string }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Handler serves the endpoint. api is the dashboard's authenticated
// /api handler: a tool reads it with GET only, so every tool is
// read-only by construction. The caller must put the dashboard's sign-in
// in front of it.
func Handler(api http.Handler, info Info) http.Handler {
	s := &server{api: api, info: info}
	return http.HandlerFunc(s.serve)
}

type server struct {
	api  http.Handler
	info Info
}

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		// No server-initiated stream: a GET is answered with 405 as
		// the streamable HTTP transport allows.
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Send requests with POST.",
			http.StatusMethodNotAllowed)
		return
	}
	if !sameOrigin(r) {
		http.Error(w,
			"Origin not allowed. Use a non-browser MCP client.",
			http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		write(w, response{Error: &rpcError{codeInvalid,
			"request too large"}})
		return
	}
	var req request
	body = bytes.TrimSpace(body)
	if err := json.Unmarshal(body, &req); err != nil ||
		req.JSONRPC != "2.0" || req.Method == "" {
		code, msg := codeParse, "invalid JSON"
		if err == nil {
			code, msg = codeInvalid, "send one JSON-RPC 2.0 request"
		}
		write(w, response{Error: &rpcError{code, msg}})
		return
	}
	if len(req.ID) == 0 {
		// A notification or a client response: nothing to answer.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	write(w, s.dispatch(r, req))
}

// sameOrigin refuses a browser request from another origin, which is
// how DNS rebinding reaches a local server. Requests without an Origin
// header (every MCP client that is not a browser) pass.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func (s *server) dispatch(r *http.Request, req request) response {
	out := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		out.Result = s.initialize(req.Params)
	case "ping":
		out.Result = struct{}{}
	case "tools/list":
		out.Result = map[string]any{"tools": toolList()}
	case "tools/call":
		out.Result, out.Error = s.call(r, req.Params)
	default:
		out.Error = &rpcError{codeNoMethod, "unknown method"}
	}
	return out
}

func (s *server) initialize(params json.RawMessage) map[string]any {
	var in struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &in)
	version := latestProtocol
	if slices.Contains(protocols, in.ProtocolVersion) {
		version = in.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo": map[string]any{
			"name": "kwatch", "version": s.info.Version},
	}
}

func write(w http.ResponseWriter, v response) {
	if v.JSONRPC == "" {
		v.JSONRPC = "2.0"
	}
	if v.ID == nil {
		v.ID = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
