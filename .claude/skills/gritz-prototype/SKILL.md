---
name: gritz-prototype
description: Deliver a feature prototype-first through gritz tasks. Agree on goals and functional requirements, have one task build the whole thing in a throwaway draft PR, review its architecture over a few rounds, write the proposal from the result, then land it as small PRs. Use when the user wants to prototype a feature before designing it, or asks for the prototype-first approach.
---

# Prototype First

Settle a design by building it. Instead of writing a proposal from a reading of the code,
agree on what the feature must do, have one gritz task build all of it, and argue about the
architecture with working code in front of you. The proposal then describes something that
already works, and the real PRs copy from it.

This is a way of running an effort within the `gritz-orchestrator` skill. Load that skill
first: its core rules, board mechanics, mute discipline and feedback relay all apply here. This
skill only covers what's different.

| Phase | Output | Ends when |
| --- | --- | --- |
| [1. Requirements](#1-requirements) | A brief in the conversation | The user agrees to it |
| [2. Prototype](#2-prototype) | One draft PR, never merged | The task opens it |
| [3. Architecture review](#3-architecture-review) | A prototype with the right design | The user is happy with it |
| [4. Proposal](#4-proposal) | A proposal PR | The user merges it |
| [5. Real PRs](#5-real-prs) | Small PRs, landed in order | The last one merges |

The user decides when each phase ends. Don't start the next one on your own.

## 1. Requirements

Write a brief with the user:

- **Goal:** one or two sentences on what becomes possible, and for whom.
- **Requirements:** a short numbered list of observable behaviour, including what happens when
  things fail, get cancelled or run at the same time. Each one should be checkable against the
  prototype.
- **Out of scope:** what the task must not build.
- **Starting point:** the existing package or mechanism to build on, and any earlier approach
  that was dropped.

Leave the design to the task. Tables, RPCs, package layout and locking are what the prototype
is there to work out. Include a design decision only if the user has made it. When you know of
a hazard, state it as a requirement ("two agents can call each other at the same time without
deadlocks"), not as a solution.

If the problem has no GitHub issue yet, create one. It describes the problem, not the solution.

## 2. Prototype

Create one task that builds the whole feature end to end. Don't split it into layers: the point
is to see the design as a whole. On top of the brief, the instruction says:

- It's a prototype. Its architecture gets reviewed, and the PR is never merged, so effort goes
  into the design rather than polish.
- The deliverable is one **draft** PR titled `feat(<scope>): prototype <what>`, with
  `Part of #<issue>` in the body, **never `Closes`**. It stays a draft.
- It includes end-to-end tests that cover the requirements. CI skips draft PRs, so the task runs
  the tests, linters and webui checks itself and reports the results, including failures and
  anything it didn't run.
- It doesn't edit user docs or proposals.
- The PR description covers how it works, the main design choices and the alternatives
  rejected, how each requirement is met, and what the author is unsure about.

Move the issue to In progress and link the draft PR from it.

## 3. Architecture review

Read the whole diff, then bring the user the few things that matter most. Review:

- **Requirements:** is each one met, and does a test show it?
- **Data model:** tables, ownership, and states that shouldn't be possible.
- **Boundaries:** which package owns what, which way dependencies point, and whether an existing
  mechanism was reused or duplicated.
- **Consistency:** transactions, lock order, retries, and what happens when a process dies
  halfway.
- **API shape:** RPCs, agent tools, config fields and permissions.
- **Size:** parts that could be left out, and code paths no production caller reaches.

Skip naming, style, comments, helper placement, small duplication, test structure and UI polish.
Those get reviewed in the real PRs. If a small thing would matter later, keep it for the
proposal or the slice it belongs to.

Discuss the findings with the user before posting anything. Then post the agreed changes as
**one** PR comment tagging the author, written as design changes ("the caller's wake should go
through the job queue, because ..."), not line edits. Ask for the PR description to be
updated in the same round, since the proposal is written from it.

Expect a few rounds. If a round shows that the basic approach is wrong, say so and suggest
starting a new prototype from an updated brief. If it shows that a requirement was wrong,
change the brief with the user first.

## 4. Proposal

Once the user is happy with the architecture, create a task that writes the proposal with the
`proposal` skill. The instruction:

- Points at the prototype PR, its description and its review comments as the source. The
  proposal describes that design; it doesn't start a new one.
- Asks for the reasons behind the choices, and the alternatives tried or rejected in review.
- Asks for an `## Implementation Plan` that slices the work into thin layers, each naming the
  parts of the prototype it takes.
- Lists what the prototype cut short that the real PRs have to do properly.
- Moves any proposal this one replaces to `rejected/`, with a note linking to the new one.

Review it against the prototype. Where they disagree, find out which one is right.

## 5. Real PRs

Follow "Executing a settled plan" in `gritz-orchestrator`: one sub-issue, one task and one PR
per layer, each gated on the user's merge, with the docs layer last. What's different:

- Each layer's task branches from `master` and uses the prototype as a reference. It doesn't
  branch from the prototype or merge it.
- The instruction names the prototype PR and the parts that belong to the slice. The code is a
  starting point: the task brings it up to the repo's standards and leaves out anything the
  slice doesn't need.
- Review is now detailed. Everything skipped in phase 3 counts.
- If a layer has to depart from the proposal, discuss it with the user and update the proposal in
  the same PR.

Keep the prototype PR open as the reference until the last code layer merges. Then ask the user
before closing it, with a comment linking to the proposal and the merged PRs.

## Tracking and resuming

The parent issue stays **In progress** from the prototype until the last layer is done. Only the
layers of phase 5 get sub-issues. To find the current phase in a new session, look at what is
linked from the issue:

| What exists | Phase |
| --- | --- |
| No prototype PR | 1, or 2 if a prototype task is running |
| Draft prototype PR, no proposal | 3 |
| Open proposal PR | 4 |
| Merged proposal | 5: the layer sub-issues show how far along it is |

The prototype task may be auto-archived between review rounds. If a comment on the PR doesn't
wake it, check the task before creating another one.
