# AGENTS.md

A guide for people and coding agents who work on this repository.

## What this is

`openai-usage-exporter` reads an OpenAI organization's usage and costs once, pushes them as
Prometheus metrics with `remote_write`, and exits. It is a member of the `*-usage-exporter` family:
the metric schema, the push, the configuration and the exit codes live in
[llm-usage-kit](https://github.com/vinitu/llm-usage-kit); this repository only talks to OpenAI.

## Layout

| Path | What it is |
|---|---|
| `main.go` | Entry point: runs the kit with this exporter's description |
| `openai.go` | `setup`: the admin key, the base URL and the two sources |
| `directory.go` | Project and key names (`/v1/organization/projects`, `.../api_keys`), read once per run |
| `page.go` | Paging: bucket answers (`next_page`) and lists (`last_id`) |
| `costs.go` | `GET /v1/organization/costs`: spend per project |
| `usage.go` | `GET /v1/organization/usage/{completions,embeddings}`: requests and tokens per project, key and model |
| `openai_test.go` | The whole exporter against a fake OpenAI that serves `testdata/` |
| `mapping_test.go`, `page_test.go` | The mapping of one result to series and the paging, with no fixture files |
| `main_test.go` | The exit code and the exporter description |
| `scripts/cover.sh` | The coverage gate of `make cover` and CI |
| `testdata/` | Answers in the documented shape, with invented numbers and names |
| `Dockerfile`, `.dockerignore` | Static binary on distroless, cross-compiled (no QEMU) |
| `deploy/kubernetes/cronjob.yaml` | A generic example CronJob |
| `.github/workflows/` | `ci-pr.yml` tests, lints and squash-merges; `ci-main.yml` tags, releases and publishes the image |

## How to test

```bash
make test    # go vet + go test -race
make cover   # the same tests, failing under 100% statement coverage (what CI runs)
make lint    # golangci-lint v2.14.0, as in CI
```

## Rules

- **Only the schema of llm-usage-kit.** Series are written through `kit.Batch` methods. A metric or
  label the kit does not have is a change to the kit first, then a version bump here.
- **Names, not IDs, label the series.** A project or key the directory does not know is labelled by its
  ID; a directory that cannot be read fails both sources. Never decode a key's `redacted_value`.
- **Read the shape from a real answer before changing it.** The fixtures were written from the API
  reference before the first live run; when a live answer differs, fix the fixture first.
- **Every statement is tested.** CI fails under 100% statement coverage. A new answer shape gets a
  case in `mapping_test.go` or a fixture; an answer that cannot be read correctly is refused
  with an error, never guessed at and never dropped in silence.
- **Never print or log the admin key.** Read it with `env.Secret`; the kit redacts it and reports HTTP
  errors by status only. The tests fail when the key appears in any output.
- **No private data in the repository.** Fixtures keep OpenAI's shape and model names; every number
  is invented. Never paste a real answer.
- **Configuration is environment only**, listed in the README.
- Keep the workflows small. Every CI minute counts.
- **Releases are automatic; never push a tag by hand.** The merge of a pull request tags, releases and
  publishes the image through `vinitu/github-workflows`, pinned by tag. The branch prefix sets the bump
  (`major/`; `feature/` or `features/` for minor; anything else patch). Merging and tagging use the
  `GHA_RELEASE_TOKEN` secret; the image uses `DOCKERHUB_NAMESPACE` (variable), `DOCKERHUB_USERNAME`
  and `DOCKERHUB_TOKEN` (secrets).
