CREATE TABLE api_keys (
    key_hash bytea PRIMARY KEY,
    scopes text[] NOT NULL,
    revoked_at timestamptz
);
