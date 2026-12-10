-- migrate:up

-- Web UI login sessions. data is the session, which holds the user's access,
-- ID and refresh tokens, encrypted with the server's auth encryption key. A
-- row past expires_at is treated as missing.
CREATE TABLE auth_sessions (
    id uuid PRIMARY KEY,
    data bytea NOT NULL,
    expires_at timestamptz NOT NULL
);

-- migrate:down

DROP TABLE auth_sessions;
