-- migrate:up

-- The agent's monogram: a hue in degrees replacing the one derived from its
-- name (NULL keeps it), and an emoji replacing its initials ('' keeps them).
ALTER TABLE agents ADD COLUMN monogram_hue integer;
ALTER TABLE agents ADD COLUMN monogram_emoji text NOT NULL DEFAULT '';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS monogram_emoji;
ALTER TABLE agents DROP COLUMN IF EXISTS monogram_hue;
