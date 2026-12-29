-- migrate:up

-- ListA2ATasks pages newest first, across the org or by responsible task.
CREATE INDEX idx_a2a_tasks_org_created ON a2a_tasks(org_id, created_at DESC, id DESC);
CREATE INDEX idx_a2a_tasks_task_created ON a2a_tasks(task_id, created_at DESC, id DESC);

-- migrate:down

DROP INDEX IF EXISTS idx_a2a_tasks_task_created;
DROP INDEX IF EXISTS idx_a2a_tasks_org_created;
