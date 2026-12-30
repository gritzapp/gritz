-- migrate:up

-- Whether the a2atask's responsible task is owed its cancel event: set by
-- the cancel, and cleared by the job that writes the event, so a job that
-- runs twice writes it once.
ALTER TABLE a2a_tasks ADD COLUMN notify_task boolean NOT NULL DEFAULT false;

-- migrate:down

ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS notify_task;
