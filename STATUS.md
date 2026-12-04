# Foundation

The active work covers the eleven current items in TODO section 1. Acceptance requires a runnable Go service that validates its environment, connects to PostgreSQL before listening, serves versioned JSON probes, enforces the didcat browser origin policy and drains active requests on shutdown.

## Implementation and commit plan

1. Initialise the Go module and validate the environment. Test defaults, invalid values and credential-safe errors.
2. Open and verify the PostgreSQL pool. Exercise connection reuse, limits and cancellation against a disposable PostgreSQL instance.
3. Add the versioned probe routes, shared JSON responses and request validation. Test the HTTP contract and database availability transitions.
4. Apply the browser origin and preflight rules to the routes. Test allowed origins and rejection boundaries.
5. Wire the service command, startup and bounded shutdown. Test the process lifecycle and run the full Go verification gate.

## Decisions

Use `net/http`. Its router supports methods and path patterns, and its request context carries client cancellation to the database. Fiber provides built-in middleware on fasthttp. chi adds route groups and per-route middleware to standard handlers. The two Foundation routes fit the standard library. [Go routing](https://go.dev/blog/routing-enhancements) · [Fiber](https://docs.gofiber.io/) · [chi](https://github.com/go-chi/chi)

## Progress

The module and environment loader are ready for human validation. `DATABASE_URL` is required and accepts pgx pool settings. `PORT` defaults to 8080 when unset. Configuration errors identify the affected setting without exposing its value.

The pool opens only after a successful ping. Configuration and pool tests, vet and module verification passed. The tagged integration test against disposable PostgreSQL 18.7 verified a timed-out acquisition at capacity and reuse of the same server connection after release.

Next, implement the versioned probes and HTTP response and validation contracts.
