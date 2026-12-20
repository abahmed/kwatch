package observe

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func promServer(t *testing.T, body string) (*Client, *http.Request) {
	t.Helper()
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			got = *r
			fmt.Fprint(w, body)
		}))
	t.Cleanup(srv.Close)
	return NewClient(Endpoint{URL: srv.URL}, nil), &got
}

func TestQueryRangeParsesMatrix(t *testing.T) {
	c, req := promServer(t, `{"status":"success","data":{
	  "resultType":"matrix","result":[{"metric":{"container":"app"},
	  "values":[[1764583200,"10"],[1764583260,"NaN"],
	  [1764583320,"30.5"]]}]}}`)

	got, err := c.QueryRange(context.Background(), "up",
		t0.Add(-time.Hour), t0, time.Minute)

	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "app", got[0].Labels["container"])
	require.Len(t, got[0].Points, 2, "NaN is dropped")
	assert.Equal(t, 30.5, got[0].Points[1].Value)
	assert.Equal(t, "/api/v1/query_range", req.URL.Path)
	assert.Equal(t, "up", req.URL.Query().Get("query"))
	assert.Equal(t, "60", req.URL.Query().Get("step"))
}

func TestQueryRangeNothingMatchedIsNotAnError(t *testing.T) {
	c, _ := promServer(t, `{"status":"success","data":{
	  "resultType":"matrix","result":[]}}`)
	got, err := c.QueryRange(context.Background(), "up",
		t0.Add(-time.Hour), t0, time.Minute)
	assert.NoError(t, err)
	assert.Empty(t, got)
}

func TestQueryRangeRefusesWhatIsNotBounded(t *testing.T) {
	many := strings.Repeat(`{"metric":{},"values":[[1,"1"]]},`, MaxSeries+1)
	tests := []struct {
		name, body string
		span       time.Duration
	}{
		{"too many series", `{"status":"success","data":{
		  "resultType":"matrix","result":[` +
			strings.TrimSuffix(many, ",") + `]}}`, time.Hour},
		{"error status", `{"status":"error","error":"bad"}`, time.Hour},
		{"vector result", `{"status":"success","data":{
		  "resultType":"vector","result":[]}}`, time.Hour},
		{"too many points", `{}`, 100 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := promServer(t, tt.body)
			_, err := c.QueryRange(context.Background(), "up",
				t0.Add(-tt.span), t0, time.Minute)
			assert.Error(t, err)
		})
	}
}

func TestQueryRangeKeepsAtMostMaxPoints(t *testing.T) {
	var vals []string
	for i := 0; i < MaxPoints+50; i++ {
		vals = append(vals, fmt.Sprintf(`[%d,"1"]`, 1764583200+i))
	}
	c, _ := promServer(t, `{"status":"success","data":{
	  "resultType":"matrix","result":[{"metric":{},"values":[`+
		strings.Join(vals, ",")+`]}]}}`)
	got, err := c.QueryRange(context.Background(), "up",
		t0.Add(-time.Hour), t0, time.Minute)
	require.NoError(t, err)
	assert.Len(t, got[0].Points, MaxPoints)
}

func TestQueryRangeRefusesSubSecondStep(t *testing.T) {
	c, _ := promServer(t, `{"status":"success","data":{
	  "resultType":"matrix","result":[]}}`)
	_, err := c.QueryRange(context.Background(), "up",
		t0.Add(-time.Minute), t0, 500*time.Millisecond)
	assert.Error(t, err)
}
