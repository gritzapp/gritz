---
title: Admin org role
description: Only an org's owner can manage its members, and the membership role that could express anything else is never read.
---

Issue: https://github.com/gritzapp/gritz/issues/2731

## Problem

`org_members.role` exists ([`model.OrgMember.Role`](https://github.com/gritzapp/gritz/blob/master/internal/model/org.go), proto `OrgMember.role`) but is write-only. It is set to `"owner"` when an org is created (`CreateOrg` in [`apiserver/org.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/org.go), `StoreUserResolver.Provision` in [`storeauth.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/storeauth.go)) and `"member"` by `AddOrgMember`, and nothing reads it for authorization. Authorization instead compares the caller with `orgs.owner`: `DeleteOrg`, `AddOrgMember` and `RemoveOrgMember` each check `org.Owner != caller.ID`. The web UI does the same with `Org.owner` (`members.index.tsx`, the **My Organisations** list in `settings.tsx`).

So the owner is the only person who can manage members, and there are two places that say who the owner is, which nothing keeps in sync.

The issue asks for an `admin` role:

- An admin can add and remove members, and make another member an admin or take that away.
- An admin can't delete the org, remove the owner, or change the owner's role.
- The owner can do everything an admin can.

## Design

### One source of truth: the membership role

`org_members.role` becomes the only record of who owns an org, and `orgs.owner` is dropped. The roles are `owner`, `admin` and `member`, ranked in that order.

Keeping both was considered (see [Trade-offs](#trade-offs)). With the role on the membership, every check is one question — "what is the caller's role in this org?" — answered by one row, and the owner is no longer a special case beside the role system. Ownership is the top rank of the same column.

Database invariants, enforced by the schema:

- `role` is one of the three values (`CHECK`).
- An org has at most one owner (a partial unique index on `org_id WHERE role = 'owner'`).

"At least one owner" is kept by the API: nothing can remove the owner's membership or change its role. Transferring ownership is out of scope (see [Open questions](#open-questions)); when it comes it is a role change of two rows in one transaction, which the partial index permits as long as the old owner is demoted first.

#### Migration

`internal/store/sql/migrations/20261214000001_org_member_roles.sql`:

```sql
-- migrate:up

-- The owner's membership row is created with the org, but make sure of it
-- before orgs.owner goes away.
INSERT INTO org_members (org_id, user_id, role)
SELECT id, owner, 'owner' FROM orgs
ON CONFLICT (org_id, user_id) DO UPDATE SET role = 'owner';

-- orgs.owner is authoritative today; anyone else marked owner is a member.
UPDATE org_members om SET role = 'member'
FROM orgs o
WHERE o.id = om.org_id AND om.role = 'owner' AND om.user_id <> o.owner;

ALTER TABLE org_members
    ADD CONSTRAINT org_members_role_check CHECK (role IN ('owner', 'admin', 'member')),
    ALTER COLUMN role DROP DEFAULT;

CREATE UNIQUE INDEX org_members_one_owner ON org_members (org_id) WHERE role = 'owner';

ALTER TABLE orgs DROP COLUMN owner;

-- migrate:down

ALTER TABLE orgs ADD COLUMN owner text;
UPDATE orgs o SET owner = om.user_id
FROM org_members om
WHERE om.org_id = o.id AND om.role = 'owner';
ALTER TABLE orgs ALTER COLUMN owner SET NOT NULL;

DROP INDEX org_members_one_owner;
ALTER TABLE org_members
    DROP CONSTRAINT org_members_role_check,
    ALTER COLUMN role SET DEFAULT 'member';
UPDATE org_members SET role = 'member' WHERE role = 'admin';
```

The column default goes too: every insert names its role, and a default would hide a caller that forgot to.

Queries in `internal/store/sql/queries/org.sql` change accordingly:

- `CreateOrg` no longer takes `owner`; `GetOrg` no longer returns it.
- `ListOrgsByMember` returns `om.role` alongside each org, the caller's role in it.
- New `GetOrgMemberRole` (the role of one member of an unarchived org; no row when the user isn't a member) and `SetOrgMemberRole`.
- `RemoveOrgMember` and `SetOrgMemberRole` gain `AND role <> 'owner'` and return the affected row, so the owner can't be removed or demoted even by a request that raced past the handler's check.

### Checking roles in the API

All role checks live in the Connect handlers in `internal/server/apiserver`. Both MCP servers — `/mcp` (`internal/server/mcpserver`) and `gritz mcp` (`internal/command/mcp.go`, which registers the same `mcpserver.AddTools` against a Connect client) — call the Connect service rather than the store, so they inherit the checks with no code of their own.

A caller passes a role-gated RPC when **both** hold:

1. **Its scopes allow the operation**, exactly as today (`caller.Scopes.Allow(authscope.OpOrgWrite)` and so on). Scopes describe what the *credential* may do.
2. **Its user's membership role is high enough** in the org the request acts on. The role describes what the *person* may do.

The role is read from `org_members` on each role-gated request, not carried in a token. App JWTs live five minutes and CLI/MCP OAuth logins longer; a role baked into a token would let a demoted admin keep managing members until it expired. The lookup is one indexed primary-key read, on RPCs that are rare. It also closes a gap: a removed member's still-valid app JWT fails the lookup and is refused, where today `org.Owner != caller.ID` would only catch it for the owner.

The unused `AppClaims.Role` field in `internal/auth/apiauth/jwt.go` is deleted rather than put to work, for the same reason.

A helper in `apiserver` does the lookup:

```go
// requireRole returns the caller's role in orgID, or PermissionDenied when the
// caller isn't a member of it or its role ranks below min.
func (s *Server) requireRole(ctx context.Context, caller *apiauth.UserInfo, orgID int64, min model.OrgRole) (model.OrgRole, error)
```

Callers without a user (`caller.ID == ""`: API keys and task tokens) have no membership and are refused by `requireRole`. Today they are refused too, because `org.Owner` is never empty; this keeps that, and makes it explicit. See [API keys](#api-keys-and-scopes).

The gated RPCs:

| RPC | Scope | Minimum role | Further rules |
| --- | --- | --- | --- |
| `DeleteOrg` | `org.delete` | `owner` | Checked against `req.id`, not `caller.OrgID` |
| `AddOrgMember` | `org.write` | `admin` | New members are always `member` |
| `RemoveOrgMember` | `org.write` | `admin` | Target can't be the owner; target must be a member |
| `UpdateOrgMember` (new) | `org.write` | `admin` | See [Updating a member](#updating-a-member) |

Everything else stays open to every member, as the issue asks. Whether integration settings, PagerDuty webhooks or API keys should also need `admin` is left as an [open question](#open-questions).

An admin may remove or demote themselves. Neither leaves the org without someone who can manage it: the owner can't be removed.

### Updating a member

The RPC is `UpdateOrgMember`, not a role-specific one, so later member fields join it instead of each adding an RPC. A request changes only the fields it sets: every updatable field is `optional`, and an unset field is left as it is.

```protobuf
service GritzService {
  // ...
  rpc UpdateOrgMember(UpdateOrgMemberRequest) returns (UpdateOrgMemberResponse);
}

message UpdateOrgMemberRequest {
  string user_id = 1;
  // "admin" or "member"; unset leaves the role as it is. The owner's role
  // can't be set or changed.
  optional string role = 2;
}

message UpdateOrgMemberResponse {
  OrgMember member = 1;
}
```

`UpdateOrgMember` acts on `caller.OrgID`:

- `InvalidArgument` when the request sets no field, or sets `role` to anything but `admin` or `member`. `owner` is refused: there is no ownership transfer.
- `PermissionDenied` unless the caller is an admin or the owner. Every field `UpdateOrgMember` has needs `admin`; a later field with a different rule (one a member may set on their own row, say) checks it per field.
- `NotFound` when `user_id` isn't a member.
- `FailedPrecondition` when `role` is set and `user_id` is the owner.
- Setting the role a member already has succeeds and changes nothing.

On success it publishes the same `org_members` change notification as add and remove (action `updated`), so open members pages refresh.

`optional` fields rather than a `google.protobuf.FieldMask`: with explicit presence, the request itself says what it changes, so a mask would only repeat it, and a mask naming a field the request leaves empty would be one more case to reject. The proto already uses `optional` for presence (`monogram_hue`) and has no field masks.

`role` stays a `string`, as `OrgMember.role` already is. An enum was considered; proto enum values share the package scope, and the existing enums here (`TaskStatus`, `TaskCommand`) use unprefixed values, so a new one would need a prefix style the file doesn't use. The server validates the three values at the boundary and converts to `model.OrgRole`.

`Org.owner` is replaced by the caller's role in that org:

```protobuf
message Org {
  int64 id = 1;
  string name = 2;
  reserved 3; // was owner
  google.protobuf.Timestamp created_at = 4;
  google.protobuf.Timestamp updated_at = 5;
  // The caller's role in the org: "owner", "admin" or "member". Empty where
  // the caller has no membership (API keys).
  string role = 6;
}
```

`ListOrgs` and `GetProfile` fill it from `ListOrgsByMember`. `GetCaller` fills it with `GetOrgMemberRole` for user callers. `CreateOrg` returns `owner`.

### MCP tool

One new tool in `internal/server/mcpserver/org.go`, beside `list_members`:

| Tool | Input | Calls |
| --- | --- | --- |
| `update_member` | `user_id` (from `list_members`); optional `role`: `admin` or `member` | `UpdateOrgMember` |

It returns the updated member in the `member` shape `list_members` uses. Like the RPC, it changes only the fields given and leaves the rest. Its description says only admins and the owner can use it and that the owner's role can't change. There are no `add_member` / `remove_member` tools today and this proposal doesn't add them.

### Web UI

`webui/src/routes/members.index.tsx`:

- The caller's role comes from `profileData.orgs` (`org.role` for the current org) instead of comparing `org.owner` with the profile id. `canManage = role === 'owner' || role === 'admin'` replaces `isOwner`, and gates the add-member form and the row menu.
- The row menu appears for every member except the owner, and offers **Make admin** or **Remove admin** (by the row's role) above **Remove**. Each calls its mutation and refetches.
- The role column keeps the crown for the owner and gives `admin` a `ShieldCheck` icon; `member` stays muted.

`webui/src/routes/settings.tsx` filters **My Organisations** by `org.role === 'owner'` instead of `org.owner === userId`.

The UI hides what the server would refuse; the server remains the check.

### API keys and scopes

Keys belong to the org, not a person (`model.Key` has no user), and their `Caller` has an empty `ID`. They have no role, so they can't do anything role-gated: delete the org, or add, remove or re-role members. That is what they can do today, and the `concepts/orgs-members-keys` page already says a key "can do what a member can … apart from the owner's actions".

Scopes keep their meaning: a ceiling on the credential. Every key, app JWT and cookie session holds `authscope.Admin()` today, so in practice only the role decides. When narrower key scopes land, a scope can only take away from what the role grants, never add to it. No scope ops are added: member management stays under `org.write`, deleting the org under `org.delete`.

Task tokens have no user and narrow scopes; neither change.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

// OrgRole is a member's role in an org. // new
type OrgRole string

const (
	OrgRoleOwner  OrgRole = "owner"  // new
	OrgRoleAdmin  OrgRole = "admin"  // new
	OrgRoleMember OrgRole = "member" // new
)

// ParseOrgRole returns the role named s, or an error for any other value. // new
func ParseOrgRole(s string) (OrgRole, error)

// AtLeast reports whether r ranks at or above min (owner > admin > member). // new
func (r OrgRole) AtLeast(min OrgRole) bool

type Org struct {
	// Owner string // removed
	// Role is the requesting user's role, set only by ListOrgsByMember. // new
	Role OrgRole
	// ...
}

type OrgMember struct {
	Role OrgRole // changed: was string
	// ...
}
```

```go
package store // github.com/gritzapp/gritz/internal/store

// GetOrgMemberRole returns userID's role in orgID, or pgx.ErrNoRows when the
// user isn't a member of that unarchived org. // new
func (s *Store) GetOrgMemberRole(ctx context.Context, tx pgx.Tx, orgID int64, userID string) (model.OrgRole, error)

// SetOrgMemberRole sets a non-owner member's role and returns the member, or
// pgx.ErrNoRows when userID isn't a non-owner member of orgID. // new
func (s *Store) SetOrgMemberRole(ctx context.Context, tx pgx.Tx, orgID int64, userID string, role model.OrgRole) (*model.OrgMember, error)

// RemoveOrgMember removes a non-owner member, returning pgx.ErrNoRows when
// userID isn't a non-owner member of orgID. // changed: was silent on no row
func (s *Store) RemoveOrgMember(ctx context.Context, tx pgx.Tx, orgID int64, userID string) error

// ResolveOrgOwner // removed: unused
```

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

// UpdateOrgMember changes the member fields the request sets. // new
func (s *Server) UpdateOrgMember(ctx context.Context, req *gritzv1.UpdateOrgMemberRequest) (*gritzv1.UpdateOrgMemberResponse, error)
```

```go
package apiauth // github.com/gritzapp/gritz/internal/auth/apiauth

type AppClaims struct {
	// Role string // removed: never read
	// ...
}
```

**How it fits:** `DeleteOrg`, `AddOrgMember`, `RemoveOrgMember` and `UpdateOrgMember` call `requireRole`, which calls `store.GetOrgMemberRole`. When `role` is set, `UpdateOrgMember` then calls `store.SetOrgMemberRole`, mapping `ErrNoRows` to `NotFound` or `FailedPrecondition` after a second `GetOrgMemberRole` on the target. `mcpserver`'s `update_member` calls the RPC through its `ServiceFunc` (the in-process handler for `/mcp`, the Connect client for `gritz mcp`). `CreateOrg`, `Provision` and `teststore` insert the creator's membership with `model.OrgRoleOwner` and no longer set `Org.Owner`.

## Implementation Plan

1. **Typed role, owner from the membership** — Delivers: `model.OrgRole`; `CreateOrg`, `Provision`, `AddOrgMember` and `teststore` use the constants; `DeleteOrg`, `AddOrgMember` and `RemoveOrgMember` check the caller's role with `requireRole` (minimum `owner` for all three, so behaviour is unchanged) instead of `orgs.owner`; `Org.role` in the proto, filled by `ListOrgs`/`GetProfile`/`GetCaller`; the web UI reads `org.role`. `AppClaims.Role` and `ResolveOrgOwner` go. Depends on: nothing. Verifiable by: existing org tests pass; a removed member's token is refused by `AddOrgMember`.
2. **Migration: drop `orgs.owner`** — Delivers: the migration above, `CreateOrg`/`GetOrg` without `owner`, `Org.owner` removed from the proto and `model.Org`. Depends on: (1), which left nothing reading `orgs.owner`. Verifiable by: migration up/down against a seeded database; a second `owner` insert fails the unique index.
3. **Admin role in member management** — Delivers: `AddOrgMember` and `RemoveOrgMember` lowered to `admin`; the owner guard in `RemoveOrgMember`'s SQL; `SetOrgMemberRole` and the `UpdateOrgMember` RPC. Depends on: (2). Verifiable by: apiserver tests for every row of the table above, including an admin trying to remove or demote the owner and to delete the org.
4. **MCP tool** — Delivers: `update_member`. Depends on: (3). Verifiable by: `mcpserver` tests against the fake client.
5. **Web UI** — Delivers: `canManage`, the **Make admin** / **Remove admin** actions and the admin icon. Depends on: (3). Verifiable by: the dev stack with a second user — promote them, sign in as them, add and remove a member, and see no menu on the owner's row.

The `concepts/orgs-members-keys` docs table gains an Admin column once (5) lands, in the effort's single `docs:` PR.

## Trade-offs

**Keep `orgs.owner` and add only `admin`/`member` roles.** Smaller change: no migration beyond a `CHECK`. But every check would read two places — the org row for "is owner" and the membership for "is admin" — and the two can still disagree, as `owner` rows in `org_members` already can today. One column with a unique index makes "exactly one owner" a database fact.

**Keep both, kept in sync.** Rejected: two writes for one fact, and nothing gained over deriving the owner from the membership.

**Put the role in scopes at token mint time** (an admin's app JWT gets a `member.write` scope, say). That reuses the scope engine, but a role change wouldn't reach outstanding tokens until they expire, and OAuth refresh tokens would carry it further. Scopes describe credentials; roles describe people; reading the role per request keeps that line.

**Enforce roles in an interceptor.** A per-procedure table in a Connect interceptor would centralise the checks, but `DeleteOrg` acts on `req.id` rather than the caller's org, and the target rules ("not the owner") need the request anyway. Four handlers calling one helper is simpler.

**Allow API keys to manage members.** They can't today. Giving keys a role would need a decision about whose authority a key carries once its creator leaves; nothing asks for it.

## Open Questions

- Should integration settings (`GenerateAtlassianWebhookSecret`, PagerDuty webhooks), API keys or workspace registration also require `admin`? The issue keeps "every member can do everything else", and this proposal follows it, but those are the remaining org-level writes.
- Ownership transfer (owner makes an admin the owner and becomes an admin) fits this schema as one transaction. Is it wanted now, or a follow-up?
- Should `AddOrgMember` take an optional `role`, so an admin can add someone as an admin in one step?
