# Phase 2 - Basic observability

## Status

Done

## Goal

Add metrics and dashboards for queue health and processing behavior.

## Deliverables

- Prometheus metrics
- Grafana dashboards
- health and readiness checks used in monitoring

## Acceptance

- queue depth and failure signals are visible
- local observability stack starts with the app

## Completed

- Atlas exports HTTP, job lifecycle, queue depth, and Redis availability metrics
- API serves `/metrics`, `/healthz`, and `/readyz`
- worker serves its own metrics and monitoring endpoints on a separate port
- docker compose includes Prometheus and Grafana with a provisioned dashboard
