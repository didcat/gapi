#!/bin/sh
set -eu

file=/run/gapi/pgpass

if [ ! -f "$file" ]; then
    password=$(cat /proc/sys/kernel/random/uuid)
    (
        umask 077
        printf 'db:5432:%s:%s:%s\n' "$POSTGRES_DB" "$POSTGRES_USER" "$password" > "$file.tmp"
    )
    chown 65534:65534 "$file.tmp"
    mv "$file.tmp" "$file"
fi

POSTGRES_PASSWORD=$(cut -d: -f5 "$file")
export POSTGRES_PASSWORD

exec docker-entrypoint.sh postgres
