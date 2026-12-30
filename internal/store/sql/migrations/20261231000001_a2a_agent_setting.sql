-- migrate:up

-- A2A is a setting on the agent instead of an a2a:message trigger, and an
-- a2atask's gritz task is found through a2a_tasks instead of a link to its
-- context. See proposals/draft/a2a-external-events.md.
ALTER TABLE agents ADD COLUMN a2a boolean NOT NULL DEFAULT false;

-- An agent with an a2a:message trigger was published over A2A, and stays so.
UPDATE agents SET a2a = true
WHERE triggers @> '[{"source": "a2a", "type": "message"}]';

-- The a2a event types and the a2a.context link type are gone. Drop the
-- triggers on a2a events, the link kinds of type a2a.context, and the link of
-- any other trigger that names one of those kinds. Both sides of SET read the
-- row as it was.
UPDATE agents a
SET triggers = COALESCE((
        SELECT jsonb_agg(
            CASE WHEN t->>'link' IN (
                SELECT COALESCE(NULLIF(l->>'kind', ''), l->>'type')
                FROM jsonb_array_elements(a.links) AS l
                WHERE l->>'type' = 'a2a.context'
            ) THEN t - 'link' ELSE t END
            ORDER BY i)
        FROM jsonb_array_elements(a.triggers) WITH ORDINALITY AS x(t, i)
        WHERE t->>'source' IS DISTINCT FROM 'a2a'
    ), '[]'::jsonb),
    links = COALESCE((
        SELECT jsonb_agg(l ORDER BY i)
        FROM jsonb_array_elements(a.links) WITH ORDINALITY AS x(l, i)
        WHERE l->>'type' IS DISTINCT FROM 'a2a.context'
    ), '[]'::jsonb)
WHERE a.triggers @> '[{"source": "a2a"}]' OR a.links @> '[{"type": "a2a.context"}]';

-- The links to A2A contexts, the only URLs an a2a.context kind accepted.
DELETE FROM task_links WHERE url LIKE 'urn:gritz:a2a:context:%';

-- Every message now reaches a gritz task, so every a2atask has one. Those
-- created failed because no task accepted their first message go.
DELETE FROM a2a_tasks WHERE task_id IS NULL;
ALTER TABLE a2a_tasks ALTER COLUMN task_id SET NOT NULL;

-- A new a2atask's gritz task is found by agent and context.
DROP INDEX idx_a2a_tasks_context;
CREATE INDEX idx_a2a_tasks_agent_context ON a2a_tasks(agent_id, context_id, created_at DESC);

-- migrate:down

DROP INDEX IF EXISTS idx_a2a_tasks_agent_context;
CREATE INDEX idx_a2a_tasks_context ON a2a_tasks(org_id, context_id);
ALTER TABLE a2a_tasks ALTER COLUMN task_id DROP NOT NULL;
ALTER TABLE agents DROP COLUMN IF EXISTS a2a;
