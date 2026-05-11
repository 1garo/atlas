# Atlas

Atlas is a local-first reliability demo. It starts as a Go API + Redis-backed queue + worker pipeline and will grow into a multi-region local Kubernetes simulation.

## MVP

- `POST /jobs` enqueues a job
- `GET /jobs/{id}` reads job state
- worker claims jobs from Redis, retries deterministic failures, and sends exhausted jobs to a DLQ

## Local run

```bash
make compose-up
```

Services:

- API: `http://localhost:8080`
- Redis: `localhost:6379`
- Prometheus: `http://localhost:9090`
- Grafana: `http://localhost:3000` (`admin` / `admin`)

## Bruno

Open [`bruno/atlas`](./bruno/atlas) in Bruno as a collection folder.

- Use the requests under `requests/jobs` to create and inspect jobs
- Use the requests under `requests/system` for health checks
- `BASE_URL` defaults to `http://localhost:8080` via [`bruno/atlas/.env`](./bruno/atlas/.env)

## Observability

- API exports `/metrics`, `/healthz`, and `/readyz`
- worker exports its own metrics and monitoring endpoints on `METRICS_ADDR`
- `docker compose up --build` starts Prometheus and Grafana with an Atlas dashboard preloaded
- `make smoke-phase2` runs the phase 2 endpoint check script against a running stack
- `make demo-data` creates a small batch of mixed jobs so the metrics and dashboards show real queue and retry activity
- Read the full walkthrough in [`docs/observability.md`](./docs/observability.md)

## Demo Data

To make the dashboards interesting, run the stack and then generate jobs:

```bash
make compose-up
make demo-data
```

You can also stream jobs continuously:

```bash
LOOP=1 DELAY_MS=100 make demo-data
```

This produces a mix of:

- successful jobs with a small processing delay
- retrying jobs
- jobs that end up in the DLQ

## Smoke test

```bash
curl -s -X POST http://localhost:8080/jobs \
  -H 'content-type: application/json' \
  -d '{"type":"email_send","payload":{"to":"dev@example.com","subject":"hello"}}'
```

```bash
curl -s http://localhost:8080/jobs/<job-id>
```

## Test and build

```bash
make test
make build
```
