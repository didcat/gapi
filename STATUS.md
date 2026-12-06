# Public documentation

The public README introduces gapi and includes a two-command Compose quickstart. The [full guide](docs/README.md) covers setup, routes, SQL key management and testing. Documentation links resolve, and both routes and all ten JSON error codes match the implementation. The quickstart, probe calls, key issuance and revocation passed in a disposable Compose project. `make check` passed.

# Scoped API keys

Implemented and awaiting human validation. GET and HEAD on both probes require `X-API-Key` with `metrics:read` before probe validation. Both probes verify each presented key against the PostgreSQL primary. Missing, invalid and revoked keys return 401, insufficient scope returns 403, and a verification outage returns 503. Browser preflights remain available. The route module is `internal/api/router/probes.go`.

Numbered SQL migrations run under a transaction and a shared startup lock before gapi listens. Migrations define scopes in `api_scopes`, and foreign keys enforce grants. `metrics:read` is the initial entry. Keys may have zero grants. SQL issuance uses the original 57 cat names and a random 32-byte suffix. Operators revoke by fingerprint. Compose provisions one dedicated readiness key on first setup. See [API keys](docs/api-keys.md) for the operator commands.

## Verification

- `make check` passed unit tests, race tests, vet and govulncheck. The scan reported zero reachable vulnerabilities and eleven module-level advisories.
- `make integration` passed on disposable PostgreSQL 18. It covered concurrent startup, migration rollback and retry, preservation of existing grants, rejection of undefined scopes, issuance with a newly registered scope and immediate HTTP revocation.
- `sh tests/compose.sh` passed first setup, readiness, a database outage and restart with a revoked key.
- The previously intermittent `TestRouteErrors` passed 250 consecutive runs. Rejected TCP uploads receive the response before a drain bounded to 500 ms or 256 KiB. The transport tests cover completed and stalled uploads. Forced shutdown closes the socket directly.

The previous Compose, local environment and Fiber work passed human validation. Scoped keys and the transport fix are ready for operator acceptance. After acceptance, continue with the next assigned feature.
