# Profile editing

Active. Implement multipart `PATCH /v1/auth/me` for username, display name, bio and an uploaded picture. Require `auth:register` and the current bearer. Omission preserves values, empty optional fields clear them, and the response returns the updated user. Store validated images in the configured S3-compatible bucket and persist a stable public URL.

1. Done. Signed uploads, public readback and deletion passed against a disposable S3-compatible bucket. The client is wired into gapi.
2. Done. Managed keys and authenticated partial updates passed PostgreSQL race tests for concurrent changes, rollback, expiry and uncertain commits.
3. The nullable display-name migration preserves every existing value. New users start with NULL. GET, PATCH and exchange return the current username for NULL. Scoped integration tests cover clearing and subsequent renaming.
4. Done. Authenticated multipart updates and their HTTP errors pass end-to-end tests. A disposable S3-compatible bucket confirmed public readback and deletion. Finish the client and operator handoff.

# Passwordless registration and sign-in

Implemented and awaiting human acceptance. Earlier work passed human validation.

The registration route requires an application key with `auth:register` and sends a localized verification link for both new and returning users. The first successful verification creates the user. Each verification atomically opens a session, consumes the link and redirects to its stored, revalidated callback. The receiving backend exchanges a one-time token using a key with `auth:verify` to obtain the verified user and an expiring session credential. All three credentials are stored as hashes.

The PostgreSQL callback allowlist starts empty. Approve the receiving application's HTTPS callback on did.cat or a literal subdomain. The [registration guide](docs/registration.md) documents setup, expiry, browser behavior, rate limits and the complete HTTP contract.

The API entry point mounts one file per routing module in `internal/api/router`. The auth module owns registration, verification, exchange, current-user and logout routes. The probe module owns health and readiness. Verification emails use the path declared by the auth module.

The emailed GET uses the verification token alone. OPTIONS preflights are key-free. Operators issue application keys with the needed scopes. [API key guide](docs/api-keys.md)

## Current user

Implemented and awaiting human acceptance. `GET /v1/auth/me` requires `auth:verify` and an active session bearer. Both it and session exchange return the verified user’s ID, email, username, display name, bio, verification time and optional picture URL. [Endpoint contract](docs/registration.md#read-the-current-user)

First verification generates a case-insensitively unique username from the email locale’s adjective, a cat name and six random alphanumeric characters. Display name starts as the username and bio starts empty. Existing users and older pending links use English for the initial assignment. Later sign-ins preserve the profile. The startup migration holds table locks during the existing-user backfill. [Profile defaults and limits](docs/registration.md#profile-defaults)

## Logout

Implemented and awaiting human acceptance. `POST /v1/auth/logout` requires `auth:register` and the current bearer token. A successful request atomically deletes the active session and returns 204. [Logout contract](docs/registration.md#log-out)

## Validation

- `make check` passed unit tests, race tests, vet and govulncheck. The scanner found zero reachable vulnerabilities and eleven advisories in required modules.
- `make integration` and the full race-enabled integration suite passed on disposable PostgreSQL 18. Tests exercised failure and retry, rollback, allowlist revocation, concurrent redemption, expiry and a complete HTTP exchange with a captured email. SQL-issued keys covered independent grants, missing and revoked keys, and successful exchange after a denied attempt.
- Current-user tests passed for separate users, repeated lookups, invalid and expired sessions, API key scope and per-route browser preflight. The HTTP test uses the session obtained from exchange.
- Profile tests passed for case-insensitive uniqueness, localized names, Unicode length limits, collision retries and concurrent account creation. Exchange and current-user reads preserved customized profiles across sign-ins in different locales.
- The profile picture migration preserved existing users and permits new users without an image. HTTP tests verified populated URLs on exchange and current-user reads, and omission after clearing the URL.
- Logout tests on PostgreSQL 18 confirmed one successful concurrent revocation, continued access from a second session and rejection of the revoked bearer by both logout and the current-user route.
- The disposable Compose build, readiness, outage, restart and revocation checks passed. Documentation links and anchors resolve.

## Human acceptance

Use an application key with `auth:register` to request a live Resend email for a controlled inbox with click tracking disabled on the sending domain. Verify the direct API link and exchange the callback token using `auth:verify`. Use the returned session with the same API key on `GET /v1/auth/me` and confirm the expected user, localized username, matching initial display name and empty bio. Log out with the `auth:register` key and confirm the same bearer then receives 401 on `/v1/auth/me` with an `auth:verify` key. A mail scanner that follows GET links can redeem them. Rate limits apply per peer IP and process, so clients behind a reverse proxy share its quota.

After acceptance, continue with the next assigned feature.
