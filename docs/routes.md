# HTTP routes

## Authentication

Request a verification email with `POST /v1/auth/register` using an API key with `auth:register`. The recipient opens `GET /v1/auth/verify` using the emailed token alone. Exchange the callback token with `POST /v1/auth/exchange` using an API key with `auth:verify`. Read the signed-in user with `GET /v1/auth/me` using `auth:verify` and the session credential in `Authorization: Bearer <session-token>`. End the current session with `POST /v1/auth/logout`, its bearer token and an application key granted `auth:register`. Supply the application key in a single `X-API-Key` header. [Schemas, redirect approvals and errors](registration.md)

## Health and readiness

| Probe            | Authorized response                 |
| ---------------- | ----------------------------------- |
| `GET /v1/health` | 200 · `{"data":{"status":"ok"}}`    |
| `GET /v1/ready`  | 200 · `{"data":{"status":"ready"}}` |

Health confirms that gapi can authenticate the request and respond. Readiness also pings PostgreSQL. Key verification and the readiness ping each have a two-second deadline.

Send exactly one `X-API-Key` header with a key granted `metrics:read`. Both probes check the key against PostgreSQL on each read, so the first request after a committed revocation returns 401. For issuance and revocation, see [API keys](api-keys.md).

With an issued key in the shell variable `GAPI_KEY`, check readiness on the default local port.

```sh
printf 'X-API-Key: %s\n' "$GAPI_KEY" | curl -i -H @- http://127.0.0.1:8080/v1/ready
```

Use `HEAD` on either path to run the same checks and receive the status and headers with an empty response body. Use the exact lowercase paths shown above. Omit trailing slashes, query parameters and request bodies, including chunked bodies. Probe JSON responses carry `Content-Type: application/json` and `Cache-Control: no-store`.

## Errors

For probes, use the HTTP status and `error.code` to identify the failure. For example, a revoked key on a GET request returns HTTP 401 with this body.

```json
{
  "error": { "code": "unauthorized", "message": "A valid API key is required." }
}
```

| HTTP | Error code            | When it occurs                                                                                            |
| ---- | --------------------- | --------------------------------------------------------------------------------------------------------- |
| 400  | `invalid_request`     | The probe received a query string or body. GET and HEAD check the key before validating the request.      |
| 400  | `invalid_preflight`   | A browser preflight omitted its origin or requested method, or repeated the requested method.             |
| 401  | `unauthorized`        | The key header is missing, empty or repeated, or the key is unknown or revoked.                           |
| 403  | `insufficient_scope`  | The active key lacks `metrics:read`.                                                                      |
| 403  | `origin_denied`       | The request supplied a disallowed origin or multiple origins.                                             |
| 403  | `preflight_denied`    | The browser requested a disallowed method or header.                                                      |
| 404  | `not_found`           | The requested path is unknown.                                                                            |
| 405  | `method_not_allowed`  | A recognized HTTP method such as POST was used on a probe. The `Allow` header lists `GET, HEAD, OPTIONS`. |
| 503  | `service_unavailable` | gapi could not verify the key against PostgreSQL. Either probe can return this error.                     |
| 503  | `not_ready`           | Key verification succeeded, but the readiness ping failed.                                                |

Unrecognized HTTP methods return 501 before routing.

## Browser access

The probes accept origins on HTTPS subdomains of `did.cat` on port 443, such as `https://app.did.cat`. The apex origin `https://did.cat` is outside that policy. Clients such as curl may omit `Origin`.

Browsers can send an unauthenticated `OPTIONS` preflight to either probe. Supply the origin, one requested method (`GET` or `HEAD`), and any requested header names (`Content-Type` or `X-API-Key`). A successful preflight returns 204 and echoes the allowed origin. The subsequent read still requires the key. Plain `OPTIONS` also returns 204 with `Allow: GET, HEAD, OPTIONS`.

```sh
curl -i -X OPTIONS http://127.0.0.1:8080/v1/ready \
  -H 'Origin: https://app.did.cat' \
  -H 'Access-Control-Request-Method: GET' \
  -H 'Access-Control-Request-Headers: X-API-Key'
```
