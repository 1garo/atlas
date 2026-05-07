# Phase 0 - Scaffold and local workflow

## Status

Done

## Goal

Create a minimal but usable Go service layout, local tooling, and Compose baseline.

## Deliverables

- Go module and root build/test commands
- service entrypoints under `cmd/`
- shared code under `internal/`
- Docker Compose file with Redis
- developer docs and phase notes

## Acceptance

- `make test` runs successfully
- `make build` produces binaries
- the repo has a runnable local environment shape

## Completed

- Go module, build/test commands, and developer docs are in place
- `cmd/` entrypoints exist for API and worker
- Compose baseline includes Redis, API, and worker
- phase planning files exist under `.plans/`
