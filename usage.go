package main

import (
	"fmt"

	kit "github.com/vinitu/llm-usage-kit"
)

// GET /v1/organization/usage/{completions,embeddings}: requests and tokens per project, API key
// and model, in daily buckets since the start of the month (UTC).

// usageKinds are the usage endpoints read. Completions covers chat, responses and batch;
// embeddings is separate.
var usageKinds = []string{"completions", "embeddings"}

type usageResult struct {
	ProjectID    string  `json:"project_id"`
	APIKeyID     string  `json:"api_key_id"`
	Model        string  `json:"model"`
	Requests     float64 `json:"num_model_requests"`
	InputTokens  float64 `json:"input_tokens"` // text input, cached part included
	CachedTokens float64 `json:"input_cached_tokens"`
	OutputTokens float64 `json:"output_tokens"`
	InputAudio   float64 `json:"input_audio_tokens"`
	OutputAudio  float64 `json:"output_audio_tokens"`
}

// record adds one bucket result. The schema's "input" is uncached input only, so the cached part
// is taken out of input_tokens; an answer with more cached than input tokens is refused.
func (r usageResult) record(b *kit.Batch, d *directory) error {
	if r.CachedTokens > r.InputTokens {
		return fmt.Errorf("usage: model %q: %v cached input tokens of %v input tokens", r.Model, r.CachedTokens, r.InputTokens)
	}
	u := d.usage(r.ProjectID, r.APIKeyID, r.Model)
	b.MonthRequests(u, r.Requests)
	b.MonthTokens(u, kit.TokenInput, r.InputTokens-r.CachedTokens)
	b.MonthTokens(u, kit.TokenOutput, r.OutputTokens)
	// Rare kinds only when used, so a text-only model does not carry three series of zeros.
	for t, n := range map[kit.TokenType]float64{
		kit.TokenCachedInput: r.CachedTokens,
		kit.TokenInputAudio:  r.InputAudio,
		kit.TokenOutputAudio: r.OutputAudio,
	} {
		if n > 0 {
			b.MonthTokens(u, t, n)
		}
	}
	return nil
}
