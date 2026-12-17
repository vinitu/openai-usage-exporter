package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	kit "github.com/vinitu/llm-usage-kit"
	"github.com/vinitu/llm-usage-kit/kittest"
)

// serve runs a kit.HTTP against a server that always gives the same answer.
func serve(t *testing.T, body string) (*kit.HTTP, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	var client *kit.HTTP
	e := kit.Exporter{Provider: "test", Setup: func(_ kit.Env, h *kit.HTTP) ([]kit.Source, error) {
		client = h
		return nil, nil
	}}
	kittest.Run(t, e, nil, kittest.Client(srv.Client()))
	return client, srv.URL + "/x?a=1"
}

func TestBucketPagesThatNeverEndAreRefused(t *testing.T) {
	ctx := context.Background()
	for body, want := range map[string]string{
		`{"data":[],"has_more":true,"next_page":""}`:  "has_more without next_page",
		`{"data":[],"has_more":true,"next_page":"p"}`: "more than 50 pages",
	} {
		c, u := serve(t, body)
		err := getBuckets(ctx, c, u, nil, func(usageResult) error { return nil })
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestListPagesThatNeverEndAreRefused(t *testing.T) {
	ctx := context.Background()
	for body, want := range map[string]string{
		`{"data":[],"has_more":true,"last_id":""}`:  "has_more without last_id",
		`{"data":[],"has_more":true,"last_id":"k"}`: "more than 50 pages",
	} {
		c, u := serve(t, body)
		if _, err := getList[apiKey](ctx, c, u, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

func TestAResultThatCannotBeReadStopsThePages(t *testing.T) {
	c, u := serve(t, `{"data":[{"results":[{"model":"m","input_tokens":1,"input_cached_tokens":2}]}],"has_more":true,"next_page":"p"}`)
	b := kittest.NewBatch()
	err := getBuckets(context.Background(), c, u, nil, func(r usageResult) error { return r.record(b.Batch, testDirectory) })
	if err == nil || !strings.Contains(err.Error(), "cached input tokens") {
		t.Fatal(err)
	}
}

func TestAnAnswerThatIsNotJSONFailsTheSource(t *testing.T) {
	c, u := serve(t, "<html>maintenance</html>")
	if err := getBuckets(context.Background(), c, u, nil, func(costResult) error { return nil }); err == nil {
		t.Error("HTML read as buckets")
	}
}
