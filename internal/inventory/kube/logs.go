package kube

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/redact"
)

const (
	logTailLines = 200
	// crashTailLines and crashKeepBytes bound the previous-run read that
	// looks for the crash's first error line.
	crashTailLines = 50
	crashKeepBytes = 16 << 10
	// startErrorAfter is how many lines after a run's first error line
	// are kept with it when the tail no longer holds it.
	startErrorAfter = 2
	// logFetchBytes is asked of the API server, logLimitBytes is kept.
	// The server applies LimitBytes to the start of the tail, so a tail
	// over the limit loses its end, where the crash message is; kwatch
	// asks for more and keeps the end itself, and asks for fewer lines
	// when even more is cut (fetchTail).
	logFetchBytes  = 256 << 10
	logLimitBytes  = 64 << 10
	logFetchBudget = 8 * time.Second
	maxLogExcerpt  = 5
)

// errorLine matches lines that usually carry the failure, including
// named errors such as "ValueError:" or "IllegalStateException".
var errorLine = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|` +
	`failed|refused|timeout|denied|cannot|unable|traceback|oomkilled|` +
	`bad address)\b|` +
	`\w(error|exception)\b`)

// errorSetting is a setting or a measure about errors ("bf-error-rate:
// 0.01") or the value of a timeout ("query timeout (ms): 500"), which
// programs print at start: it reports no error.
var errorSetting = regexp.MustCompile(
	`(?i)\b(?:\w+-)*error-(?:rate|ratio|level|log|page|pages|handler|` +
		`reporting)\b|\btimeout(?: ?\((?:ms|s|sec|seconds)\))?` +
		`["']?\s*[:=]\s*["']?\d+|\btimeout policy\b`)

// base64Line matches a line that is nothing but a long base64 run, such as
// the body of a key whose BEGIN line fell outside the log tail.
var base64Line = regexp.MustCompile(`^[A-Za-z0-9+/_-]{40,}={0,2}$`)

// runtimeLogFailure matches what the kubelet or container runtime writes
// into the log body when it cannot read the container's log file. It is
// the node's error, not the application's, so it is never output.
var runtimeLogFailure = regexp.MustCompile(`(?i)^(` +
	`unable to retrieve container logs for |` +
	`failed to try resolving symlinks in path|` +
	`rpc error: .*(container|task) .*not found|` +
	`container \S+ not found|` +
	`failed to get container logs? )`)

// IsRuntimeLogFailure reports text that is the kubelet or runtime failing
// to read a container's log, not anything the application said.
func IsRuntimeLogFailure(text string) bool {
	return runtimeLogFailure.MatchString(strings.TrimSpace(text))
}

// IsErrorLine reports whether a log line looks like it carries a failure:
// by its words, or by an explicit level of error or worse ("[emerg]
// unknown directive"). A line marked info or lower is none, whatever
// its words say.
func IsErrorLine(line string) bool {
	if belowWarning(levelWord(line)) {
		return false
	}
	if errorLine.MatchString(errorSetting.ReplaceAllString(line, "")) {
		return true
	}
	isErr, found := lineLevel(line)
	return found && isErr
}

// LogReader fetches a container's recent output for evidence.
type LogReader struct {
	Client kubernetes.Interface
}

// Excerpt returns the most telling lines of a container's previous (or,
// when it has not restarted, current) output: error-looking lines, else
// the last lines. Output is redacted before it leaves this function.
func (r LogReader) Excerpt(
	ctx context.Context, container inventory.EntityID,
) []string {
	return ErrorExcerpt(r.Lines(ctx, container))
}

// Lines returns the recent output of a container's previous run, or of
// its current run when it has not restarted, oldest first. Every line is
// redacted and bounded; blank lines are dropped. It reads at most
// logTailLines lines within logFetchBudget and keeps their last
// logLimitBytes bytes.
func (r LogReader) Lines(
	ctx context.Context, container inventory.EntityID,
) []string {
	for _, previous := range []bool{true, false} {
		body, _, err := r.read(ctx, container, previous, logTailLines)
		if err == nil && len(bytes.TrimSpace(body)) > 0 {
			return logLines(lastBytes(body, logLimitBytes))
		}
	}
	return nil
}

// CurrentLines returns the recent output of a container's current run
// only, oldest first, redacted and bounded like Lines. It is for a
// container that is still running, such as a stuck init container.
func (r LogReader) CurrentLines(
	ctx context.Context, container inventory.EntityID,
) []string {
	lines, _ := r.CurrentRunLines(ctx, container)
	return lines
}

// CurrentRunLines is CurrentLines with the read's error: an error
// means the read failed (a Forbidden one means pods/log is not granted).
func (r LogReader) CurrentRunLines(
	ctx context.Context, container inventory.EntityID,
) ([]string, error) {
	body, _, err := r.read(ctx, container, false, crashTailLines)
	if err != nil {
		return nil, err
	}
	return logLines(lastBytes(body, crashKeepBytes)), nil
}

// PreviousLines returns the output of a container's previous run only,
// never of the current one, as Lines would. An empty result with a nil
// error means the previous run printed nothing; an error means the
// read failed (a Forbidden one means pods/log is not granted).
func (r LogReader) PreviousLines(
	ctx context.Context, container inventory.EntityID,
) ([]string, error) {
	body, _, err := r.read(ctx, container, true, crashTailLines)
	if err != nil {
		return nil, err
	}
	return logLines(lastBytes(body, crashKeepBytes)), nil
}

// PreviousLinesFromStart is PreviousLines for a run that stopped soon
// after it started: a program that stops at start prints its error
// first and a long stack trace after it, past the tail. When the tail
// is full, the run's first error line (and the lines after it) from its
// start come first, unless the tail already holds them. Only for short
// runs: a long run's early lines say nothing of how it ended.
func (r LogReader) PreviousLinesFromStart(
	ctx context.Context, container inventory.EntityID,
) ([]string, error) {
	return r.linesFromStart(ctx, container, true)
}

// CurrentLinesFromStart is PreviousLinesFromStart for the current run of a
// container that stopped and was not restarted.
func (r LogReader) CurrentLinesFromStart(
	ctx context.Context, container inventory.EntityID,
) ([]string, error) {
	return r.linesFromStart(ctx, container, false)
}

func (r LogReader) linesFromStart(
	ctx context.Context, container inventory.EntityID, previous bool,
) ([]string, error) {
	body, asked, err := r.read(ctx, container, previous, crashTailLines)
	if err != nil {
		return nil, err
	}
	tail := logLines(lastBytes(body, crashKeepBytes))
	// Counted on the raw body: blank and filtered lines fill the tail too.
	if bytes.Count(body, []byte{'\n'}) < int(asked) {
		return tail, nil
	}
	return append(notIn(r.firstError(ctx, container, previous), tail),
		tail...), nil
}

// notIn keeps the lines of head that tail does not hold.
func notIn(head, tail []string) []string {
	seen := make(map[string]bool, len(tail))
	for _, line := range tail {
		seen[line] = true
	}
	var out []string
	for _, line := range head {
		if !seen[line] {
			out = append(out, line)
		}
	}
	return out
}

// firstError reads the start of one run of a container and returns
// its first error line and the startErrorAfter lines that follow it
// (the detail many runtimes print on the next lines), or nil.
func (r LogReader) firstError(
	ctx context.Context, container inventory.EntityID, previous bool,
) []string {
	body, err := r.readHead(ctx, container, previous)
	if err != nil {
		return nil
	}
	head := logLines(body)
	for i, line := range head {
		if IsErrorLine(line) {
			return head[i:min(len(head), i+1+startErrorAfter)]
		}
	}
	return nil
}

// readHead fetches the first crashKeepBytes of one run of a container:
// LimitBytes without TailLines counts from the start of the log.
func (r LogReader) readHead(
	ctx context.Context, container inventory.EntityID, previous bool,
) ([]byte, error) {
	pod, name, ok := strings.Cut(container.Name, "/")
	if !ok || r.Client == nil {
		return nil, errors.New("no log client or container name")
	}
	fetchCtx, cancel := context.WithTimeout(ctx, logFetchBudget)
	defer cancel()
	limit := int64(crashKeepBytes)
	body, err := r.Client.CoreV1().Pods(container.Namespace).GetLogs(
		pod, &corev1.PodLogOptions{
			Container: name, Previous: previous, LimitBytes: &limit,
		}).DoRaw(fetchCtx)
	if err != nil {
		return nil, err
	}
	// The limit can cut the last line; keep whole lines only.
	if i := bytes.LastIndexByte(body, '\n'); i >= 0 {
		body = body[:i+1]
	}
	return body, nil
}

// read fetches one run's log tail within logFetchBudget. tail is how
// many lines the body holds at most (fetchTail may ask for fewer).
func (r LogReader) read(
	ctx context.Context, container inventory.EntityID, previous bool,
	lines int64,
) (body []byte, tail int64, err error) {
	pod, name, ok := strings.Cut(container.Name, "/")
	if !ok || r.Client == nil {
		return nil, 0, errors.New("no log client or container name")
	}
	fetchCtx, cancel := context.WithTimeout(ctx, logFetchBudget)
	defer cancel()
	limit := int64(logFetchBytes)
	body, tail, err = r.fetchTail(fetchCtx, container.Namespace, pod,
		corev1.PodLogOptions{Container: name, Previous: previous,
			TailLines: &lines, LimitBytes: &limit})
	if err == nil && previous && logGone(body) {
		return nil, 0, apierrors.NewNotFound(
			corev1.Resource("pods/log"), container.Name)
	}
	return body, tail, err
}

// tailRetries is how many times fetchTail asks again for half as many
// lines.
const tailRetries = 3

// fetchTail reads a log tail of opts.TailLines lines and opts.LimitBytes
// bytes, both set. The server applies LimitBytes from the start of the
// tail, so a tail over the limit loses its end, the newest lines: the
// read is made again for half as many lines, at most tailRetries times.
// tail is the lines asked for by the read returned.
func (r LogReader) fetchTail(
	ctx context.Context, namespace, pod string, opts corev1.PodLogOptions,
) (body []byte, tail int64, err error) {
	tail = *opts.TailLines
	for retry := 0; ; retry++ {
		asked := opts
		asked.TailLines = &tail
		body, err = r.Client.CoreV1().Pods(namespace).GetLogs(
			pod, &asked).DoRaw(ctx)
		if err != nil || int64(len(body)) < *opts.LimitBytes ||
			retry == tailRetries || tail < 2 {
			return body, tail, err
		}
		tail /= 2
	}
}

// logGone reports a body that is only the kubelet saying it has no log:
// it removes the log of every run but the last ended one, and then
// answers a read of the removed one with a sentence, not an error.
func logGone(body []byte) bool {
	said := false
	for _, line := range strings.Split(string(body), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !IsRuntimeLogFailure(line) {
			return false
		}
		said = true
	}
	return said
}

// lastBytes keeps at most the last n bytes of body, from the first
// whole line within them, or from a rune boundary when one line is
// longer than n.
func lastBytes(body []byte, n int) []byte {
	if len(body) <= n {
		return body
	}
	start := len(body) - n
	if body[start-1] == '\n' {
		return body[start:]
	}
	tail := body[start:]
	if i := bytes.IndexByte(tail, '\n'); i >= 0 {
		return tail[i+1:]
	}
	for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
		tail = tail[1:]
	}
	return tail
}

