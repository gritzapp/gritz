-- migrate:up

-- The text of the A2A client's first message, which titles the a2atask in
-- the UI. Set when the a2atask is created, and never changed.
ALTER TABLE a2a_tasks ADD COLUMN first_message text NOT NULL DEFAULT '';

-- Fill it from the client's earliest message to the a2atask on its gritz
-- task: a message event from the a2a actor, or, before those, an external
-- a2a message event.
UPDATE a2a_tasks t
SET first_message = COALESCE((
    SELECT CASE e.type WHEN 'message' THEN e.payload->>'text' ELSE e.payload->>'data' END
    FROM events e
    WHERE e.task_id = t.task_id
      AND e.payload->'details'->>'a2a_task_id' = t.id::text
      AND (
          (e.type = 'message' AND e.payload->'actor'->>'kind' = 'a2a')
          OR (e.type = 'external' AND e.payload->>'source' = 'a2a' AND e.payload->>'type' = 'message')
      )
    ORDER BY e.id
    LIMIT 1
), '');

-- migrate:down

ALTER TABLE a2a_tasks DROP COLUMN IF EXISTS first_message;
