# openai-usage-exporter

Reads the usage and costs of an [OpenAI](https://platform.openai.com) organization once, pushes them to
Prometheus with `remote_write`, and exits. Run it every 15 minutes from a Kubernetes CronJob, from
cron, or by hand.

It is one of the `*-usage-exporter` family: every exporter of the family is built on
[llm-usage-kit](https://github.com/vinitu/llm-usage-kit) and emits the same metric schema, so one
dashboard and one set of alerts cover every provider. It is a single static Go binary.

## What it reads

All calls use an **admin key** (platform.openai.com → Settings → Organization → Admin keys) with
read access to the usage and the projects. A project API key is refused with HTTP 403.

| Source | Calls | What it gives |
|---|---|---|
| names (shared) | `GET /v1/organization/projects`, `GET /v1/organization/projects/{id}/api_keys` | Project and key names for the labels; read once per run |
| `usage` | `GET /v1/organization/usage/completions`, `GET /v1/organization/usage/embeddings`, `group_by=project_id,api_key_id,model` | Requests and tokens per project, key and model, daily buckets from the 1st of the month (UTC) |
| `costs` | `GET /v1/organization/costs`, `group_by=project_id` | Money spent per project, daily buckets from the 1st of the month (UTC) |

Every list and bucket answer is read page by page (`has_more`). Labels carry **names, never IDs**
where OpenAI knows the name: a key that no longer exists, or a project the exporter could not list,
is labelled by its ID so its usage still counts. Only a key's `id` and `name` are decoded; its
redacted value is never read.

Costs are split by project only: OpenAI does not split them by key or model here. Usage (requests
and tokens) is split by project, key and model.

## Metrics

The names and labels are defined by [llm-usage-kit](https://github.com/vinitu/llm-usage-kit#metrics).
Every series carries `job`, `instance`, `provider="openai"` and `account`. This exporter sends:

| Metric | Labels | Meaning |
|---|---|---|
| `llm_requests_total` | `project`, `consumer`, `api_key`, `model` | Requests since the 1st of the month (UTC) |
| `llm_tokens_total` | as above, `token_type` | Tokens since the 1st of the month: `input` (uncached text), `cached_input`, `output`, `input_audio`, `output_audio` (the last three only when used) |
| `llm_spend_usd` | `project`, `window="month"` | Spend since the 1st of the month (UTC), USD; costs tied to no project have an empty `project` |
| `llm_budget_usd` | `window="month"`, `scope="account"` | Your own budget, when `BUDGET_USD` is set |
| `llm_exporter_success` | `source` | 1 when the source was read in this run, 0 when it failed |
| `llm_exporter_last_success_timestamp_seconds` | `source` | When the source was last read |
| `llm_exporter_duration_seconds` | | How long the run took |

`consumer` is the key name without a date suffix (`hermes-2026-11` → `hermes`), so a rotated key
keeps its graphs. Pushed series have no stale markers; wrap every metric in `last_over_time` with a
window longer than the schedule:

```promql
sum by (project) (last_over_time(llm_spend_usd{provider="openai",window="month"}[30m]))
sum by (consumer, model) (increase(llm_requests_total{provider="openai"}[1d]))
```

## Quick start

To try it without a receiver, use `DRY_RUN=1`: it reads your organization, prints the series and
sends nothing.

```bash
go install github.com/vinitu/openai-usage-exporter@latest
OPENAI_ADMIN_KEY=... DRY_RUN=1 openai-usage-exporter
```

With Docker:

```bash
docker run --rm -e OPENAI_ADMIN_KEY -e DRY_RUN=1 ghcr.io/vinitu/openai-usage-exporter:latest
```

To push, set `METRICS_URL` to a Prometheus remote_write receiver and drop `DRY_RUN`:

```bash
OPENAI_ADMIN_KEY=... METRICS_URL=http://localhost:9090/api/v1/write openai-usage-exporter
```

## Configuration

Everything is configured by environment variables. Nothing else is read.

| Variable | Required | Meaning |
|---|---|---|
| `OPENAI_ADMIN_KEY` | yes | An OpenAI admin key with read access. Use one made for this exporter only |
| `OPENAI_BASE_URL` | no | The API base. Default `https://api.openai.com`. For tests and proxies |

And the variables every exporter of the family shares — `METRICS_URL`, `METRICS_USER`,
`METRICS_PASSWORD`, `ACCOUNT_LABEL`, `INSTANCE_LABEL`, `JOB_LABEL`, `BUDGET_USD`, `DRY_RUN` —
described in [llm-usage-kit](https://github.com/vinitu/llm-usage-kit#configuration).

Exit codes: `0` both sources were read and the series reached the receiver; `1` a source failed or
the receiver refused the data (the other source's series are still pushed); `2` the configuration is
wrong, nothing was read or sent. When the project or key names cannot be read, both sources fail:
labels are never switched from names to IDs behind your back.

The admin key and the receiver password are never printed or logged, not even in part. Errors name
the method, the path and the HTTP status only.

## Kubernetes

`deploy/kubernetes/cronjob.yaml` is a generic example: every 15 minutes, never twice at the same
time, stopped after 90 seconds, as user 65532 with a read-only root filesystem and no capabilities.

```bash
kubectl create secret generic openai-usage-exporter --from-literal=admin-key='<openai-admin-key>'
kubectl create secret generic openai-usage-exporter-push \
  --from-literal=url='http://<prometheus-service>.<namespace>.svc:9090/api/v1/write'
kubectl apply -f deploy/kubernetes/cronjob.yaml
```

## Development

```bash
make test      # go vet and the tests with the race detector
make cover     # the same tests, failing under 100% statement coverage (what CI runs)
make lint      # golangci-lint, the version CI uses
make dry-run   # build, then read your organization (OPENAI_ADMIN_KEY in the environment)
```

The tests are offline: a fake OpenAI serves the answers in `testdata/`, which follow the documented
shape with invented numbers and names.

## Releases

Every merge to `main` is tagged, released and built into an image (`ghcr.io/vinitu/openai-usage-exporter`
and, when configured, Docker Hub) by `vinitu/github-workflows`. The branch prefix sets the bump:
`major/` for major, `feature/` or `features/` for minor, anything else for patch. Never push a tag
by hand.

The image build gets the release tag as the `VERSION` build argument, and the binary reports it in its
User-Agent (`openai-usage-exporter/v1.2.3 (llm-usage-kit v0.2.0)`). A local `docker build` without
`--build-arg VERSION=...` reports `dev`.

The workflows need the `GHA_RELEASE_TOKEN` secret (a personal access token), and for Docker Hub the
`DOCKERHUB_NAMESPACE` variable plus the `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` secrets.

## License

MIT
