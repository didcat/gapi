# Scoped API keys

Docker Compose, local environment settings and the Fiber migration passed human validation.

Protect GET and HEAD on both probes with a live PostgreSQL check for `metrics:read`. Use `X-API-Key` before probe validation, allow browser preflights, and return 401 for missing, invalid or revoked keys, 403 for insufficient scope and 503 if verification fails. Operators manage keys with SQL. Compose provisions its own key once.

## Implementation and commit plan

1. Move route registration into `internal/api/router` and keep the probe module together.
2. Apply embedded forward-only SQL migrations transactionally before listening. Serialize concurrent launches and create the key table.
3. Issue `did:<cat-name>:<purpose>:<unique-id>` keys in SQL using the original cat list and a 32-byte base64url suffix from pgcrypto. Add PostgreSQL scope verification and the HTTP guard.
4. Provision a persistent Compose key and use it for Docker readiness.
5. Wire the guard into both probes, update callers and test revocation across requests.

Verify each slice with its focused tests. Finish with `make check`, tagged integration tests against disposable PostgreSQL and the Compose smoke test.

Only the probe routes and handlers belong in `internal/api/router`. API assembly, middleware, responses and HTTP contract tests live outside it.

Both probe routes now enforce the scope. `make check`, `make integration` on disposable PostgreSQL 18 and `sh tests/compose.sh` passed. These covered concurrent migrations, rollback and retry, immediate revocation, a database outage and restart with a revoked Compose key. The scan found zero reachable vulnerabilities and eleven module-level advisories. All 57 cat names match the original list.

Next, introduce a registry of defined scopes, seed `metrics:read`, and accept keys with zero grants. Verify that unknown scopes are rejected and additional defined scopes work without issuer changes, then repeat the final gate.
