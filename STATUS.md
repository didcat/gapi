# Passwordless registration

Active. Previous work passed human validation.

Completion requires public registration with no user row until a valid email link is redeemed, a PostgreSQL redirect allowlist checked at issuance and redemption, an atomic single-use session exchange, rate limits, and reusable Resend delivery in English, Portuguese and Catalan.

## Implementation and commit plan

1. Done. Redirect parsing and path glob tests pass, including rejection of wildcard hosts, ambiguous paths and external domains.
2. Done. Reusable HTML and plain-text mail, all three locales and mocked Resend delivery pass race tests and vet.
3. Done. Verification, verified users and session exchange pass expiry, rollback and concurrent redemption tests against disposable PostgreSQL 18.
4. Done. Public routes issue mail, redirect on verification and exchange credentials. Peer rate limits, browser-readable throttling, input rejection and failure responses pass HTTP tests.
5. The complete flow passes against PostgreSQL and a captured sender, including delivery failure, retry, HEAD, replay, and sign-in for existing users. Finish the operator and client guide.

Registration doubles as sign-in for verified users. Browser auth accepts approved callback origins. The HTTPS redirect allowlist starts empty and is limited to did.cat and explicit subdomains. Registration links are built from the configured API origin. Only hashes of verification, exchange and session credentials are stored.
