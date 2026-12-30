-- name: CreateA2ATask :one
INSERT INTO a2a_tasks (id, org_id, agent_id, context_id, task_id, first_message, state, status_message, status_message_id, waiting_run, stop_checks, caller_task_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING created_at, updated_at;

-- name: GetA2ATask :one
SELECT * FROM a2a_tasks WHERE id = $1 AND org_id = $2;

-- name: GetA2ATaskForUpdate :one
SELECT * FROM a2a_tasks WHERE id = $1 AND org_id = $2
FOR UPDATE;

-- name: UpdateA2ATask :one
UPDATE a2a_tasks
SET state = $2, status_message = $3, status_message_id = $4,
    waiting_run = $5, stop_checks = $6, notify_caller = $7, reported = $8, notify_task = $9, updated_at = now()
WHERE id = $1
RETURNING updated_at;

-- name: ClearA2ATaskNotifyCaller :exec
-- The caller's notice was delivered. It isn't a change to the a2atask, so
-- updated_at stays.
UPDATE a2a_tasks SET notify_caller = false WHERE id = $1;

-- name: ClearA2ATaskNotifyTask :exec
-- The responsible task's cancel event was written. As above, updated_at
-- stays.
UPDATE a2a_tasks SET notify_task = false WHERE id = $1;

-- name: ListOpenA2ATasksAndCallsForUpdate :many
-- The non-terminal a2atasks a task is responsible for, and those it started.
SELECT * FROM a2a_tasks
WHERE (task_id = sqlc.arg(task_id)::bigint OR caller_task_id = sqlc.arg(task_id)::bigint)
  AND state IN ('working', 'input-required')
ORDER BY id
FOR UPDATE;

-- name: ListOpenA2ATasksForUpdate :many
-- The state list is idx_a2a_tasks_open's predicate, so the index serves it.
SELECT * FROM a2a_tasks
WHERE task_id = $1 AND state IN ('working', 'input-required')
ORDER BY id
FOR UPDATE;

-- name: LockA2AContext :exec
-- Takes the transaction-scoped advisory lock of an agent's context among
-- outside clients, which orders the first messages of its new a2atasks. A
-- caller task's contexts need none: its row lock orders its messages.
SELECT pg_advisory_xact_lock(hashtextextended('a2a ' || sqlc.arg(agent_id)::BIGINT::TEXT || ' ' || sqlc.arg(context_id)::TEXT, 0));

-- name: GetA2AContextTaskForUpdate :one
-- Locks the unarchived gritz task that handles the agent's context: the
-- task of its newest a2atask. A task archived while this waits for its lock
-- no longer matches, and none is returned. A context belongs to who opened
-- it: a caller task's contexts are its own, apart from outside clients' (a
-- NULL caller) and other tasks' of the same ID.
SELECT tasks.id FROM a2a_tasks
JOIN tasks ON tasks.id = a2a_tasks.task_id
WHERE a2a_tasks.agent_id = sqlc.arg(agent_id) AND a2a_tasks.context_id = sqlc.arg(context_id)
  AND a2a_tasks.caller_task_id IS NOT DISTINCT FROM sqlc.narg(caller_task_id)::bigint
  AND NOT tasks.archived
ORDER BY a2a_tasks.created_at DESC
LIMIT 1
FOR UPDATE OF tasks;

-- name: GetA2ATaskWithTaskVersion :one
SELECT sqlc.embed(a2a_tasks), tasks.version AS task_version
FROM a2a_tasks
JOIN tasks ON tasks.id = a2a_tasks.task_id
WHERE a2a_tasks.id = $1 AND a2a_tasks.org_id = $2;

-- name: ListA2ATasksPage :many
SELECT sqlc.embed(a2a_tasks), tasks.version AS task_version
FROM a2a_tasks
JOIN tasks ON tasks.id = a2a_tasks.task_id
WHERE a2a_tasks.org_id = sqlc.arg(org_id)
  AND (sqlc.arg(task_id)::bigint = 0 OR a2a_tasks.task_id = sqlc.arg(task_id)::bigint)
  AND (sqlc.arg(agent_id)::bigint = 0 OR a2a_tasks.agent_id = sqlc.arg(agent_id)::bigint)
  AND (sqlc.arg(caller_task_id)::bigint = 0 OR a2a_tasks.caller_task_id = sqlc.arg(caller_task_id)::bigint)
  AND (sqlc.arg(related_task_id)::bigint = 0 OR a2a_tasks.task_id = sqlc.arg(related_task_id)::bigint OR a2a_tasks.caller_task_id = sqlc.arg(related_task_id)::bigint)
  AND (sqlc.arg(context_id)::text = '' OR a2a_tasks.context_id = sqlc.arg(context_id)::text)
  AND (
    NOT sqlc.arg(use_cursor)::bool
    OR (a2a_tasks.created_at, a2a_tasks.id) < (sqlc.arg(cursor_created_at)::timestamptz, sqlc.arg(cursor_id)::uuid)
  )
ORDER BY a2a_tasks.created_at DESC, a2a_tasks.id DESC
LIMIT sqlc.arg(page_limit);
