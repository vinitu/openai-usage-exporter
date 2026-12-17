package main

import (
	"context"
	"fmt"
	"net/http"

	kit "github.com/vinitu/llm-usage-kit"
)

// Provider is the value of the provider label.
const Provider = "openai"

// DefaultBaseURL is the OpenAI API.
const DefaultBaseURL = "https://api.openai.com"

// setup reads the configuration and returns the two sources: usage (month-to-date requests and
// tokens per project, API key and model) and costs (month-to-date spend per project). Both read
// the names of the projects and keys once, through the same directory.
func setup(env kit.Env, client *kit.HTTP) ([]kit.Source, error) {
	key, err := env.Secret("OPENAI_ADMIN_KEY")
	if err != nil {
		return nil, err
	}
	base, err := env.URL("OPENAI_BASE_URL", DefaultBaseURL)
	if err != nil {
		return nil, err
	}
	auth := http.Header{"Authorization": {"Bearer " + key}}
	names := &names{load: func(ctx context.Context) (*directory, error) {
		return loadDirectory(ctx, client, base, auth)
	}}
	return []kit.Source{
		{Name: "usage", Collect: func(ctx context.Context, b *kit.Batch) error {
			d, err := names.get(ctx)
			if err != nil {
				return err
			}
			since := kit.MonthStart(b.Now()).Unix()
			for _, kind := range usageKinds {
				u := fmt.Sprintf("%s/v1/organization/usage/%s?start_time=%d&bucket_width=1d&limit=31&group_by=project_id&group_by=api_key_id&group_by=model", base, kind, since)
				if err := getBuckets(ctx, client, u, auth, func(r usageResult) error { return r.record(b, d) }); err != nil {
					return err
				}
			}
			return nil
		}},
		{Name: "costs", Collect: func(ctx context.Context, b *kit.Batch) error {
			d, err := names.get(ctx)
			if err != nil {
				return err
			}
			u := fmt.Sprintf("%s/v1/organization/costs?start_time=%d&bucket_width=1d&limit=31&group_by=project_id", base, kit.MonthStart(b.Now()).Unix())
			return getBuckets(ctx, client, u, auth, func(r costResult) error { return r.record(b, d) })
		}},
	}, nil
}
