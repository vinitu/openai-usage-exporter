package main

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"sync"

	kit "github.com/vinitu/llm-usage-kit"
)

// GET /v1/organization/projects and /v1/organization/projects/{id}/api_keys: the names that
// label the usage. Only id and name are read; a key's redacted value is never decoded.

type project struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type apiKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// directory maps project and key IDs to their names.
type directory struct {
	projects map[string]string
	keys     map[string]string
}

func loadDirectory(ctx context.Context, c *kit.HTTP, base string, auth http.Header) (*directory, error) {
	ps, err := getList[project](ctx, c, base+"/v1/organization/projects?limit=100&include_archived=true", auth)
	if err != nil {
		return nil, err
	}
	d := &directory{projects: map[string]string{}, keys: map[string]string{}}
	for _, p := range ps {
		d.projects[p.ID] = p.Name
		if p.Status != "active" {
			// The keys of an archived project are gone; its old usage keeps the key IDs.
			continue
		}
		keys, err := getList[apiKey](ctx, c, base+"/v1/organization/projects/"+url.PathEscape(p.ID)+"/api_keys?limit=100", auth)
		if err != nil {
			return nil, err
		}
		for _, k := range keys {
			d.keys[k.ID] = k.Name
		}
	}
	return d, nil
}

// usage labels one result. An ID the directory does not know (a deleted key, a project made
// after the directory was read) is used as its own name, so its usage is still counted.
func (d *directory) usage(projectID, keyID, model string) kit.Usage {
	u := kit.Usage{Model: model, Project: orID(d.projects[projectID], projectID)}
	if keyID != "" {
		u.APIKey = orID(d.keys[keyID], keyID)
		u.Consumer = consumer(u.APIKey)
	}
	return u
}

func orID(name, id string) string {
	if name == "" {
		return id
	}
	return name
}

// dateSuffix is the rotation date at the end of a key name: hermes-2026-12, warp-m1-2027-03-01.
var dateSuffix = regexp.MustCompile(`-\d{4}-\d{2}(-\d{2})?$`)

// consumer is the key name without its date suffix, so a rotated key keeps its graphs.
func consumer(keyName string) string {
	return dateSuffix.ReplaceAllString(keyName, "")
}

// names reads the directory once per run, for whichever source asks first.
type names struct {
	once sync.Once
	load func(context.Context) (*directory, error)
	d    *directory
	err  error
}

func (n *names) get(ctx context.Context) (*directory, error) {
	n.once.Do(func() { n.d, n.err = n.load(ctx) })
	return n.d, n.err
}
