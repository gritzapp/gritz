-- migrate:up

-- Every gritz task's A2A context ID: its permanent address for A2A work.
-- The default is the only thing that ever writes it: it gives each existing
-- task its own (a volatile default is evaluated per row), and every new
-- task, however it is created. No query updates it.
ALTER TABLE tasks ADD COLUMN context_id uuid NOT NULL DEFAULT gen_random_uuid();

-- The lookup of a message's context, and the guarantee that a context is
-- one task.
CREATE UNIQUE INDEX idx_tasks_context_id ON tasks(context_id);

-- An a2atask's context is now its responsible task's. The contexts clients
-- chose until now named a task only together with the agent and whoever
-- opened them, and are dropped: each a2atask takes its task's context ID.
UPDATE a2a_tasks SET context_id = tasks.context_id::text
FROM tasks
WHERE tasks.id = a2a_tasks.task_id;

ALTER TABLE a2a_tasks ALTER COLUMN context_id TYPE uuid USING context_id::uuid;

-- a2a_tasks.context_id stays as a copy of tasks.context_id, so that reading
-- an a2atask needs no join. The foreign key keeps the copy honest: an
-- a2atask can't name a context that isn't its task's, and a task that has
-- a2atasks can't change its context ID.
ALTER TABLE tasks ADD CONSTRAINT tasks_id_context_id_key UNIQUE (id, context_id);
ALTER TABLE a2a_tasks ADD CONSTRAINT a2a_tasks_task_context_fkey
    FOREIGN KEY (task_id, context_id) REFERENCES tasks(id, context_id);

-- migrate:down

ALTER TABLE a2a_tasks DROP CONSTRAINT IF EXISTS a2a_tasks_task_context_fkey;
ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_id_context_id_key;
ALTER TABLE a2a_tasks ALTER COLUMN context_id TYPE text USING context_id::text;
DROP INDEX IF EXISTS idx_tasks_context_id;
ALTER TABLE tasks DROP COLUMN IF EXISTS context_id;
