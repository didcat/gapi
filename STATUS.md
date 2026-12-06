# Passwordless registration and sign-in

Implemented and awaiting human acceptance. Earlier work passed human validation.

The public registration route sends a localized verification link for both new and returning users. The first successful verification creates the user. Each verification atomically opens a session, consumes the link and redirects to its stored, revalidated callback. The receiving app exchanges a one-time token for the verified user and an expiring session credential. All three credentials are stored as hashes.

The PostgreSQL callback allowlist starts empty. Approve the receiving application's HTTPS callback on did.cat or a literal subdomain. The [registration guide](docs/registration.md) documents setup, expiry, browser behavior, rate limits and the complete HTTP contract.

The API entry point mounts one file per routing module in `internal/api/router`. The auth module owns registration, verification and exchange routes. The probe module owns health and readiness. Verification emails use the path declared by the auth module.

## Auth API key scopes

The registry migration and its PostgreSQL 18 tests are complete. Existing keys retain their original grants. Next, enforce `auth:register` on registration and `auth:verify` on exchange. The emailed GET uses only its verification token. Verify the HTTP flow, then document the client contract and run the final Go and database gates.

## Validation

- `make check` passed unit tests, race tests, vet and govulncheck. The scanner found zero reachable vulnerabilities and eleven advisories in required modules.
- `make integration` and the full race-enabled integration suite passed on disposable PostgreSQL 18. Tests exercised failure and retry, rollback, allowlist revocation, concurrent redemption, expiry and a complete HTTP exchange with a captured email.
- The disposable Compose build, readiness, outage, restart and revocation checks passed. Documentation links and anchors resolve.

## Human acceptance

Send a live Resend email to a controlled inbox with click tracking disabled on the sending domain. Verify the direct API link and exchange it at an approved callback. A mail scanner that follows GET links can redeem them. Rate limits apply per peer IP and process, so clients behind a reverse proxy share its quota.

After acceptance, continue with the next assigned feature.
