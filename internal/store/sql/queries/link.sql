-- name: CreateLink :one
INSERT INTO task_links (task_id, relevance, url, title, kind, claim, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: ListLinksByTask :many
SELECT l.id, l.task_id, l.relevance, l.url, l.title, l.created_at, l.kind, l.claim, l.disabled_at
FROM task_links l
JOIN tasks t ON l.task_id = t.id
WHERE l.task_id = $1 AND t.org_id = $2
ORDER BY l.created_at ASC;

-- name: DisableLink :one
UPDATE task_links SET disabled_at = now()
WHERE id = sqlc.arg(id) AND task_id = sqlc.arg(task_id) AND disabled_at IS NULL
RETURNING *;

-- name: FindSubscribedLinks :many
SELECT l.id, l.task_id, l.relevance, l.url, l.title, l.created_at, l.kind, l.claim, t.org_id, t.agent_id
FROM task_links l
JOIN tasks t ON l.task_id = t.id
WHERE l.url = sqlc.arg(url) AND l.kind <> '' AND l.disabled_at IS NULL
  AND t.archived = FALSE
  AND t.org_id = ANY(sqlc.arg(org_ids)::BIGINT[])
ORDER BY t.org_id, l.task_id, l.id;

-- name: LockResource :exec
-- Takes the transaction-scoped advisory lock of a resource in an org.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(org_id)::BIGINT::TEXT || ' ' || sqlc.arg(url)::TEXT, 0));
