#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
dir=$(mktemp -d "${TMPDIR:-/tmp}/gapi-compose-test-XXXXXXXX")
COMPOSE_PROJECT_NAME=$(basename "$dir" | tr '[:upper:]' '[:lower:]')
export COMPOSE_PROJECT_NAME COMPOSE_FILE=compose.yaml COMPOSE_DISABLE_ENV_FILE=1 PORT=0

cleanup() {
    docker compose down --volumes --rmi local
    rmdir "$dir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

sql() {
    docker compose exec -T db psql -XAt -v ON_ERROR_STOP=1 -U gapi -d gapi -c "$1"
}

probe() {
    docker compose exec -T gapi cat /run/gapi/probe-key | sed 's/^/X-API-Key: /' | curl -sS -H @- "$@"
}

make up
addr=$(docker compose port gapi 8080)
test "$(probe -f "http://$addr/v1/ready")" = '{"data":{"status":"ready"}}'
test "$(docker compose exec -T gapi stat -c '%a' /run/gapi/probe-key)" = 600
test "$(sql 'SELECT count(*) FROM api_keys')" = 1
sql 'CREATE TABLE compose_test (value integer)'
sql 'INSERT INTO compose_test VALUES (42)'

docker compose stop db
test "$(probe -o /dev/null -w '%{http_code}' "http://$addr/v1/health")" = 503
test "$(probe -o /dev/null -w '%{http_code}' "http://$addr/v1/ready")" = 503

make down
containers=$(docker compose ps --all --quiet)
test -z "$containers"
make up
test "$(sql 'SELECT value FROM compose_test')" = 42
test "$(sql 'SELECT count(*) FROM api_keys')" = 1

addr=$(docker compose port gapi 8080)
sql 'UPDATE api_keys SET revoked_at = now()'
test "$(probe -o /dev/null -w '%{http_code}' "http://$addr/v1/ready")" = 401
make down
docker compose up --detach
addr=$(docker compose port gapi 8080)
test "$(probe --retry 5 --retry-connrefused --retry-delay 1 -o /dev/null -w '%{http_code}' "http://$addr/v1/health")" = 401
test "$(sql 'SELECT count(*) FROM api_keys WHERE revoked_at IS NULL')" = 0
