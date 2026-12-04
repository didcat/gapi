# Local environment

The local `.env` is owner-readable and owner-writable, ignored by Git, and has separate production and testing sections. The database names differ. Next, load the appropriate defaults in each Make target and verify explicit overrides.

# Fiber HTTP migration

Implemented and awaiting human validation. gapi serves the health and readiness probes with Fiber v3.5.0 and its CORS middleware. Request validation preserves the didcat origin restrictions and the existing preflight rejection codes.

The listener drains active requests for ten seconds and closes outstanding connections at the deadline. After a client disconnects, a readiness check can continue until its two-second deadline. Fiber returns 501 for unregistered HTTP verbs and emits CORS grants on ordinary cross-origin responses and successful preflights.

`make build`, `make check`, the unit suite on Go 1.25.0 and `make integration` against disposable PostgreSQL 18 passed. The integration suite verified process startup, readiness and SIGTERM. The vulnerability scan reported zero reachable findings and eleven module-level advisories outside the detected call paths.

Next, review the browser and shutdown behavior for acceptance.
