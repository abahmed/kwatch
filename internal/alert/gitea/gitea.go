package gitea

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alert/issues"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

const giteaAPIURL = "https://gitea.com/api/v1"

type Gitea struct {
	issues *issues.Map
	sender transport.Sender
	url    string
	token  string
	owner  string
	repo   string

	clusterName string
}

// NewGitea returns a new Gitea object

func NewGitea(
	config map[string]interface{},
	clusterName string,
	dependencies transport.Dependencies,
) *Gitea {
	token, ok := config["token"].(string)
	if !ok || len(token) == 0 {
		klog.InfoS("initializing gitea with empty token")
		return nil
	}

	owner, ok := config["owner"].(string)
	if !ok || len(owner) == 0 {
		klog.InfoS("initializing gitea with empty owner")
		return nil
	}

	repo, ok := config["repo"].(string)
	if !ok || len(repo) == 0 {
		klog.InfoS("initializing gitea with empty repo")
		return nil
	}

	server := giteaAPIURL
	if s, ok := config["url"].(string); ok && len(s) > 0 {
		if !transport.ValidEndpoint(s) {
			klog.InfoS("initializing gitea with an invalid url",
				"setting", "url")
			return nil
		}
		server = s
	}

	klog.InfoS("initializing gitea",
		"url", transport.LogURL(server),
		"owner", owner,
		"repo", repo)

	return &Gitea{
		issues: issues.NewMap(
			clock.Require(dependencies.Clock).Now,
		).ForCluster(clusterName),
		sender: transport.NewSender(dependencies),
		url: fmt.Sprintf(
			"%s/repos/%s/%s/issues",
			strings.TrimRight(server, "/"),
			url.PathEscape(owner),
			url.PathEscape(repo),
		),
		token:       token,
		owner:       owner,
		repo:        repo,
		clusterName: clusterName,
	}
}

// Name returns name of the provider
func (g *Gitea) Name() string {
	return "Gitea"
}

// titleLimit is Gitea's maximum issue title length.
const titleLimit = 255

// SendIncident opens one issue per incident, comments on updates and
// closes it on recovery.
func (g *Gitea) SendIncident(
	ctx context.Context, msg notification.Message,
) error {
	return g.issues.Deliver(ctx, g, msg,
		issues.Title(msg, titleLimit), issues.Body(msg))
}

// SendMessage treats a plain message as a notice, which never opens an
// issue.
func (g *Gitea) SendMessage(ctx context.Context, msg string) error {
	return g.SendIncident(ctx, notification.Notice(msg))
}

// SkipsPlainMessages implements api.PlainMessageSkipper: plain messages
// become notices, which SendIncident skips.
func (g *Gitea) SkipsPlainMessages() bool { return true }

// TakesConfirmations implements api.ConfirmationReceiver: the fix
// confirmation is one comment on the incident's issue.
func (g *Gitea) TakesConfirmations() bool { return true }

// Create implements issues.Tracker.
func (g *Gitea) Create(
	ctx context.Context, title, body string,
) (string, error) {
	response, err := g.call(ctx, "POST", g.url, map[string]string{
		"title": title, "body": body,
	})
	if err != nil {
		return "", err
	}
	var created struct {
		Number int `json:"number"`
	}
	if err := json.Unmarshal(response, &created); err != nil ||
		created.Number == 0 {
		return "", nil
	}
	return strconv.Itoa(created.Number), nil
}

// findLimit is how many of the newest open issues Find checks. The text
// search (q=) is not used: it depends on an asynchronous indexer, so an
// issue made a moment ago may not be searchable yet. A create lost to a
// timeout is always among the newest issues.
const findLimit = 50

// Find implements issues.Finder: it lists the newest open issues and
// returns the one whose body carries marker.
func (g *Gitea) Find(ctx context.Context, marker string) (string, error) {
	response, err := g.call(ctx, "GET",
		g.url+"?state=open&type=issues&sort=newest&limit="+
			strconv.Itoa(findLimit), nil)
	if err != nil {
		return "", err
	}
	var found []struct {
		Number int    `json:"number"`
		Body   string `json:"body"`
	}
	if json.Unmarshal(response, &found) != nil {
		return "", nil
	}
	for _, item := range found {
		if strings.Contains(item.Body, marker) {
			return strconv.Itoa(item.Number), nil
		}
	}
	return "", nil
}

// Comment implements issues.Tracker.
func (g *Gitea) Comment(ctx context.Context, id, body string) error {
	_, err := g.call(ctx, "POST",
		g.url+"/"+id+"/comments", map[string]string{"body": body})
	return err
}

// Close implements issues.Tracker.
func (g *Gitea) Close(ctx context.Context, id, body string) error {
	if err := g.Comment(ctx, id, body); err != nil {
		return err
	}
	return g.CloseState(ctx, id)
}

// CloseState implements issues.StateCloser.
func (g *Gitea) CloseState(ctx context.Context, id string) error {
	_, err := g.call(ctx, "PATCH",
		g.url+"/"+id, map[string]string{"state": "closed"})
	return err
}

// Reopen implements issues.Reopener: an incident that fails again inside
// its reopen window reopens the issue it closed.
func (g *Gitea) Reopen(ctx context.Context, id string) error {
	_, err := g.call(ctx, "PATCH",
		g.url+"/"+id, map[string]string{"state": "open"})
	return err
}

func (g *Gitea) call(
	ctx context.Context, method, url string, payload interface{},
) ([]byte, error) {
	var body []byte
	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}
	return g.sender.Send(ctx, transport.Request{
		Provider: g.Name(), Method: method, URL: url, Body: body,
		ContentType: "application/json", Headers: map[string]string{
			"Authorization": "token " + g.token,
		},
	})
}

// HasThread implements delivery.ThreadLookup.
func (g *Gitea) HasThread(key string) bool {
	return g.issues.HasThread(key)
}

// SnapshotThreads implements delivery.ThreadStateProvider.
func (g *Gitea) SnapshotThreads() map[string]string {
	return g.issues.SnapshotThreads()
}

// RestoreThreads implements delivery.ThreadStateProvider.
func (g *Gitea) RestoreThreads(saved map[string]string) {
	g.issues.RestoreThreads(saved)
}
