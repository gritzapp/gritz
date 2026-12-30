-- migrate:up

-- The gritz task that started the a2atask with send_a2a_message; NULL for an
-- outside A2A client's. Set when the a2atask is created, and never changed.
ALTER TABLE a2a_tasks ADD COLUMN caller_task_id bigint REFERENCES tasks(id);

-- A caller's a2atasks: newest first for ListA2ATasks, and the open ones when
-- the caller is archived.
CREATE INDEX idx_a2a_tasks_caller ON a2a_tasks(caller_task_id, created_at DESC, id DESC)
    WHERE caller_task_id IS NOT NULL;

-- migrate:down

DROP INDEX IF EXISTS idx_a2a_tasks_caller;
ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS caller_task_id;
