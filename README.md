# gapi

gapi is the shared HTTP API for didcat applications. It requires Go 1.25 or newer and PostgreSQL.

## Run

On a fresh checkout, copy `.env.example` to `.env`, set the database URLs, and run `make run`. Put `PORT` and `DATABASE_URL` in the production section and `GAPI_TEST_DATABASE_URL` in the testing section for `make integration`. Single-quote PostgreSQL URLs. Exported environment variables take precedence, so you can also supply the URL directly.

```sh
DATABASE_URL=postgresql://localhost/gapi make run
```

`DATABASE_URL` is required and accepts pgx pool settings such as `pool_max_conns`. `PORT` defaults to 8080. Before listening, gapi connects to PostgreSQL and applies pending SQL files from `internal/postgres/migrations` in filename order. The binary embeds these files. Concurrent launches share a migration lock, and PostgreSQL commits the changes and their `schema_migrations` entries together. Add the next numbered file for each schema change. SIGINT and SIGTERM allow active HTTP requests ten seconds to finish.

| Probe | Success | Database unavailable |
| --- | --- | --- |
| `GET /v1/health` | 200 · `{"data":{"status":"ok"}}` | 200 |
| `GET /v1/ready` | 200 · `{"data":{"status":"ready"}}` | 503 · `{"error":{"code":"not_ready","message":"Service is unavailable."}}` |

Both probes support HEAD and accept empty requests without query parameters. Browser access is limited to HTTPS subdomains of `did.cat` on port 443. Probe preflights permit GET and HEAD with the Content-Type and X-API-Key headers.

## API keys

Point `DATABASE_URL` at the writable PostgreSQL primary. The startup migrations enable `pgcrypto`. To issue a key, run the following SQL and save the returned `api_key` in a secret store. Keep its `fingerprint` for revocation.

```sql
SELECT * FROM issue_api_key('testing', ARRAY['metrics:read']);
```

Keys have the form `did:<cat-name>:<purpose>:<unique-id>`. PostgreSQL picks a cat at random and generates a 32-byte base64url suffix. The purpose normalizes to lowercase and accepts up to 32 letters, digits or hyphens, starting with a letter. The database stores the SHA-256 digest of the full key, its scopes and its revocation time.

To revoke a key in psql, use its fingerprint.

```sql
\prompt 'Key fingerprint: ' fingerprint
UPDATE api_keys SET revoked_at = now()
WHERE key_hash = decode(:'fingerprint', 'hex') AND revoked_at IS NULL;
```

## Run with Docker Compose

Run `make up` to build gapi and start it with a dedicated PostgreSQL 18 database. On first setup the database container generates a password, waits for the API migrations and issues a `compose-readiness` key scoped to `metrics:read`. The shared credentials volume holds the key at `/run/gapi/probe-key`, readable by the non-root API process. Docker uses it for its readiness check. For a standalone container, mount an issued key at that path.

Once startup finishes, `docker compose ps` shows readiness. Set `PORT` in your shell or `.env` to change the host port. PostgreSQL is accessible inside the Compose network.

Run `make down` to remove the containers and network. The database and password volumes persist for the next `make up`.

Run `sh tests/compose.sh` to check readiness and data persistence in a disposable Compose project.

## Build and check

`make` builds `bin/gapi`. `make test` runs the unit tests. With `govulncheck` on PATH, `make check` also runs the race detector, vet and the vulnerability scan. `make clean` removes the binary.

Run the integration tests against a disposable database.

```sh
GAPI_TEST_DATABASE_URL=postgresql://localhost/gapi_test make integration
```
