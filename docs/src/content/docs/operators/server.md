---
title: Server
description: Run gritz server with PostgreSQL, single sign-on, the GitHub App and Atlassian integrations, and the endpoints it serves.
sidebar:
  order: 2
---

`gritz server` is the control plane: the API, the Web UI, the MCP endpoint and
the webhooks, backed by PostgreSQL. Every flag can also be set with the
environment variable next to it.

```bash
gritz server \
  --db "$GRITZ_DATABASE_URL" \
  --base-url https://gritz.example.com
```

## Core settings

| Flag | Environment variable | Default | |
| --- | --- | --- | --- |
| `--addr`, `-a` | | `:6464` | Address to listen on. |
| `--db`, `-d` | `GRITZ_DATABASE_URL` | | PostgreSQL connection string, such as `postgres://gritz:…@db:5432/gritz`. |
| `--base-url` | `GRITZ_BASE_URL` | | The URL users reach the server at, such as `https://gritz.example.com`, without a trailing slash. |
| `--cors` | `GRITZ_CORS` | off | Permissive CORS headers, for development only. |

The server applies its database migrations itself when it starts. Its job
queue lives in a `river` schema it creates in the same database, so its
database user needs to be allowed to create schemas.

`--base-url` builds every URL the server hands out or registers with a provider:
the login callback (`/auth/callback`), the GitHub and Atlassian OAuth callbacks,
and the MCP and custom webhook URLs shown on **Settings → Organisation**. Set it
to the public URL, behind any TLS-terminating proxy.

The server exports OpenTelemetry traces when `OTEL_EXPORTER_OTLP_ENDPOINT` is
set.

## Authentication

