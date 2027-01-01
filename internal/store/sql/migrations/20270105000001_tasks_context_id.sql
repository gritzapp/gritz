-- migrate:up

-- Every gritz task's A2A context ID: its permanent address for A2A work.
-- Only the default writes it, for existing tasks (a volatile default is
-- evaluated per row) and for new ones.
ALTER TABLE tasks ADD COLUMN context_id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX idx_tasks_context_id ON tasks(context_id);

-- migrate:down

DROP INDEX IF EXISTS idx_tasks_context_id;
ALTER TABLE tasks DROP COLUMN IF EXISTS context_id;
