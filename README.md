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

## Bruno

Open [`bruno/atlas`](./bruno/atlas) in Bruno as a collection folder.

- Use the requests under `requests/jobs` to create and inspect jobs
- Use the requests under `requests/system` for health checks
- `BASE_URL` defaults to `http://localhost:8080` via [`bruno/atlas/.env`](./bruno/atlas/.env)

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
