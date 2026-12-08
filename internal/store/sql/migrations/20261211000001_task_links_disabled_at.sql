-- migrate:up

-- A disabled link receives no events and holds no claim. NULL is enabled.
ALTER TABLE task_links ADD COLUMN disabled_at timestamp;

DROP INDEX idx_task_links_subscribed;
CREATE INDEX idx_task_links_subscribed ON task_links (url)
  WHERE kind <> '' AND disabled_at IS NULL;

-- migrate:down

DROP INDEX idx_task_links_subscribed;
CREATE INDEX idx_task_links_subscribed ON task_links (url) WHERE kind <> '';

ALTER TABLE task_links DROP COLUMN disabled_at;
