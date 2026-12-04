# Fiber HTTP migration

Move serving, routing and CORS response handling to Fiber. Preserve the probe JSON, origin and preflight restrictions, bounded readiness checks and ten-second shutdown drain. Keep Go 1.25 support.

## Implementation and commit plan

1. Complete. Probe and browser contracts run over HTTP, including HEAD, request framing and repeated headers.
2. Move the listener, request contexts and graceful shutdown to Fiber. Verify draining, forced closure and startup cancellation.
3. Register native Fiber routes and configure Fiber CORS for the existing browser policy. Run the full verification gate and the disposable PostgreSQL integration suite.

The baseline unit suite and the expanded HTTP suite with the race detector passed. Next, migrate the listener. Human validation follows the full gate.
