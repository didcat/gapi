# Fiber HTTP migration

Move serving, routing and CORS response handling to Fiber. Preserve the probe JSON, origin and preflight restrictions, bounded readiness checks and ten-second shutdown drain. Keep Go 1.25 support.

## Implementation and commit plan

1. Complete. Probe and browser contracts run over HTTP, including HEAD, request framing and repeated headers.
2. Complete. The Fiber transport drains active requests, closes connections at the deadline and handles cancellation during startup.
3. Activate the transport with native Fiber routes and Fiber CORS for the existing browser policy. Run the full verification gate and the disposable PostgreSQL integration suite.

The unit suite passed. The Fiber lifecycle tests passed three times under the race detector. Fiber v3.5.0 supports Go 1.25. Patched Brotli and compress dependencies cleared both reachable findings from the dependency scan. Human validation follows the full gate.
