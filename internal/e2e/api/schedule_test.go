package api_test

import (
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/durationpb"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestAgentSchedule_InvalidTimezone(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "nightly",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "0 9 * * *"}},
	}})

	// Act
	edited := h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: agent.Id})
	edited.Schedules[0].Timezone = "Mars/Phobos"
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: edited})

	// Assert - rejected, and the stored schedule is unchanged.
	assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)
	assert.ErrorContains(t, err, "invalid timezone")
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: agent.Id}), agent, protocmp.Transform())
}

func TestAgentSchedule_Enable(t *testing.T) {
	t.Parallel()
	// Arrange - a disabled schedule has no next run.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "nightly",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "0 9 * * *"}},
	}})
	assert.Assert(t, agent.Schedules[0].NextRunAt == nil)

	// Act - enable it.
	agent.Schedules[0].Enabled = true
	resp, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: agent})

	// Assert - its next run is computed from now.
	assert.NilError(t, err)
	assert.Assert(t, resp.Agent.Schedules[0].NextRunAt.AsTime().After(time.Now()))

	// Act - disable it.
	agent = resp.Agent
	agent.Schedules[0].Enabled = false
	resp, err = h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: agent})

	// Assert - its next run is cleared.
	assert.NilError(t, err)
	assert.Assert(t, resp.Agent.Schedules[0].NextRunAt == nil)
}

// A fire routes the schedule's schedule.fired event, and its agent's trigger
// creates one task, named like any other triggered task, with the event first,
// the created event attributed to the router and no instruction when neither
// the agent nor the trigger has a prompt, and records the run on the schedule.
func TestAgentSchedule_Fire(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "deps",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: gritzevents.Source, Type: gritzevents.EventTypeScheduleFired}},
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "0 9 * * *", Enabled: true}},
	}})
	before := time.Now()

	// Act
	h.Org.FireSchedule(agent.Id, agent.Schedules[0].Id)

	// Assert - exactly one task of the agent.
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0]
	assert.DeepEqual(t,
		task,
		&gritzv1.Task{
			Id:        task.Id,
			Workspace: harness.DefaultWorkspace,
			Runner:    harness.DefaultRunner,
			AgentId:   agent.Id,
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "name", "workspace", "runner", "agent_id"),
	)
	// The schedule.fired event first, then the created event (the router),
	// then the start command. The server-assigned id, task_id and created_at
	// are ignored.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task.Id}),
		[]*gritzv1.Event{
			{Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: `Schedule "nightly" fired`,
				Url:         model.ScheduleURL(agent.Schedules[0].Id),
				Source:      gritzevents.Source,
				Type:        gritzevents.EventTypeScheduleFired,
			}}},
			{Payload: &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
				Kind:     gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED,
				Actor:    &gritzv1.Actor{Kind: model.ActorKindRouter},
				ToStatus: model.TaskStatusPending.Label(),
			}}},
			{Payload: &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{
				Command:   gritzv1.TaskCommand_START,
				Version:   1,
				Runner:    harness.DefaultRunner,
				Workspace: harness.DefaultWorkspace,
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "task_id", "created_at"),
	)
	// The run is recorded on the schedule, and its next run moves on.
	sched := h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: agent.Id}).Schedules[0]
	assert.Equal(t, sched.LastTaskId, task.Id)
	assert.Assert(t, !sched.LastRunAt.AsTime().Before(before.Truncate(time.Microsecond)))
	assert.Assert(t, sched.NextRunAt.AsTime().After(before))
}

// A fire creates a task of the schedule's agent as it is when it fires: its
// workspace, runner, auto-archive, variables and prompt, followed by the
// prompt of the trigger on the schedule.
func TestAgentSchedule_FireAgentTemplate(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId: "runner-1",
		Workspaces: []*gritzv1.RegisteredWorkspace{{
			Name: "story",
			Variables: []*gritzv1.VariableDecl{
				{Name: "BRANCH", Default: "main"},
				{Name: "JIRA_ISSUE", Required: true},
			},
		}},
	})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:        "story",
		Workspace:   "story",
		Runner:      "runner-1",
		Prompt:      "Groom the backlog.",
		AutoArchive: durationpb.New(time.Hour),
		Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
		Triggers: []*gritzv1.AgentTrigger{{
			Source:     gritzevents.Source,
			Type:       gritzevents.EventTypeScheduleFired,
			Conditions: []*gritzv1.RuleCondition{{Attr: "name", Op: "equals", Value: "nightly"}},
			Prompt:     "Start with the oldest epic.",
		}},
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "@daily", Enabled: true}},
	}})
	agent.Variables = map[string]string{"JIRA_ISSUE": "APP-143"}
	agent.Prompt = "Groom the backlog, oldest first."
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: agent})
	assert.NilError(t, err)

	// Act
	h.Org.FireSchedule(agent.Id, agent.Schedules[0].Id)

	// Assert
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: tasks[0].Id})
	assert.DeepEqual(t,
		task,
		&gritzv1.Task{
			Id:          task.Id,
			Workspace:   "story",
			Runner:      "runner-1",
			AgentId:     agent.Id,
			AutoArchive: durationpb.New(time.Hour),
			Variables:   map[string]string{"JIRA_ISSUE": "APP-143"},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "name", "workspace", "runner", "agent_id", "auto_archive", "variables"),
	)
	// The schedule.fired, created and start command events carry no
	// message; the agent's prompt and then the trigger's are separate router
	// messages.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task.Id}),
		[]*gritzv1.Event{
			{},
			{},
			{},
			{Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:  "Groom the backlog, oldest first.",
				Actor: &gritzv1.Actor{Kind: model.ActorKindRouter},
			}}},
			{Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:  "Start with the oldest epic.",
				Actor: &gritzv1.Actor{Kind: model.ActorKindRouter},
			}}},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Event{}, "message"),
	)
}

