package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	kit "github.com/vinitu/llm-usage-kit"
	"github.com/vinitu/llm-usage-kit/kittest"
)

// The tests here run the whole exporter against a fake OpenAI that serves testdata/.
// The clock is kittest.Now: 2026-12-15 10:30 UTC, so "this month" starts 2026-12-01.

const testKey = "test-admin-key-5c1d"

var monthStart = strconv.FormatInt(kit.MonthStart(kittest.Now).Unix(), 10)

// fake is a stand-in for api.openai.com. It serves the fixtures, checks the key and the query,
// counts the calls, and can answer one path with a status instead.
type fake struct {
	*httptest.Server
	calls map[string]int
}

func fakeOpenAI(t *testing.T, failPath string, status int) *fake {
	t.Helper()
	f := &fake{calls: map[string]int{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls[r.URL.Path]++
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == failPath {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"message":"no"}}`))
			return
		}
		q := r.URL.Query()
		file := ""
		switch {
		case r.URL.Path == "/v1/organization/projects":
			if q.Get("include_archived") != "true" {
				t.Errorf("projects query: %s", r.URL.RawQuery)
			}
			file = "projects.json"
		case strings.HasPrefix(r.URL.Path, "/v1/organization/projects/") && strings.HasSuffix(r.URL.Path, "/api_keys"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/organization/projects/"), "/api_keys")
			file = "api-keys-" + id + ".json"
			if a := q.Get("after"); a != "" {
				file = "api-keys-" + id + "-after-" + a + ".json"
			}
		case strings.HasPrefix(r.URL.Path, "/v1/organization/usage/"), r.URL.Path == "/v1/organization/costs":
			if q.Get("start_time") != monthStart || q.Get("bucket_width") != "1d" || q.Get("limit") != "31" {
				t.Errorf("%s query: %s", r.URL.Path, r.URL.RawQuery)
			}
			name := strings.TrimPrefix(r.URL.Path, "/v1/organization/")
			file = strings.ReplaceAll(name, "/", "-") + ".json"
			if p := q.Get("page"); p != "" {
				file = strings.TrimSuffix(file, ".json") + "-" + p + ".json"
			}
		}
		body, err := os.ReadFile(filepath.Join("testdata", file))
		if file == "" || err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(f.Close)
	return f
}

// run runs the exporter against the fake. extra overrides or adds variables.
func run(t *testing.T, f *fake, extra map[string]string) kittest.Result {
	t.Helper()
	env := map[string]string{"OPENAI_ADMIN_KEY": testKey, "OPENAI_BASE_URL": f.URL, "ACCOUNT_LABEL": "personal"}
	for k, v := range extra {
		env[k] = v
	}
	res := kittest.Run(t, exporter(), env, kittest.Client(f.Client()))
	res.WantNoSecret(t, testKey)
	return res
}

func TestUsageAndCosts(t *testing.T) {
	f := fakeOpenAI(t, "", 0)
	res := run(t, f, map[string]string{"BUDGET_USD": "20"})
	res.WantCode(t, kit.ExitOK)

	luna := []string{"project", "hermes", "consumer", "hermes", "api_key", "hermes-2026-11", "model", "gpt-6-luna"}
	tokens := func(tt string) []string { return append(append([]string{}, luna...), "token_type", tt) }
	// Two daily buckets on two pages: 10 + 5 requests.
	res.Want(t, 15, kit.MetricRequestsTotal, luna...)
	// input_tokens includes the cached part; the schema's "input" does not: (1000-400) + (500-100).
	res.Want(t, 1000, kit.MetricTokensTotal, tokens("input")...)
	res.Want(t, 500, kit.MetricTokensTotal, tokens("cached_input")...)
	res.Want(t, 300, kit.MetricTokensTotal, tokens("output")...)
	res.Want(t, 30, kit.MetricTokensTotal, tokens("input_audio")...)
	res.Want(t, 20, kit.MetricTokensTotal, tokens("output_audio")...)

	// A key name with no date suffix is its own consumer; no cached series for a model with none.
	nano := []string{"project", "Default project", "consumer", "openai-exporter", "api_key", "openai-exporter", "model", "gpt-5.4-nano"}
	res.Want(t, 2, kit.MetricRequestsTotal, nano...)
	if _, ok := res.Find(kit.MetricTokensTotal, append(nano, "token_type", "cached_input")...); ok {
		t.Error("a cached_input series of zero")
	}
	// The key of the second page of the hermes key list, used for embeddings.
	res.Want(t, 7, kit.MetricRequestsTotal, "project", "hermes", "consumer", "memory", "api_key", "memory-2026-11", "model", "text-embedding-3-small")
	res.Want(t, 700, kit.MetricTokensTotal, "project", "hermes", "consumer", "memory", "api_key", "memory-2026-11", "model", "text-embedding-3-small", "token_type", "input")
	// An archived project keeps its name; a key that no longer exists is labelled by its ID.
	res.Want(t, 1, kit.MetricRequestsTotal, "project", "Old", "consumer", "key_gone", "api_key", "key_gone", "model", "gpt-4o")

	res.Want(t, 2, kit.MetricSpendUSD, "project", "hermes", "window", "month")
	res.Want(t, 0.05, kit.MetricSpendUSD, "project", "Default project", "window", "month")
	res.Want(t, 0.1, kit.MetricSpendUSD, "window", "month") // costs not tied to a project
	res.Want(t, 20, kit.MetricBudgetUSD, "scope", "account", "window", "month")
	res.Want(t, 1, kit.MetricExporterSuccess, "source", "usage")
	res.Want(t, 1, kit.MetricExporterSuccess, "source", "costs")

	// The names are read once per run; the archived project's keys are not asked for.
	if f.calls["/v1/organization/projects"] != 1 || f.calls["/v1/organization/projects/proj_hermes/api_keys"] != 2 ||
		f.calls["/v1/organization/projects/proj_old/api_keys"] != 0 || f.calls["/v1/organization/usage/completions"] != 2 ||
		f.calls["/v1/organization/costs"] != 1 {
		t.Errorf("calls: %v", f.calls)
	}
	if s, _ := res.Find(kit.MetricExporterSuccess, "source", "costs"); s.Label(kit.LabelProvider) != "openai" || s.Label(kit.LabelAccount) != "personal" || s.Label(kit.LabelJob) != "openai-usage-exporter" {
		t.Errorf("base labels: %s", s)
	}
}

func TestOneSourceFailsTheOtherIsStillPushed(t *testing.T) {
	res := run(t, fakeOpenAI(t, "/v1/organization/costs", http.StatusTooManyRequests), nil)
	res.WantCode(t, kit.ExitFailed)
	res.Want(t, 0, kit.MetricExporterSuccess, "source", "costs")
	res.Want(t, 1, kit.MetricExporterSuccess, "source", "usage")
	res.WantNone(t, kit.MetricSpendUSD)
	if !strings.Contains(res.Stderr, "source costs: GET /v1/organization/costs: HTTP 429") {
		t.Error(res.Stderr)
	}

	res = run(t, fakeOpenAI(t, "/v1/organization/usage/embeddings", http.StatusInternalServerError), nil)
	res.WantCode(t, kit.ExitFailed)
	res.Want(t, 0, kit.MetricExporterSuccess, "source", "usage")
	res.WantNone(t, kit.MetricRequestsTotal)
	res.Want(t, 2, kit.MetricSpendUSD, "project", "hermes", "window", "month")
}

func TestNamesThatCannotBeReadFailBothSources(t *testing.T) {
	for _, path := range []string{"/v1/organization/projects", "/v1/organization/projects/proj_default/api_keys"} {
		f := fakeOpenAI(t, path, http.StatusForbidden)
		res := run(t, f, nil)
		res.WantCode(t, kit.ExitFailed)
		res.Want(t, 0, kit.MetricExporterSuccess, "source", "usage")
		res.Want(t, 0, kit.MetricExporterSuccess, "source", "costs")
		if f.calls[path] != 1 || strings.Count(res.Stderr, "HTTP 403") != 2 {
			t.Errorf("%s: calls %v, %s", path, f.calls, res.Stderr)
		}
	}
}

func TestWrongKeyIsAFailureNotALeak(t *testing.T) {
	res := run(t, fakeOpenAI(t, "", 0), map[string]string{"OPENAI_ADMIN_KEY": "wrong-key-77"})
	res.WantCode(t, kit.ExitFailed)
	res.WantNoSecret(t, "wrong-key-77")
	res.Want(t, 0, kit.MetricExporterSuccess, "source", "usage")
	res.Want(t, 0, kit.MetricExporterSuccess, "source", "costs")
}

func TestConfigErrors(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"no key":                    {},
		"a blank key":               {"OPENAI_ADMIN_KEY": "   "},
		"a base URL with no scheme": {"OPENAI_ADMIN_KEY": testKey, "OPENAI_BASE_URL": "api.openai.com"},
	} {
		res := kittest.Run(t, exporter(), env)
		if res.Code != kit.ExitConfig || len(res.Series) != 0 {
			t.Errorf("%s: code %d, %d series: %s", name, res.Code, len(res.Series), res.Stderr)
		}
		res.WantNoSecret(t, testKey)
	}
}

func TestSetupDefaultsToAPIOpenAICom(t *testing.T) {
	var n int
	e := exporter()
	inner := e.Setup
	e.Setup = func(env kit.Env, h *kit.HTTP) ([]kit.Source, error) {
		sources, err := inner(env, h)
		n = len(sources)
		return nil, err // no sources: the run reads nothing
	}
	res := kittest.Run(t, e, map[string]string{"OPENAI_ADMIN_KEY": testKey})
	res.WantCode(t, kit.ExitOK)
	if n != 2 || DefaultBaseURL != "https://api.openai.com" || Provider != "openai" {
		t.Fatalf("%d sources, base %s", n, DefaultBaseURL)
	}
}
