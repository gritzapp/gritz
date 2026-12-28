---
title: Schedules
description: Emit a schedule.fired event on a cron schedule, in a timezone, and turn it into tasks with an agent's triggers or deliver it to linked tasks.
sidebar:
  order: 7
---

A schedule is a clock on an [agent](/concepts/agents/): a nightly dependency
bump, a weekly report, an hourly check. Each time it fires, it emits a
`schedule.fired` [event](/reference/event-types/#gritz) on the schedule's own
URL, `gritz://schedule/<id>`. The schedule creates nothing itself:

- the agent's [triggers](/concepts/agents/#triggers) on `schedule.fired` create
  tasks from it, like from any other event;
- tasks with a [subscribed link](/concepts/events-and-links/) to the schedule
  receive it, and are woken by it if their link kind says so.

Schedules are edited with their agent: in the **Schedules** section of the agent
form on the [Web UI](/using/web-ui/#agents)'s **Agents** page, or with
[`put_agent`](/integrations/mcp/#agents).

## Creating a schedule

**Add schedule** in the agent form's **Schedules** section adds one, saved with
the agent. Each schedule has:

- **Name**: the event's `name` attribute, which triggers can match. Optional.
- **Cron expression**: when to fire. See below.
- **Timezone**: the timezone the cron expression is read in. Defaults to your
  browser's.
- **On/off**: the switch on the schedule's header. A schedule that is off is
  saved but doesn't fire.

Adding a schedule to an agent that has no trigger on `schedule.fired` also adds
one under **Starts on**, with no conditions, so each time a schedule fires it
creates a task. Removing the agent's last schedule removes its triggers on
`schedule.fired`.

## Turning it into tasks

A trigger on **gritz: Schedule Fired** creates a task of its agent, as for any
other event. It only matches the schedules of its own agent:

- A trigger with no conditions matches every schedule of the agent.
- A condition on `name`, such as `name equals nightly`, picks one schedule.
  Give each schedule its own trigger to give each its own prompt.
- The task starts with the agent's prompt, then the
  [trigger's prompt](/concepts/agents/#the-triggers-prompt), each only when it
  is set, and starts at once. Its first event is the `schedule.fired` event.
- The task takes the agent's runner, workspace,
  [auto-archive](/concepts/tasks/#auto-archive) delay, variables and features,
  read each time the schedule fires.

A schedule whose agent has no matching trigger fires without creating a task,
and its events reach only the tasks linked to it.

The runner checks a task's variables when it starts the task. If the
workspace's `variables:` changed after the agent was saved, and no longer
accepts its values (a new required variable, or one the agent sets that the
workspace no longer declares), the schedule still fires, and the task fails with
the reason on its timeline. Fix the agent's variables to fix it.

## Cron expressions

A schedule takes a standard five-field cron expression: minute, hour, day of
month, month, day of week. There is no seconds field. These shorthands work too:
`@yearly`, `@monthly`, `@weekly`, `@daily` and `@hourly`.

| Expression | Fires |
| --- | --- |
| `0 9 * * *` | Every day at 09:00 |
| `30 6 * * 1-5` | Weekdays at 06:30 |
| `0 */4 * * *` | Every four hours, on the hour |
| `@weekly` | Sundays at midnight |

The expression is evaluated in the schedule's timezone, so `0 9 * * *` in
`Europe/Paris` fires at 09:00 Paris time on both sides of a daylight saving
change. An expression or timezone gritz can't parse is rejected when you save.

Times are minute-precise: a schedule fires within a few seconds of the minute it
is due. If the server is down when a schedule is due, it fires once when the
server is back, however many times it was due in between, and then carries on
from the next due time.

## One task per run, or not

By default every time a schedule fires its trigger creates a new task. It
doesn't reuse or wait for the previous one, so if the last run is still going,
the two run side by side.

To skip a run while the previous task is still unarchived, give the agent a
[link kind](/concepts/agents/#link-kinds) of type **gritz: Schedule** with a
[claim](/concepts/agents/#claims), such as `schedule-owner`, and set the
trigger's **Link** to that kind and its **Yield to claims** to that claim. The
task the trigger creates holds the claim on the schedule, and the trigger
creates nothing until that task is archived.

To wake one long-lived task on every run instead, also turn on
`schedule.fired` with **Wake** in that link kind. The linked task is woken each
time the schedule fires, and the trigger keeps yielding to it. The task
completes between runs, so set its auto-archive delay longer than the schedule's
period, or it is archived and stops receiving the events.

The agent form shows each saved schedule's next run, and its last run with a
link to the task it created, or "no task created". The **Agents** list shows an
agent's schedules, with their next runs, under **Starts on**.

## Waking every task

To have a schedule wake every task of its agent, however it was created, give
the agent a link kind of type **gritz: Schedule** with `schedule.fired` and
**Wake**, and add the schedule to the kind's
[**Autolink**](/concepts/agents/#autolinks) list. Each task the agent creates
from then on is linked to the schedule, and each time the schedule fires it
wakes every one of them that is unarchived. The agent needs no trigger on
`schedule.fired` for this: without one, the schedule creates nothing and only
wakes its linked tasks. A schedule can be autolinked in the same save that adds
it. Removing a schedule in the agent form removes it from the kinds that
autolink it, and each schedule lists those kinds.

## Fire now

**Fire now**, on each saved schedule in the agent form, fires the schedule at
once: its event reaches the same triggers and linked tasks a real run would. It
opens the task the event reached, or lists them when it reached several or
none. The schedule's next run and last run don't change. MCP clients use
[`fire_schedule`](/integrations/mcp/#agents).

## Editing, disabling and deleting

Changes to a schedule, or to its agent, apply to the runs that follow; tasks
already created keep their settings. Changing the cron expression or timezone
moves its next run. Turning a schedule off clears its next run; turning it back
on schedules the next due time from now, without catching up on the runs it
missed. Deleting a schedule doesn't touch the tasks it created, and deleting the
agent deletes its schedules.
