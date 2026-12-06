# API keys

Operators issue and revoke keys through SQL on the writable PostgreSQL primary. Clients send the full key in a single `X-API-Key` header. Probes require `metrics:read`. Registration, profile updates and logout require `auth:register`. Session exchange and current-user lookup require `auth:verify`. [Route reference](routes.md)

## Issue a key

Start gapi once to apply its migrations, then open psql on the application database. For the Compose setup, run this from the repository root.

```sh
docker compose exec db psql -U gapi -d gapi
```

Choose a purpose that identifies the caller and request the scopes it needs.

```sql
SELECT * FROM issue_api_key('testing', ARRAY['metrics:read']);
```

Save the returned `api_key` in the caller's secret store. Keep the `fingerprint` to identify the key for revocation. For the curl examples, load the full key into the shell variable `GAPI_KEY`.

Keys follow `did:<cat-name>:<purpose>:<unique-id>`. PostgreSQL picks a random cat name and generates a suffix from 32 random bytes encoded as unpadded base64url. The issuer trims and lowercases the purpose. It must start with a letter and contain 1–32 ASCII letters, digits or hyphens. The fingerprint is the hex-encoded SHA-256 digest of the full key. PostgreSQL stores the digest, scope grants and revocation time.

## Registered scopes

An application backend that requests email links, exchanges session tokens and reads the signed-in user can use a key with both auth scopes. The email verification GET uses the emailed token. Existing keys keep their assigned scopes when the migration runs.

```sql
SELECT * FROM issue_api_key('auth-client', ARRAY['auth:register', 'auth:verify']);
```

This query lists the scopes available on the current instance.

```sql
SELECT name FROM api_scopes ORDER BY name;
```

New scopes are registered by numbered SQL migrations. Each assignment in `api_key_scopes` references a registered name. An unknown scope rejects the entire issuance. An empty array (`ARRAY[]::text[]`) issues a valid key with no grants.

## Revoke a key

In psql, enter the fingerprint saved at issuance.

```sql
\prompt 'Key fingerprint: ' fingerprint
UPDATE api_keys SET revoked_at = now()
WHERE key_hash = decode(:'fingerprint', 'hex') AND revoked_at IS NULL;
```

`UPDATE 1` means the key was revoked. The protected routes check the key and its grant against PostgreSQL on each request. The first request after the revocation commits receives HTTP 401.

To rotate a client key, issue its replacement, switch the client to it, then revoke the old fingerprint. For the dedicated Compose readiness key, replace `/run/gapi/probe-key` through the `db` container's writable volume. Keep ownership `65534:65534` and mode `0600`. Revoking the key currently in that file makes Docker report gapi as unhealthy. [Compose setup](README.md#run-with-docker-compose)
