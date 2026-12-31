-- migrate:up

-- The agent of the gritz task that started the a2atask, set with
-- caller_task_id and NULL for an outside A2A client's: with it, the row
-- names both sides of a call by agent and task. A task's agent never
-- changes, so existing calls take it from their caller's task.
ALTER TABLE a2a_tasks ADD COLUMN caller_agent_id bigint REFERENCES agents(id);

UPDATE a2a_tasks SET caller_agent_id = tasks.agent_id
FROM tasks
WHERE tasks.id = a2a_tasks.caller_task_id;

-- migrate:down

ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS caller_agent_id;
