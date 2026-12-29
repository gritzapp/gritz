-- name: GetAuthSession :one
SELECT data FROM auth_sessions WHERE id = $1 AND expires_at > now();

-- name: PutAuthSession :exec
INSERT INTO auth_sessions (id, data, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET data = EXCLUDED.data, expires_at = EXCLUDED.expires_at;

-- name: DeleteAuthSession :exec
DELETE FROM auth_sessions WHERE id = $1;

-- name: DeleteExpiredAuthSessions :execrows
DELETE FROM auth_sessions WHERE expires_at <= now();
