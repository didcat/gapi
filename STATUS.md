# Scoped API keys

Implemented and awaiting human validation. GET and HEAD on both probes require `X-API-Key` with `metrics:read` before probe validation. Both probes verify each presented key against the PostgreSQL primary. Missing, invalid and revoked keys return 401, insufficient scope returns 403, and a verification outage returns 503. Browser preflights remain available. The route module is `internal/api/router/probes.go`.

Numbered SQL migrations run under a transaction and a shared startup lock before gapi listens. Migrations define scopes in `api_scopes`, and foreign keys enforce grants. `metrics:read` is the initial entry. Keys may have zero grants. SQL issuance uses the original 57 cat names and a random 32-byte suffix. Operators revoke by fingerprint. Compose provisions one dedicated readiness key on first setup. See `README.md` for the operator commands.

## Verification

- `make check` passed unit tests, race tests, vet and govulncheck. The scan reported zero reachable vulnerabilities and eleven module-level advisories.
- `make integration` passed on disposable PostgreSQL 18. It covered concurrent startup, migration rollback and retry, preservation of existing grants, rejection of undefined scopes, issuance with a newly registered scope and immediate HTTP revocation.
- `sh tests/compose.sh` passed first setup, readiness, a database outage and restart with a revoked key.

One integration run hit an intermittent connection reset in `TestRouteErrors`. The complete rerun passed. The same reset reproduced five times in 60 runs on the original revision. It affects a client still uploading a chunked probe body when the server closes the rejected request.

The previous Compose, local environment and Fiber work passed human validation. The scoped-key change is ready for operator acceptance. After acceptance, continue with the next assigned feature.
