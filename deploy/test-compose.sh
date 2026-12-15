#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
export IM_COMPOSE_ENV_FILE="$work/im.env"
stack=(docker compose --project-name "im-verify-$$" -f "$repo/deploy/compose.yml" -f "$work/dependencies.yml")
build_flag=--build
if [[ -n "${IM_SERVER_IMAGE:-}" ]]; then
    build_flag=--no-build
fi

cat >"$IM_COMPOSE_ENV_FILE" <<'ENV'
IM_MYSQL_DSN=im_test:im-test-password@tcp(mysql:3306)/im_test
IM_REDIS_URL=redis://redis:6379
IM_REDIS_PREFIX=im-compose-verify
# The throwaway MySQL container has no certificate a client could verify.
IM_MYSQL_TLS=off
ENV

cat >"$work/dependencies.yml" <<'YAML'
services:
  mysql:
    image: mysql:8.4
    environment:
      MYSQL_DATABASE: im_test
      MYSQL_USER: im_test
      MYSQL_PASSWORD: im-test-password
      MYSQL_ROOT_PASSWORD: im-root-test-password
    healthcheck:
      test: [CMD, mysql, -h, 127.0.0.1, -uim_test, -pim-test-password, im_test, -e, SELECT 1]
      interval: 3s
      timeout: 2s
      retries: 30
  redis:
    image: redis:7.4
    healthcheck:
      test: [CMD, redis-cli, ping]
      interval: 3s
      timeout: 2s
      retries: 10
YAML

cleanup() {
    local status=$?
    if (( status != 0 )); then
        "${stack[@]}" ps >&2 || true
        "${stack[@]}" logs --tail=60 >&2 || true
    fi
    "${stack[@]}" down --volumes --remove-orphans || true
    rm -f "$IM_COMPOSE_ENV_FILE" "$work/dependencies.yml"
    rmdir "$work"
    return "$status"
}
trap cleanup EXIT

"${stack[@]}" up -d --wait mysql redis
if [[ "$build_flag" == --no-build ]]; then
    "${stack[@]}" pull im-a gateway
    "${stack[@]}" --profile tools run --rm --pull never migrate
else
    "${stack[@]}" --profile tools run --rm --build migrate
fi
"${stack[@]}" up "$build_flag" -d --wait
"${stack[@]}" exec -T im-a 7link-im provision compose-test "Compose verification" >/dev/null

origin=http://127.0.0.1:18080
request=(curl --fail --silent --show-error --max-time 10)
page="$("${request[@]}" -H 'Accept: text/html' "$origin/")"
asset="$(printf '%s' "$page" | sed -n 's/.*src="\(\/assets\/[^"]*\.js\)".*/\1/p')"
test -n "$asset"
"${request[@]}" "$origin$asset" >/dev/null
"${request[@]}" -H 'Accept: application/json' "$origin/" | jq -e '.data.resources[] | select(.href == "/help")' >/dev/null
"${request[@]}" "$origin/help/en-US/server-start" | grep -F 'id="help"' >/dev/null
"${request[@]}" "$origin/console" | grep -F '<html' >/dev/null

guest="$("${request[@]}" -X POST "$origin/v1/tenants/compose-test/guest-sessions")"
token="$(jq -er '.token | select(length > 0)' <<<"$guest")"
auth=(-H "Authorization: Bearer $token")
created="$("${request[@]}" "${auth[@]}" -H 'Content-Type: application/json' \
    -d '{"subject":"Compose verification","request_key":"compose-check"}' "$origin/v1/conversations")"
room="$(jq -er '.id | select(length > 0)' <<<"$created")"

"${stack[@]}" stop im-a
# Wait for the gateway's five-second Docker DNS cache to expire after stopping a replica.
sleep 5
"${request[@]}" --retry 6 --retry-delay 1 "$origin/readyz" | jq -e '.status == "ready"' >/dev/null
"${request[@]}" "${auth[@]}" -H 'Content-Type: application/json' \
    -d '{"body":"Message after stopping im-a","request_key":"compose-message"}' \
    "$origin/v1/conversations/$room/messages" | jq -e '.sequence >= 1 and .body == "Message after stopping im-a"' >/dev/null

"${stack[@]}" up -d --wait im-a
"${stack[@]}" stop im-b
sleep 5
"${request[@]}" --retry 6 --retry-delay 1 "${auth[@]}" "$origin/v1/conversations/$room/messages" |
    jq -e '.[-1].body == "Message after stopping im-a"' >/dev/null
printf '%s\n' 'Compose deployment, frontend assets, session and replica failover passed.'
