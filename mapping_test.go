package main

import (
	"strings"
	"testing"

	kit "github.com/vinitu/llm-usage-kit"
	"github.com/vinitu/llm-usage-kit/kittest"
)

var testDirectory = &directory{
	projects: map[string]string{"proj_a": "hermes"},
	keys:     map[string]string{"key_a": "warp-m1-2026-12-01"},
}

func TestMoreCachedThanInputTokensIsRefused(t *testing.T) {
	b := kittest.NewBatch()
	err := usageResult{Model: "m", InputTokens: 10, CachedTokens: 11}.record(b.Batch, testDirectory)
	if err == nil || !strings.Contains(err.Error(), "cached input tokens") {
		t.Fatal(err)
	}
	b.WantNone(t, kit.MetricRequestsTotal)
}

func TestCostsInAnotherCurrencyAreRefused(t *testing.T) {
	b := kittest.NewBatch()
	r := costResult{ProjectID: "proj_a"}
	r.Amount.Value, r.Amount.Currency = 1, "eur"
	if err := r.record(b.Batch, testDirectory); err == nil || !strings.Contains(err.Error(), `"eur"`) {
		t.Fatal(err)
	}
	r.Amount.Currency = "USD"
	if err := r.record(b.Batch, testDirectory); err != nil {
		t.Fatal(err)
	}
	b.Want(t, 1, kit.MetricSpendUSD, "project", "hermes", "window", "month")
}

func TestConsumerDropsTheDateSuffix(t *testing.T) {
	for name, want := range map[string]string{
		"hermes-2026-11":     "hermes",
		"warp-m1-2027-03-01": "warp-m1",
		"openai-exporter":    "openai-exporter",
		"model-2026":         "model-2026",
	} {
		if got := consumer(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	u := testDirectory.usage("proj_a", "key_a", "gpt")
	if u.Project != "hermes" || u.APIKey != "warp-m1-2026-12-01" || u.Consumer != "warp-m1" || u.Model != "gpt" {
		t.Errorf("%+v", u)
	}
}
