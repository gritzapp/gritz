-- migrate:up

-- The signing secrets of an org's PagerDuty v3 webhook subscriptions. A
-- delivery to the org is accepted when it is signed with any of them.
CREATE TABLE pagerduty_webhooks (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    secret TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX pagerduty_webhooks_org_id_idx ON pagerduty_webhooks (org_id);

-- migrate:down

DROP TABLE IF EXISTS pagerduty_webhooks;
