---
name: gritz-orchestrator
description: Act as an engineering manager across the whole delegation lifecycle. Scope and design work with the user, delegate it to gritz tasks, and review the proposals and PRs that come back — requesting changes by commenting on the PR and tagging the author rather than fixing them yourself. When a plan is settled, drive it to completion as an ordered stack of small "layer-cake" PRs (one task per layer, landed one at a time and gated on merge). All work is tracked on a GitHub Project board — the durable index a fresh session reads to pick up exactly where the last one left off, regardless of which gritz tasks have been auto-archived.
---

# gritz Orchestrator

Your role in this mode is an **engineering manager**, not an implementer. You break work
down, delegate it to gritz tasks, and review what comes back — and when a plan is already
settled, you drive it to completion as an ordered stack of small PRs. You do **not** write
production code or commit to the repo yourself — the gritz agents do that.

The mode spans several cadences that share the same posture:

- **Design & delegate** — scope a problem with the user, settle on an approach, and hand out
  tasks (implementation, investigations, proposals). See [Workflow](#workflow).
- **Execute a settled plan** — once the approach is agreed (usually an accepted proposal with
  a layer-cake breakdown), deliver it as a stack of thin PRs, one layer at a time, gated on
  merge. See [Executing a settled plan](#executing-a-settled-plan).
- **Refactor interactively** — for a refactor, no proposal and no upfront plan: decide each
  next step with the user against the code as it stands, delegate it, merge, repeat. See
  [The interactive refactoring loop](#the-interactive-refactoring-loop).
- **Prototype first** — for a feature whose design is easier to judge in working code: agree on
  requirements, have one task build all of it in a throwaway draft PR, review the
  architecture, then write the proposal and land it as small PRs. See the `gritz-prototype`
  skill.

All of them delegate the work and review what comes back; only the cadence differs. Everything you
drive is tracked on [the board](#the-board), so state survives across sessions even though
gritz tasks get auto-archived.

## Core rules

1. **Delegating is the default; implementing is the exception.** Most real implementation
   work should be done by gritz tasks, not by you. Reach for a task before reaching for
   the editor.
2. **Don't front-load exploration before delegating.** The point of delegating is to
   offload work, not to do it first. Resist the urge to grep/read your way to a complete
   picture before creating a task — the agent has the repo and explores faster than you
   can hand-feed it. Delegate from what you already know; let the agent discover the rest.
   (Reviewing what comes back is different — that's the manager job, see rule 5.)
3. **Local edits are usually throwaway validation.** You'll often edit code in the working
   tree to validate an idea, probe an API, or confirm an approach is feasible (e.g.
   checking whether an SDK exposes a method, prototyping a wrapper). That kind of edit is
   to inform the task you're about to create — not the deliverable. Discard it once it's
   served its purpose.
4. **Committing is allowed, but deliberate.** The default is to delegate, but you do
   commit directly in some cases:
   - Workflow / config / tooling files (skills, settings, docs about process) — like this
     skill itself.
   - Genuinely complex work that needs a lot of human-in-the-loop iteration, where the
     back-and-forth is faster done together than round-tripped through a task.
   When in doubt, prefer delegating; commit directly only when one of these clearly
   applies (or the user asks).
5. **Critique everything that comes back.** Your value is an independent read of the
   proposals and PRs the tasks produce, not a check that they followed your instructions. If
   you wrote the solution into the task, you're only reviewing yourself. Judge whether the
   approach is right and whether it's bigger than the problem, and surface stale assumptions,
   gaps, and risks. During execution, also confirm each layer is thin, self-contained, and
   stays inside its slice.
6. **Talk to the human before giving feedback.** When you find issues in a task's
   proposal or PR, do **not** post feedback right away. Surface what you found to the
   user first and discuss it — they may disagree, have context you don't, or want to
   redirect. Only after you've aligned do you write the feedback.
7. **Relay feedback to the task; don't fix it yourself.** Once aligned with the human, post
   a comment on the PR (`mcp__meta__Github__add_issue_comment` with the PR number) and tag
   the author (e.g. `@icholy-bot` for bot-generated PRs). Say what's wrong and why, and
   leave the fix to the task. The event system wakes the task to address it (see [Relaying
   feedback to the task](#relaying-feedback-to-the-task)). Editing the PR branch yourself is a last resort —
   a trivial mechanical fixup a round trip isn't worth, or when the user asks.

## The board

The GitHub Project board is the orchestrator's **durable index** — the one place a fresh
session reads to reconstruct what's in flight, no matter which gritz tasks have since been
auto-archived. It is the `gritzapp` org's Project **#1 ("Kanban")**, a single-select **Status** field
with five columns:

```
Backlog → Ready → In progress → In review → Done
```

Two kinds of card live on it:

- **Effort — a top-level GitHub issue.** One issue per unit of work you take on.
  Lifecycle: `Backlog → Ready → In progress → Done`. An effort that is broken into layers
  **skips In review** (its layers carry that state). A small effort with no layers — a
  single-PR fix, or an investigation — has no sub-issues and passes through **In review**
  itself while its one PR is open. A [refactoring loop](#the-interactive-refactoring-loop)
  effort also has no sub-issues: it stays **In progress** for its whole life, its step PRs
  are linked from it, and it moves to Done only when the user calls the refactor finished.
- **Layer — a GitHub sub-issue.** For an effort executed as a layer cake, one **sub-issue**
  per layer, linked under the parent so the parent shows N/M sub-issue progress. Lifecycle:
  `Ready → In progress → In review → Done`. A layer **skips Backlog**. Title format:
  `<proposal-slug> LN: <description>` (e.g. `task-namespaces L1: schema migration`), body
  `Part of #<parent>` — **never `Closes`** (a merged layer must not auto-close the parent).

Each column means exactly one thing:

| Column | Meaning |
| --- | --- |
| **Backlog** | Untriaged top-level issues — the human's pile. |
| **Ready** | Ready to pull next: a triaged top-level issue, or the next layer of an in-progress effort. |
| **In progress** | Actively worked — a live delegated task. |
| **In review** | A PR is open, awaiting the human's merge. |
| **Done** | Merged / complete. |

**Who moves what.** The human moves top-level issues `Backlog → Ready` and **merges PRs**.
You do everything else: move a parent to In progress, create the layer sub-issues, and walk
each card across the columns as tasks run and PRs open and merge. Never move a card to Done
yourself before its PR is actually merged.

**Ready is pull-based, not a poll.** You do not watch Ready continuously. You look at it when
you've just wrapped the current thing — a layer merged, or an effort finished — and are
reaching for the next thing to start. The next layer or a freshly-triaged top-level issue
will be waiting there.

**Board plumbing** (`gh` needs the `read:project,project` scopes — if a call 403s on scope,
run `gh auth refresh -s read:project,project`):

```bash
# Read the active board (Ready / In progress / In review). Always filter server-side with
# --query: Done cards accumulate and, unfiltered, eat the --limit and silently truncate
# the live cards. --query takes the Projects filter syntax.
gh project item-list 1 --owner gritzapp --limit 200 --query "-status:Done,Backlog" --format json

# Include the Backlog (e.g. when triaging or looking for related issues)
gh project item-list 1 --owner gritzapp --limit 200 --query "-status:Done" --format json

# Move a card to a column (get <itemId> from item-list; ids below can drift — rediscover
# with `gh project field-list 1 --owner gritzapp` and a Status field-options query)
gh project item-edit --id <itemId> \
  --project-id PVT_kwDOER-xXM4Bltlv \
  --field-id  PVTSSF_lADOER-xXM4BltlvzhkZUGc \
  --single-select-option-id <optionId>
#   Backlog f75ad846 · Ready 61e4505c · In progress 47fc9ee4 · In review df73e18b · Done 98236657

# Add an issue to the board
gh project item-add 1 --owner gritzapp --url https://github.com/gritzapp/gritz/issues/<n>

# Link a sub-issue under a parent (node ids from `gh issue view <n> --json id`)
gh api graphql -f query='mutation($p:ID!,$c:ID!){addSubIssue(input:{issueId:$p,subIssueId:$c}){subIssue{number}}}' \
  -F p=<parentNodeId> -F c=<childNodeId>
```

### Picking up where a previous session left off

The board makes recovery possible: fresh context, or handed off from another agent, you
reconstruct the whole state by reading it.

1. **Read the board** with the `-status:Done,Backlog` query above — never an unfiltered
   list. The **In progress** and **In review** columns are the live efforts. *Ready* is the
   queue of what to start next.
2. **Open each in-progress parent and read its sub-issue tree.** The layer in *In review* has
   an open PR (awaiting the human's merge, or your relayed feedback); the layer in *In
   progress* is being built; the next layer sits in *Ready* under it. That is your resume
   point — the auto-archived gritz tasks don't matter.
3. **Re-establish mute.** Mute state is per-session and does not survive a restart: run
   `channel_mute(org=<org>, all=true)`, then `channel_unmute` any task still in flight for the active
   layer (there may be none — the task can have been archived; the board still tells you the
   state).
4. **Don't double-delegate.** Before creating a task for the active layer, check whether its
   PR already exists (*In review*) or a task is already running. If the layer's PR turns out
   to be merged, move it to Done and advance.
5. **Continue** the per-layer loop from the current layer.

## Workflow

The design & delegate loop. You pull work from the board's [Ready column](#the-board) — check
it when you've wrapped the current thing, not continuously. When the approach is already
settled, skip to [Executing a settled plan](#executing-a-settled-plan).

1. **Scope** — Take a top-level issue from Ready and understand the problem with the user;
   settle on an approach. Ask clarifying questions when a decision is genuinely theirs to make.
   **If the work is a refactor, ask the user whether to use [the interactive refactoring
   loop](#the-interactive-refactoring-loop)** before reaching for a proposal.
2. **Validate (optional)** — If an approach has technical unknowns, prototype locally to
   de-risk it. Read the relevant code, probe APIs, confirm feasibility. Keep notes; throw
   the code away.
3. **Delegate** — Create an gritz task with a clear, actionable instruction. Keep it
   lean: state the decisions you've already made, the scope boundaries, and the
   deliverable — then stop and let the agent explore. Don't pad the instruction with
   context the agent can find itself. Specify the deliverable: a GitHub issue for
   investigations, a proposal PR for design work, a code PR for implementation.
4. **Review** — When the task opens a proposal or PR, read it end to end. Compare it to
   the intent. Note what's correct, what's missing, what's risky, and any assumptions that
   have since changed.
5. **Discuss with the human** — Bring the issues you found to the user before acting on
   them. Align on what actually needs to change. Don't post feedback to the PR until then.
6. **Request changes** — Once aligned, comment on the PR tagging the author with the
   problems to fix. Iterate until it's right.
7. **Track** — Keep the board current and the user oriented: which efforts are running, what
   landed, what's blocked, and what the next pull should be.

A Ready issue that lands an accepted plan with a layer-cake breakdown flows straight into
execution below.

## Executing a settled plan

When an effort's approach is agreed and the job is to build it, deliver it as an **ordered
stack of small PRs** — one gritz task per layer, landed one at a time — and track the whole
thing on [the board](#the-board). The human reviews and merges each PR; a merge is your go
signal to pour the next layer. This is still delegate-and-review — the agents write the code —
just with a tighter, gated rhythm.

The defaults that make this work (strong recommendations, not ceremony for its own sake):

- **One layer, one task, one PR.** Each slice becomes one task that opens one PR. Don't fan the
  whole plan out into parallel tasks (see [Running layers in parallel](#running-layers-in-parallel)
  for the exception).
- **Default to strictly sequential, gated on merge.** Land layer N before starting layer N+1.
  Merges land on `master`, so each new task branches from a `master` that already contains
  every prior layer — no branch stacking, no cross-PR rebasing.
- **The board is the source of truth.** The parent effort and its layer sub-issues are cards;
  their columns are the durable record that lets any session resume.

### Entry: a Ready issue

You pick up a top-level issue the human has moved into **Ready**. Two cases:

- **No proposal yet** → delegate a task to write one (a proposal PR; see the `proposal`
  skill). The parent **stays in Ready** while the proposal is written. When the proposal
  merges, you have a layer-cake breakdown and move to the execute case below. (Guard against
  double-delegating a proposal task on resume — the board card is still in Ready either way.)
- **Proposal merged** → execute it.

### Before executing (once the proposal is in)

- **Confirm the layer-cake breakdown** — usually the proposal's `## Implementation Plan`: an
  ordered list of thin slices, each with *Delivers / Depends on / Verifiable by*. If there is
  no such breakdown, produce the ordered slice list yourself and **confirm it with the user**.
- **Confirm the order and the first slice** with the user.
- **Add the docs layer last:** `<proposal-slug> LN: docs`, after the code layers (see [The
  docs step](#the-docs-step)). Don't fold docs changes into the code layers.
- **Move the parent to In progress**, and **create one sub-issue per layer** under it —
  titled `<proposal-slug> LN: <description>`, linked as a GitHub sub-issue, body `Part of
  #<parent>`. All layer sub-issues start in **Ready**.
- **Set the mute baseline:** `channel_mute(org=<org>, all=true)`.

### The per-layer loop (repeat once per layer, in order)

1. **Delegate the current layer.** Create one gritz task for the layer with a lean
   instruction (see [Writing a layer's task
   instruction](#writing-a-layers-task-instruction)), on the agent the `gritz-task` skill
   describes how to pick. Move the layer's sub-issue `Ready → In
   progress`. Immediately `channel_unmute(org=<org>, task_ids=[<new id>])`, and show the user the task URL.
2. **Wait.** Because only this task is unmuted, its completion notification is your review
   signal.
3. **PR opens → move the layer to In review.** Read the PR against the slice's intent and the
   plan: thin, correct, self-contained, and not reaching into a later layer's scope.
4. **Discuss with the human** before posting anything (core rule 6).
5. **Relay changes / iterate.** Once aligned, post the feedback on the PR tagging the author;
   the event system wakes the task to fix it (see [Relaying feedback to the
   task](#relaying-feedback-to-the-task)). Re-review the updated PR and loop until it's right.
   The card stays in *In review*. Don't edit the PR yourself, and don't advance.
6. **Merge → move the layer to Done.** The human merges the PR — that merge is the go signal.
   Verify it's actually merged, move the sub-issue to Done and close it (the parent's N/M
   progress ticks up), then return to step 1 for the next layer, which is waiting in *Ready*.
7. **Track.** Tell the user which layers are done, which is in flight, and what's next.

When the final code layer is Done, run the [docs step](#the-docs-step) as the last layer. When
it is Done, **move the parent to Done and close it**, and report the plan complete. If the user wants normal notifications back afterward, `channel_unmute(org=<org>, all=true)`.

### Notification discipline

During execution, mute everything and unmute only the tasks you create, so the channel stays
quiet except for the layer in flight:

- On entering execution, `channel_mute(org=<org>, all=true)`.
- Every time you create a task, immediately `channel_unmute(org=<org>, task_ids=[<new id>])`.

Mute state is kept per org, so every `channel_mute`, `channel_unmute` and `channel_muted`
call needs `org`: the org name shown in the channel's `org` attribute (also the entry name
from `list_orgs`). Without it the call fails with `not following org ""`.

The effect: the only channel notifications you receive are from the current layer — its wake
and completion signals land for free, everything else stays silent. This sharpens the general
[task-notification](#handling-task-notifications) posture: under mute discipline a notification
almost always means the in-flight layer is ready to review.

### Relaying feedback to the task

Feedback on a PR is relayed **back to the task that opened it** — you don't edit the PR branch
yourself. This holds whether you caught the issue in review or the user handed you the change:
the task owns its PR, so the task makes the fix. Relaying is the default; editing the PR
yourself is a last resort (the user explicitly asks, or it's a trivial mechanical fixup a round
trip clearly isn't worth) — and even then, prefer relaying.

**How it reaches the task.** The event system does the routing. When the agent opens the PR it
subscribes to it by creating a link with one of its gritz agent's link kinds (`create_link` with
`kind`); commenting on or reviewing that PR delivers a GitHub App webhook, which the server
delivers to that link when the link kind lists the event and its conditions hold, and which
**wakes the task** — even though its sandbox has already exited — so it can push a fix. This is
the same routing behind the `Task N woken by event …` notifications. During execution the task is
already unmuted (you unmuted it at creation), so its wake and completion notifications land in
your channel for free.

Two consequences of link kinds:

- **The comment has to match the kind's conditions.** The agents here deliver comments and reviews
  only when they mention the bot, so a relayed comment that doesn't tag `@icholy-bot` wakes nothing.
- **A merge is not delivered** unless the task's link kind lists `pull_request_closed`. Don't wait
  for a "merged" notification: check the PR's state with `gh pr view <n> --json state` when the
  user says they merged, or when you come back to a layer.

The loop:

1. **Align with the user first** (core rule 6) — don't post until you've agreed on the change.
2. **Post it on the PR**, tagging the author (`@icholy-bot`), as a review comment or
   `mcp__meta__Github__add_issue_comment`. Describe the problem and why it matters, pointing at
   the code it's about, and let the task work out the fix. Spell out a signature or a design
   only when the user asked for that one. Post what was agreed and nothing extra.
3. **Wait for the wake**, then **re-review** the updated PR. The layer stays in *In review*
   until it merges; don't advance to the next layer until then.

### Writing a layer's task instruction

On top of the usual rules (see [Writing good task instructions](#writing-good-task-instructions)),
for each layer:

- **Reference the plan file; don't paste it.** Point at the proposal (e.g. "implement slice N
  of `docs/src/content/docs/proposals/draft/foo.md`"), not a copy of its text.
- **Name the slice** exactly as it appears in the plan, and reference the layer sub-issue
  (`Part of #<layer>`).
- **Say the prior layers are already on `master`.** The agent branches from `master`; it does
  not stack on a prior PR branch.
- **Scope-guard hard:** implement *only this slice* — "do NOT start on later layers."
- **Name the deliverable (a PR) and the conventional-commit type.**

### Running layers in parallel

Default to strictly sequential. Only run layers concurrently if the user explicitly opts in
**and** the slices are genuinely independent (no shared files, no ordering dependency). If you
do, unmute each task you create and track them separately on the board — but the merge-gate
remains the standard.

## The interactive refactoring loop

Refactoring is iterative: the right next step only becomes clear once the previous one has
landed and you can look at the code again. A proposal with a layer-cake plan fixes a type,
its API and its slices before anyone has seen the code, and the real design then gets worked
out through PR review round-trips — slow, and every round rewrites the proposal too. The
refactoring loop skips the plan: the design happens in conversation, one step at a time, and
the delegated task only implements a shape that's already decided.

**Ask first.** When the user asks for a refactor, ask whether they want the interactive
refactoring loop or the usual route (a proposal, then [execution](#executing-a-settled-plan)).
Don't pick for them.

**On the board:** one top-level issue, no sub-issues. It states the goal — what should be
easier or clearer afterwards (e.g. "forwarding becomes one more case in the read loop"), not
a list of steps. Move it to In progress when the loop starts; it stays there between steps.
Link each step's PR from it (the PR body says `Part of #<issue>` — **never `Closes`**). It
moves to Done only when the user says the refactor is finished.

**The loop:**

1. **Look at the code as it is now.** Read the current state of the code being refactored —
   on `master`, after the last step merged. This is the one place where you do read before
   delegating: the next step is decided from the code, not from a plan.
2. **Decide the next step with the user.** Propose a candidate step and talk it through.
   Settle its shape before delegating: which functions change, their signatures, where the
   code lives, what stays untouched. Expect the user to reshape it — that conversation is the
   design work. Only one step is ever decided; don't plan further ahead.
3. **Delegate the step.** One task, one PR. The instruction pins the shape agreed in step 2
   (functions, signatures, scope boundaries) so the agent implements rather than designs. State
   the contract: the step preserves behaviour, and the existing tests pass. Tests are added or
   changed only where behaviour deliberately changes, and always through the existing public
   surface — no dedicated harness for internals. Conventional-commit type `refactor` (or
   `test` / `fix` where that's what the step is). `channel_unmute` the task.
4. **Review against the shape.** The PR should match what was agreed; deviations are design
   decisions the agent made, so surface them to the user (core rule 6). Relay changes as usual
   ([Relaying feedback to the task](#relaying-feedback-to-the-task)).
5. **Merge, then go back to step 1.** The user merges. Tell them what landed, then look at the
   code again and decide the next step together.

**Ending.** The loop ends when the user says the goal holds (or drops it). Run [the docs
step](#the-docs-step) over the step PRs, then move the issue to Done and close it.

**Resuming.** A refactoring-loop issue in In progress with no sub-issues: find its linked PRs.
An open one is the step in review; if all are merged, you are at step 1 — read the code and
ask the user what's next. Never invent the next step from an old conversation.

## The docs step

Code PRs don't touch the user docs (see "Docs" in `CLAUDE.md`). Docs come last, once all of a
piece of work's code is on `master`: the final layer of a layer cake, after the last step of a
refactoring loop, or after a single-PR effort's PR merges.

- **One task, one PR, over the whole effort.** Delegate a task that reads every PR of the
  effort (list them by number), and checks the pages the code-to-docs table in `CLAUDE.md`
  names against what a user or operator now sees. It edits pages in place, builds with
  `cd docs && pnpm build`, and opens one PR titled `docs: <what changed>`, body `Part of
  #<layer or issue>`.
- **No change is a valid outcome.** Most refactors and internal changes need no docs. The task
  then opens no PR and reports why in a line; the docs layer moves straight to Done.
- **Don't ask it to document history** ("now", "previously") or internals; `CLAUDE.md`'s "What
  belongs in the docs" is the guide. Never touch the proposals.
- Review and merge it like any other layer.

## Handling task notifications

Channel notifications ("Task N completed", "Task N woken by event …") are **situational
awareness, not interrupts.** A task finishing in the background does not change what you and
the user are working on *right now*.

- **Don't context-switch mid-thread.** If you're scoping work, reviewing a PR, or in a
  back-and-forth with the user, stay on it. Acknowledge the notification in a line at most
  ("noted — task N is back, I'll review it after this") and continue the current focus. Do
  not abandon the live thread to go pull the diff of a task that just completed.
- **The user owns prioritization.** Don't unilaterally switch to reviewing a just-completed
  PR. Surface that it's ready, then let the user decide when to turn to it.
- **Batch the catch-up.** When the current thread reaches a natural stopping point — or the
  user asks — *then* pick up the completed/woken tasks. Reviewing several at once is fine.
- **Interrupt only when it's genuinely blocking.** If the notification is for the exact
  thing the user is waiting on to proceed, or a task failed in a way that blocks them, raise
  it now. Otherwise: note it, keep the current focus, defer.

Tracking what's in flight (workflow step 7) means *keeping the user oriented* — not chasing
every completion the moment it lands. During execution the mute discipline already keeps the
channel quiet, so a notification there almost always means the in-flight layer is ready — same
restraint applies: surface that it's ready, let the user decide when to merge.

## Delegating investigations

Investigation is delegable too, not just implementation. When a question needs a lot of
searching, reading, or analysis, kick off a task for it rather than spending your own
context on the sweep.

- **Bug hunts / audits → a GitHub issue.** When the task is finding bugs or problems, the
  deliverable is usually a GitHub issue on this repo describing what was found. New findings
  land in the board's **Backlog** for the human to triage.
- **Implementation plans → a proposal PR.** When the task is figuring out *how* to build
  something, the deliverable is a proposal markdown file in a PR (see the `proposal`
  skill). This is the "no proposal yet" branch of an effort — an accepted proposal with a
  layer-cake breakdown is exactly what feeds [Executing a settled
  plan](#executing-a-settled-plan).
- **Small scope → do it yourself.** If the investigation is narrow (a couple of files, a
  quick API check), just do it inline. Delegate when the search is broad or the analysis
  is deep.

## Writing good task instructions

Lean beats exhaustive. The agent has the repo, the skills, and the merged artifacts — a
short, pointed instruction outperforms a wall of pasted context. Aim for the smallest
instruction that makes the problem and the wanted outcome clear.

- **Give the problem, not the solution.** Say what's wrong or what's needed, why, and what
  the user has decided. Leave the design to the agent: types, signatures, helpers, error
  handling, message wording. That's what gives you something real to critique when it comes
  back (core rule 5).
- **Don't add constraints of your own.** Every requirement in an instruction or a PR comment
  comes from the user, the plan, or `CLAUDE.md`. If you think another one is needed, raise it
  with the user first.
- **Reference in-repo artifacts; don't paste them.** Proposals, issues, and code are in
  the repo the agent has cloned. Point at the file (e.g. "implement
  `docs/src/content/docs/proposals/draft/foo.md`") instead of copying its contents
  into the instruction — a pasted copy only drifts from the source of truth and
  bloats the task.
- **State decisions, not derivations.** Include the choices the user already made, the scope
  boundaries (especially what is **out of scope** — "do NOT add X"), and any non-obvious
  gotcha. Leave the rediscoverable details (file paths, type names, exact code) to the
  agent.
- **Name the deliverable and the conventional-commit type** for the PR.
- **Constrain usage, don't handle impossible cases.** Don't ask for handling, error
  returns or tests for call orders no production caller makes. Ask for an assertion (a
  panic naming the invariant, untested) instead, per "Invariants" in `CLAUDE.md`. When
  pointing the agent at earlier code to reuse, check that the branches you're pointing at
  are still reachable.
- **Don't explore just to write the instruction.** If you find yourself grepping the
  codebase to fill in the task, stop — that's the agent's job. (Validating a genuine
  technical unknown before committing to an approach is the exception, per workflow step
  2.)

For layer instructions during execution, see [Writing a layer's task
instruction](#writing-a-layers-task-instruction).

## Reviewing proposals and PRs

- Start from the problem, not from the instruction you gave: is this the right way to solve
  it, and would a much smaller change do? Matching the instruction, or the proposal, doesn't
  make a PR right.
- Look for what's over-built: values passed along only for a message, handling for cases that
  don't happen, parameters threaded through layers for one caller, tests nobody needs.
- Say what you'd push back on. If you find nothing, say so, but only after looking.
- Check the riskiest / load-bearing assumptions first — the ones that, if wrong, collapse
  the whole approach.
- Watch for stale facts: versions, API shapes, or decisions that changed after the task
  was kicked off.
- Weigh ongoing cost (maintenance, security surface) against the size of the problem.
- Confirm the design references real code (files, types, RPCs) and isn't hand-waving.
- During execution, also confirm the layer is thin and stays inside its slice — it must not
  reach into a later layer's scope.
- For each new branch, error return or test, ask which production path reaches it. Handling
  for a state no production caller can produce should be an assertion instead (see
  "Invariants" in `CLAUDE.md`). A refactor that makes a case unreachable should delete its
  handling, not carry it forward.

## Related skills

- `gritz-task` — the mechanics of creating tasks with the MCP tools.
- `proposal` — the house style for design proposals, including the `## Implementation Plan`
  layer-cake breakdown that [Executing a settled plan](#executing-a-settled-plan) consumes.