Users sign in with OpenID Connect. The server is built against
[ZITADEL](https://zitadel.com/) and works with other providers that follow the
same code flow.

| Flag | Environment variable | |
| --- | --- | --- |
| `--auth-domain` | `GRITZ_AUTH_DOMAIN` | The OIDC issuer, without `https://`, such as `instance.zitadel.cloud`. |
| `--auth-client-id` | `GRITZ_AUTH_CLIENT_ID` | The OIDC client ID. |
| `--auth-client-secret` | `GRITZ_AUTH_CLIENT_SECRET` | The OIDC client secret. |
| `--auth-scopes` | `GRITZ_AUTH_SCOPES` | Comma-separated scopes requested at login. Defaults to `openid,profile,email,offline_access`. |
| `--auth-skip-nonce-verify` | `GRITZ_AUTH_SKIP_NONCE_VERIFY` | Skip the ID token nonce check, for providers that set a nonce gritz never sent. |
| `--auth-encryption-key` | `GRITZ_AUTH_ENCRYPTION_KEY` | Hex-encoded 32-byte key that encrypts the session cookies and the Web UI sessions stored in the database. Required unless `--no-auth` is set. |
| `--auth-session-max-age` | `GRITZ_AUTH_SESSION_MAX_AGE` | How long a Web UI session lasts after its last sign-in or token refresh. Defaults to `720h` (30 days). Match it to your provider's refresh token idle expiration. |
| `--auth-app-key` | `GRITZ_AUTH_APP_KEY` | Hex-encoded 32-byte Ed25519 seed that signs the tokens gritz issues itself: task tokens and MCP OAuth tokens. |
| `--no-auth` | | Disable sign-in, for development only. |

Register `<base-url>/auth/callback` as the redirect URI, and `<base-url>` as the
post-logout URI, with your provider.

Generate both keys with `openssl rand -hex 32`. Set `--auth-app-key` in
production: without it the server generates a new key on every start, and the
tokens of running tasks and connected MCP clients stop working at each restart.

Web UI sessions are stored in the database, encrypted with
`--auth-encryption-key`, so they survive a restart and work on every replica.
A session expires `--auth-session-max-age` after it was last refreshed, and
the session cookie with it; expired sessions are deleted. Changing
`--auth-encryption-key` signs everyone out.

Amazon Cognito needs `--auth-scopes openid,email,profile`, and
`--auth-skip-nonce-verify` when it federates to another identity provider.

With `--no-auth`, every browser request is served as a single `dev` user, and the
server provisions an admin API key, `xat_dev`, for a local runner. Never expose
such a server.

API keys (`xat_…`), created by users on the **Keys** page, authenticate the CLI,
runners and webhook senders. They work the same with and without SSO.

## GitHub App

The GitHub integration is enabled when `--github-client-id` is set. It needs a
GitHub App: users install it on their repositories so GitHub sends gritz their
events, and sign in with it to link their GitHub accounts. See
[GitHub](/integrations/github/) for what users do with it.

### Create the App

Create a GitHub App under your account's or organisation's **Settings →
Developer settings → GitHub Apps**, with:

- **Callback URL**: `<base-url>/github/callback`, where users land after linking
  their GitHub account. Leave **Request user authorization (OAuth) during
  installation** off.
- **Setup URL**: `<base-url>/ui/github/setup`, where users land after installing
  the App, to link the installation to their gritz organisation. Turn on
  **Redirect on update** so changing an installation's repositories lands there
  too.
- **Webhook**: active, with the URL `<base-url>/webhook/github` and a secret,
  such as one from `openssl rand -hex 32`. gritz refuses deliveries whose
  signature doesn't match it.
- **Permissions**:

  | Permission | Access | Used for |
  | --- | --- | --- |
  | Repository → Issues | Read and write | Issue and issue comment events, and reacting to them. |
  | Repository → Pull requests | Read and write | Pull request, review and review comment events, and reacting to them. |
  | Repository → Contents | Read | Push events. |
  | Repository → Checks | Read | Check run events. |
  | Organization → Members | Read | Checking that a user linking an installation is a member of its GitHub organisation. |

- **Subscribe to events**: **Issues**, **Issue comment**, **Pull request**,
  **Pull request review**, **Pull request review comment**, **Push** and
  **Check run**. GitHub
  sends `installation` events to every App without a subscription; gritz uses
  them to unlink an installation when it is uninstalled.
- **Where can this GitHub App be installed?**: **Any account**, unless only your
  own account or organisation will use it.

Then generate a private key on the App's page.

When you add a permission to an existing App, each installation's owner has to
accept it on GitHub before the App receives the events that need it.

### Configure the server

| Flag | Environment variable | |
| --- | --- | --- |
| `--github-app-id` | `GRITZ_GITHUB_APP_ID` | The App ID. |
| `--github-app-slug` | `GRITZ_GITHUB_APP_SLUG` | The App's slug, used to build its install URL. |
| `--github-client-id` | `GRITZ_GITHUB_CLIENT_ID` | The App's OAuth client ID. |
| `--github-client-secret` | `GRITZ_GITHUB_CLIENT_SECRET` | The App's OAuth client secret. |
| `--github-webhook-secret` | `GRITZ_GITHUB_WEBHOOK_SECRET` | The App's webhook secret. |
| `--github-private-key` | `GRITZ_GITHUB_APP_PRIVATE_KEY` | The App's private key, as PEM content rather than a path. |

The App ID, client ID and slug are on the App's page: the slug is the last part
of its public URL, `https://github.com/apps/<slug>`. Without a slug, users have
no **Install** button for the GitHub App and can only link an existing installation by
its ID. The server checks the App ID and private key when it starts, and fails
to start if either is invalid.

The App reacts to events and checks memberships as itself. Agents don't get
access to GitHub through it yet; see
[`capabilities`](/operators/workspaces-yaml/#capabilities).

## Atlassian

The Jira integration is enabled when `--atlassian-client-id` is set. Create an
OAuth 2.0 app in the Atlassian developer console with the callback URL
`<base-url>/atlassian/callback`:

| Flag | Environment variable | |
| --- | --- | --- |
| `--atlassian-client-id` | `GRITZ_ATLASSIAN_CLIENT_ID` | The OAuth client ID. |
| `--atlassian-client-secret` | `GRITZ_ATLASSIAN_CLIENT_SECRET` | The OAuth client secret. |

Jira webhooks are received at `<base-url>/webhook/atlassian?org=<org-id>`, one
URL per organisation.

## Background jobs

| Flag | Environment variable | Default | |
| --- | --- | --- | --- |
| `--jobs-workers` | `GRITZ_JOBS_WORKERS` | `10` | The most jobs each replica works at once in each of the event routing and GitHub reaction queues. |
| `--archive-poll` | `GRITZ_ARCHIVE_POLL` | `0` (off) | How often to archive tasks past their auto-archive deadline. |
| `--archive-batch` | `GRITZ_ARCHIVE_BATCH` | `100` | The most tasks archived per tick. |
| `--schedule-poll` | `GRITZ_SCHEDULE_POLL` | `10s` | How often to fire due schedules. `0` turns schedules off. |
| `--schedule-batch` | `GRITZ_SCHEDULE_BATCH` | `100` | The most schedules fired per tick. |

Webhook deliveries from GitHub, Jira, PagerDuty and custom events are answered
`202 Accepted` once the event is queued in the database, and routed by a
background job right after; a delivery that fails to route is retried. The
archiver and the scheduler run as background jobs too, one at a time across
every replica.

Auto-archive only happens when `--archive-poll` is set, for example to `1m`.
Archiving a task makes its runner destroy the task's sandbox.

## Limits

| Flag | Environment variable | Default | |
| --- | --- | --- | --- |
| `--max-orgs-per-user` | `GRITZ_MAX_ORGS_PER_USER` | `20` | The most organisations a user can belong to. Deleted organisations don't count. |

A user at the limit can't create an organisation or be added to one. A lower
limit doesn't remove anyone's existing memberships.

## Endpoints

| Path | |
| --- | --- |
| `/ui/` | The Web UI. `/` redirects here. |
| `/healthz` | `200 ok` when the database answers, `503` otherwise. Unauthenticated, for load balancer checks. |
| `/auth/` | Login, callback and logout. |
| `/mcp` | The user-facing MCP server, for Claude Code, Cursor and other MCP clients. See [MCP](/integrations/mcp/). |
| `/.well-known/oauth-authorization-server`, `/.well-known/oauth-protected-resource`, `/oauth/register`, `/oauth/authorize`, `/oauth/token` | OAuth for MCP clients that connect to `/mcp`, with dynamic client registration. |
| `/events` | The notification stream that runners and `gritz notify` hold open. |
| `/webhook/github`, `/webhook/atlassian` | GitHub and Jira webhooks, when those integrations are enabled. |
| `/a2a/<org-id>/<agent-id>`, `/a2a/<org-id>/<agent-id>/.well-known/agent-card.json` | The A2A endpoint of an agent published over A2A, authenticated with an API key or an OAuth token, and its public agent card. See [A2A](/integrations/a2a/). |
| `/webhook/custom` | Custom events, authenticated with an API key. See [Custom events](/integrations/custom-events/). |
| `/webhook/pagerduty` | PagerDuty webhooks, always enabled. Each organisation adds its subscriptions' signing secrets; see [PagerDuty](/integrations/pagerduty/). |
| `/github/login`, `/github/callback`, `/atlassian/login`, `/atlassian/callback` | Account linking. |
| `/shell/driver`, `/shell/attach` | WebSocket relay for `gritz shell`: the driver dials one leg, the operator's terminal the other. |

The API itself is served over Connect RPC, under `/gritz.v1.GritzService/`.

Put the server behind a proxy that terminates TLS, passes WebSocket upgrades
through, and allows long-lived streaming responses: the notification stream and
`gritz shell` sessions stay open for as long as they are in use.
