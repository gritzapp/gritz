-- migrate:up

-- Whether the a2atask's state and status message are its agent's own report
-- (update_a2a_task) rather than the server's doing: a caller task reads the
-- first as a message from the agent, and the second as an event.
ALTER TABLE a2a_tasks ADD COLUMN reported boolean NOT NULL DEFAULT false;

-- migrate:down

ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS reported;
