---
title: Rename event and link URL to URI
description: An event's and a link's resource address is called a URL and must be an absolute http(s) URL, so a custom event can't name a resource that has no web address, such as a URN or an internal identifier.
---

Issue: https://github.com/gritzapp/gritz/issues/2472

## Problem

Every event names the resource it is about, and every link names the resource
it subscribes to. That address is the routing key: a link receives an event when
the event's canonical address equals the link's, and triggers yield to claims
held on it. Today it is called a URL on every surface (the custom webhook
envelope, the `url` attr that conditions match on, the proto, the store, the MCP
tools), and `model.EventTypeDef.ValidateEvent` requires an absolute `http` or
`https` URL with a host.

GitHub and Jira events do name web pages, but custom events often don't. An
alert is `urn:alertmanager:fingerprint:3f2a…`, a deployment is
`deploy://checkout-api/2026-11-30T14:00Z`, a ticket in an internal system is
`acme-ticket:4211`, or just `alert-4211`. To use one of these today a sender has to invent a fake
`https://` URL, and that URL then shows up as a hyperlink to nowhere in the web
UI and in the agent's brief.

The address is an identifier first and a web page only sometimes. It should be
called a URI, and a custom event should be able to send any identifier.

## Design

### Summary

- The resource address of an event and of a link is renamed from `url` to `uri`
  on every surface below, outright, with no aliases. The one exception is the
  custom webhook envelope, which keeps accepting `url` as an alias of `uri`
  (see [The envelope's `url` alias](#the-envelopes-url-alias)).
- An event's or link's URI is **any non-empty string**. There is no scheme or
  host check, and no well-formedness check.
- The `custom.url` link type becomes `custom.uri`, still the identity: it uses
  the URI exactly as sent and accepts anything.
- The GitHub and Jira link types don't change: their canonicalisers only accept
  their own `https` URLs, so any other value is simply not one of their
  resources.
- Anything that renders the URI as a hyperlink does so only for `http` and
  `https`; every other URI is shown as text.
- Stored data is carried over by Postgres migrations: the `task_links.url`
  column, the `url` key of external and link event payloads, conditions on the
  `url` attr in agents' triggers and link kinds, the `url` attr and `custom.url`
  link type in orgs' custom event types, `custom.url` link kinds in agents, and
  the kind name of links and triggers that inherited it.

**Not renamed:** an instruction's `url` (`Instruction.url`,
`InstructionPayload.url`). It is where a person gave the instruction, a page the
agent replies on, not a routing key, and it stays an http(s) URL. The task's own
`url`, `badge_url`, the org's `*_webhook_url` fields and `mcp_url` are web
addresses and are not touched either.

### What a URI is

A URI is any non-empty string. `ValidateEvent` drops the parse, scheme and host
check and keeps only the emptiness check:

- Empty: `uri is required`.
- Anything else passes: `https://alerts.example.com/4211`, `urn:x:y`,
  `deploy://checkout-api/42`, `acme-ticket:4211`, `alert-4211`.

There is no URI validator. gritz never parses the value as a URI; it
compares it for equality, hands it to the link types' canonicalisers, matches
conditions on it as a string, and shows it. None of those needs it to be
well-formed, so a format rule would only reject senders whose identifiers don't
happen to look like RFC 3986 URIs. "URI" names what the value is for, an
identifier of the resource, not a syntax gritz enforces.

`ValidateEvent` is source-agnostic and stays that way: `TestEvent` on a GitHub
type accepts `urn:x` too. Such an event names no GitHub resource, so no link
type accepts it and it reaches no subscribed link; triggers still match on its
attrs. That is the same outcome as a GitHub type tested with
`https://example.com` today, and real GitHub and Jira webhooks only ever produce
their own `https` URLs.

### Canonicalisation

`model.LinkTypeDef.Canonical` keeps its signature and contract, with "URL"
replaced by "URI" in its doc comment: it returns the resource's canonical URI,
and false if `raw` isn't one of its resources. `SchemaRegistry.CanonicalURL`
becomes `CanonicalURI`.

| Link type | Canonical | Change |
| --- | --- | --- |
| `github.issue`, `github.pr`, `github.workflow_run` | `githubx.Canonical*`: parses `raw`, requires host `github.com`/`api.github.com` and a matching path, returns `https://github.com/…` | None. A value that isn't a GitHub URL (a URN, or one that doesn't parse) returns false. |
| `jira.issue` | `atlassian.CanonicalIssue`: requires a `*.atlassian.net` host | None, for the same reason. |
| `custom.url` → `custom.uri` | `raw, true` for any string | Renamed only; still the identity. |

