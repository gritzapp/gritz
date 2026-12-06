-- migrate:up

-- A schedule emits schedule.fired, and a trigger of its agent creates the
-- task. Every agent with schedules gets one unconditioned trigger on it,
-- carrying the prompt of its first schedule, prepended so that an existing
-- wildcard trigger doesn't win first.
UPDATE agents a SET triggers = jsonb_build_array(jsonb_strip_nulls(jsonb_build_object(
    'source', 'gritz',
    'type', 'schedule.fired',
    'prompt', NULLIF((
        SELECT s.prompt FROM schedules s WHERE s.agent_id = a.id ORDER BY s.position, s.id LIMIT 1
    ), '')
))) || a.triggers
WHERE EXISTS (SELECT 1 FROM schedules s WHERE s.agent_id = a.id);

ALTER TABLE schedules DROP COLUMN prompt;

-- migrate:down

ALTER TABLE schedules ADD COLUMN prompt text NOT NULL DEFAULT '';
