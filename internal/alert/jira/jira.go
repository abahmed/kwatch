package jira

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/alert/issues"
	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/delivery/transport"
	"github.com/abahmed/kwatch/internal/notification"
)

const jiraAPIPath = "/rest/api/2/issue"

type jiraFields struct {
	Project     map[string]string `json:"project"`
	IssueType   map[string]string `json:"issuetype"`
	Summary     string            `json:"summary"`
	Description string            `json:"description"`
}

type jiraPayload struct {
	Fields jiraFields `json:"fields"`
}

type Jira struct {
	issues     *issues.Map
	sender     transport.Sender
	url        string
	user       string
	apiToken   string
	projectKey string
	issueType  string
	// closeTransition names the workflow transition a resolve applies;
	// empty means the resolve only comments.
	closeTransition string
	// reopenTransition names the transition that reopens a closed issue
	// when its incident fails again; empty means a recurrence opens a new
	// issue instead.
	reopenTransition string

	clusterName string
}

// NewJira returns a new Jira object

func NewJira(
	config map[string]interface{},
	clusterName string,
	dependencies transport.Dependencies,
) *Jira {
	url, ok := config["url"].(string)
	if !ok || len(url) == 0 {
		klog.InfoS("initializing jira with empty url")
		return nil
	}

	if !transport.ValidEndpoint(url) {
		klog.InfoS("initializing jira with an invalid url",
			"setting", "url")
		return nil
	}

	user, ok := config["user"].(string)
	if !ok || len(user) == 0 {
		klog.InfoS("initializing jira with empty user")
		return nil
	}

	apiToken, ok := config["apiToken"].(string)
	if !ok || len(apiToken) == 0 {
		klog.InfoS("initializing jira with empty apiToken")
		return nil
	}

	projectKey, ok := config["projectKey"].(string)
	if !ok || len(projectKey) == 0 {
		klog.InfoS("initializing jira with empty projectKey")
		return nil
	}

	issueType, _ := config["issueType"].(string)
	if len(issueType) == 0 {
		issueType = "Task"
	}

	// Workflows differ per project, so closing is opt-in: unset, a
	// resolve only comments.
	closeTransition, _ := config["closeTransition"].(string)
	closeTransition = strings.TrimSpace(closeTransition)
	reopenTransition, _ := config["reopenTransition"].(string)
	reopenTransition = strings.TrimSpace(reopenTransition)

	klog.InfoS("initializing jira",
		"url", transport.LogURL(url),
		"projectKey", projectKey,
		"issueType", issueType,
		"closeTransition", closeTransition,
		"reopenTransition", reopenTransition)

	return &Jira{
		issues: issues.NewMap(
			clock.Require(dependencies.Clock).Now,
		).ForCluster(clusterName),
		sender:           transport.NewSender(dependencies),
		url:              strings.TrimRight(url, "/") + jiraAPIPath,
		user:             user,
		apiToken:         apiToken,
		projectKey:       projectKey,
		issueType:        issueType,
		closeTransition:  closeTransition,
		reopenTransition: reopenTransition,
		clusterName:      clusterName,
	}
}

// Name returns name of the provider
func (g *Jira) Name() string {
	return "Jira"
}

// titleLimit is Jira's maximum summary length.
const titleLimit = 255

// SendIncident opens one issue per incident and comments on updates and
// on recovery.
func (g *Jira) SendIncident(
	ctx context.Context, msg notification.Message,
) error {
	return g.issues.Deliver(ctx, g, msg,
		issues.Title(msg, titleLimit),
		issues.RichBody(msg, notification.JiraDialect(), "{noformat}"))
}

// SendMessage treats a plain message as a notice, which never opens an
// issue.
func (g *Jira) SendMessage(ctx context.Context, msg string) error {
	return g.SendIncident(ctx, notification.Notice(msg))
}

// SkipsPlainMessages implements api.PlainMessageSkipper: plain messages
// become notices, which SendIncident skips.
func (g *Jira) SkipsPlainMessages() bool { return true }

// TakesConfirmations implements api.ConfirmationReceiver: the fix
// confirmation is one comment on the incident's issue.
func (g *Jira) TakesConfirmations() bool { return true }

// Create implements issues.Tracker.
func (g *Jira) Create(
	ctx context.Context, title, body string,
) (string, error) {
	response, err := g.call(ctx, "POST", g.url, jiraPayload{
		Fields: jiraFields{
			Project:     map[string]string{"key": g.projectKey},
			IssueType:   map[string]string{"name": g.issueType},
			Summary:     title,
			Description: body,
		},
	})
	if err != nil {
		return "", err
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(response, &created); err != nil {
		return "", nil
	}
	return created.Key, nil
}

// Find implements issues.Finder with a JQL text search for the marker in
// the descriptions of the project's unresolved issues.
func (g *Jira) Find(ctx context.Context, marker string) (string, error) {
	jql := fmt.Sprintf(
		`project = "%s" AND description ~ "%s" AND statusCategory != Done`,
		g.projectKey, marker)
	query := "?fields=description&maxResults=5&jql=" + url.QueryEscape(jql)
	base := strings.TrimSuffix(g.url, "/issue")
	response, err := g.call(ctx, "GET", base+"/search"+query, nil)
	if gone(err) {
		// Jira Cloud retired /search for the enhanced /search/jql, which
		// takes the same query; Jira Data Center keeps /search.
		response, err = g.call(ctx, "GET", base+"/search/jql"+query, nil)
	}
	if err != nil {
		return "", err
	}
	var found struct {
		Issues []struct {
			Key    string `json:"key"`
			Fields struct {
				Description string `json:"description"`
			} `json:"fields"`
		} `json:"issues"`
	}
	if json.Unmarshal(response, &found) != nil {
		return "", nil
	}
	for _, issue := range found.Issues {
		if strings.Contains(issue.Fields.Description, marker) {
			return issue.Key, nil
		}
	}
	return "", nil
}

// gone reports an endpoint the server no longer has (404 or 410).
func gone(err error) bool {
	var status *transport.StatusError
	return errors.As(err, &status) &&
		// 404 Not Found or 410 Gone: the endpoint was retired.
		(status.StatusCode == 404 || status.StatusCode == 410)
}

// Comment implements issues.Tracker.
func (g *Jira) Comment(ctx context.Context, id, body string) error {
	_, err := g.call(ctx, "POST",
		g.url+"/"+id+"/comment", map[string]string{"body": body})
	return err
}

func (g *Jira) call(
	ctx context.Context, method, url string, payload interface{},
) ([]byte, error) {
	var body []byte
	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}
	auth := "Basic " + base64.StdEncoding.EncodeToString(
		[]byte(g.user+":"+g.apiToken),
	)
	return g.sender.Send(ctx, transport.Request{
		Provider: g.Name(), Method: method, URL: url, Body: body,
		ContentType: "application/json", Headers: map[string]string{
			"Authorization": auth,
		},
	})
}

// HasThread implements delivery.ThreadLookup.
func (g *Jira) HasThread(key string) bool {
	return g.issues.HasThread(key)
}

// SnapshotThreads implements delivery.ThreadStateProvider.
func (g *Jira) SnapshotThreads() map[string]string {
	return g.issues.SnapshotThreads()
}

// RestoreThreads implements delivery.ThreadStateProvider.
func (g *Jira) RestoreThreads(saved map[string]string) {
	g.issues.RestoreThreads(saved)
}
