# User profiles

Active. Usernames must be unique without regard to case and contain 3–32 ASCII letters or digits. Display names require 1–64 characters and bios allow 0–500. New profiles use the verified email request's locale for the adjective, a cat name and a random six-character alphanumeric suffix. Display name starts as the username and bio as an empty string.

1. Done. PostgreSQL 18 migration tests passed for existing accounts and pending links, generated defaults, case-insensitive collisions and Unicode length boundaries.
2. Done. Verification uses the persisted email locale to create a profile and reuses an existing account by email. Forced username collisions and simultaneous links for one account passed five race-enabled PostgreSQL runs.
3. Return the profile on session exchange and current-user reads, document the contract, and run the Go and PostgreSQL gates.

# Passwordless registration and sign-in

Implemented and awaiting human acceptance. Earlier work passed human validation.

The registration route requires an application key with `auth:register` and sends a localized verification link for both new and returning users. The first successful verification creates the user. Each verification atomically opens a session, consumes the link and redirects to its stored, revalidated callback. The receiving backend exchanges a one-time token using a key with `auth:verify` to obtain the verified user and an expiring session credential. All three credentials are stored as hashes.

The PostgreSQL callback allowlist starts empty. Approve the receiving application's HTTPS callback on did.cat or a literal subdomain. The [registration guide](docs/registration.md) documents setup, expiry, browser behavior, rate limits and the complete HTTP contract.

The API entry point mounts one file per routing module in `internal/api/router`. The auth module owns registration, verification, exchange, current-user and logout routes. The probe module owns health and readiness. Verification emails use the path declared by the auth module.

The emailed GET uses the verification token alone. OPTIONS preflights are key-free. Operators issue application keys with the needed scopes. [API key guide](docs/api-keys.md)

## Current user

Implemented and awaiting human acceptance. `GET /v1/auth/me` requires an `auth:verify` API key and an active session in `Authorization: Bearer <session-token>`. It returns the session owner's current ID, email and verification time under `data` with caching disabled. Both this endpoint and session exchange include `profile_picture_url` on the user when the nullable image URL is set. [Endpoint contract](docs/registration.md#read-the-current-user)

## Logout

Implemented and awaiting human acceptance. `POST /v1/auth/logout` requires `auth:register` and the current bearer token. A successful request atomically deletes the active session and returns 204. [Logout contract](docs/registration.md#log-out)

## Validation

- `make check` passed unit tests, race tests, vet and govulncheck. The scanner found zero reachable vulnerabilities and eleven advisories in required modules.
- `make integration` and the full race-enabled integration suite passed on disposable PostgreSQL 18. Tests exercised failure and retry, rollback, allowlist revocation, concurrent redemption, expiry and a complete HTTP exchange with a captured email. SQL-issued keys covered independent grants, missing and revoked keys, and successful exchange after a denied attempt.
- Current-user tests passed for separate users, repeated lookups, invalid and expired sessions, API key scope and per-route browser preflight. The HTTP test uses the session obtained from exchange.
- The profile picture migration preserved existing users and permits new users without an image. HTTP tests verified populated URLs on exchange and current-user reads, and omission after clearing the URL.
- Logout tests on PostgreSQL 18 confirmed one successful concurrent revocation, continued access from a second session and rejection of the revoked bearer by both logout and the current-user route.
- The disposable Compose build, readiness, outage, restart and revocation checks passed. Documentation links and anchors resolve.

## Human acceptance

Use an application key with `auth:register` to request a live Resend email for a controlled inbox with click tracking disabled on the sending domain. Verify the direct API link and exchange the callback token using `auth:verify`. Use the returned session with the same API key on `GET /v1/auth/me` and confirm the expected user. Log out with the `auth:register` key and confirm the same bearer then receives 401 on `/v1/auth/me` with an `auth:verify` key. A mail scanner that follows GET links can redeem them. Rate limits apply per peer IP and process, so clients behind a reverse proxy share its quota.

After acceptance, continue with the next assigned feature.
