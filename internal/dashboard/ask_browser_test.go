//go:build browser

package dashboard

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/abahmed/kwatch/internal/question"
)

// The box answers on Enter, on a wide screen and a phone. With
// KWATCH_QUESTION_MODEL the real model reads the question, and
// KWATCH_ASK_SHOTS keeps screenshots there.
func TestBrowserQuestionBox(t *testing.T) {
	var reader Questions = sure("fix")
	if path := os.Getenv("KWATCH_QUESTION_MODEL"); path != "" {
		r, err := question.Open(path, 1)
		if err != nil {
			t.Fatal(err)
		}
		reader = r
	}
	actx, _ := browserSetup(t)
	srv := httptest.NewServer(askServer(t, reader).Handler())
	t.Cleanup(srv.Close)
	for _, size := range []struct {
		name string
		w, h int64
	}{{"wide", 1280, 800}, {"phone", 390, 800}} {
		tab, problems := browserTab(t, actx)
		tab, cancel := context.WithTimeout(tab, 40*time.Second)
		t.Cleanup(cancel)
		signInBrowser(t, tab, srv.URL)
		var png []byte
		err := chromedp.Do(tab, chromedp.EmulateViewport(size.w, size.h),
			chromedp.Navigate(srv.URL+"/"),
			chromedp.WaitVisible(chromedp.CSS(".ask-input")),
			chromedp.SendKeys(chromedp.CSS(".ask-input"),
				"how do I fix api"+kb.Enter),
			chromedp.WaitVisible(chromedp.CSS(".ask-link")),
			chromedp.WaitVisible(chromedp.CSS(".ask-out .copy-ico")),
			settleFonts(), chromedp.Sleep(300*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		png, err = chromedp.Run(tab, chromedp.CaptureScreenshot())
		if err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("KWATCH_ASK_SHOTS"); dir != "" {
			file := filepath.Join(dir, "ask-"+size.name+".png")
			if err := os.WriteFile(file, png, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := problems.take(); len(got) != 0 {
			t.Errorf("%s: %v", size.name, got)
		}
	}
}

// The other readings are buttons: the whole reply when kwatch asks back,
// below the answer when it told the likely one. A click answers.
func TestBrowserQuestionChoices(t *testing.T) {
	for name, lead := range map[string]float64{"asks": .05, "tells": .3} {
		t.Run(name, func(t *testing.T) {
			r := sure("problems")
			r.kind = question.Kind{Name: "problems", Lead: lead,
				Next: "state", Third: "changes"}
			actx, _ := browserSetup(t)
			srv := httptest.NewServer(askServer(t, r).Handler())
			t.Cleanup(srv.Close)
			tab, problems := browserTab(t, actx)
			tab, cancel := context.WithTimeout(tab, 40*time.Second)
			t.Cleanup(cancel)
			signInBrowser(t, tab, srv.URL)
			err := chromedp.Do(tab, chromedp.EmulateViewport(390, 800),
				chromedp.Navigate(srv.URL+"/"),
				chromedp.WaitVisible(chromedp.CSS(".ask-input")),
				chromedp.SendKeys(chromedp.CSS(".ask-input"),
					"api acting weird"+kb.Enter),
				chromedp.WaitVisible(chromedp.CSS(".ask-choice")),
				settleFonts(), chromedp.Sleep(300*time.Millisecond))
			if err != nil {
				t.Fatal(err)
			}
			if dir := os.Getenv("KWATCH_ASK_SHOTS"); dir != "" {
				png, err := chromedp.Run(tab, chromedp.CaptureScreenshot())
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir,
					"choices-"+name+".png"), png, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := chromedp.Do(tab,
				chromedp.Click(chromedp.CSS(".ask-choice")),
				chromedp.WaitNotPresent(chromedp.CSS(".ask-choice")),
				chromedp.WaitVisible(chromedp.CSS(".ask-answer"))); err != nil {
				t.Fatal(err)
			}
			if got := problems.take(); len(got) != 0 {
				t.Error(got)
			}
		})
	}
}
