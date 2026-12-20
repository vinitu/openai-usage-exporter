package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	kit "github.com/vinitu/llm-usage-kit"
)

// maxPages stops a provider that keeps answering has_more.
const maxPages = 50

// bucketPage is one page of an organization usage or costs answer: time buckets of results.
// The next page is asked for with page=<next_page>.
type bucketPage[R any] struct {
	Data []struct {
		Results []R `json:"results"`
	} `json:"data"`
	HasMore  bool   `json:"has_more"`
	NextPage string `json:"next_page"`
}

// getBuckets reads every page of a bucketed answer and hands each result to each.
func getBuckets[R any](ctx context.Context, c *kit.HTTP, rawURL string, auth http.Header, each func(R) error) error {
	next := ""
	for range maxPages {
		u := rawURL
		if next != "" {
			u += "&page=" + url.QueryEscape(next)
		}
		var p bucketPage[R]
		if err := c.GetJSON(ctx, u, auth, &p); err != nil {
			return err
		}
		for _, bk := range p.Data {
			for _, r := range bk.Results {
				if err := each(r); err != nil {
					return err
				}
			}
		}
		if !p.HasMore {
			return nil
		}
		if p.NextPage == "" {
			return errors.New("has_more without next_page")
		}
		next = p.NextPage
	}
	return fmt.Errorf("more than %d pages", maxPages)
}

// listPage is one page of an organization list (projects, API keys). The next page is asked for
// with after=<last_id>.
type listPage[T any] struct {
	Data    []T    `json:"data"`
	HasMore bool   `json:"has_more"`
	LastID  string `json:"last_id"`
}

// getList reads every page of a list. rawURL already carries a query.
func getList[T any](ctx context.Context, c *kit.HTTP, rawURL string, auth http.Header) ([]T, error) {
	var all []T
	after := ""
	for range maxPages {
		u := rawURL
		if after != "" {
			u += "&after=" + url.QueryEscape(after)
		}
		var p listPage[T]
		if err := c.GetJSON(ctx, u, auth, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Data...)
		if !p.HasMore {
			return all, nil
		}
		if p.LastID == "" {
			return nil, errors.New("has_more without last_id")
		}
		after = p.LastID
	}
	return nil, fmt.Errorf("more than %d pages", maxPages)
}
