-- name: CreateTask :one
INSERT INTO tasks (name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id, context_id;

-- name: GetTask :one
SELECT id, name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features, context_id
FROM tasks
WHERE id = $1 AND org_id = $2;

-- name: GetTaskForUpdate :one
SELECT id, name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features, context_id
FROM tasks
WHERE id = $1 AND org_id = $2
FOR UPDATE;

-- name: ListTasks :many
SELECT id, name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features, context_id
FROM tasks
WHERE archived = FALSE AND org_id = $1
ORDER BY created_at DESC;

-- name: HasUnarchivedTasks :one
SELECT EXISTS (SELECT 1 FROM tasks WHERE org_id = $1 AND archived = FALSE);

-- name: ListTasksPage :many
SELECT id, name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features, context_id
FROM tasks
WHERE org_id = sqlc.arg(org_id)
  AND (sqlc.arg(archived)::bool OR archived = FALSE)
  AND (cardinality(sqlc.arg(agent_ids)::bigint[]) = 0 OR agent_id = ANY(sqlc.arg(agent_ids)::bigint[]))
  AND (
    NOT sqlc.arg(use_cursor)::bool
    OR (created_at, id) < (sqlc.arg(cursor_created_at)::timestamp, sqlc.arg(cursor_id)::bigint)
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: UpdateTask :exec
UPDATE tasks
SET name = $1, runner = $2, workspace = $3, status = $4, command = $5, version = $6, updated_at = $7, archived = $8, auto_archive = $9, shell_session = $10
WHERE id = $11 AND org_id = $12;

-- name: ClearShellSession :exec
UPDATE tasks
SET shell_session = ''
WHERE shell_session = $1 AND org_id = $2;

-- name: ListTasksDueForArchive :many
SELECT id, version, org_id
FROM tasks
WHERE archived = FALSE
  AND auto_archive <> 0
  AND command = 0
  -- completed, failed, cancelled
  AND status IN (5, 6, 7)
  AND updated_at + (INTERVAL '1 microsecond' * auto_archive) < (NOW() AT TIME ZONE 'UTC')
ORDER BY updated_at
LIMIT $1;

-- name: DeleteTask :exec
DELETE FROM tasks WHERE id = $1 AND org_id = $2;

-- name: GetTaskByContextID :one
-- The org's task with the A2A context ID, archived or not, read without a
-- lock: a task's context ID never changes, so whoever needs the row locked
-- locks it by the ID this returns.
SELECT id, name, runner, workspace, status, command, version, org_id, archived, created_at, updated_at, auto_archive, shell_session, variables, agent_id, features, context_id
FROM tasks
WHERE context_id = $1 AND org_id = $2;
