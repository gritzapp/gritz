-- name: CreateAgent :one
INSERT INTO agents (org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, features, monogram_hue, monogram_text)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id;

-- name: GetAgent :one
SELECT id, org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, created_at, updated_at, deleted_at, features, monogram_hue, monogram_text
FROM agents
WHERE org_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: LockLiveAgent :one
-- Share-locks a live agent until the transaction ends, so DeleteAgent (which
-- locks it for update) can't delete it while a task of it is created or
-- unarchived.
SELECT id FROM agents
WHERE org_id = $1 AND id = $2 AND deleted_at IS NULL
FOR SHARE;

-- name: ListAgents :many
SELECT id, org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, created_at, updated_at, deleted_at, features, monogram_hue, monogram_text
FROM agents
WHERE org_id = $1 AND deleted_at IS NULL
ORDER BY name, id;

-- name: ListEventOrgs :many
-- The orgs an event of the actor routes in: every unarchived org the actor
-- is a member of, and the unarchived orgs in org_ids (the event's orgs), each
-- only when it has a live agent. An empty org_ids reduces this to the member
-- orgs; an empty user_id to the passed-in ones.
SELECT o.id
FROM orgs o
WHERE o.archived = FALSE
  AND (
      o.id = ANY(sqlc.arg(org_ids)::BIGINT[])
      OR EXISTS (
          SELECT 1 FROM org_members m
          WHERE m.org_id = o.id AND m.user_id = sqlc.arg(user_id)
      )
  )
  AND EXISTS (
      SELECT 1 FROM agents a
      WHERE a.org_id = o.id AND a.deleted_at IS NULL
  )
ORDER BY o.id;

-- name: UpdateAgent :execrows
UPDATE agents
SET name = $1, workspace = $2, runner = $3, prompt = $4, auto_archive = $5,
    variables = $6, triggers = $7, links = $8, features = $9,
    monogram_hue = $10, monogram_text = $11, updated_at = now()
WHERE id = $12 AND org_id = $13 AND deleted_at IS NULL;

-- name: LockAgentForDelete :one
SELECT id FROM agents
WHERE org_id = $1 AND id = $2 AND deleted_at IS NULL
FOR UPDATE;

-- name: DeleteAgent :exec
-- Soft-deletes the agent: archived tasks keep referencing its row.
UPDATE agents SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND org_id = $2;

-- name: AgentInUse :one
-- Whether an unarchived task references the agent.
SELECT EXISTS (
    SELECT 1 FROM tasks t
    WHERE t.agent_id = sqlc.arg(agent_id) AND t.org_id = sqlc.arg(org_id) AND t.archived = FALSE
)::boolean AS in_use;
