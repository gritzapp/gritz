-- migrate:up

-- An a2atask's context is its responsible task's (tasks.context_id): the
-- context IDs clients chose until now are replaced, and a task that served
-- several of them now has one.
UPDATE a2a_tasks SET context_id = tasks.context_id::text
FROM tasks
WHERE tasks.id = a2a_tasks.task_id;

-- A context ID no longer needs an agent to name one context: it names one
-- gritz task. The only query that filters by it lists an org's a2atasks,
-- newest first.
DROP INDEX idx_a2a_tasks_agent_context;
CREATE INDEX idx_a2a_tasks_context ON a2a_tasks(context_id, created_at DESC, id DESC);

-- migrate:down

-- The context IDs clients chose are gone for good.
DROP INDEX IF EXISTS idx_a2a_tasks_context;
CREATE INDEX idx_a2a_tasks_agent_context ON a2a_tasks(agent_id, context_id, created_at DESC);
