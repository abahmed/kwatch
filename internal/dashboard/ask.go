package dashboard

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/question"
)

// Questions reads typed questions; question.Reader satisfies it. It only
// picks the kind of answer, the facts come from kwatch.
type Questions interface {
	Clean(text string, isName func(string) string) string
	Kind(clean string) question.Kind
	// Known reports a word that is no typing mistake.
	Known(word string) bool
}

const (
	maxQuestion     = 300
	maxQuestionBody = 2048
	// sureLead is the lead under which the model alone is not certain.
	sureLead = .5
	// maxAsking is one question being read and a few waiting; the wait
	// stays inside the server's write timeout.
	maxAsking = 4
	askWait   = 6 * time.Second
)

// questionBox is the question box: absent unless SetQuestions ran.
type questionBox struct {
	reader atomic.Pointer[Questions]
	asking atomic.Int32
	turn   chan struct{}
}

// SetQuestions turns the question box on.
func (s *Server) SetQuestions(q Questions) {
	if s == nil || q == nil {
		return
	}
	s.ask.turn = make(chan struct{}, 1)
	s.ask.reader.Store(&q)
}

// asksQuestions reports whether the question box is on.
func (s *Server) asksQuestions() bool { return s.ask.reader.Load() != nil }

type askRequest struct {
	Q string `json:"q"`
	// As is the choice picked after kwatch asked back; empty at first.
	As string `json:"as,omitempty"`
}

// AskResponse is the /api/ask response.
type AskResponse struct {
	Answer string `json:"answer"`
	// Command is the fix step's command, shown apart so it can be
	// copied.
	Command string `json:"command,omitempty"`
	// More is how to look further by hand, shown under the answer.
	More string `json:"more,omitempty"`
	// Lines are log lines, shown as they are.
	Lines  []string  `json:"lines,omitempty"`
	Links  []AskLink `json:"links"`
	Kind   string    `json:"kind"`
	Period string    `json:"period"`
	Sure   bool      `json:"sure"`
	// Choices are the facts to pick from when kwatch asks back, or,
	// beside a sure answer, the other facts that may have been meant.
	Choices []AskChoice `json:"choices,omitempty"`
	// facts are the kinds of fact the answer was built to hold; they
	// are not sent.
	facts []string
	// alike is another kind the same answer serves: how the nodes are is
	// both their state and what is wrong with them.
	alike string
}

// AskChoice is a fact kwatch offers; its kind goes back as "as" with the
// same question.
type AskChoice struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Question is what to ask when this is picked, when the choice is
	// between names and not between facts.
	Question string `json:"question,omitempty"`
}

// AskLink is an incident the answer is about.
type AskLink struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// chosen reads every question as the fact the person picked.
type chosen struct {
	Questions
	kind string
}

func (c chosen) Kind(clean string) question.Kind {
	if topicPhrases[c.kind] != "" {
		if r, ok := c.Questions.(topicReader); ok {
			if kind := r.AsTopic(clean, c.kind); kind.Name != "" {
				return kind
			}
		}
		return question.Kind{Name: "other", Lead: 1}
	}
	return question.Kind{Name: c.kind, Lead: 1}
}

// topicReader is a model that can read a question as one topic.
type topicReader interface {
	AsTopic(clean, topic string) question.Kind
}

// askHandler serves POST /api/ask. It changes nothing.
func (s *Server) askHandler(w http.ResponseWriter, r *http.Request) {
	reader := s.ask.reader.Load()
	if reader == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	text, as, ok := s.readQuestion(w, r)
	if !ok {
		return
	}
	zone, err := parseZone(r.URL.Query())
	if err != nil {
		writeBadQuery(w, err)
		return
	}
	v := s.view()
	if v == nil {
		unavailable(w)
		return
	}
	release, ok := s.waitTurn(r.Context())
	if !ok {
		w.Header().Set("Retry-After", "2")
		writeError(w, http.StatusTooManyRequests,
			"kwatch is reading other questions; try again")
		return
	}
	defer release()
	reads := *reader
	if as != "" {
		reads = chosen{reads, as}
	}
	writeJSON(w, r, s.answer(r.Context(), v, reads, text, zone))
}

func (s *Server) readQuestion(
	w http.ResponseWriter, r *http.Request,
) (string, string, bool) {
	if !onlyPost(w, r) {
		return "", "", false
	}
	if !s.auth.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross-origin request")
		return "", "", false
	}
	ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || ct != "application/json" {
		writeError(w, http.StatusBadRequest, "send JSON")
		return "", "", false
	}
	var req askRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, maxQuestionBody+1))
	if err != nil || len(body) > maxQuestionBody ||
		json.Unmarshal(body, &req) != nil {
		writeError(w, http.StatusBadRequest, "bad request body")
		return "", "", false
	}
	text := strings.TrimSpace(req.Q)
	if text == "" || utf8.RuneCountInString(text) > maxQuestion {
		writeError(w, http.StatusBadRequest,
			"a question has 1 to 300 characters")
		return "", "", false
	}
	if req.As != "" && askPhrases[req.As] == "" &&
		topicPhrases[req.As] == "" {
		writeError(w, http.StatusBadRequest, "unknown choice")
		return "", "", false
	}
	return text, req.As, true
}

// waitTurn lets one question run at a time. Few may wait, each no longer
// than askWait and only while its caller is there.
func (s *Server) waitTurn(ctx context.Context) (func(), bool) {
	if s.ask.asking.Add(1) > maxAsking {
		s.ask.asking.Add(-1)
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, askWait)
	defer cancel()
	select {
	case s.ask.turn <- struct{}{}:
		return func() {
			<-s.ask.turn
			s.ask.asking.Add(-1)
		}, true
	case <-ctx.Done():
		s.ask.asking.Add(-1)
		return nil, false
	}
}
