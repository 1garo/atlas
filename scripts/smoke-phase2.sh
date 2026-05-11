#!/bin/sh

set -eu

base_url="${BASE_URL:-http://localhost:8080}"
worker_url="${WORKER_METRICS_URL:-http://localhost:9091}"
prom_url="${PROMETHEUS_URL:-http://localhost:9090}"
grafana_url="${GRAFANA_URL:-http://localhost:3000}"

check() {
  url="$1"
  expected="$2"

  code="$(curl -s -o /dev/null -w '%{http_code}' "$url")"
  if [ "$code" != "$expected" ]; then
    printf 'expected %s for %s, got %s\n' "$expected" "$url" "$code" >&2
    exit 1
  fi
}

check "$base_url/healthz" 200
check "$base_url/readyz" 200
check "$base_url/metrics" 200
check "$worker_url/healthz" 200
check "$worker_url/readyz" 200
check "$worker_url/metrics" 200
check "$prom_url/-/ready" 200
check "$grafana_url/api/health" 200

printf 'phase 2 smoke checks passed\n'
