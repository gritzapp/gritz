-- name: CreateOrg :one
INSERT INTO orgs (name, owner, created_at, updated_at)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetOrg :one
SELECT id, name, owner, created_at, updated_at, archived, github_installation_id, atlassian_webhook_secret
FROM orgs
WHERE id = $1;

-- name: ListOrgsByMember :many
SELECT o.id, o.name, o.owner, o.created_at, o.updated_at, o.archived, o.github_installation_id, om.role
FROM orgs o
JOIN org_members om ON o.id = om.org_id
WHERE om.user_id = $1 AND o.archived = FALSE
ORDER BY o.name;

-- name: CountOrgMembershipsByUser :one
SELECT COUNT(*)
FROM org_members om
JOIN orgs o ON o.id = om.org_id
WHERE om.user_id = $1 AND o.archived = FALSE;

-- name: UpdateOrg :exec
UPDATE orgs SET
    name = $2,
    updated_at = $3
WHERE id = $1;

-- name: ArchiveOrg :exec
UPDATE orgs SET archived = TRUE, updated_at = CURRENT_TIMESTAMP WHERE id = $1;

-- name: AddOrgMember :one
-- An existing membership is kept as it is; the no-op update makes RETURNING
-- yield its stored role and creation time.
INSERT INTO org_members (org_id, user_id, role, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (org_id, user_id) DO UPDATE SET role = org_members.role
RETURNING role, created_at;

-- name: RemoveOrgMember :exec
DELETE FROM org_members
WHERE org_id = $1 AND user_id = $2;

-- name: ListOrgMembers :many
SELECT om.org_id, om.user_id, om.role, om.created_at
FROM org_members om
WHERE om.org_id = $1
ORDER BY om.created_at;

-- name: ListOrgMembersWithUsers :many
SELECT om.org_id, om.user_id, om.role, om.created_at, u.email, u.name
FROM org_members om
JOIN users u ON om.user_id = u.id
WHERE om.org_id = $1
ORDER BY om.created_at;

-- name: GetOrgAtlassianWebhookSecret :one
SELECT atlassian_webhook_secret FROM orgs WHERE id = $1 AND archived = FALSE;

-- name: SetOrgAtlassianWebhookSecret :exec
UPDATE orgs SET atlassian_webhook_secret = $2 WHERE id = $1;

-- name: SetOrgGitHubInstallation :exec
UPDATE orgs SET
    github_installation_id = sqlc.arg(github_installation_id)::BIGINT,
    updated_at = CURRENT_TIMESTAMP
WHERE id = sqlc.arg(id);

-- name: ClearGitHubInstallation :exec
UPDATE orgs SET
    github_installation_id = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE github_installation_id = sqlc.arg(github_installation_id)::BIGINT;

-- name: ListOrgIDsByGitHubInstallation :many
-- Returns the ids of the non-archived orgs that share the given GitHub App
-- installation. Used to resolve a webhook's installation to the orgs an event
-- belongs to, independent of the actor's membership.
SELECT id FROM orgs
WHERE github_installation_id = sqlc.arg(github_installation_id)::BIGINT
  AND archived = FALSE;

-- name: DestroyOrg :exec
DELETE FROM orgs WHERE id = $1;

-- name: GetOrgMemberRole :one
SELECT om.role
FROM org_members om
JOIN orgs o ON o.id = om.org_id
WHERE om.org_id = $1 AND om.user_id = $2 AND o.archived = FALSE;

-- name: IsOrgMember :one
SELECT EXISTS(
    SELECT 1 FROM org_members om
    JOIN orgs o ON o.id = om.org_id
    WHERE om.org_id = $1 AND om.user_id = $2 AND o.archived = FALSE
) AS is_member;

-- name: GetOrgCustomEventTypes :one
SELECT custom_event_types FROM orgs WHERE id = $1;

-- name: SetOrgCustomEventTypes :exec
UPDATE orgs SET
    custom_event_types = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: LockOrg :exec
-- Serializes changes to an org's custom event types.
SELECT id FROM orgs WHERE id = $1 FOR UPDATE;
