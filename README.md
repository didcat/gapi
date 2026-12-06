# gapi

gapi is the shared HTTP API for didcat applications. It requires Go 1.25 or newer and PostgreSQL.

## Run

On a fresh checkout, copy `.env.example` to `.env`, set the database URLs, and run `make run`. Put `PORT` and `DATABASE_URL` in the production section and `GAPI_TEST_DATABASE_URL` in the testing section for `make integration`. Single-quote PostgreSQL URLs. Exported environment variables take precedence, so you can also supply the URL directly.

```sh
DATABASE_URL=postgresql://localhost/gapi make run
```

`DATABASE_URL` is required and accepts pgx pool settings such as `pool_max_conns`. `PORT` defaults to 8080. Before listening, gapi connects to PostgreSQL and applies pending SQL files from `internal/postgres/migrations` in filename order. The binary embeds these files. Concurrent launches share a migration lock, and PostgreSQL commits the changes and their `schema_migrations` entries together. Add the next numbered file for each schema change. SIGINT and SIGTERM allow active HTTP requests ten seconds to finish.

| Probe | Authorized response |
| --- | --- |
| `GET /v1/health` | 200 · `{"data":{"status":"ok"}}` |
| `GET /v1/ready` | 200 · `{"data":{"status":"ready"}}` |

Both probes support HEAD and accept empty requests without query parameters. Browser access is limited to HTTPS subdomains of `did.cat` on port 443. Probe preflights permit GET and HEAD with the Content-Type and X-API-Key headers.

Send a `metrics:read` key in `X-API-Key` for every GET or HEAD. Missing, invalid and revoked keys return 401. A valid key without the scope returns 403. A PostgreSQL verification failure returns 503 on either probe. Readiness also returns 503 if its database ping fails. OPTIONS preflights work without credentials.

```sh
printf 'X-API-Key: %s\n' "$GAPI_KEY" | curl -H @- http://127.0.0.1:8080/v1/ready
```

## API keys

Point `DATABASE_URL` at the writable PostgreSQL primary. The startup migrations enable `pgcrypto`. To issue a key, run the following SQL and save the returned `api_key` in a secret store. Keep its `fingerprint` for revocation.

```sql
SELECT * FROM issue_api_key('testing', ARRAY['metrics:read']);
```

Numbered SQL migrations define scopes in `api_scopes`. Each grant in `api_key_scopes` references a registered name. The initial registry contains `metrics:read`. Passing `ARRAY[]::text[]` issues a key with no grants. An unknown scope rejects the entire issuance.

Keys have the form `did:<cat-name>:<purpose>:<unique-id>`. PostgreSQL picks a cat at random and generates a 32-byte base64url suffix. The purpose normalizes to lowercase and accepts up to 32 letters, digits or hyphens, starting with a letter. The database stores the SHA-256 digest of the full key, its scopes and its revocation time.

To revoke a key in psql, use its fingerprint.

```sql
\prompt 'Key fingerprint: ' fingerprint
UPDATE api_keys SET revoked_at = now()
WHERE key_hash = decode(:'fingerprint', 'hex') AND revoked_at IS NULL;
```

Both probes read the key state from PostgreSQL on every request. Revocation takes effect on the first request after commit.

## Run with Docker Compose

Run `make up` to build gapi and start it with a dedicated PostgreSQL 18 database. On first setup the database container generates a password, waits for the API migrations and issues a `compose-readiness` key scoped to `metrics:read`. The shared credentials volume holds the key at `/run/gapi/probe-key`, readable by the non-root API process. Docker uses it for its readiness check. For a standalone container, mount an issued key at that path.

Once startup finishes, `docker compose ps` shows readiness. Set `PORT` in your shell or `.env` to change the host port. PostgreSQL is accessible inside the Compose network.

Run `make down` to remove the containers and network. The database and credentials persist for the next `make up`. Revoking the Compose key makes Docker report the API as unhealthy until an operator installs a newly issued key in the mounted file.

Run `sh tests/compose.sh` to check readiness and data persistence in a disposable Compose project.

## Build and check

`make` builds `bin/gapi`. `make test` runs the unit tests. With `govulncheck` on PATH, `make check` also runs the race detector, vet and the vulnerability scan. `make clean` removes the binary.

Run the integration tests against a disposable database.

```sh
GAPI_TEST_DATABASE_URL=postgresql://localhost/gapi_test make integration
```