`custom.uri` uses the URI **byte for byte**, as `custom.url` does today, and
`CreateLink` with a `custom.uri` kind accepts exactly what it accepts with a
`custom.url` kind today. It does not apply RFC 3986 §6 normalisation
(lowercasing the scheme and an http host, removing default ports, resolving dot
segments, percent-encoding case): the value need not be a URI in the RFC sense
at all, normalisation rules are scheme-specific, and normalising http URIs would
change the key of links already stored. The documented contract ("every event
about the same resource must send the same URI") stays as it is.

Because any string is accepted, a link or a custom event can carry
`javascript:alert(1)`. Rendering, below, is what keeps it inert.

### Matching events to links

Nothing changes in how matching works. The router computes the event's canonical
URI per org with `CanonicalURI`, looks up `task_links` rows whose `uri` equals it
(`FindSubscribedLinks`, still served by `idx_task_links_subscribed`), and checks
claims on the same rows. The key is an opaque string compared for equality: a
URN or any other identifier matches exactly when the link was created with the
same string, which `custom.uri` guarantees by storing it as sent.

The `uri` attr (the derived view `InputEvent.Attr("uri")`, formerly `url`) is
the raw `InputEvent.URI`, as `url` is today. The `prefix`, `contains`, `equals`
and `glob` ops work on any string; a `glob` such as `urn:alert:**` works
because doublestar treats `:` as an ordinary character.

### Rendering

**Web UI.** A new helper in `webui/src/lib/uri.ts`:

```ts
// webHref returns uri when it is an absolute http or https URL, the only URIs
// the UI renders as hyperlinks, and undefined otherwise.
export function webHref(uri: string): string | undefined
```

Every place that puts an event's or a link's address in an `href` calls it and
renders the URI as plain, selectable, monospace text when it returns
`undefined`:

- `components/task-links.tsx` (the link row's `<a href={link.url}>`)
- `components/task-timeline.tsx` (`SourceLink`, the link event's `<a>`)
- `routes/events.$id.tsx` (the header link and the URL field, relabelled "URI")
- `routes/events.index.tsx` (the row's link)

`lib/timeline.ts`'s `sourceFromUrl` and `linkTypeFromUrl` become `sourceFromUri`
and `linkTypeFromUri`. They already go through `new URL()` inside a `try` and
fall back to `'other'`/`''`, so a URN gets the generic icon and needs no other
change. `components/external-source.tsx` follows the rename.

**Agents.** The agent sees the URI as text and never follows a hyperlink, so
nothing is filtered:

- `agentprompt` labels it `URI:` instead of `URL:` on external events, and the
  link block prints it unchanged.
- `PROMPT.md`'s "respond on the platform from the most recent instruction or
  event url" becomes "…from the most recent instruction's URL or event's URI,
  when it is a web address". A `urn:` event leaves the agent to report through
  `report` instead, which is what it does today when there is nowhere to reply.

**Notifications.** The `ChannelMessage` strings in `eventrouter` embed the URI in
text only; they need only the field rename.

### The envelope's `url` alias

The custom webhook is called by external systems we don't control, so it is the
one surface where the old name keeps working. `customserver.Envelope` gets a
`uri` field and keeps `url`:

```go
type Envelope struct {
	Type        string              `json:"type"`
	Description string              `json:"description"`
	Body        string              `json:"body"`
	URI         string              `json:"uri"`
	// URL is an alias of URI accepted from senders that predate the rename.
	URL         string              `json:"url,omitempty"`
	Attrs       map[string][]string `json:"attrs"`
	Details     map[string]string   `json:"details"`
}
```

`ServeHTTP` resolves the address before validation:

| `uri` | `url` | Result |
| --- | --- | --- |
| set | empty or absent | `uri` is used. |
| empty or absent | set | `url` is used, exactly as if it had been sent as `uri`. |
| set | set | `400 send the resource URI as "uri" or its alias "url", not both`, even when the two are equal. |
| empty or absent | empty or absent | `400 uri is required`. |

Rejecting both, rather than preferring one or accepting equal values, means a
sender never has two places to keep in sync and never has a silently ignored
field. Since the server switches over in a single deploy, no sender needs to
send both to bridge versions. An empty string counts as absent, as it does for
`url` today (`json.Decoder` can't tell them apart into a `string`, and an empty
URI is never valid anyway).

After resolution every error names `uri`, whichever field was sent:
`uri is required`, and `attr "uri" must be sent as the envelope's "uri"
field`. `attrs.url` is no longer reserved: after the migration
no type declares a `url` attr, so `attrs: {"url": […]}` gets the ordinary
`attr "url" not declared by event type "…"`.

The structured log line in `ServeHTTP` logs `uri`, plus `alias: true` when the
sender used `url`, so we can see who still sends it.

### Affected surfaces

#### Proto (`proto/gritz/v1/gritz.proto`)

Fields are renamed and keep their numbers, so the binary encoding is unchanged:

| Message | Field |
| --- | --- |
| `TaskLink` | `string url = 4` → `string uri = 4`; the claim comment says "on its URI" |
| `CreateLinkRequest` | `string url = 3` → `string uri = 3`; doc comment |
| `ExternalPayload` | `string url = 2` → `string uri = 2` |
| `LinkPayload` | `string url = 3` → `string uri = 3` |
| `TestEventRequest` | `string url = 8` → `string uri = 8`; doc comment: "the event's resource URI", and the error list says "a missing uri" instead of "a missing or non-absolute http(s) url" |
| `EventTypeDef.link_types` | comment: `custom.uri` |

The proto JSON names change (`url` → `uri`), which only the web UI and the MCP
servers' `ProtoJSONResult` output see; both ship with the server. Generated code
in `internal/proto/` and `webui/src/gen/` is regenerated by `mise run generate`.

Because field numbers are kept, the runner's SQLite replica
(`runnerstore`'s `events.event`, a protobuf-encoded `gritz.v1.Event`) decodes
unchanged and needs **no SQLite migration**, and a runner or driver mid-deploy
decodes events from a server on either side of the rename.

#### Go model (`internal/model`)

| Type | Change |
| --- | --- |
| `Link` | `URL string \`json:"url"\`` → `URI string \`json:"uri"\``; comments |
| `ExternalPayload` | `URL` → `URI`, JSON `uri` |
| `LinkPayload` | `URL` → `URI`, JSON `uri` |
| `EventTypeDef` | `ValidateEvent(rawURL, …)` → `ValidateEvent(uri, …)`, checks only that `uri` is non-empty, reserves `body` and `uri`; comments on `Attrs`, `LinkTypes` |
| `LinkTypeDef` | `Canonical` comment |

`ExternalPayload` and `LinkPayload` are the JSON stored in `events.payload`, so
their tag change ships with the payload migration.

#### Store (`internal/store`)

- `task_links.url` → `task_links.uri`; `queries/link.sql` (`CreateLink`,
  `ListLinksByTask`, `FindSubscribedLinks`'s `sqlc.arg(url)` → `sqlc.arg(uri)`),
  regenerated `sqlc/link.sql.go`, `link.go`.
- `events.payload` rows of type `external` and `link`: key `url` → `uri`.
- `agents.triggers`, `agents.links`, `orgs.custom_event_types`: see
  [Migrations](#migrations).
- `teststore` follows the field rename.

#### eventrouter (`internal/server/eventrouter`)

- `InputEvent.URL` → `URI`; `Attr("uri")` replaces `Attr("url")`.
- `SchemaRegistry.CanonicalURL` → `CanonicalURI`.
- `ValidateCustomEventTypes` requires the derived `body` and `uri` attrs.
- `Route`'s empty check, `create`'s trigger link, the external payloads it writes,
  the notification strings, local variable names (`url`, `urls`, `orgsByURL`).

#### customserver (`internal/server/customserver`)

- `Envelope` as above; `ServeHTTP` alias resolution, validation, log line.
- `LinkTypeURL = "custom.url"` → `LinkTypeURI = "custom.uri"`, label
  `Custom: URI`; `Canonical` stays the identity.

#### githubserver and atlassianserver

- Every registered event type's attr `Key: "url"` → `Key: "uri"` (9 in
  `githubserver/schema.go`, 5 in `atlassianserver/schema.go`). Their labels
  ("Comment URL", "PR URL", …) and placeholders stay: GitHub and Jira values are
  web URLs.
- `InputEvent.URL` → `URI` where the webhooks build events; their log lines log
  `uri`.

#### apiserver (`internal/server/apiserver`)

- `link.go`: `subscribeLink` canonicalises `link.URI`; error text.
- `event_types.go`: `TestEvent` reads `req.Uri`, error text and comment.

#### mcpserver (`internal/server/mcpserver`, also `gritz mcp`)

| Tool | Change |
| --- | --- |
| `test_event` | input `url` → `uri`; description "The URI of the resource the event is about, such as its web URL…"; attrs description "Not \"body\" or \"uri\"." |
| `create_link` | input `url` → `uri` ("The resource's URI") |
| `list_events` | summary field `url` → `uri` |
| `get_task` | link summary field `url` → `uri` |
| `set_custom_event_types` and related descriptions | mention `uri` and `custom.uri` |

#### agentmcp (`internal/runner/agentmcp`)

- `create_link` input `url` → `uri`, description "URI of the external
  resource; a web URL for GitHub and Jira kinds"; its result text.
- `get_my_task` renders links and events through `agentprompt`, covered above.

#### CLI (`internal/command`)

No command takes or prints an event's or link's address: `gritz task` doesn't
create links, and `gritz tool github-mcp --url` is the upstream GitHub MCP endpoint, unrelated.
`gritz mcp` exposes mcpserver's tools and inherits their rename.

#### Web UI (`webui/`)

- Regenerated `gen/gritz/v1/gritz_pb.ts`; every `.url` read of a `TaskLink`,
  `ExternalPayload` or `LinkPayload` becomes `.uri`.
- `webHref` and the four rendering sites above.
- `lib/custom-event-types.ts`: `PINNED_ATTR_KEYS = ['body', 'uri']`, the pinned
  attr def (`key: 'uri'`, label `URI`, help "Matched against the event URI."),
  and the JSON Schema it builds for the envelope: `required: ['type', 'uri']`,
  `uri: { type: 'string', minLength: 1 }`, dropping today's `format: 'uri'` so
  the schema accepts what the server accepts. The alias is not in the schema: it documents what senders should send.
- `components/custom-event-type-form.tsx`: hint "body and uri come from every
  event…".
- `components/test-event-form.tsx`: the derived attr is `uri`, sent as `req.uri`.
- The agent editor reads attrs and link types from `GetEventTypes`, so condition
  rows and the link type select pick up `uri` and `Custom: URI` with no change.

#### Docs (`docs/src/content/docs/`)

Per `CLAUDE.md`, the push-triggered docs agent updates the user docs after each
slice lands. The pages that describe the address are:

- `reference/custom-event-envelope`: field table, the `url` section (becomes
  `uri`, documenting the alias and the both-sent error), status codes.
- `integrations/custom-events`: setup steps, `custom.uri`, "The URI is the
  subscription key", which can now recommend a URN when there's no web page.
- `reference/event-types`: the derived `uri` attr, the `custom.uri` link type.
- `concepts/events-and-links`, `concepts/agents`: matching on the event's URI.
- `integrations/github`, `integrations/jira`: conditions on the `uri` attr.
- `integrations/mcp`, `using/agent-tools`: tool inputs.
- `reference/api` embeds the proto and picks up its comments.

### Migrations

All three are Postgres migrations in `internal/store/sql/migrations/`, each
shipped in the slice whose code reads the new shape. SQLite needs none (see
[Proto](#proto-protogritzv1gritzproto)).

**`20261208000001_link_event_uri.sql`** (slice 2):

```sql
-- migrate:up

-- A link's and an event's resource address is a URI.
ALTER TABLE task_links RENAME COLUMN url TO uri;

UPDATE events
SET payload = (payload - 'url') || jsonb_build_object('uri', payload->'url')
WHERE type IN ('external', 'link') AND payload ? 'url';

-- migrate:down

UPDATE events
SET payload = (payload - 'uri') || jsonb_build_object('url', payload->'uri')
WHERE type IN ('external', 'link') AND payload ? 'uri';

ALTER TABLE task_links RENAME COLUMN uri TO url;
```

`idx_task_links_subscribed` follows the column rename; its name doesn't mention
the column and is kept.

**`20261209000001_uri_attr.sql`** (slice 3) renames the derived attr wherever it
is stored: conditions in `agents.triggers[*].conditions` and
`agents.links[*].events[*].conditions` (every event type has the attr, so every
condition on `url` is on the derived one), and the attr defs of
`orgs.custom_event_types[*].attrs`. Soft-deleted agents are rewritten too, so the
table holds one shape.

```sql
-- migrate:up

-- An org's custom type may already declare its own attr named "uri", which
-- would collide with the renamed derived attr. Stop rather than guess.
DO $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM orgs o,
      jsonb_array_elements(o.custom_event_types) t,
      jsonb_array_elements(COALESCE(t->'attrs', '[]')) a
    WHERE a->>'key' = 'uri'
  ) THEN
    RAISE EXCEPTION 'a custom event type declares an attr "uri"; rename it before migrating';
  END IF;
END $$;

-- rename_attr rewrites "attr": "url" to "attr": "uri" in a conditions array.
CREATE FUNCTION pg_temp.rename_attr(conds jsonb, old text, new text) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
  SELECT COALESCE(jsonb_agg(
    CASE WHEN c->>'attr' = old THEN jsonb_set(c, '{attr}', to_jsonb(new)) ELSE c END
    ORDER BY i), '[]')
  FROM jsonb_array_elements(conds) WITH ORDINALITY AS e(c, i)
$$;

UPDATE agents SET triggers = (
  SELECT COALESCE(jsonb_agg(
    CASE WHEN t ? 'conditions'
      THEN jsonb_set(t, '{conditions}', pg_temp.rename_attr(t->'conditions', 'url', 'uri'))
      ELSE t END
    ORDER BY i), '[]')
  FROM jsonb_array_elements(triggers) WITH ORDINALITY AS e(t, i)
);

UPDATE agents SET links = (
  SELECT COALESCE(jsonb_agg(
    CASE WHEN l ? 'events' THEN jsonb_set(l, '{events}', (
      SELECT jsonb_agg(
        CASE WHEN ev ? 'conditions'
          THEN jsonb_set(ev, '{conditions}', pg_temp.rename_attr(ev->'conditions', 'url', 'uri'))
          ELSE ev END
        ORDER BY j)
      FROM jsonb_array_elements(l->'events') WITH ORDINALITY AS f(ev, j)))
    ELSE l END
    ORDER BY i), '[]')
  FROM jsonb_array_elements(links) WITH ORDINALITY AS e(l, i)
);

-- The pinned attr def the web form writes is {"key": "url", "label": "URL",
-- "help": "Matched against the event URL."}; its copy is updated only where it
-- is still that default.
UPDATE orgs SET custom_event_types = (
  SELECT COALESCE(jsonb_agg(
    jsonb_set(t, '{attrs}', (
      SELECT jsonb_agg(
        CASE WHEN a->>'key' = 'url' THEN
          a || jsonb_build_object('key', 'uri')
            || CASE WHEN a->>'label' = 'URL' THEN '{"label": "URI"}' ELSE '{}' END::jsonb
            || CASE WHEN a->>'help' = 'Matched against the event URL.'
                 THEN '{"help": "Matched against the event URI."}' ELSE '{}' END::jsonb
        ELSE a END
        ORDER BY j)
      FROM jsonb_array_elements(t->'attrs') WITH ORDINALITY AS f(a, j)))
    ORDER BY i), '[]')
  FROM jsonb_array_elements(custom_event_types) WITH ORDINALITY AS e(t, i)
)
WHERE custom_event_types <> '[]';

-- migrate:down
-- The same statements with 'uri' and 'url' swapped (and the copy reversed),
-- without the collision check.
```

Every custom type declares `attrs` (the derived pair is required), so the
`jsonb_set` on `{attrs}` always has an array to rewrite.

**`20261210000001_custom_uri_link_type.sql`** (slice 4) renames the link type.
`AgentLink.Name()` falls back to `Type` when `Kind` is empty, so a `custom.url`
entry without an explicit kind is also a kind named `custom.url`: triggers name
it in `link`, and its tasks' `task_links.kind` holds it. The migration renames
that implicit kind with its type, and leaves an explicit `kind: "custom.url"`
(a name the user chose) alone:

```sql
-- migrate:up

-- Links of an implicit custom.url kind, before the agents they're checked against change.
UPDATE task_links tl SET kind = 'custom.uri'
FROM tasks t, agents a
WHERE tl.task_id = t.id AND t.agent_id = a.id AND tl.kind = 'custom.url'
  AND EXISTS (
    SELECT 1 FROM jsonb_array_elements(a.links) l
    WHERE l->>'type' = 'custom.url' AND COALESCE(l->>'kind', '') = ''
  );

-- Triggers naming an implicit custom.url kind of their agent.
UPDATE agents a SET triggers = (
  SELECT jsonb_agg(
    CASE WHEN t->>'link' = 'custom.url' THEN jsonb_set(t, '{link}', '"custom.uri"') ELSE t END
    ORDER BY i)
  FROM jsonb_array_elements(a.triggers) WITH ORDINALITY AS e(t, i)
)
WHERE EXISTS (
  SELECT 1 FROM jsonb_array_elements(a.links) l
  WHERE l->>'type' = 'custom.url' AND COALESCE(l->>'kind', '') = ''
) AND a.triggers @> '[{"link": "custom.url"}]';

-- The link kinds themselves.
UPDATE agents SET links = (
  SELECT jsonb_agg(
    CASE WHEN l->>'type' = 'custom.url' THEN jsonb_set(l, '{type}', '"custom.uri"') ELSE l END
    ORDER BY i)
  FROM jsonb_array_elements(links) WITH ORDINALITY AS e(l, i)
)
WHERE links @> '[{"type": "custom.url"}]';

-- Custom event types that declare the link type.
UPDATE orgs SET custom_event_types = (
  SELECT jsonb_agg(
    CASE WHEN t->'link_types' ? 'custom.url'
      THEN jsonb_set(t, '{link_types}', (
        SELECT jsonb_agg(CASE WHEN n = 'custom.url' THEN 'custom.uri' ELSE n END ORDER BY j)
        FROM jsonb_array_elements_text(t->'link_types') WITH ORDINALITY AS f(n, j)))
      ELSE t END
    ORDER BY i)
  FROM jsonb_array_elements(custom_event_types) WITH ORDINALITY AS e(t, i)
)
WHERE custom_event_types @> '[{"link_types": ["custom.url"]}]';

-- migrate:down
-- The same statements with 'custom.uri' and 'custom.url' swapped.
```

Link event payloads (`LinkPayload.kind`) keep `custom.url` for links created
before the migration: they are history, and the timeline shows the kind as text.

Agents that are running with `custom.url` in their brief and call `create_link`
with it get the existing `unknown link kind` error, which lists `custom.uri`;
that is the recovery path `CreateLink` already provides.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

// ValidateEvent checks an event of this type: uri must be non-empty, and
// every attr must be declared by the type other than the derived body and uri.
func (def EventTypeDef) ValidateEvent(uri string, attrs map[string][]string) error // param renamed

type Link struct {
	URI string `json:"uri"` // renamed from URL
	// ...
}

type ExternalPayload struct {
	URI string `json:"uri"` // renamed from URL
	// ...
}

type LinkPayload struct {
	URI string `json:"uri"` // renamed from URL
	// ...
}
```

```go
package eventrouter // github.com/gritzapp/gritz/internal/server/eventrouter

type InputEvent struct {
	URI string // renamed from URL; the event's resource URI, the derived "uri" attr
	// ...
}

// CanonicalURI returns the canonical URI of an event of type def at raw: that
// of the first of def's link types that accepts raw, and false if none does.
func (r *SchemaRegistry) CanonicalURI(def model.EventTypeDef, raw string) (string, bool) // renamed from CanonicalURL
```

```go
package customserver // github.com/gritzapp/gritz/internal/server/customserver

// Envelope is the JSON body of a custom event submission.
type Envelope struct {
	URI string `json:"uri"` // new
	// URL is an alias of URI; sending both is an error.
	URL string `json:"url,omitempty"`
	// ...
}

// LinkTypeURI is the link type a custom event type may declare: the resource
// is whatever the event's URI names, used as sent. // renamed from LinkTypeURL
const LinkTypeURI = "custom.uri"
```

```go
package store // github.com/gritzapp/gritz/internal/store

// FindSubscribedLinks returns the subscribed links on uri in orgIDs' unarchived tasks.
func (s *Store) FindSubscribedLinks(ctx context.Context, tx *sql.Tx, uri string, orgIDs []int64) ([]SubscribedLink, error) // param renamed
```

**How it fits:** the webhook handlers and `TestEvent` build an
`eventrouter.InputEvent` with `URI`; `customserver` and `TestEvent` check it with
`EventTypeDef.ValidateEvent`, which only requires it to be non-empty. The router passes it to
`CanonicalURI` and then `FindSubscribedLinks`. `apiserver.subscribeLink` runs a
`CreateLink` request's `uri` through the kind's `LinkTypeDef.Canonical`, which
for `custom.uri` is the identity.

## Implementation Plan

Each slice is one PR that merges to master on its own, ships in the next
release with the server, runner and driver together, and leaves everything
working. Slices 2–6 are renames in one layer each; only slice 7 changes what is
accepted, and only for events: links already accept any string.

1. **Render only web URIs as links** — Delivers: `webHref` in
   `webui/src/lib/uri.ts` and its use in `task-links.tsx`, `task-timeline.tsx`,
   `events.$id.tsx`, `events.index.tsx`; a non-http(s) address renders as text.
   Today that only affects `custom.url` links created with a non-URL, which
   `CreateLink` already accepts. Depends on: nothing. Verifiable by: a
   `webHref` unit test (`https:`, `http:`, `urn:`, `javascript:`, garbage) and
   the task page of a task with a `custom.url` link to `urn:x:1` showing text.
2. **Store and model: `url` → `uri`** — Delivers: migration
   `20261208000001_link_event_uri.sql`; `model.Link`, `ExternalPayload`,
   `LinkPayload` fields and JSON tags; `link.sql` and sqlc; every Go caller of
   the model fields. Proto is unchanged; the `Proto()`/`FromProto` mappers map
   `URI` to the still-named `Url`. Depends on: nothing. Verifiable by: the
   migration running up and down on a database with external and link events;
   store tests for links and events; e2e link and event tests passing unchanged.
3. **The `uri` attr** — Delivers: migration `20261209000001_uri_attr.sql`; attr
   keys in `githubserver` and `atlassianserver` schemas; `InputEvent.Attr("uri")`;
   `ValidateCustomEventTypes` and `ValidateEvent` reserve `uri`; web UI pinned
   attr (`custom-event-types.ts`, the form hint, `test-event-form.tsx`'s attr key,
   still sent as `req.url`); the envelope keeps `url` as its only field.
   Depends on: nothing (orthogonal to 2). Verifiable by: the migration up and
   down against agents with triggers and link-kind conditions on `url` and a
   custom type declaring it, and aborting on a custom `uri` attr; eventrouter
   tests matching on `uri`; an e2e test saving an agent with a `uri` condition.
4. **The `custom.uri` link type** — Delivers: migration
   `20261210000001_custom_uri_link_type.sql`; `LinkTypeURI`, label
   `Custom: URI`; `Canonical` still the identity. Depends on: (3), only so the
   migrations apply in a fixed order to the same JSON. Verifiable by: the
   migration on an agent with an implicit and one with an explicit `custom.url`
   kind (implicit kind, trigger links and task links renamed; explicit kind
   kept); e2e custom-event routing tests with `custom.uri`.
5. **Proto, RPCs and MCP tools** — Delivers: the field renames in `gritz.proto`
   and regenerated code; `InputEvent.URI`, `CanonicalURI`; `apiserver`
   `CreateLink`/`TestEvent`; mcpserver `test_event`, `create_link`,
   `list_events`, `get_task`; agentmcp `create_link`; `agentprompt` `URI:` label;
   web UI `.uri` reads and `req.uri`. Validation still requires an absolute
   http(s) URL. Depends
   on: (2), (3), (4). Verifiable by: `buf breaking` reporting only JSON-name
   changes (no wire change); a runner replica created before the slice still
   decoding its events; e2e and webui tests.
6. **Envelope `uri` with the `url` alias** — Delivers: `Envelope.URI`, the alias
   resolution table, `uri` in error messages and the log line; the web UI's
   envelope JSON Schema uses `uri`. Depends on: (5). Verifiable by: customserver
   tests for each row of the table; an e2e test posting with `url` routing like
   one with `uri`.
7. **Accept any non-empty URI** — Delivers: `ValidateEvent` (webhook and
   `TestEvent`) drops the scheme and host check and keeps only
   `uri is required`; the `must be an absolute http or https URL` error is
   removed; `PROMPT.md`'s reply sentence; proto comments and MCP tool
   descriptions that mentioned an absolute http(s) URL; the web UI's envelope
   JSON Schema drops `format: 'uri'`. `custom.uri` and `CreateLink` are
   untouched. Depends on: (1), (6). Verifiable by: `ValidateEvent` tests (empty
   rejected; `urn:alert:42`, `alert-42` and `https://…` accepted); an e2e test
   where a custom event with `urn:alert:42` creates a task with a `custom.uri`
   link, a second event with the same URN wakes it, and the task page shows the
   URN as text.

The docs agent updates the user pages after slices 3, 4, 5 (MCP tools), 6 and 7;
nothing in the plan edits `docs/` beyond this proposal.

## Trade-offs

- **Keep the name `url` and only relax validation.** Smallest change, but every
  surface would keep calling a URN a URL, and the issue asks for the rename.
- **Accept the alias on every surface, or for a deprecation period.** `CLAUDE.md`
  rules out compatibility paths, and every other caller (web UI, MCP tools,
  runner, driver) ships with the server. Only webhook senders are outside our
  release, so only the envelope keeps `url`, permanently.
- **Both `uri` and `url` sent: prefer `uri`, or accept them when equal.**
  Preferring one silently ignores a field the sender set; accepting equal values
  invites senders to send both forever. Rejecting is the only rule with one
  place for the value. The cost is a 400 for a sender that sends both, which no
  sender has a reason to do.
- **Require an absolute URI (RFC 3986: a scheme, and a host for http(s)).**
  Would catch a sender that sends a relative path by mistake, but nothing in
  gritz parses the value: it is compared, canonicalised by link types that
  already reject what they don't recognise, matched as a string and displayed.
  A syntax rule would only turn away identifiers like `alert-4211`, and would
  have made `custom.uri` and `CreateLink` start rejecting links they accept
  today. Any non-empty string it is.
- **Restrict schemes (an allowlist, or `urn:` only).** Rejected for the same
  reason, more so: senders pick identifiers we don't know about. Safety is
  handled where it matters, at rendering, by linking only http(s).
- **Normalise URIs (RFC 3986 §6) in `custom.uri`.** Would forgive
  `HTTPS://Example.com` against `https://example.com`, but the value needn't be
  an RFC URI, normalisation is scheme-specific, it would change keys of stored
  links, and it would make the documented "send the same string" rule fuzzy.
  Byte-for-byte stays.
- **Keep the http(s) check for built-in sources.** Their webhooks never produce
  anything else, so the only effect would be on `TestEvent`, where a separate
  rule per source adds a branch for no user benefit.
- **One migration for everything.** Fewer files, but it would tie the column
  rename, attr rename and link-type rename into one PR across most of the
  codebase. Separate migrations let each slice carry the data change its code
  needs.
- **Rename `Instruction.url` too.** It is a reply address, always a web page, and
  not a routing key; renaming it would widen the change without making anything
  more accurate.

## Open Questions

- **A custom `uri` attr.** Migration 3 aborts if an org's custom type already
  declares an attr named `uri`. Before slice 3 ships we should check production
  (`SELECT … WHERE a->>'key' = 'uri'`, as in the migration); if any exist, rename
  that attr and its conditions by hand first, or should the migration rename it
  (to `uri_attr`, say) itself?
- **Rewriting `events.payload`.** Migration 1 rewrites every external and link
  event in one `UPDATE`. That is fine at today's table size; if it isn't by the
  time the slice ships, should it batch, or should the payload JSON keep `url`
  and only the Go field be renamed?
- **A length limit.** Neither `url` nor `uri` has one beyond the envelope's 1 MiB.
  Is this the time to cap the URI (2048 bytes?), since it is an indexed column?
- **Reserve `url` as an attr key.** After the rename a custom type may declare an
  attr named `url`, which sits next to the envelope's `url` alias. Harmless, since
  attrs live under `attrs`, but potentially confusing; should
  `ValidateCustomEventTypes` reject it?
