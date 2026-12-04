# Foundation

The active work covers the eleven current items in TODO section 1. Acceptance requires a runnable Go service that validates its environment, connects to PostgreSQL before listening, serves versioned JSON probes, enforces the didcat browser origin policy and drains active requests on shutdown.

## Implementation and commit plan

1. Initialise the Go module and validate the environment. Test defaults, invalid values and credential-safe errors.
2. Open and verify the PostgreSQL pool. Exercise connection reuse, limits and cancellation against a disposable PostgreSQL instance.
3. Add the versioned probe routes, shared JSON responses and request validation. Test the HTTP contract and database availability transitions.
4. Apply the browser origin and preflight rules to the routes. Test allowed origins and rejection boundaries.
5. Implement bounded HTTP shutdown and test active request draining.
6. Wire the service command and local build, run and verification entry points. Exercise the real process and run the full Go verification gate.

## Decisions

Use `net/http`. Its router supports methods and path patterns, and its request context carries client cancellation to the database. Fiber provides built-in middleware on fasthttp. chi adds route groups and per-route middleware to standard handlers. The two Foundation routes fit the standard library. [Go routing](https://go.dev/blog/routing-enhancements) · [Fiber](https://docs.gofiber.io/) · [chi](https://github.com/go-chi/chi)

## Progress

The module and environment loader are ready for human validation. `DATABASE_URL` is required and accepts pgx pool settings. `PORT` defaults to 8080 when unset. Configuration errors identify the affected setting without exposing its value.

The pool opens only after a successful ping. Configuration and pool tests, vet and module verification passed. The tagged integration test against disposable PostgreSQL 18.7 verified a timed-out acquisition at capacity and reuse of the same server connection after release.

The route tests and package vet passed. `GET /v1/health` returns process liveness. `GET /v1/ready` pings PostgreSQL with the request context and a two-second limit. Both support HEAD, reject bodies and query parameters, and use a JSON data or error envelope. The tests cover readiness failure and recovery with an injected dependency. Live process verification follows command integration.

Browser access accepts HTTPS origins on the default port at one or more DNS labels beneath `did.cat`. Preflights on the probes allow GET, HEAD and the Content-Type header. Requests without an Origin header also work. API tests, race checks and vet passed for this slice.

The HTTP server stops accepting connections on cancellation, gives active requests ten seconds to finish and closes remaining connections at the deadline. Listener and active-request tests passed, including three race-enabled runs and vet.

Next, connect the command to environment loading, PostgreSQL and OS signals, then verify the built binary and run the repository gate.
