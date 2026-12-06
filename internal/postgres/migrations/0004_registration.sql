CREATE TABLE registration_redirects (
    pattern text PRIMARY KEY CHECK (
        pattern COLLATE "C" ~* '^https://([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?[.])*did[.]cat(:[1-9][0-9]{0,4})?(/|$)'
    )
);

CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text COLLATE "C" NOT NULL UNIQUE CHECK (email <> '' AND email = lower(email)),
    verified_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE registration_requests (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    email text COLLATE "C" NOT NULL CHECK (email <> '' AND email = lower(email)),
    redirect_url text NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX registration_requests_expiry ON registration_requests (expires_at);

CREATE TABLE sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash bytea UNIQUE CHECK (octet_length(token_hash) = 32),
    exchange_hash bytea UNIQUE CHECK (octet_length(exchange_hash) = 32),
    exchange_expires_at timestamptz,
    expires_at timestamptz NOT NULL,
    CHECK ((exchange_hash IS NULL) = (exchange_expires_at IS NULL)),
    CHECK ((token_hash IS NULL) <> (exchange_hash IS NULL))
);

CREATE INDEX sessions_expiry ON sessions (expires_at);
