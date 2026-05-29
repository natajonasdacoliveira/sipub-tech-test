#!/usr/bin/env bash
set -euo pipefail

[ -f .env ] && set -a && source .env && set +a
HTTP_PORT="${HTTP_PORT:-8080}"
BASE_URL="${BASE_URL:-http://localhost:${HTTP_PORT}}"
MOVIE_ID="${MOVIE_ID:-$((900000 + RANDOM * 10 + RANDOM % 10))}"
CREATE_KEY="${CREATE_KEY:-smoke-create-${MOVIE_ID}}"
DELETE_KEY="${DELETE_KEY:-smoke-delete-${MOVIE_ID}}"
TITLE="${TITLE:-Smoke Test Movie}"
YEAR="${YEAR:-2026}"

tmp_dir="$(mktemp -d)"
trap 'rm -rf "$tmp_dir"' EXIT

status_file="$tmp_dir/status"
body_file="$tmp_dir/body"

request() {
  local method="$1"
  local path="$2"
  shift 2
  curl -sS -o "$body_file" -w "%{http_code}" -X "$method" "${BASE_URL}${path}" "$@" > "$status_file"
  cat "$status_file"
}

body() {
  cat "$body_file"
}

require_status() {
  local actual="$1"
  local expected="$2"
  local label="$3"
  if [[ "$actual" != "$expected" ]]; then
    echo "FAIL ${label}: expected HTTP ${expected}, got ${actual}" >&2
    echo "Response body:" >&2
    body >&2
    exit 1
  fi
  echo "OK   ${label}: HTTP ${actual}"
}

extract_json_string() {
  local field="$1"
  sed -n "s/.*\"${field}\":\"\\([^\"]*\\)\".*/\\1/p" "$body_file"
}

wait_for_ready() {
  for _ in $(seq 1 60); do
    local status
    status="$(request GET /ready || true)"
    if [[ "$status" == "200" ]]; then
      echo "OK   readiness: HTTP 200"
      return
    fi
    sleep 1
  done
  echo "FAIL readiness: service did not become ready" >&2
  exit 1
}

poll_job_completed() {
  local job_id="$1"
  for _ in $(seq 1 30); do
    local status
    status="$(request GET "/v1/jobs/${job_id}")"
    require_status "$status" "200" "job ${job_id} readable"
    if body | grep -q '"status":"COMPLETED"'; then
      echo "OK   job ${job_id}: COMPLETED"
      return
    fi
    if body | grep -q '"status":"FAILED"'; then
      echo "FAIL job ${job_id}: FAILED" >&2
      body >&2
      exit 1
    fi
    sleep 1
  done
  echo "FAIL job ${job_id}: did not complete in time" >&2
  body >&2
  exit 1
}

echo "Smoke target: ${BASE_URL}"
echo "Smoke movie id: ${MOVIE_ID}"

status="$(request GET /health)"
require_status "$status" "200" "health"

wait_for_ready

status="$(request GET /v1/movies/)"
require_status "$status" "200" "list movies"
if ! body | grep -q '"id":8'; then
  echo "FAIL list movies: seeded movie id 8 not found in response" >&2
  body >&2
  exit 1
fi
echo "OK   seed data: movie id 8 present"

status="$(request GET /v1/movies/8)"
require_status "$status" "200" "get seeded movie"

payload="{\"id\":${MOVIE_ID},\"title\":\"${TITLE}\",\"year\":\"${YEAR}\"}"
status="$(request POST /v1/movies/ -H "Content-Type: application/json" -H "Idempotency-Key: ${CREATE_KEY}" -d "$payload")"
if [[ "$status" == "201" ]]; then
  echo "OK   create movie: HTTP 201"
elif [[ "$status" == "202" ]]; then
  echo "OK   create movie: HTTP 202"
  job_id="$(extract_json_string job_id)"
  if [[ -z "$job_id" ]]; then
    echo "FAIL create movie: async response did not include job_id" >&2
    body >&2
    exit 1
  fi
  poll_job_completed "$job_id"
else
  require_status "$status" "201" "create movie"
fi

status="$(request POST /v1/movies/ -H "Content-Type: application/json" -H "Idempotency-Key: ${CREATE_KEY}" -d "$payload")"
case "$status" in
  201|202) echo "OK   repeated create idempotency: HTTP ${status}" ;;
  *) require_status "$status" "201" "repeated create idempotency" ;;
esac

status="$(request GET "/v1/movies/${MOVIE_ID}")"
require_status "$status" "200" "get created movie"

status="$(request DELETE "/v1/movies/${MOVIE_ID}" -H "Idempotency-Key: ${DELETE_KEY}")"
if [[ "$status" == "204" ]]; then
  echo "OK   delete movie: HTTP 204"
elif [[ "$status" == "202" ]]; then
  echo "OK   delete movie: HTTP 202"
  job_id="$(extract_json_string job_id)"
  if [[ -z "$job_id" ]]; then
    echo "FAIL delete movie: async response did not include job_id" >&2
    body >&2
    exit 1
  fi
  poll_job_completed "$job_id"
else
  require_status "$status" "204" "delete movie"
fi

status="$(request DELETE "/v1/movies/${MOVIE_ID}" -H "Idempotency-Key: ${DELETE_KEY}")"
case "$status" in
  204|202) echo "OK   repeated delete idempotency: HTTP ${status}" ;;
  *) require_status "$status" "204" "repeated delete idempotency" ;;
esac

status="$(request GET "/v1/movies/${MOVIE_ID}")"
require_status "$status" "404" "get deleted movie"

echo "Smoke test passed."
