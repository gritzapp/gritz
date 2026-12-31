-- name: CreateAgent :one
INSERT INTO agents (org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, features, monogram_hue, monogram_text, a2a, a2a_agents)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id;

-- name: GetAgent :one
SELECT id, org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, created_at, updated_at, deleted_at, features, monogram_hue, monogram_text, a2a, a2a_agents
FROM agents
WHERE org_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListAgentsDeleted :many
-- Whether each of the org's agents among ids is deleted. An ID the org never
-- had has no row.
SELECT id, (deleted_at IS NOT NULL)::boolean AS deleted FROM agents
WHERE org_id = $1 AND id = ANY(sqlc.arg(ids)::bigint[]);

-- name: ListCallableAgents :many
-- The live agents the task's agent lists in its a2a_agents.
SELECT sqlc.embed(callee) FROM tasks
JOIN agents caller ON caller.id = tasks.agent_id
JOIN agents callee ON callee.id = ANY(caller.a2a_agents)
WHERE tasks.id = sqlc.arg(task_id) AND tasks.org_id = sqlc.arg(org_id)
  AND callee.org_id = tasks.org_id AND callee.deleted_at IS NULL
ORDER BY callee.name, callee.id;

-- name: GetTaskAgentName :one
-- The name of the task's agent, deleted or not: a task keeps its agent's row.
SELECT agents.name FROM tasks
JOIN agents ON agents.id = tasks.agent_id
WHERE tasks.id = sqlc.arg(task_id) AND tasks.org_id = sqlc.arg(org_id);

-- name: LockLiveAgent :one
-- Share-locks a live agent until the transaction ends, so DeleteAgent (which
-- locks it for update) can't delete it while a task of it is created or
-- unarchived.
SELECT id FROM agents
WHERE org_id = $1 AND id = $2 AND deleted_at IS NULL
FOR SHARE;

-- name: ListAgents :many
SELECT id, org_id, name, workspace, runner, prompt, auto_archive, variables, triggers, links, created_at, updated_at, deleted_at, features, monogram_hue, monogram_text, a2a, a2a_agents
FROM agents
WHERE org_id = $1 AND deleted_at IS NULL
ORDER BY name, id;

-- name: UpdateAgent :execrows
UPDATE agents
SET name = $1, workspace = $2, runner = $3, prompt = $4, auto_archive = $5,
    variables = $6, triggers = $7, links = $8, features = $9,
    monogram_hue = $10, monogram_text = $11, a2a = $12, a2a_agents = $13, updated_at = now()
WHERE id = $14 AND org_id = $15 AND deleted_at IS NULL;

-- name: UpdateAgentLinks :exec
-- Rewrites the links of an agent written earlier in the same transaction,
-- once its references are resolved.
UPDATE agents SET links = $1
WHERE id = $2 AND org_id = $3;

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
