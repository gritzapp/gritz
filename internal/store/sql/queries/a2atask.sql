-- name: CreateA2ATask :one
INSERT INTO a2a_tasks (id, org_id, agent_id, context_id, task_id, state, status_message, status_message_id, waiting_run, stop_checks)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING created_at, updated_at;

-- name: GetA2ATask :one
SELECT * FROM a2a_tasks WHERE id = $1 AND org_id = $2;

-- name: GetA2ATaskForUpdate :one
SELECT * FROM a2a_tasks WHERE id = $1 AND org_id = $2
FOR UPDATE;

-- name: UpdateA2ATask :one
UPDATE a2a_tasks
SET task_id = $2, state = $3, status_message = $4, status_message_id = $5,
    waiting_run = $6, stop_checks = $7, updated_at = now()
WHERE id = $1
RETURNING updated_at;

-- name: ListOpenA2ATasksForUpdate :many
-- The state list is idx_a2a_tasks_open's predicate, so the index serves it.
SELECT * FROM a2a_tasks
WHERE task_id = $1 AND state IN ('working', 'input-required')
ORDER BY id
FOR UPDATE;

-- name: TaskHasEnabledLink :one
SELECT EXISTS (
    SELECT 1 FROM task_links
    WHERE task_id = sqlc.arg(task_id) AND url = sqlc.arg(url) AND disabled_at IS NULL
);
