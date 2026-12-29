-- migrate:up

-- A2A tasks. See proposals/draft/a2a-external-events.md.
CREATE TABLE a2a_tasks (
    id                uuid PRIMARY KEY,
    org_id            bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    agent_id          bigint NOT NULL REFERENCES agents(id), -- the {agent_id} path segment
    context_id        text NOT NULL,
    task_id           bigint REFERENCES tasks(id), -- the responsible gritz task; NULL when the message reached none
    state             text NOT NULL,           -- working, input-required, completed, ...
    status_message    text NOT NULL DEFAULT '',
    status_message_id uuid,                    -- the A2A messageId of status_message; NULL while it is empty
    waiting_run       bigint,                  -- the version of task_id whose run declared a wait; NULL for none
    stop_checks       smallint NOT NULL DEFAULT 0, -- runs in a row that completed with this unreported
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_a2a_tasks_context ON a2a_tasks(org_id, context_id);
-- The stop check's lookup: a task's open a2atasks.
CREATE INDEX idx_a2a_tasks_open ON a2a_tasks(task_id)
    WHERE state IN ('working', 'input-required');

-- migrate:down

DROP TABLE IF EXISTS a2a_tasks;
