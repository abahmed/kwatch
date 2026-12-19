package observe

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Line bounds of one log query.
const (
	// MaxLines is the most lines a query may ask for.
	MaxLines = 200
	// MaxLineBytes cuts a line before it is returned.
	MaxLineBytes = 2000
)

// Line is one log line.
type Line struct {
	At   time.Time
	Text string
}

// lokiResponse is the part of the Loki API envelope read here.
type lokiResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Values [][2]string `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// QueryLines reads the newest limit lines of a stream selector in a
// window, oldest first. limit is capped at MaxLines.
func (c *Client) QueryLines(
	ctx context.Context, selector string, start, end time.Time, limit int,
) ([]Line, error) {
	limit = min(max(limit, 1), MaxLines)
	params := url.Values{
		"query":     {selector},
		"start":     {strconv.FormatInt(start.UnixNano(), 10)},
		"end":       {strconv.FormatInt(end.UnixNano(), 10)},
		"limit":     {strconv.Itoa(limit)},
		"direction": {"backward"},
	}
	var resp lokiResponse
	err := c.get(ctx, "/loki/api/v1/query_range", params, &resp)
	if err != nil {
		return nil, err
	}
	if resp.Status != "success" || resp.Data.ResultType != "streams" {
		return nil, errors.New("not a log result")
	}
	var out []Line
	for _, stream := range resp.Data.Result {
		for _, v := range stream.Values {
			if line, ok := lineOf(v); ok {
				out = append(out, line)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].At.Before(out[j].At)
	})
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// lineOf reads ["unix nanoseconds", "line"].
func lineOf(v [2]string) (Line, bool) {
	ns, err := strconv.ParseInt(v[0], 10, 64)
	if err != nil {
		return Line{}, false
	}
	text := v[1]
	if len(text) > MaxLineBytes {
		text = strings.ToValidUTF8(text[:MaxLineBytes], "")
	}
	return Line{At: time.Unix(0, ns).UTC(), Text: text}, true
}

// LabelNames lists the label names of the backend, the cheap read that
// validates a Loki URL and says how its streams are labelled.
func (c *Client) LabelNames(ctx context.Context) ([]string, error) {
	var resp struct {
		Status string   `json:"status"`
		Data   []string `json:"data"`
	}
	if err := c.get(ctx, "/loki/api/v1/labels", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "success" {
		return nil, ErrStatus
	}
	if len(resp.Data) > maxLabelNames {
		resp.Data = resp.Data[:maxLabelNames]
	}
	return resp.Data, nil
}

// maxLabelNames bounds the label names kept.
const maxLabelNames = 500
