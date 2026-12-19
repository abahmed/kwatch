package observe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueryLinesMergesStreamsOldestFirstAndCaps(t *testing.T) {
	var q url.Values
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			q = r.URL.Query()
			w.Write([]byte(`{"status":"success","data":{
			 "resultType":"streams","result":[
			 {"stream":{},"values":[["3000000000","c"],["1000000000","a"]]},
			 {"stream":{},"values":[["2000000000","b"],["x","bad"]]}]}}`))
		}))
	defer srv.Close()
	c := NewClient(Endpoint{URL: srv.URL}, nil)

	got, err := c.QueryLines(context.Background(), `{pod="p"}`,
		t0.Add(-time.Minute), t0, 2)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "b", got[0].Text)
	assert.Equal(t, "c", got[1].Text)
	assert.Equal(t, "backward", q.Get("direction"))
	assert.Equal(t, "2", q.Get("limit"))
}

func TestQueryLinesCapsTheLimitAndTheLine(t *testing.T) {
	var q url.Values
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			q = r.URL.Query()
			w.Write([]byte(`{"status":"success","data":{
			 "resultType":"streams","result":[{"values":[["1","` +
				strings.Repeat("é", MaxLineBytes) + `"]]}]}}`))
		}))
	defer srv.Close()
	c := NewClient(Endpoint{URL: srv.URL}, nil)

	got, err := c.QueryLines(context.Background(), `{a="b"}`, t0, t0, 5000)

	require.NoError(t, err)
	assert.Equal(t, "200", q.Get("limit"))
	assert.LessOrEqual(t, len(got[0].Text), MaxLineBytes)
	assert.True(t, strings.ToValidUTF8(got[0].Text, "") == got[0].Text)
}

func TestLabelNames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/loki/api/v1/labels", r.URL.Path)
			w.Write([]byte(`{"status":"success","data":["pod","app"]}`))
		}))
	defer srv.Close()
	names, err := NewClient(Endpoint{URL: srv.URL}, nil).LabelNames(
		context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"pod", "app"}, names)
}
