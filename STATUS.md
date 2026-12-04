# Foundation

All eleven current items in TODO section 1 are implemented and await human acceptance and security review. The service validates its environment, verifies PostgreSQL before listening, serves versioned JSON probes and drains active requests on shutdown. [Run and test instructions](README.md)

## Decisions

Use `net/http`. Its router supports methods and path patterns, and its request context carries client cancellation to the database. Fiber provides built-in middleware on fasthttp. chi adds route groups and per-route middleware to standard handlers. The two Foundation routes fit the standard library. [Go routing](https://go.dev/blog/routing-enhancements) · [Fiber](https://docs.gofiber.io/) · [chi](https://github.com/go-chi/chi)

The Go module is `did.cat/gapi`. `DATABASE_URL` accepts pgx pool settings. Browser access allows HTTPS origins one or more DNS labels beneath `did.cat` on port 443. The two probes accept GET and HEAD with an empty body and no query parameters.

## Verification

- `make` and `make check` passed. Unit tests, race tests and vet passed across all five packages. govulncheck reported no vulnerabilities.
- `make integration`, race-enabled integration tests and tagged vet passed on Linux with disposable PostgreSQL 18.7. Tests verified pool reuse, acquisition deadlines, active request draining, forced closure at the drain deadline and clean SIGTERM exit.
- With PostgreSQL paused, liveness stayed at 200 and readiness returned 503 in 2.00 seconds. A fresh process exited after 5.02 seconds without opening its HTTP port. The original process returned readiness 200 after PostgreSQL resumed.

## Next

Review the Foundation contract and mark accepted items in TODO. The next implementation begins when a human marks another item `- [?]`.
