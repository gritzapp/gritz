-- migrate:up

-- A schedule emits schedule.fired, and a trigger of its agent creates the
-- task. Each schedule's prompt moves into a trigger conditioned on its name,
-- prepended so that an existing wildcard trigger doesn't win first.
UPDATE agents a SET triggers = (
    SELECT jsonb_agg(
        jsonb_strip_nulls(jsonb_build_object(
            'source', 'gritz',
            'type', 'schedule.fired',
            'conditions', jsonb_build_array(jsonb_build_object('attr', 'schedule', 'op', 'equals', 'value', s.name)),
            'prompt', NULLIF(s.prompt, '')
        ))
        ORDER BY s.position, s.id
    ) FROM schedules s WHERE s.agent_id = a.id
) || a.triggers
WHERE EXISTS (SELECT 1 FROM schedules s WHERE s.agent_id = a.id);

ALTER TABLE schedules DROP COLUMN prompt;

-- migrate:down

ALTER TABLE schedules ADD COLUMN prompt text NOT NULL DEFAULT '';
