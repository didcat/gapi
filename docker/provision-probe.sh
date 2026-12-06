#!/bin/sh
set -eu

file=/run/gapi/probe-key
pending=$file.pending
umask 077

sql() {
    psql -XqAtw -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"
}

if [ -f "$file" ]; then
    exit 0
fi

ready=$(sql -c "SELECT to_regprocedure('issue_api_key(text,text[])') IS NOT NULL" 2>/dev/null)
[ "$ready" = t ] || exit 1

registered=f
if [ -s "$pending" ]; then
    hash=$(tr -d '\n' < "$pending" | sha256sum | cut -d ' ' -f 1)
    registered=$(sql -v hash="$hash" <<'SQL'
SELECT EXISTS (SELECT FROM api_keys WHERE key_hash = decode(:'hash', 'hex'));
SQL
    )
fi

if [ "$registered" = f ]; then
    sql <<'SQL'
BEGIN;
SELECT api_key FROM issue_api_key('compose-readiness', ARRAY['metrics:read'])
\g /run/gapi/probe-key.pending
COMMIT;
SQL
fi

chown 65534:65534 "$pending"
mv "$pending" "$file"
