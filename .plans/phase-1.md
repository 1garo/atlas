# Phase 1 - Job pipeline MVP

## Status

Done

## Goal

Build the first end-to-end Atlas slice: API -> Redis queue -> worker -> job state updates.

## Deliverables

- `POST /jobs`
- `GET /jobs/{id}`
- Redis-backed queue and job store
- deterministic retry behavior
- DLQ handling

## Acceptance

- a valid job can be submitted and processed locally
- a forced failure retries predictably
- jobs move to DLQ after the retry limit

## Completed

- `POST /jobs` enqueues jobs
- `GET /jobs/{id}` reads persisted job state
- worker consumes jobs, retries deterministically, and DLQs exhausted failures
- Redis is used for both queueing and job state
