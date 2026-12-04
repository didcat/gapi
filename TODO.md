## 1. Foundation

- [?] Initialise the Go project.
- [?] Evaluate Fiber and suitable alternatives before committing to a framework.
- [?] Implement environment-based configuration.
- [?] Validate required configuration during startup.
- [?] Establish PostgreSQL connectivity and connection pooling.
- [?] Implement graceful startup and shutdown.
- [?] Establish `/v1` API versioning.
- [?] Implement consistent response and error conventions.
- [?] Implement request validation.
- [?] Configure CORS for authorised didcat applications (*.did.cat).
- [?] Implement health and readiness endpoints.

## 2. API keys

- [ ] Implement API key generation.
- [ ] Generate cryptographically secure keys.
- [ ] Store key hashes rather than plaintext credentials.
- [ ] Associate keys with consuming applications.
- [ ] Implement API key authentication middleware.
- [ ] Implement key activation and revocation.
- [ ] Support optional key expiration.
- [ ] Support key rotation.
- [ ] Establish a secure mechanism for provisioning keys.
- [ ] Distinguish application credentials from user credentials.

## 3. Scopes

- [ ] Establish a consistent scope naming convention.
- [ ] Define available scopes centrally.
- [ ] Support API key scope assignments.
- [ ] Support user-level scope assignments.
- [ ] Establish default user scopes.
- [ ] Implement scope enforcement middleware.
- [ ] Prevent privilege escalation through scope modification.
- [ ] Enforce both application and user permissions where applicable.
- [ ] Deny unauthorised operations by default.

## 4. Email

- [ ] Integrate Resend.
- [ ] Configure sender identities.
- [ ] Implement reusable transactional email functionality.
- [ ] Implement reusable HTML and plaintext email templates.
- [ ] Create authentication email templates.
- [ ] Handle email delivery failures gracefully.
- [ ] Keep email provider implementation isolated from business logic.

## 5. Authentication

### Passwordless authentication

- [ ] Implement email-based passwordless authentication.
- [ ] Generate cryptographically secure magic-link tokens.
- [ ] Store token hashes rather than plaintext tokens.
- [ ] Implement configurable token expiration.
- [ ] Enforce single-use token consumption atomically.
- [ ] Implement magic-link delivery through the email module.
- [ ] Prevent account enumeration.
- [ ] Prevent authentication email flooding.
- [ ] Validate authentication redirect destinations.
- [ ] Account for email scanners and automatic link previews.
- [ ] Support authentication across authorised didcat applications.

### Registration

- [ ] Support public account registration.
- [ ] Normalise email addresses consistently.
- [ ] Enforce email uniqueness.
- [ ] Require proof of email ownership before account activation.
- [ ] Assign default scopes upon registration.
- [ ] Prevent duplicate account creation.
- [ ] Handle concurrent registration attempts safely.
- [ ] Integrate registration with the passwordless authentication flow.

## 6. Sessions

- [ ] Implement stateful PostgreSQL-backed sessions.
- [ ] Generate cryptographically secure session identifiers.
- [ ] Store session identifier hashes.
- [ ] Implement session authentication middleware.
- [ ] Implement configurable session expiration.
- [ ] Implement session renewal.
- [ ] Support multiple concurrent sessions per user.
- [ ] Implement current-session retrieval.
- [ ] Implement logout.
- [ ] Implement session revocation.
- [ ] Implement global logout.
- [ ] Invalidate sessions when an account is deleted or suspended.
- [ ] Establish secure session transport for web and native clients.
- [ ] Address CSRF protection where cookie-based authentication is used.
- [ ] Implement opportunistic cleanup of expired sessions and tokens.

## 7. Users

- [ ] Establish the shared didcat user identity.
- [ ] Implement immutable, unique user identifiers.
- [ ] Implement current-user retrieval.
- [ ] Implement user retrieval by identifier with appropriate permissions.
- [ ] Implement profile updates.
- [ ] Establish public and private user information boundaries.
- [ ] Prevent modification of protected user attributes.
- [ ] Implement verified email address changes.
- [ ] Implement account suspension.
- [ ] Implement account deletion.
- [ ] Define behaviour for deleted user references.
- [ ] Maintain consistent user identity across didcat applications.

## 8. Object storage

- [ ] Integrate an S3-compatible storage provider.
- [ ] Implement configurable storage credentials and endpoints.
- [ ] Establish object naming and ownership conventions.
- [ ] Implement file uploads.
- [ ] Implement file retrieval.
- [ ] Implement file deletion.
- [ ] Support private and public objects.
- [ ] Implement presigned URLs where appropriate.
- [ ] Enforce object ownership and access permissions.
- [ ] Validate file types and sizes.
- [ ] Prevent unrestricted bucket access.
- [ ] Handle storage failures gracefully.

## 9. Security

- [ ] Enforce authentication and authorisation consistently.
- [ ] Establish minimum request body limits.
- [ ] Implement targeted authentication request throttling.
- [ ] Prevent SQL injection through parameterised queries.
- [ ] Prevent mass assignment vulnerabilities.
- [ ] Prevent insecure direct object references.
- [ ] Avoid exposing internal errors to consumers.
- [ ] Prevent credentials and authentication tokens from appearing in logs.
- [ ] Configure appropriate HTTP security headers.
- [ ] Establish secure production configuration defaults.
- [ ] Review dependencies for known vulnerabilities.

## 10. Deployment

- [ ] Prepare the application for Railway deployment.
- [ ] Configure production environment variables.
- [ ] Configure PostgreSQL connectivity.
- [ ] Configure S3-compatible storage connectivity.
- [ ] Configure Resend credentials.
- [ ] Establish initial database schema provisioning.
- [ ] Configure the API domain.
- [ ] Configure HTTPS.
- [ ] Configure Railway health checks.
- [ ] Verify application startup and core functionality in production.