// logLines splits a log body into redacted, bounded, non-blank lines.
// The whole body is redacted before splitting, because some secrets (a
// PEM private key) span several lines and per-line redaction would leak
// their middle. Lines that are only a long base64 run become [redacted].
func logLines(body []byte) []string {
	var lines []string
	// Credentials only: a pod or service address is no secret and helps
	// whoever debugs the failure, the same as in an event or a
	// termination message (docs/configuration.md, evidence policy).
	text := redact.Credentials(string(body))
	// Split rather than scan: a scanner stops for good at its first line
	// over its token limit (redaction can lengthen one past the body's
	// own limit) and would silently drop the rest of the excerpt.
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || IsRuntimeLogFailure(line) {
			continue
		}
		if base64Line.MatchString(line) {
			// A bare base64 run is a blob, probably a secret: keep its
			// place in the excerpt instead of dropping it unseen.
			line = "[redacted]"
		}
		lines = append(lines, logLine(line))
	}
	return lines
}

// ErrorExcerpt keeps the error-looking lines, else every line, and at
// most the last maxLogExcerpt of them.
func ErrorExcerpt(all []string) []string {
	var errors []string
	for _, line := range all {
		if IsErrorLine(line) {
			errors = append(errors, line)
		}
	}
	lines := errors
	if len(lines) == 0 {
		lines = all
	}
	if len(lines) > maxLogExcerpt {
		lines = lines[len(lines)-maxLogExcerpt:]
	}
	return lines
}
