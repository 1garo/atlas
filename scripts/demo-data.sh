#!/bin/sh

set -eu

base_url="${BASE_URL:-http://localhost:8080}"
count="${COUNT:-50}"
delay_ms="${DELAY_MS:-200}"
loop="${LOOP:-0}"

post_job() {
  body="$1"
  curl -sS -X POST "$base_url/jobs" \
    -H 'content-type: application/json' \
    -d "$body"
}

extract_id() {
  sed -n 's/.*"id":"\([^"]*\)".*/\1/p'
}

sleep_ms() {
  ms="$1"
  sec="$(awk "BEGIN { printf \"%.3f\", $ms / 1000 }")"
  sleep "$sec"
}

run_once() {
  i=1
  while [ "$i" -le "$count" ]; do
    mod=$((i % 10))
    if [ "$mod" -eq 0 ]; then
      body='{"type":"fraud_check","payload":{"always_fail":true}}'
    elif [ "$mod" -eq 5 ]; then
      body='{"type":"fraud_check","payload":{"failures_before_success":2,"work_ms":250}}'
    else
      body='{"type":"email_send","payload":{"to":"dev@example.com","subject":"Atlas demo job","work_ms":100}}'
    fi

    response="$(post_job "$body")"
    job_id="$(printf '%s' "$response" | extract_id)"
    printf '%s\n' "$job_id"

    sleep_ms "$delay_ms"
    i=$((i + 1))
  done
}

if [ "$loop" = "1" ]; then
  while :; do
    run_once
  done
else
  run_once
fi
