package main

import (
	"fmt"
	"strings"

	kit "github.com/vinitu/llm-usage-kit"
)

// GET /v1/organization/costs?group_by=project_id: money spent per project, in daily buckets since
// the start of the month (UTC). Costs cannot be split by key or model here.

type costResult struct {
	ProjectID string `json:"project_id"`
	Amount    struct {
		Value    float64 `json:"value"`
		Currency string  `json:"currency"`
	} `json:"amount"`
}

// record adds one bucket result to the month's spend. Money in another currency is refused,
// never converted.
func (r costResult) record(b *kit.Batch, d *directory) error {
	if !strings.EqualFold(r.Amount.Currency, "usd") {
		return fmt.Errorf("costs: currency %q, expected usd", r.Amount.Currency)
	}
	b.Spend(kit.WindowMonth, d.usage(r.ProjectID, "", ""), r.Amount.Value)
	return nil
}
