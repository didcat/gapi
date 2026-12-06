# Passwordless registration and sign-in

New and returning users follow the same email flow. A successful registration request sends an email. The first successful visit to its verification link creates the verified user. Subsequent visits using fresh links create sessions for the same user.

## Request a link

From the application backend, send `POST /v1/auth/register` with `Content-Type: application/json` and one `X-API-Key` header carrying an `auth:register` key. Keep application keys in the backend secret store. [Issue a scoped key](api-keys.md#issue-a-key)

```json
{
  "email": "reader@example.org",
  "redirect_url": "https://did.cat/registration/news/accept?lang=ca",
  "locale": "ca"
}
```

Supply a single plain ASCII email address and an approved absolute callback URL. gapi lowercases the email. Optional `locale` selects English (`en`), Portuguese (`pt`) or Catalan (`ca`). Omit it to use the configured default. Registration and exchange each accept one uncompressed JSON object of at most 8 KiB. Omit query parameters and unknown fields.

The response is `202 {"data":{"status":"accepted"}}` for both new and existing addresses when Resend accepts the email. Each request stores its own verification hash, expiration and validated callback. A delivery failure returns 503. gapi attempts to discard that request, and the user can request another link immediately within the rate limit.

## Verify and exchange

1. The recipient opens `GET /v1/auth/verify?token=<verification-token>` on the configured gapi origin. The email token is the only credential on this GET. The link accepts exactly one token and no body. The caller cannot supply another callback.
2. gapi locks the request, checks expiry and revalidates its stored callback against current approval rules. In one transaction it creates or reuses the verified user, creates a session and consumes the request. Only one concurrent redemption succeeds.
3. gapi returns an empty `303 See Other` with the approved URL in `Location`, retaining existing query parameters and adding `token=<exchange-token>`. The response sets `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.
4. The receiving app passes that query parameter to its backend, which sends `POST /v1/auth/exchange` with an `X-API-Key` carrying `auth:verify`, `Content-Type: application/json` and body `{"token":"<exchange-token>"}`. One exchange can succeed before both the exchange and session expire. The response is HTTP 200.

```json
{
  "data": {
    "user": {
      "id": 42,
      "email": "reader@example.org",
      "username": "eixeritfelixb7k2m9",
      "display_name": "eixeritfelixb7k2m9",
      "bio": "",
      "verified_at": "2026-12-05T15:00:00Z"
    },
    "token": "<session-token>",
    "expires_at": "2026-12-06T15:00:00Z"
  }
}
```

`data.token` is the session credential for the returned user. Keep it private. The API generates each credential from 32 cryptographically random bytes and stores SHA-256 hashes. The session lifetime starts at verification. If an exchange token expires, has been used or its successful response is lost, request a fresh email link.

On the callback, exchange promptly and remove the token from the address bar before loading other resources. Return `Referrer-Policy: no-referrer` and `Cache-Control: no-store` on the callback page. Exclude query strings, redirect locations and credential-bearing bodies from access logs, tracing and analytics on both applications and their proxies. A mail scanner that follows GET links can consume a verification link before the recipient opens it.

## Profile defaults

First verification generates a username from an adjective in the email's language (`en`, `pt` or `ca`), a cat name and six random letters or digits, joined without separators. For example, a Catalan email can produce `eixeritfelixb7k2m9`. Accounts and pending links created before gapi recorded the request locale use English for this initial assignment. Later sign-ins preserve the existing profile.

| Field          | Rule                                                              | Initial value                      |
| -------------- | ----------------------------------------------------------------- | ---------------------------------- |
| `username`     | Required, 3–32 ASCII letters or digits, unique regardless of case | Generated username                 |
| `display_name` | Optional, 1–64 characters when set                                | Username fallback (stored as NULL) |
| `bio`          | 0–500 characters                                                  | Empty string                       |

## Read the current user

Send `GET /v1/auth/me` from the application backend with both headers below. Use the session credential returned in `data.token` by the exchange. Omit the query string and body.

```http
GET /v1/auth/me HTTP/1.1
X-API-Key: <application-key-with-auth:verify>
Authorization: Bearer <session-token>
```

An active session returns HTTP 200 with `Cache-Control: no-store` and the user's current data. When the stored display name is NULL, GET, PATCH and session exchange return the current username in `display_name`. Existing stored names, including names identical to an earlier username, are preserved until explicitly changed or cleared. Both exchange and the current-user endpoint include `profile_picture_url` in the user object when an image URL is set. They omit the field when the user has no picture.

```json
{
  "data": {
    "id": 42,
    "email": "reader@example.org",
    "username": "eixeritfelixb7k2m9",
    "display_name": "eixeritfelixb7k2m9",
    "bio": "",
    "verified_at": "2026-12-05T15:00:00Z",
    "profile_picture_url": "https://gapi.did.cat/v1/profile-pictures/42/0123456789abcdef0123456789abcdef.jpg"
  }
}
```

The session can be used again until logout or expiry. A missing, invalid or expired session returns 401 `unauthorized` with a Bearer challenge.

## Edit the current user

Send `PATCH /v1/auth/me` with `multipart/form-data`, an application key granted `auth:register` and the user's active session bearer. Each field is optional and may appear once. Omitted fields retain their stored values. A valid empty form returns the current profile.

| Form field        | Present with a value                                    | Present but empty                          |
| ----------------- | ------------------------------------------------------- | ------------------------------------------ |
| `username`        | Set a unique 3–32 character ASCII alphanumeric username | 400                                        |
| `display_name`    | Set a 1–64 character display name                       | Clear to NULL and use the current username |
| `bio`             | Set a bio of up to 500 characters                       | Clear to `""`                              |
| `profile_picture` | Upload a PNG or JPEG file                               | Remove the picture                         |

Email, picture URLs, duplicate fields and unknown fields are rejected. Username conflicts are case-insensitive and return 409. An invalid field or rejected upload leaves the stored profile intact. Success returns HTTP 200 with the same `data` object as the current-user GET. Removing the picture omits `profile_picture_url` from that object.

For example, from the application backend, this request updates a display name, clears a bio and replaces the picture. Let `fetch` set the multipart boundary.

```js
const form = new FormData();
form.set("display_name", "Mia");
form.set("bio", "");
form.set("profile_picture", imageFile);

const response = await fetch(new URL("/v1/auth/me", apiOrigin), {
  method: "PATCH",
  headers: {
    "X-API-Key": applicationKey,
    Authorization: `Bearer ${sessionToken}`,
  },
  body: form,
});
```

Use `form.set("profile_picture", "")` to remove the picture. When building `new FormData(htmlForm)`, an unselected file input can produce a zero-byte file. Use `form.delete("profile_picture")` to preserve the current image in that case. Images are decoded and re-encoded before upload. The file and its encoded output are each limited to 2 MiB, 4096 pixels per side and 4,194,304 total pixels. The full multipart body has a 2 MiB + 64 KiB limit.

### Picture storage

Configure the five S3 settings together. Text updates work with storage disabled.

| Variable                                      | Value                                                                                                                                                                 |
| --------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `S3_ENDPOINT`                                 | S3 API origin for path-style requests, such as `https://objects.example.org`. HTTP loopback is supported for development.                                             |
| `S3_REGION`                                   | Provider's signing region.                                                                                                                                            |
| `S3_BUCKET`                                   | Bucket name.                                                                                                                                                          |
| `S3_ACCESS_KEY_ID` and `S3_SECRET_ACCESS_KEY` | Credentials with `s3:GetObject`, `s3:PutObject` and `s3:DeleteObject` permissions under `avatars/`.                                                                   |
| `S3_PUBLIC_BASE_URL`                          | Optional direct public bucket or CDN base. Leave unset to serve private objects through stable gapi links.                                                            |

With `S3_PUBLIC_BASE_URL` unset, gapi builds `profile_picture_url` from its configured `ORIGIN`. Use that URL directly in an image's `src`. It is public to anyone who has the link and stays stable for the lifetime of that upload. A fresh profile read also returns a working gapi link for an existing managed upload. URLs stored for externally hosted pictures retain their original value.

`GET` or `HEAD /v1/profile-pictures/{user_id}/{filename}` checks that the picture still belongs to the user's current profile. It returns an uncached `302 Found` to a method-specific S3 URL valid for five minutes. The browser reads the image from the bucket. Cleared and replaced picture links return 404 on gapi. Previously issued S3 links can work until expiry if the old object still exists. Treat signed URLs as temporary bearer credentials and exclude their query strings and redirect locations from logs.

For Railway Buckets, keep `S3_PUBLIC_BASE_URL` unset and give the service read access to its objects. Railway supports this presigned-read pattern for private buckets. [Railway file-serving guide](https://docs.railway.com/storage-buckets/uploading-serving)

Set `S3_PUBLIC_BASE_URL` only when a public bucket or CDN already serves the object keys directly. After PostgreSQL commits a replacement or removal, gapi attempts to delete the previous managed object. Existing external picture URLs are never sent to storage for deletion. A storage outage during cleanup, an interrupted upload, or an unacknowledged database commit can leave an unreferenced object. For reconciliation, compare aged objects under `avatars/` to `users.profile_picture_key` after outstanding updates finish.

## Log out

Send `POST /v1/auth/logout` with the current session bearer and an application key granted `auth:register`. Omit the query string and body.

```http
POST /v1/auth/logout HTTP/1.1
X-API-Key: <application-key-with-auth:register>
Authorization: Bearer <session-token>
```

Success returns `204 No Content` with `Cache-Control: no-store`. Discard the session token on the client. Reusing it on logout or the current-user endpoint returns 401. Other sessions for the same user remain active.

## Configure delivery and lifetimes

Set these in the environment or the repository's untracked `.env`. Restart gapi after changes. [Database and startup settings](README.md#run-with-your-own-postgresql-instance)

| Variable              | Value                                                                                                                                   |
| --------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `ORIGIN`              | Public gapi origin for email links and private pictures, e.g. `https://gapi.did.cat`. Use HTTPS or HTTP loopback for local development. |
| `RESEND_KEY`          | Required for sending. A Resend API key authorized to send from the configured domain.                                                   |
| `MAIL_SENDER`         | Required for sending. A single verified-domain mailbox, optionally formatted as `didcat <no-reply@did.cat>`.                            |
| `MAIL_DEFAULT_LOCALE` | `en` (default), `pt` or `ca`.                                                                                                           |
| `VERIFICATION_TTL`    | Email link lifetime. Default `15m`, range `1s` to `24h`.                                                                                |
| `EXCHANGE_TTL`        | Callback token lifetime. Default `1m`, range `1s` to `5m`.                                                                              |
| `SESSION_TTL`         | Session lifetime. Default `24h`, range `1s` to `2160h` (90 days).                                                                       |

Disable click tracking on the Resend sending domain so the delivered link goes directly to gapi. gapi sends both HTML and plain text. Registration has an eight-second deadline for issuance and delivery. Verification, exchange and database-backed browser origin checks each have a two-second deadline. [Resend tracking settings](https://resend.com/blog/open-and-click-tracking)

## Approve callbacks

The allowlist starts empty. On the writable primary, insert a pattern for a callback operated by the receiving app. In Compose, open psql with `docker compose exec db psql -U gapi -d gapi`.

```sql
INSERT INTO registration_redirects (pattern)
VALUES ('https://did.cat/registration/*/accept')
ON CONFLICT DO NOTHING;
```

Patterns require HTTPS and the exact `did.cat` hostname or a named subdomain. Hostnames compare case-insensitively. Match ports exactly, including whether the URL spells out `:443`. Match paths case-sensitively. A single `*` matches zero or more characters within one segment. For example, `https://did.cat/*` matches `/` and `/welcome`. A final `/**` also matches nested paths. Only approve paths that can safely receive a credential and keep it on the intended destination.

Use ASCII letters, digits, `.`, `_`, `~` or `-` within path segments. URLs with userinfo, fragments, encoded paths, backslashes, repeated slashes or dot segments are rejected. Keep patterns free of query parameters. A callback may carry unique query keys using the same unreserved characters. The name `token` is reserved regardless of case.

To revoke this approval, remove its row. Outstanding links still require a matching pattern when opened.

```sql
DELETE FROM registration_redirects
WHERE pattern = 'https://did.cat/registration/*/accept';
```

Expiry is enforced during redemption. Operators can periodically remove expired requests and sessions, including sessions whose exchange window closed before use.

```sql
DELETE FROM registration_requests WHERE expires_at <= now();
DELETE FROM sessions
WHERE expires_at <= now() OR exchange_expires_at <= now();
```

## Browser access and errors

Auth routes accept requests without `Origin`, HTTPS subdomains of `did.cat` on port 443, and browser origins represented by a valid callback pattern. Browser origins use effective ports, so explicit and implicit HTTPS port 443 are equivalent for CORS. A browser preflight uses `OPTIONS` with the route's method. Registration and exchange accept `Content-Type` and `X-API-Key` in preflight. The email link accepts `Content-Type`. The current-user GET and logout accept `Authorization` and `X-API-Key`. The current-user PATCH also accepts `Content-Type`. Preflights require no key and return 204 on success.

Limits are independent per route, TCP peer IP and gapi instance. Each one-minute window allows 10 registration POSTs, 30 verification GETs, 30 exchange POSTs, 30 current-user GETs, 30 profile PATCHes and 30 logout POSTs. A reverse proxy shares its peer-IP quota across the clients it forwards. Forwarded client-IP headers do not affect the limits.

Errors use `{"error":{"code":"…","message":"…"}}`. On a route protected by an API key, a missing, repeated, invalid or revoked API key returns 401 `unauthorized`. A key missing the required scope returns 403 `insufficient_scope`. A denied exchange leaves its token available until expiry.

| HTTP      | Code                                     | Meaning                                                                                                |
| --------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| 400       | `invalid_request`                        | Invalid body, fields, locale, query or email.                                                          |
| 400       | `invalid_redirect`                       | The callback is malformed, unapproved or its approval was removed.                                     |
| 400       | `invalid_token`                          | The verification or exchange token is unknown, expired or spent.                                       |
| 400 / 403 | `invalid_preflight` / `preflight_denied` | The preflight is incomplete or requests a disallowed method or header.                                 |
| 403       | `origin_denied`                          | The origin is malformed, repeated or unapproved.                                                       |
| 405       | `method_not_allowed`                     | Use the method listed for this route. `HEAD` cannot redeem a link.                                     |
| 409       | `username_taken`                         | The requested username is already in use.                                                              |
| 413       | `payload_too_large`                      | The form, uploaded file or re-encoded image exceeds its size limit.                                    |
| 415       | `unsupported_media_type`                 | The profile update requires multipart/form-data.                                                       |
| 429       | `rate_limited`                           | Retry after the number of seconds in the `Retry-After` header.                                         |
| 503       | `service_unavailable`                    | Database, configuration, storage or email delivery failure. Retry registration after service recovers. |