// Fire now routes one schedule.fired event of the schedule without touching
// its run state: the agent's trigger creates a task, and a task linked to the
// schedule with a waking kind is woken.
func TestFireSchedule(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "deps",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: gritzevents.Source, Type: gritzevents.EventTypeScheduleFired}},
		Links: []*gritzv1.AgentLink{{
			Type:   model.LinkTypeSchedule,
			Events: []*gritzv1.AgentLinkEvent{{Type: gritzevents.EventTypeScheduleFired, Wake: true}},
		}},
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "0 9 * * *", Enabled: true}},
	}})
	sched := agent.Schedules[0]
	url := model.ScheduleURL(sched.Id)
	linked := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})
	h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: linked.ID, Url: url, Kind: model.LinkTypeSchedule})

	// Act
	resp, err := h.Org.Client.FireSchedule(t.Context(), &gritzv1.FireScheduleRequest{ScheduleId: sched.Id})

	// Assert - the linked task and one created task.
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(resp.TaskIds, 2))
	assert.Equal(t, resp.TaskIds[0], linked.ID)
	created := resp.TaskIds[1]
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: created}).AgentId, agent.Id)
	// The linked task gets the event, which wakes it: a start command follows.
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: linked.ID})
	assert.DeepEqual(t,
		events[len(events)-2:],
		[]*gritzv1.Event{
			{
				Wake: true,
				Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Description: `Schedule "nightly" fired`,
					Url:         url,
					Source:      gritzevents.Source,
					Type:        gritzevents.EventTypeScheduleFired,
				}},
			},
			{Payload: &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{
				Command:   gritzv1.TaskCommand_START,
				Version:   1,
				Runner:    harness.DefaultRunner,
				Workspace: harness.DefaultWorkspace,
			}}},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Event{}, "wake", "external", "command"),
	)
	// The schedule's run state is untouched.
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: agent.Id}).Schedules[0], sched, protocmp.Transform())
}

// A task a GitHub trigger creates is linked by autolink to the agent's own
// schedule, referenced in the save that added it, and Fire wakes it.
func TestFireSchedule_Autolink(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "implementer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "github", Type: "issue_opened"}},
		Links: []*gritzv1.AgentLink{{
			Type:     model.LinkTypeSchedule,
			Events:   []*gritzv1.AgentLinkEvent{{Type: gritzevents.EventTypeScheduleFired, Wake: true}},
			Autolink: []string{"gritz://reference/nightly"},
		}},
		Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", Ref: "nightly", CronExpr: "0 3 * * *"}},
	}})
	sched := agent.Schedules[0]
	opened, err := h.Org.Client.TestEvent(t.Context(), &gritzv1.TestEventRequest{
		Source: "github",
		Type:   "issue_opened",
		Url:    "https://github.com/o/r/issues/1",
		Fire:   true,
	})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(opened.Agents, 1))
	task := opened.Agents[0].CreatedTaskId
	assert.DeepEqual(t,
		h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: task}),
		[]*gritzv1.TaskLink{{TaskId: task, Relevance: "autolink", Url: model.ScheduleURL(sched.Id), Kind: model.LinkTypeSchedule}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.TaskLink{}, "id", "created_at"),
	)

	// Act
	resp, err := h.Org.Client.FireSchedule(t.Context(), &gritzv1.FireScheduleRequest{ScheduleId: sched.Id})

	// Assert - delivered to the triggered task, and it wakes.
	assert.NilError(t, err)
	assert.DeepEqual(t, resp.TaskIds, []int64{task})
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task})
	last := events[len(events)-1]
	assert.Equal(t, last.GetExternal().GetType(), gritzevents.EventTypeScheduleFired)
	assert.Assert(t, last.Wake)
}
