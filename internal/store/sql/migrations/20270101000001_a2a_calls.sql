-- migrate:up

-- The agents an agent's tasks may call over A2A, by ID. Empty by default.
ALTER TABLE agents ADD COLUMN a2a_agents bigint[] NOT NULL DEFAULT '{}';

-- The gritz task that started the a2atask with send_a2a_message; NULL for an
-- outside A2A client's. Set when the a2atask is created, and never changed.
ALTER TABLE a2a_tasks ADD COLUMN caller_task_id bigint REFERENCES tasks(id);

-- Whether the caller task is owed a notice of the a2atask's current state.
-- Set with the state, and cleared by the job that delivers the notice.
ALTER TABLE a2a_tasks ADD COLUMN notify_caller boolean NOT NULL DEFAULT false;

-- A caller's a2atasks: newest first for ListA2ATasks, and the open ones when
-- the caller is archived.
CREATE INDEX idx_a2a_tasks_caller ON a2a_tasks(caller_task_id, created_at DESC, id DESC)
    WHERE caller_task_id IS NOT NULL;

-- migrate:down

DROP INDEX IF EXISTS idx_a2a_tasks_caller;
ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS notify_caller;
ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS caller_task_id;
ALTER TABLE agents DROP COLUMN IF EXISTS a2a_agents;
