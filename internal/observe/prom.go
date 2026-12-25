package observe

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// Series bounds of one range query.
const (
	// MaxSeries is the most series a query may return; more is an
	// error, since the queries aggregate and should return one or few.
	MaxSeries = 20
	// MaxPoints is the most points kept per series.
	MaxPoints = 400
)

// Point is one sample.
type Point struct {
	At    time.Time
	Value float64
}

// Series is one labelled run of samples, oldest first.
type Series struct {
	Labels map[string]string
	Points []Point
}

// promResponse is the part of the Prometheus API envelope read here.
type promResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Values [][2]any          `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

// QueryRange runs a PromQL range query. A query that matches nothing
// returns no series and no error.
func (c *Client) QueryRange(
	ctx context.Context, query string, start, end time.Time,
	step time.Duration,
) ([]Series, error) {
	if step < time.Second || end.Before(start) {
		return nil, errors.New("invalid range")
	}
	if int(end.Sub(start)/step) > MaxPoints {
		return nil, errors.New("range has too many points")
	}
	params := url.Values{
		"query": {query},
		"start": {strconv.FormatInt(start.Unix(), 10)},
		"end":   {strconv.FormatInt(end.Unix(), 10)},
		"step":  {strconv.FormatInt(int64(step/time.Second), 10)},
	}
	var resp promResponse
	if err := c.get(ctx, "/api/v1/query_range", params, &resp); err != nil {
		return nil, err
	}
	return seriesOf(resp)
}

// BuildInfo reads the version endpoint, the cheap check that a URL is a
// Prometheus-compatible API kwatch may read.
func (c *Client) BuildInfo(ctx context.Context) error {
	return c.get(ctx, "/api/v1/status/buildinfo", nil, nil)
}

// CheckQuery asks the query API for a constant: a Service that only
// answers its version, or serves a web page on every path, is no
// backend to read.
func (c *Client) CheckQuery(ctx context.Context) error {
	var resp promResponse
	err := c.get(ctx, "/api/v1/query",
		url.Values{"query": {"vector(1)"}}, &resp)
	if err != nil {
		return err
	}
	if resp.Status != "success" {
		return fmt.Errorf("%w: query failed", ErrStatus)
	}
	return nil
}

// seriesOf converts a matrix response, bounded.
func seriesOf(resp promResponse) ([]Series, error) {
	if resp.Status != "success" {
		return nil, fmt.Errorf("%w: query failed", ErrStatus)
	}
	if resp.Data.ResultType != "matrix" {
		return nil, errors.New("result is not a matrix")
	}
	if len(resp.Data.Result) > MaxSeries {
		return nil, errors.New("too many series")
	}
	var out []Series
	for _, r := range resp.Data.Result {
		s := Series{Labels: r.Metric}
		for _, v := range r.Values {
			p, ok := pointOf(v)
			if ok && len(s.Points) < MaxPoints {
				s.Points = append(s.Points, p)
			}
		}
		if len(s.Points) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// pointOf reads [unix seconds, "value"]; NaN and infinities are
// dropped.
func pointOf(v [2]any) (Point, bool) {
	secs, ok := v[0].(float64)
	text, isText := v[1].(string)
	if !ok || !isText {
		return Point{}, false
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value != value || value > 1e300 || value < -1e300 {
		return Point{}, false
	}
	return Point{At: time.Unix(int64(secs), 0).UTC(), Value: value}, true
}
