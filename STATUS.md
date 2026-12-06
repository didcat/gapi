# Private bucket picture delivery

Active. Return a stable public gapi link for each current managed picture when no public CDN base is configured. GET and HEAD on that link must verify the stored user/key association and redirect to a fresh, five-minute, method-specific signed S3 URL. Existing uploads must work on the next profile read.

1. Done. Storage signatures and PostgreSQL association checks passed. Exchange, profile reads and updates carry the managed key internally, including for uploads created before this change.
2. Done. The public picture module issues no-store redirects after checking the current object. Wire tests passed for older uploads, GET/HEAD signatures, replacement, removal, explicit CDNs and external URLs. Enable private delivery as the default and finalize the guide.
3. Update the storage guide and verify the full Go and database gates.

# Passwordless registration and sign-in

Implemented and awaiting human acceptance. Earlier work passed human validation.

The registration route requires an application key with `auth:register` and sends a localized verification link for both new and returning users. The first successful verification creates the user. Each verification atomically opens a session, consumes the link and redirects to its stored, revalidated callback. The receiving backend exchanges a one-time token using a key with `auth:verify` to obtain the verified user and an expiring session credential. All three credentials are stored as hashes.

The PostgreSQL callback allowlist starts empty. Approve the receiving application's HTTPS callback on did.cat or a literal subdomain. The [registration guide](docs/registration.md) documents setup, expiry, browser behavior, rate limits and the complete HTTP contract.

The API entry point mounts one file per routing module in `internal/api/router`. The auth module owns registration, verification, exchange, profile reads and edits, and logout. The probe module owns health and readiness. Verification emails use the path declared by the auth module.

The emailed GET uses the verification token alone. OPTIONS preflights are key-free. Operators issue application keys with the needed scopes. [API key guide](docs/api-keys.md)

## Current user

Implemented and awaiting human acceptance. `GET /v1/auth/me` requires `auth:verify` and an active session bearer. Both it and session exchange return the verified user’s ID, email, username, display name, bio, verification time and optional picture URL. [Endpoint contract](docs/registration.md#read-the-current-user)

First verification generates a case-insensitively unique username from the email locale’s adjective, a cat name and six random alphanumeric characters. New users have a NULL display name and an empty bio. User responses show the current username whenever the stored display name is NULL. Existing users and older pending links use English for the initial assignment. Later sign-ins preserve the profile. The startup migration holds table locks during the existing-user backfill. [Profile defaults and limits](docs/registration.md#profile-defaults)

## Profile editing

Implemented and awaiting human acceptance. `PATCH /v1/auth/me` takes FormData, an `auth:register` application key and the session bearer. Omitted fields are preserved. Empty display name, bio and picture fields clear their stored values. A cleared display name follows subsequent username changes. Migration 0009 preserves every previously stored display name, including exact username matches. [Profile editing contract](docs/registration.md#edit-the-current-user)

JPEG/PNG uploads use the configured S3-compatible bucket. A distinct managed key is saved with each public URL. Removal or replacement attempts deletion after the database commits. Cleanup failures can leave an unreferenced object. [Storage settings and reconciliation](docs/registration.md#picture-storage)

## Logout

Implemented and awaiting human acceptance. `POST /v1/auth/logout` requires `auth:register` and the current bearer token. A successful request atomically deletes the active session and returns 204. [Logout contract](docs/registration.md#log-out)

## Validation

- `make check` passed unit tests, race tests, vet and govulncheck. The scanner found zero reachable vulnerabilities and eleven advisories in required modules.
- `make integration` and the full race-enabled integration suite passed on disposable PostgreSQL 18. Tests exercised failure and retry, rollback, allowlist revocation, concurrent redemption, expiry and a complete HTTP exchange with a captured email. SQL-issued keys covered independent grants, missing and revoked keys, and successful exchange after a denied attempt.
- Current-user tests passed for separate users, repeated lookups, invalid and expired sessions, API key scope and per-route browser preflight. The HTTP test uses the session obtained from exchange.
- Profile tests passed for case-insensitive uniqueness, localized names, Unicode length limits, collision retries and concurrent account creation. Exchange and current-user reads preserved customized profiles across sign-ins in different locales.
- The profile picture migration preserved existing users and permits new users without an image. HTTP tests verified populated URLs on exchange and current-user reads, and omission after clearing the URL.
- Profile editing passed multipart size and image validation, access control, concurrent updates, rollback, session expiry and uncertain commit checks. Migration tests confirmed stored names survive upgrades. HTTP tests cleared a custom display name, renamed the user and verified the fallback on GET and PATCH.
- The supplied S3 configuration passed local validation. A built gapi executable, PostgreSQL 18 and a disposable Moto bucket verified upload, anonymous picture readback, clearing and object deletion. Hosted bucket permissions and CDN delivery await human validation.
- Logout tests on PostgreSQL 18 confirmed one successful concurrent revocation, continued access from a second session and rejection of the revoked bearer by both logout and the current-user route.
- The disposable Compose build, readiness, outage, restart and revocation checks passed. Documentation links and anchors resolve.

## Human acceptance

Use an application key with `auth:register` to request a live Resend email for a controlled inbox with click tracking disabled on the sending domain. Verify the direct API link and exchange the callback token using `auth:verify`. Use the returned session with the same API key on `GET /v1/auth/me` and confirm the expected user, localized username, matching initial display name and empty bio. Log out with the `auth:register` key and confirm the same bearer then receives 401 on `/v1/auth/me` with an `auth:verify` key. A mail scanner that follows GET links can redeem them. Rate limits apply per peer IP and process, so clients behind a reverse proxy share its quota.

For profile editing, upload and clear a picture through the configured public bucket or CDN and verify the public URL. After acceptance, continue with the next assigned feature.
