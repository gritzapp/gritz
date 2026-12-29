---
title: Simplify authorization
description: A scope engine authorizes every call, but every user credential holds the admin wildcard, and no single place says who can call what.
---

Issue: https://github.com/gritzapp/gritz/issues/2734

## Problem

Authorization goes through [`internal/auth/authscope`](https://github.com/gritzapp/gritz/tree/master/internal/auth/authscope), a generic scope matching engine: operation paths, attribute predicates, `Scopes.Allow` and `Scopes.AllowOp`, with the taxonomy in `task.go` (see [Scope-based permissions](/proposals/implemented/scope-based-permissions/)). Almost nothing uses it as a scope engine:

- **Every user credential holds `authscope.Admin()`** (`*.*`): app JWTs (`NewAppClaims` in [`apiauth/jwt.go`](https://github.com/gritzapp/gritz/blob/master/internal/auth/apiauth/jwt.go)), cookie sessions (`Auth.User` in [`apiauth.go`](https://github.com/gritzapp/gritz/blob/master/internal/auth/apiauth/apiauth.go)), OAuth logins (`issueTokens` in `oauthflow`, through `NewAppClaims`), API keys (`CreateKey` in [`apiserver/key.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/key.go)) and the `xat_dev` key (`DevUserModule` in [`server/module.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/module.go)). For them every check passes.
- **Keys store scopes that are always `*.*`.** `keys.scopes` defaults to `ARRAY['*.*']`, `CreateKey` writes `Admin()`, and no RPC creates a narrower key. Only the e2e harness does (`CreateScopedKey`), to test the engine.
- **Only task tokens hold narrow scopes** ([`agentauth.Scopes`](https://github.com/gritzapp/gritz/blob/master/internal/auth/agentauth/scope.go)): `task.read` and `task.write` on their own task while unarchived, and `github_token.create` when the runner passes the `github_token` capability. No handler checks `github_token.create`: `CreateGitHubToken` answers `unimplemented` on the server. The claims already carry `TaskID`, which `Reply` and `UpdateTask` read directly.
- **Roles exist but nothing reads them.** `AppClaims.Role` is declared and never set or read. `org_members.role` is `owner` or `member` and never read for authorization; `DeleteOrg`, `AddOrgMember` and `RemoveOrgMember` compare against `orgs.owner`.
- **No single place says who can call what.** There are over 60 `Allow`/`AllowOp` calls across `apiserver`, `taskservice`, `shellserver` and `customserver`, most of them a coarse `AllowOp` followed by an instance `Allow` that only a task token can fail. Whether a task token may call an RPC is decided by whether its two scopes happen to match the op the handler names. `Ping`, `GetCaller` and `GetProfile` check nothing, so task tokens can call them.
- **The HTTP routes beside Connect check even less.** `/shell/attach` and `/events` take a bearer caller's `OrgID` as is, so a task token can attach to the operator leg of any shell session in its org, or subscribe to the org's notification stream.
- **Membership is checked only when a token is minted.** `/auth/token` and the OAuth refresh call `ResolveOrg`; a member removed from an org keeps calling the API with their app JWT until it expires.

[Admin org role](/proposals/draft/admin-org-role/) is on hold because it would add membership roles as a second permission system next to scopes. This proposal removes the scope engine first and replaces it with something roles can extend. It doesn't design the admin role.

## Design

### Callers

Three kinds of caller reach the API, and each is authorized by what it is:

| Caller | Credential | Authorized by |
| --- | --- | --- |
| **User** | App JWT (web UI, `gritz login`, OAuth/MCP clients), cookie session | Membership of the org the request acts in, read from `org_members` on each request |
| **API key** | `xat_` key | Belonging to the org (`keys.org_id`, already checked against archived orgs by `GetKeyByHash`) |
| **Task token** | App JWT with a `task_id` claim, minted by `CreateTaskToken` | A fixed set of RPCs, each on its own task while unarchived |

`apiauth.UserInfo.Type` gains `AuthTypeTask`, set by `authenticate` when the verified claims carry a `TaskID`, so the kind of caller is one field rather than a combination of `Type`, `ID` and `TaskID`. `UserInfo.TaskID` stays: it names the task.

### Who can call what: one table

A new package, `internal/auth/authz`, holds the whole policy. Its centrepiece is `authz.Rules`, a map from every `GritzService` procedure to one access level:

| Level | User (member of caller's org) | User (any) | API key | Task token |
| --- | --- | --- | --- | --- |
| `Account` | ✓ | ✓ | – | – |
| `User` | ✓ | – | – | – |
| `Org` | ✓ | – | ✓ | – |
| `OrgOrTask` | ✓ | – | ✓ | its own unarchived task |
| `Task` | – | – | – | its own unarchived task |

- `Account` is for RPCs about the caller's own account rather than an org, so a user whose current org was deleted or who was removed from it can still list their orgs and switch.
- `User` is for org RPCs that need a person behind them: a user row to read, or an owner to compare.
- `Org` is the default: anything done on behalf of the org.
- `OrgOrTask` and `Task` admit a task token at the interceptor; the task it may touch is checked against the loaded row (see [Task tokens](#task-tokens)).

The table, which replaces every scope check:

| Procedure | Level | Further check in the handler |
| --- | --- | --- |
| `Ping`, `GetCaller` | `Org` | |
| `GetProfile`, `ListOrgs`, `CreateOrg`, `UnlinkGitHubAccount`, `UnlinkAtlassianAccount` | `Account` | |
| `DeleteOrg` | `Account` | Owner of `req.id`, as today |
| `AddOrgMember`, `RemoveOrgMember` | `User` | Owner of the caller's org, as today |
| `LinkGitHubInstallation` | `User` | |
| `ListOrgMembers`, `GetOrgSettings`, `GenerateAtlassianWebhookSecret`, `AddPagerDutyWebhook`, `DeletePagerDutyWebhook` | `Org` | |
| `CreateAgent`, `GetAgent`, `ListAgents`, `UpdateAgent`, `DeleteAgent`, `FireSchedule` | `Org` | |
| `GetEventTypes`, `GetCustomEventTypes`, `SetCustomEventTypes`, `TestEvent` | `Org` | |
| `ListExternalEvents`, `GetEvent`, `DeleteEvent`, `ListEventsByTask` | `Org` | |
| `CreateKey`, `ListKeys`, `DeleteKey` | `Org` | |
| `RegisterWorkspaces`, `ListWorkspaces`, `ClearWorkspaces` | `Org` | |
| `CreateTaskToken`, `GetRunSpecInputs`, `ListRunnerEvents` | `Org` | |
| `ListTasks`, `CreateTask`, `ArchiveTask`, `UnarchiveTask`, `CancelTask`, `RestartTask`, `ResetSandbox`, `OpenShell`, `ListLogChunksByTask` | `Org` | |
| `GetTask`, `ListLinks`, `AppendLogChunk` | `OrgOrTask` | `authz.CheckTask` on the loaded row |
| `UpdateTask` | `OrgOrTask` | `CheckTask` in `taskservice`; a task can't add messages, as today |
| `CreateLink`, `DisableLink` | `OrgOrTask` | `CheckTask` in `taskservice` |
| `SubmitRunnerEvents` | `OrgOrTask` | `CheckTask` in `taskservice`, per event |
| `CreateGitHubToken` | `OrgOrTask` | None: it answers `unimplemented` |
| `Reply` | `Task` | `CheckTask` in `taskservice` |

A task token's set is exactly what the sandbox calls today: the driver (`GetTask`, `SubmitRunnerEvents`, `ListLinks`), the log shipper (`AppendLogChunk`), the injected `gritz` MCP server (`UpdateTask`, `CreateLink`, `DisableLink`, `Reply`, and `CreateGitHubToken` through `get_github_token`, `git-credential` and `github-mcp`). Task tokens lose `ArchiveTask`, `CancelTask`, `RestartTask`, `ResetSandbox`, `OpenShell`, `ListEventsByTask` and `ListLogChunksByTask` on their own task, and `Ping`, `GetCaller` and `GetProfile`, none of which the sandbox calls.

The routes outside Connect are listed in the package doc beside the table, so the package is still the one place to look:

| Route | Who |
| --- | --- |
| `POST /webhook/custom` | `Org`, through `Authorizer.Authorize` (replaces `Allow(OpEventCreate)`) |
| `/shell/driver` | `Task`, and the caller's `TaskID` must be the session's task (replaces `Allow(OpTaskRead, …)`) |
| `/shell/attach`, `/events` | `Org`, through `Authorize`, for bearer callers; cookie sessions still name the org in `org_id` and are checked with `ResolveOrg`, as today. Task tokens are refused |
| `/auth/token`, `/oauth/token` | Users; membership checked by `ResolveOrg` before minting (unchanged) |
| `/mcp` | The Connect table, see below |

### The interceptor

`Authorizer.Interceptor()` replaces `apiauth.RequireUserInterceptor` on the Connect handler in `server.Handler`. For each call it looks up `req.Spec().Procedure` in `Rules` and calls `Authorize`, which:

1. Answers `Unauthenticated` when there is no caller.
2. Answers `PermissionDenied` when the caller's kind isn't admitted by the level.
3. For a user at any level but `Account`, reads `IsOrgMember(caller.OrgID, caller.ID)` and answers `PermissionDenied` when it is false. The query already excludes archived orgs.

`New` walks the `GritzService` descriptor and panics if a procedure has no rule, naming it: an RPC added without deciding who may call it fails every server start, so every e2e test, rather than shipping open or shut by accident. A lookup miss at call time is then unreachable.

The membership read is one indexed lookup per user RPC. It is the row [Admin org role](/proposals/draft/admin-org-role/) will read the role from (see [Roles](#roles)), and it closes the removed-member gap above. Cookie sessions and the `--no-auth` dev user reach Connect without an org (`OrgID` 0) and so are refused everything but `Account` RPCs, which is what their admin scopes amounted to anyway: every org-scoped query with org 0 returns nothing. The web UI calls Connect with the app JWT from `/auth/token`, and the dev runner and CLI with `xat_dev`.

### `/mcp` goes through the interceptor

`/mcp` serves `mcpserver.Handler(s.api)`, which calls the `apiserver.Server` methods directly and so bypasses Connect interceptors. Today that is safe only because each handler checks scopes itself, and `RequireResourceAuth` accepts task tokens and keys.

`/mcp` instead gets a Connect client over an in-process transport: an `http.RoundTripper` that serves each request with the same interceptor-wrapped Connect handler `server.Handler` mounts, into a buffer. The tool handler's context, which carries the caller `RequireResourceAuth` attached, travels on the request, so the interceptor sees the same caller. `mcpserver` already takes any `GritzServiceHandler`, and `gritz mcp` already passes it a Connect client, so `mcpserver` doesn't change. Every RPC is unary, so buffering the response is enough.

### Task tokens

A task token is recognised by `Type == AuthTypeTask`, and what it may touch is checked by one function:

```go
// CheckTask returns PermissionDenied unless a caller whose TaskID is taskID
// may act on task: always when taskID is 0, otherwise only on that task
// while it is unarchived.
func CheckTask(taskID int64, task *model.Task) error
```

It replaces both halves of today's check: the coarse `AllowOp` goes (the interceptor already refused task tokens on every other RPC), and the instance `Allow(op, task.ScopeAttr()...)` becomes `CheckTask(caller.TaskID, task)` after the row is loaded. Archiving still revokes the token on the next call, as the `task.archived:"false"` predicate does today.

In `taskservice`, `Actor.Scopes` becomes `Actor.TaskID`; `Caller(u)` copies `u.TaskID`, and `Tx.load` calls `CheckTask(a.TaskID, task)` and wraps the error in `ErrPermissionDenied`, as it does now. Server-internal actors (`RouterActor`, `ArchiverActor`) have `TaskID` 0. The `caller.TaskID != req.TaskId` check in `Reply` goes: the level admits only task tokens, and `load` refuses another task.

Read and write no longer differ for a task: its set has both, on one task, under one condition.

#### GitHub tokens

The direction to keep "GitHub token minting when enabled" has nothing to enforce on the server: `CreateGitHubToken` answers `unimplemented`, and nothing checks `github_token.create`. So the token stops carrying the capability: `CreateTaskTokenRequest.capabilities` and `GetRunSpecInputsRequest.capabilities` are removed, and the runner stops sending them. The `github_token` capability stays where it does something, in the runner: it decides whether the sandbox's `gritz` MCP server offers `get_github_token`. When the server mints GitHub tokens again, that RPC's handler checks whatever the feature needs, and the claim it reads is added then.

### API keys

A key has no person behind it, belongs to one org, and has full access today. It keeps that: a key is `Org`, admitted to everything a member can do except RPCs that need a person (`Account`, `User`). That is no change in practice: those RPCs fail for a key today, because they read a user row or compare `orgs.owner` with an empty `caller.ID`.

When roles land, a key has the fixed role `member`, not stored: it can do what every member can and nothing that needs `admin` or `owner`. That matches what [Admin org role](/proposals/draft/admin-org-role/) already says of keys. Giving keys a stored role is an [open question](#open-questions); the table makes it a one-column change later (`Authorize` reads the key's role instead of assuming `member`).

`keys.scopes` is dropped by a new migration, `internal/store/sql/migrations/20261215000001_drop_key_scopes.sql`:

```sql
-- migrate:up
ALTER TABLE keys DROP COLUMN scopes;

-- migrate:down
ALTER TABLE keys ADD COLUMN scopes TEXT[] DEFAULT ARRAY['*.*'];
```

The `CreateKey`, `GetKey`, `GetKeyByHash` and `ListKeys` queries stop selecting and inserting it.

### Roles

This proposal adds no role, but it leaves the place for one:

- The interceptor already reads the caller's `org_members` row on every user request. Selecting `role` with it is a change to one query, and `UserInfo` (or the context) carries the role for the handler.
- Levels are ordered by who they admit. `Admin` and `Owner` levels slot in above `User`, and `AddOrgMember`, `RemoveOrgMember` move from `User` plus a handler check to `Admin` in the table.
- Nothing else carries authority: no scopes on tokens, no `AppClaims.Role`, so a role read per request is the only source.

`DeleteOrg` stays `Account` plus a handler check, because it acts on `req.id`, not the caller's org; the role proposal decides how it reads the role in that org.

### Every scope check and its replacement

Each site below loses its `Allow`/`AllowOp` call; the right column is what decides instead.

| Site | Today | Replaced by |
| --- | --- | --- |
| `apiserver/task.go` `ListTasks` | `Allow(OpTaskRead)` | `Org` |
| `apiserver/task.go` `CreateTask` | `AllowOp(OpTaskCreate)`, then `Allow(OpTaskCreate, workspace, runner, archived)` | `Org`; both checks go, nothing holds a narrowed create scope |
| `apiserver/task.go` `GetTask` | `AllowOp(OpTaskRead)`, `Allow(OpTaskRead, task.ScopeAttr())` | `OrgOrTask` + `CheckTask` |
| `apiserver/task.go` `UpdateTask` | `AllowOp(OpTaskWrite)` + `taskservice.load` | `OrgOrTask` + `CheckTask` in `load` |
| `apiserver/task.go` `ArchiveTask`, `UnarchiveTask`, `CancelTask`, `RestartTask`, `ResetSandbox` | `AllowOp(OpTaskWrite)` + `load` | `Org` |
| `apiserver/shell.go` `OpenShell` | `AllowOp(OpTaskWrite)` + `load` | `Org` |
| `apiserver/link.go` `CreateLink`, `DisableLink` | `AllowOp(OpTaskWrite)` + `load` | `OrgOrTask` + `CheckTask` in `load` |
| `apiserver/link.go` `ListLinks` | `AllowOp(OpTaskRead)`, `Allow(OpTaskRead, task.ScopeAttr())` | `OrgOrTask` + `CheckTask` |
| `apiserver/log.go` `AppendLogChunk` | `AllowOp(OpTaskWrite)`, `Allow(OpTaskWrite, task.ScopeAttr())` | `OrgOrTask` + `CheckTask` |
| `apiserver/log.go` `ListLogChunksByTask` | `AllowOp`, `Allow`, and a row load for predicated callers | `Org`; the predicated branch goes |
| `apiserver/event.go` `ListExternalEvents`, `GetEvent` | `Allow(OpEventRead)` | `Org` |
| `apiserver/event.go` `DeleteEvent` | `Allow(OpEventWrite)` | `Org` |
| `apiserver/event.go` `ListEventsByTask` | `AllowOp`, `Allow`, and a row load for predicated callers | `Org`; the predicated branch goes |
| `apiserver/runner.go` `SubmitRunnerEvents` | `AllowOp(OpTaskWrite)` + `load` per event | `OrgOrTask` + `CheckTask` in `load` |
| `apiserver/runner.go` `ListRunnerEvents` | `Allow(OpTaskRead, WithTaskRunner)` | `Org` |
| `apiserver/tasktoken.go` `CreateTaskToken` | `Allow(OpTaskTokenCreate)` | `Org` |
| `apiserver/runspec.go` `GetRunSpecInputs` | `Allow(OpTaskTokenCreate)` | `Org` |
| `apiserver/message.go` `Reply` | `caller.TaskID != req.TaskId` + `load` | `Task` + `CheckTask` in `load` |
| `apiserver/workspace.go` `RegisterWorkspaces`, `ClearWorkspaces` | `Allow(OpWorkspaceWrite)` | `Org` |
| `apiserver/workspace.go` `ListWorkspaces` | `Allow(OpWorkspaceRead)` | `Org` |
| `apiserver/key.go` `CreateKey`, `ListKeys`, `DeleteKey` | `Allow(OpKeyCreate / OpKeyRead / OpKeyWrite)` | `Org` |
| `apiserver/github.go` `LinkGitHubInstallation` | `Allow(OpOrgWrite)` | `User` |
| `apiserver/event_types.go` `GetEventTypes`, `GetCustomEventTypes` | `Allow(OpOrgRead)` | `Org` |
| `apiserver/event_types.go` `SetCustomEventTypes` | `Allow(OpOrgWrite)` | `Org` |
| `apiserver/event_types.go` `TestEvent` | `Allow(OpOrgRead)`, or `OpOrgWrite` when firing | `Org` |
| `apiserver/agent.go` `CreateAgent`, `UpdateAgent`, `DeleteAgent`, `FireSchedule` | `Allow(OpOrgWrite)` | `Org` |
| `apiserver/agent.go` `GetAgent`, `ListAgents` | `Allow(OpOrgRead)` | `Org` |
| `apiserver/org.go` `CreateOrg` | `Allow(OpOrgCreate)` | `Account` |
| `apiserver/org.go` `ListOrgs` | `Allow(OpOrgRead)` | `Account` |
| `apiserver/org.go` `DeleteOrg` | `Allow(OpOrgDelete)` + owner of `req.id` | `Account` + owner check |
| `apiserver/org.go` `AddOrgMember`, `RemoveOrgMember` | `Allow(OpOrgWrite)` + owner | `User` + owner check |
| `apiserver/org.go` `ListOrgMembers`, `GetOrgSettings` | `Allow(OpOrgRead)` | `Org` |
| `apiserver/org.go` `GenerateAtlassianWebhookSecret`, `AddPagerDutyWebhook`, `DeletePagerDutyWebhook` | `Allow(OpOrgWrite)` | `Org` |
| `apiserver/org.go` `UnlinkGitHubAccount`, `UnlinkAtlassianAccount` | `Allow(OpAccountWrite)` | `Account` |
| `apiserver/apiserver.go` `Ping`, `GetCaller` | nothing | `Org` |
| `apiserver/apiserver.go` `GetProfile` | nothing | `Account` |
| `apiserver/github.go` `CreateGitHubToken` | nothing | `OrgOrTask` |
| `taskservice/transition.go` `Tx.load` | `a.Scopes.Allow(OpTaskWrite, task.ScopeAttr())` | `CheckTask(a.TaskID, task)` |
| `shellserver` `DriverHandler` | `Allow(OpTaskRead, WithTaskID, WithTaskArchived(false))` | `Authorize(…, Task)` and `caller.TaskID == e.taskID`; users and keys no longer pass |
| `customserver` `WebhookHandler.ServeHTTP` | `Allow(OpEventCreate)` | `Authorize(…, Org)` |
| `shellserver` `AttachHandler` (bearer callers) | nothing | `Authorize(…, Org)` |
| `notifyserver` SSE handler (bearer callers) | nothing | `Authorize(…, Org)` |

What goes with them:

- `internal/auth/authscope`, entirely: the engine, `Parse`/`ParseScopes`, the JSON codec, every `Op*` (including `OpTaskTokenCreate` and `OpGitHubTokenCreate`), the attributes and `Admin()`.
- `internal/auth/agentauth/scope.go` (`Scopes`, `ScopeOptions`). `agentauth.CapabilityGitHubToken` and `ValidCapability` stay for the runner's workspace validation and agent MCP server.
- `UserInfo.Scopes`, `AppClaims.Scopes`, `AppClaims.Role`; `NewTaskTokenClaims` loses its `scopes` parameter.
- `model.Task.ScopeAttr`, `model.Key.Scopes`, `scopeStrings`/`parseScopes` in `store/key.go`, the `Scopes` in `StoreKeyValidator`, `CreateKey` and `DevUserModule`.
- `taskservice.Actor.Scopes`.
- The e2e harness's `CreateScopedKey` and `createKey`'s `scopes` parameter. Tests that narrow a key (`agent_test`, `runner_test`, `test_event_test`, `runspec_test`, `taskscope_test`) are rewritten against task tokens where they test what a task can reach, and deleted where they test the engine. `authscope/scope_test.go`, `agentauth/scope_test.go` and `apiserver/scope_test.go` go.
- `apiauth.RequireUserInterceptor`, which the interceptor subsumes.

### API

```go
package authz // github.com/gritzapp/gritz/internal/auth/authz

// Access says which callers may call a procedure.
type Access int

const (
	// Account admits any user, member of the caller's org or not.
	Account Access = iota
	// User admits a user who is a member of the caller's org.
	User
	// Org admits a member of the caller's org or one of its API keys.
	Org
	// OrgOrTask admits what Org does and task tokens, each limited to its own task.
	OrgOrTask
	// Task admits only task tokens, each limited to its own task.
	Task
)

// Rules maps every GritzService procedure to who may call it.
var Rules = map[string]Access{ /* the table above */ }

// Members reports org membership.
type Members interface {
	// IsOrgMember reports whether userID is a member of the unarchived org orgID.
	IsOrgMember(ctx context.Context, tx pgx.Tx, orgID int64, userID string) (bool, error)
}

// Authorizer decides whether a caller may make a call.
type Authorizer struct{ ... }

// New returns an Authorizer that reads membership from m; it panics if a
// GritzService procedure has no rule.
func New(m Members) *Authorizer

// Authorize returns a Connect error unless caller is admitted at access.
func (a *Authorizer) Authorize(ctx context.Context, caller *apiauth.UserInfo, access Access) error

// Interceptor authorizes each Connect call by its procedure's rule.
func (a *Authorizer) Interceptor() connect.UnaryInterceptorFunc

// CheckTask returns PermissionDenied unless a caller whose TaskID is taskID
// may act on task: always when taskID is 0, otherwise only on that task
// while it is unarchived.
func CheckTask(taskID int64, task *model.Task) error
```

```go
package apiauth // github.com/gritzapp/gritz/internal/auth/apiauth

// AuthTypeTask labels a task token. // new
const AuthTypeTask = "task"

type UserInfo struct {
	// Scopes authscope.Scopes // removed
	// ...
}

type AppClaims struct {
	// Role string             // removed: never read
	// Scopes authscope.Scopes // removed
	// ...
}

// NewTaskTokenClaims builds the claims of a task token for taskID in orgID. // changed: no scopes
func NewTaskTokenClaims(orgID, taskID int64) *AppClaims

// RequireUserInterceptor // removed: authz.Authorizer.Interceptor answers Unauthenticated
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

type Actor struct {
	// Scopes *authscope.Scopes // removed
	// TaskID is the task a task token acts for; 0 for every other actor. // new
	TaskID int64
	// ...
}
```

```go
package model // github.com/gritzapp/gritz/internal/model

type Key struct {
	// Scopes authscope.Scopes // removed
	// ...
}

// func (t *Task) ScopeAttr() []authscope.Attr // removed
```

```go
package agentauth // github.com/gritzapp/gritz/internal/auth/agentauth

// type ScopeOptions // removed
// func Scopes(ScopeOptions) authscope.Scopes // removed
```

Proto: `capabilities` is removed from `CreateTaskTokenRequest` and `GetRunSpecInputsRequest` (`reserved 2;`), and the `CreateTaskToken` comment loses "plus the requested capabilities".

**How it fits:** the server module constructs one `authz.Authorizer` with the store as `Members`. `server.Handler` installs its `Interceptor` on the Connect handler and builds `/mcp`'s service as a Connect client over an in-process transport to that same handler. `customserver`, `shellserver` and `notifyserver` take the `Authorizer` and call `Authorize` on their routes. `apiserver` handlers that admit task tokens and load a task call `authz.CheckTask`; `taskservice.Tx.load` calls it with `Actor.TaskID`.

## Implementation Plan

1. **`/mcp` through Connect** — Delivers: the in-process transport and `/mcp` served from a Connect client over it, so `/mcp` calls run the same interceptors as `/gritz.v1.GritzService/*`. Depends on: nothing. Verifiable by: existing `mcpserver` and e2e MCP tests pass unchanged; a test that an interceptor sees an `/mcp` call with its caller.
2. **`authz` package and interceptor** — Delivers: `AuthTypeTask`, `authz.Access`, `Rules`, `Authorizer` with the membership read, `Interceptor` replacing `RequireUserInterceptor`, and `Authorize` on `/webhook/custom`, `/shell/attach` and `/events`. The scope checks stay, so this only tightens: task tokens lose `Ping`, `GetCaller`, `GetProfile`, the task RPCs outside their set, shell attach and the notification stream, and removed members are refused at once. Depends on: (1). Verifiable by: an e2e test over caller kinds (member, non-member user, key, task token, task token of an archived task) and a procedure per level, through Connect and `/mcp`; a removed member's still-valid JWT is refused.
3. **`CheckTask` for task instances** — Delivers: `authz.CheckTask`; `taskservice.Actor.TaskID` replacing `Actor.Scopes`; `GetTask`, `ListLinks`, `AppendLogChunk`, `Reply` and the shell driver leg on `CheckTask`/`TaskID`; their `Allow`/`AllowOp` calls removed. Depends on: (2). Verifiable by: e2e tests that a task token reaches its own task, not another task, and not its own task once archived, on each `OrgOrTask` RPC and the driver leg.
4. **Remove the remaining scope checks** — Delivers: every other `Allow`/`AllowOp` in `apiserver` and `customserver` deleted, per the table. Depends on: (2). Verifiable by: the e2e suite passes; `rg 'Scopes\.Allow'` matches only code (4) never touches.
5. **Remove scopes from credentials** — Delivers: `authscope`, `agentauth.Scopes`, `UserInfo.Scopes`, `AppClaims.Scopes` and `Role`, `model.Key.Scopes`, `Task.ScopeAttr`, the scope code in `store/key.go`, the key queries without `scopes`, the `capabilities` proto fields and the runner's sending of them, `CreateScopedKey` and the scope tests. Depends on: (3), (4). Verifiable by: `go build ./...` with `authscope` gone; the e2e suite passes.
6. **Migration: drop `keys.scopes`** — Delivers: `20261215000001_drop_key_scopes.sql`. Depends on: (5), which stopped reading and writing the column. Verifiable by: migration up and down against a seeded database; keys still authenticate.

No docs change is expected: what users and keys can do doesn't change, and task tokens are internal. The effort's `docs:` task checks `concepts/orgs-members-keys` and `operators/*` once (6) lands.

## Trade-offs

**Keep the scope engine and give users narrower scopes.** The engine is general enough for per-key scopes, but nobody asks for them, and every user credential has held `*.*` since it landed. It costs about 90 two-step checks, a JSON grammar in tokens and a database column, to express one narrow grant. A fixed task set and a membership read say the same thing in a table.

**Checks in each handler, without a table.** Each handler would call `s.authorize(ctx, authz.Org)` on its first line. That is about as much code, but the policy is spread over 60 handlers again, and a new handler that forgets the call is open. The table, with `New` panicking on a missing entry, makes forgetting impossible.

**Leave `/mcp` calling handlers directly and refuse task tokens there.** Smaller than the in-process transport, but `/mcp` would then need its own copy of every rule the interceptor applies (membership, `Account`/`User` for keys). Routing it through Connect keeps one chain.

**A generated wrapper around `GritzServiceHandler`.** Would put the check in front of both `/mcp` and Connect without a transport, but needs a code generator for ~60 methods. The transport is a few dozen lines.

**Roles or membership in the token.** A five-minute JWT, or a longer OAuth login, would keep a removed member's or a demoted admin's authority until it expired. One indexed read per request is cheaper than that gap. This also keeps `AppClaims.Role` deleted rather than put to use.

**Keys as a person** (bound to their creator, inheriting their role). A key outlives the person who made it, and a runner key shouldn't stop working when someone leaves the org. Keys stay org credentials.

**Keep task-token access to its own lifecycle RPCs** (`ArchiveTask`, `RestartTask`, `OpenShell`, …). Nothing in the sandbox calls them, and a sandbox that can open a shell into or reset itself gains nothing an operator wants. Granting exactly what is called keeps the set readable.

## Open Questions

- Should runner-facing RPCs (`CreateTaskToken`, `GetRunSpecInputs`, `RegisterWorkspaces`, `ClearWorkspaces`) refuse user callers? A user can mint a task token today and still can under `Org`. A `Key` level (keys only) would close it, but it would also stop a user running a runner with their own login.
- Should keys get a stored role when roles land, so an org can make an admin key, or stay fixed at `member`?
- Should a task token's `UpdateTask` be limited to `name`, the only field `update_my_task` sets? It can set `start` and `auto_archive` today, and still could.
- `CreateGitHubToken` answers `unimplemented` and three sandbox tools call it. Should the RPC, the `github_token` capability and those tools be removed in a follow-up, or is server-side minting coming back?
