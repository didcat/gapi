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

make up
addr=$(docker compose port gapi 8080)
test "$(curl -fsS "http://$addr/v1/ready")" = '{"data":{"status":"ready"}}'
sql 'CREATE TABLE compose_test (value integer)'
sql 'INSERT INTO compose_test VALUES (42)'

docker compose stop db
test "$(curl -fsS "http://$addr/v1/health")" = '{"data":{"status":"ok"}}'
test "$(curl -sS -o /dev/null -w '%{http_code}' "http://$addr/v1/ready")" = 503

make down
containers=$(docker compose ps --all --quiet)
test -z "$containers"
make up
test "$(sql 'SELECT value FROM compose_test')" = 42
