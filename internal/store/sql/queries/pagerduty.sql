-- name: ListPagerDutyWebhookSecrets :many
SELECT w.secret
FROM pagerduty_webhooks w
JOIN orgs o ON o.id = w.org_id
WHERE w.org_id = $1 AND o.archived = FALSE;

-- name: ListPagerDutyWebhooks :many
SELECT id, org_id, label, created_at
FROM pagerduty_webhooks
WHERE org_id = $1
ORDER BY id;

-- name: CountPagerDutyWebhooks :one
SELECT count(*) FROM pagerduty_webhooks WHERE org_id = $1;

-- name: CreatePagerDutyWebhook :one
INSERT INTO pagerduty_webhooks (org_id, label, secret)
VALUES ($1, $2, $3)
RETURNING id, org_id, label, created_at;

-- name: DeletePagerDutyWebhook :exec
DELETE FROM pagerduty_webhooks WHERE id = $1 AND org_id = $2;
