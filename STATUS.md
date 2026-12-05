# Docker Compose

Implemented and awaiting human validation. `make up` builds the non-root gapi image and waits for readiness against a dedicated PostgreSQL 18 database. The API is published on loopback at `PORT` (default 8080). `make down` preserves the database and password volumes.

A clean Compose startup, `make check`, the tagged Go integration tests against the Compose database and `sh tests/compose.sh` passed. The Compose test verified probe responses during a database outage and read back a saved row after teardown and restart. Next, confirm the workflow in the usual development checkout.

# Local environment

Implemented and awaiting validation with the user's PostgreSQL instance. The public `.env.example` provides separate localhost URLs for `gapi` and `gapi_test`. The Git-ignored local `.env` has mode 0600. `make run` loads `DATABASE_URL` and `PORT` from the production section. `make integration` loads `GAPI_TEST_DATABASE_URL` from the testing section. Exported settings take precedence.

`make check` passed. Both Make targets loaded their expected settings from a copy of the example. With a disposable PostgreSQL 18 instance and separate fixture settings, `make run` returned 200 on readiness and `make integration` passed.

# Fiber HTTP migration

Implemented and awaiting human validation. gapi serves the health and readiness probes with Fiber v3.5.0 and its CORS middleware. Request validation preserves the didcat origin restrictions and the existing preflight rejection codes.

The listener drains active requests for ten seconds and closes outstanding connections at the deadline. After a client disconnects, a readiness check can continue until its two-second deadline. Fiber returns 501 for unregistered HTTP verbs and emits CORS grants on ordinary cross-origin responses and successful preflights.

`make build`, `make check`, the unit suite on Go 1.25.0 and `make integration` against disposable PostgreSQL 18 passed. The integration suite verified process startup, readiness and SIGTERM. The vulnerability scan reported zero reachable findings and eleven module-level advisories outside the detected call paths.

Next, review the browser and shutdown behavior for acceptance.
