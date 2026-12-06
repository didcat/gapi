# Current user

Active. Add `GET /v1/auth/me` to the auth router. Require both an `auth:verify` application key and the bearer session issued by exchange. Return only the current user's ID, email and verification time.

1. Done. The read-only lookup returns the current user of an active session. PostgreSQL tests for identity, expiry and token purposes passed under the race detector.
2. Done. The route, Bearer challenge and scoped preflight pass HTTP tests. An exchanged session returns exactly its user fields under `data` with `Cache-Control: no-store`.
3. Document the endpoint and run the final Go and PostgreSQL checks.

# Passwordless registration and sign-in

Implemented and awaiting human acceptance. Earlier work passed human validation.

The registration route requires an application key with `auth:register` and sends a localized verification link for both new and returning users. The first successful verification creates the user. Each verification atomically opens a session, consumes the link and redirects to its stored, revalidated callback. The receiving backend exchanges a one-time token using a key with `auth:verify` to obtain the verified user and an expiring session credential. All three credentials are stored as hashes.

The PostgreSQL callback allowlist starts empty. Approve the receiving application's HTTPS callback on did.cat or a literal subdomain. The [registration guide](docs/registration.md) documents setup, expiry, browser behavior, rate limits and the complete HTTP contract.

The API entry point mounts one file per routing module in `internal/api/router`. The auth module owns registration, verification and exchange routes. The probe module owns health and readiness. Verification emails use the path declared by the auth module.

The emailed GET uses the verification token alone. OPTIONS preflights are key-free. Operators issue application keys with the needed scopes. [API key guide](docs/api-keys.md)

## Validation

- `make check` passed unit tests, race tests, vet and govulncheck. The scanner found zero reachable vulnerabilities and eleven advisories in required modules.
- `make integration` and the full race-enabled integration suite passed on disposable PostgreSQL 18. Tests exercised failure and retry, rollback, allowlist revocation, concurrent redemption, expiry and a complete HTTP exchange with a captured email. SQL-issued keys covered independent grants, missing and revoked keys, and successful exchange after a denied attempt.
- The disposable Compose build, readiness, outage, restart and revocation checks passed. Documentation links and anchors resolve.

## Human acceptance

Use an application key with `auth:register` to request a live Resend email for a controlled inbox with click tracking disabled on the sending domain. Verify the direct API link and exchange the callback token using `auth:verify`. A mail scanner that follows GET links can redeem them. Rate limits apply per peer IP and process, so clients behind a reverse proxy share its quota.

After acceptance, continue with the next assigned feature.
