# Atlas Observability Guide

Atlas has three observability layers that complement each other:

- logs tell you what happened
- Prometheus stores measurements and answers how much or how fast
- Grafana turns Prometheus data into dashboards and trends

If you only use one of them, you lose context. The practical workflow is:

1. look at Grafana to see what changed
2. use Prometheus to confirm the exact metric pattern
3. use logs to explain why the system behaved that way

## What Each Tool Is For

### Logs

Atlas logs still go to container stdout/stderr.

Use logs when you want:

- job IDs
- error messages
- retry and DLQ reasons
- startup and shutdown events

Useful commands:

```bash
docker compose logs -f api
docker compose logs -f worker
```

Logs are not what Prometheus or Grafana primarily handle in this project. They do not replace logs.

### Prometheus

Prometheus scrapes Atlas metrics endpoints and stores numbers over time.

Use it when you want:

- request rate
- queue depth
- retry counts
- DLQ growth
- latency percentiles
- Redis reachability samples

Atlas exposes metrics at:

- `http://localhost:8080/metrics`
- `http://localhost:9091/metrics`

Prometheus itself is available at:

- `http://localhost:9090`

### Grafana

Grafana reads Prometheus and visualizes the numbers.

Use it when you want:

- trends over time
- side-by-side comparisons
- dashboards for demos
- a quick way to spot regressions

Grafana in this repo is pre-provisioned with the Atlas dashboard:

- `http://localhost:3000`

Login:

- user: `admin`
- password: `admin`

## Recommended Workflow

Start the stack:

```bash
make compose-up
```

Generate data:

```bash
make demo-data
```

If you want a live stream of activity:

```bash
LOOP=1 DELAY_MS=100 make demo-data
```

Then use the tools in this order:

1. Grafana to spot the behavior change
2. Prometheus to inspect the exact time series
3. logs to inspect the job-level story

## What the Demo Data Does

`make demo-data` creates a repeating mix of jobs:

- mostly successful `email_send` jobs
- some retrying `fraud_check` jobs
- some jobs that eventually go to the DLQ

That means the dashboard will show:

- queue depth moving up and down
- request rate increasing
- p95 request latency with some variation
- job outcome counters changing

## How To Read The Dashboard

The Atlas dashboard is in:

- [`deploy/observability/grafana/dashboards/atlas.json`](/home/hungaroxd/dev/atlas/deploy/observability/grafana/dashboards/atlas.json)

The panels mean:

- Queue Depth: how much work is waiting, processing, delayed, or dead-lettered
- HTTP Request Rate: how much traffic the API is seeing
- HTTP p95 Latency: how quickly the API responds under load
- Job Outcomes: how many jobs succeed, retry, or dead-letter

When the system is healthy:

- queued depth moves but does not grow forever
- retries happen occasionally, not continuously
- DLQ stays near zero unless you intentionally force failures
- request latency stays low

When something is wrong:

- queued depth climbs and does not fall
- DLQ starts increasing
- `atlas_redis_up` drops to 0
- HTTP 5xx responses appear

## Useful PromQL Queries

Try these in Prometheus or Grafana:

```promql
atlas_queue_depth
```

```promql
rate(atlas_http_requests_total[5m])
```

```promql
sum(rate(atlas_http_requests_total{status=~"5.."}[5m])) by (route, status)
```

```promql
histogram_quantile(0.95, sum(rate(atlas_http_request_duration_seconds_bucket[5m])) by (le, route))
```

```promql
sum(rate(atlas_job_events_total[5m])) by (event, type)
```

```promql
atlas_redis_up
```

## What To Do When A Panel Looks Bad

### Queue depth is growing

Look at:

- `atlas_queue_depth{kind="queued"}`
- `atlas_queue_depth{kind="processing"}`
- worker logs

Interpretation:

- if `queued` rises while `processing` stays flat, the worker is not keeping up
- if `processing` stays high, the worker is busy or stuck on slow jobs

### DLQ is not empty

Look at:

- `atlas_queue_depth{kind="dlq"}`
- `atlas_job_events_total{event="dead_lettered"}`
- worker logs for the job type and error

Interpretation:

- DLQ growth usually means a job type is failing repeatedly
- the logs tell you the concrete job ID and reason

### Redis is down

Look at:

- `atlas_redis_up`
- `docker compose logs -f redis`
- API and worker readiness endpoints

Interpretation:

- Prometheus tells you the service became unreachable
- logs tell you whether it is startup, connection, or runtime related

### API latency is rising

Look at:

- `atlas_http_request_duration_seconds`
- `atlas_http_requests_total`
- API logs

Interpretation:

- if latency rises without traffic, the service itself may be slow
- if latency rises with traffic, the system may be under load

## A Simple Daily Practice

If you want to get better at observability, use the same loop repeatedly:

1. create demo load
2. open Grafana and notice one metric that changed
3. open Prometheus and ask what the metric is doing over time
4. open logs and find the job or error that explains it
5. write down the pattern you saw

That habit is more valuable than memorizing dashboards.
