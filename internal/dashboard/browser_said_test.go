//go:build browser

package dashboard

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

func saidDetail() map[string]any {
	d := stubDetail()
	d["fixSteps"] = []any{}
	// No message of this one reached a channel.
	delete(d, "timing")
	delete(d, "deliveries")
	delete(d, "release")
	d["summary"] = map[string]any{"what": "Deployment cart keeps crashing.",
		"why": map[string]any{}, "proof": []any{}, "told": []any{},
		"stage": map[string]any{"step": "happening"},
		"said": map[string]any{"at": "2026-01-01T10:02:00Z",
			"lines": []any{
				map[string]any{"text": "It hit its 64Mi memory limit."},
				map[string]any{"text": "Fix: raise the limit above 64Mi.",
					"action": true},
				map[string]any{"text": "kubectl rollout undo " +
					"deployment/cart --to-revision=13",
					"code": true, "action": true},
			}}}
	return d
}

// summaryTexts is the text of "Why?" and "What should I do?".
func summaryTexts(t *testing.T, d map[string]any) (string, string) {
	t.Helper()
	actx, _ := browserSetup(t)
	srv := stubIssueServer(t, d)
	tab, problems := browserTab(t, actx)
	signInBrowser(t, tab, srv.URL)
	err := chromedp.Do(tab, chromedp.Navigate(srv.URL+"/issues/stub-1"),
		chromedp.WaitReady(chromedp.CSS(".ds-r-why dd p")))
	if err != nil {
		t.Fatal(err)
	}
	got, err := chromedp.Run(tab, chromedp.Evaluate[string](
		`['.ds-r-why dd', '[data-ds-row="next"] dd'].map(
		  (s) => document.querySelector(s).textContent).join("\n")`))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems.take() {
		t.Error(p)
	}
	why, todo, _ := strings.Cut(got, "\n")
	return why, todo
}

// "Why?" shows the alert's own lines, without calling them an alert
// nobody is known to have got, and "What should I do?" starts with its
// fix and command.
func TestBrowserIssuePageSaysWhatTheAlertSaid(t *testing.T) {
	why, todo := summaryTexts(t, saidDetail())
	if !strings.Contains(why, "64Mi memory limit") ||
		!strings.Contains(why, "As of ") ||
		strings.Contains(why, "alert") || strings.Contains(why, "Fix:") {
		t.Errorf("Why? = %q", why)
	}
	for _, want := range []string{"Fix: raise the limit above 64Mi.",
		"--to-revision=13"} {
		if !strings.Contains(todo, want) {
			t.Errorf("What should I do? lacks %q: %q", want, todo)
		}
	}
}

// With a send on record the account is called the alert, and a
// release's own undo gives way to the account's rollback command.
func TestBrowserIssuePageSentAccountAndOneRollback(t *testing.T) {
	d := saidDetail()
	d["timing"] = map[string]any{"toldAt": "2026-01-01T10:02:05Z",
		"toldVia": "Slack"}
	d["release"] = map[string]any{"at": "2026-01-01T10:00:00Z",
		"verdict": "failed", "undo": map[string]any{
			"text":    "Undo the release",
			"command": "kubectl rollout undo deployment/cart"}}
	why, todo := summaryTexts(t, d)
	if !strings.Contains(why, "The alert, as of ") {
		t.Errorf("Why? = %q", why)
	}
	if n := strings.Count(todo, "kubectl rollout undo"); n != 1 {
		t.Errorf("%d rollback commands: %q", n, todo)
	}
}
