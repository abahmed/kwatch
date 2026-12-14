package alertmanager

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Path is the one route the receiver serves.
const Path = "/api/alerts/alertmanager"

// maxBody caps a request body at 1 MiB.
const maxBody = 1 << 20

// Handler serves the webhook. It answers with counts and errors only,
// never with names or causes.
type Handler struct {
	token   [sha256.Size]byte
	proc    *Processor
	limit   *limiter
	enabled func() bool
}

// NewHandler builds the handler. enabled may be nil (always on); when it
// reports false the route does not exist (404).
func NewHandler(
	token string, perMinute int, proc *Processor,
	now func() time.Time, enabled func() bool,
) *Handler {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return &Handler{token: sum, proc: proc,
		limit: newLimiter(now, perMinute), enabled: enabled}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != Path || (h.enabled != nil && !h.enabled()) {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	addr := sourceAddr(r)
	if ok, wait := h.limit.allow(addr); !ok {
		tooMany(w, wait)
		return
	}
	if blocked, wait := h.limit.blocked(addr); blocked {
		tooMany(w, wait)
		return
	}
	if !h.authorized(r) {
		h.limit.fail(addr)
		w.Header().Set("WWW-Authenticate", "Bearer")
		reply(w, http.StatusUnauthorized, map[string]string{
			"error": "unauthorized"})
		return
	}
	h.serve(w, r)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		badPayload(w)
		return
	}
	pl, err := parsePayload(body)
	if err != nil {
		badPayload(w)
		return
	}
	reply(w, http.StatusOK, h.proc.Process(pl))
}

// authorized compares the bearer token in constant time; hashing first
// makes the comparison independent of the token's length.
func (h *Handler) authorized(r *http.Request) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(got)))
	return subtle.ConstantTimeCompare(sum[:], h.token[:]) == 1
}

func sourceAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func badPayload(w http.ResponseWriter) {
	reply(w, http.StatusBadRequest, map[string]string{
		"error": "unsupported payload version"})
}

func tooMany(w http.ResponseWriter, wait time.Duration) {
	secs := int((wait + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
	reply(w, http.StatusTooManyRequests, map[string]string{
		"error": "rate limited"})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
