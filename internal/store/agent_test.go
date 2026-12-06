package store_test

import (
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestAgentCRUD(t *testing.T) {
	t.Parallel()
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()

	// Create
	agent := &model.Agent{
		OrgID:       org.OrgID,
		Name:        "implementer",
		Workspace:   "w",
		Runner:      "r",
		Prompt:      "Implement the issue and open a pull request.",
		AutoArchive: 24 * time.Hour,
		Variables:   map[string]string{"REPO": "gritz"},
		Triggers: []model.AgentTrigger{{
			Source:     "atlassian",
			Type:       "label_added",
			Conditions: []model.Condition{{Attr: "label", Op: "equals", Value: "build-it"}},
			Public:     true,
			YieldTo:    []string{"pr-owner"},
			Link:       "jira.issue",
			Prompt:     "Start from the issue's acceptance criteria.",
		}},
		Links: []model.AgentLink{
			{Type: "jira.issue", Events: []model.AgentLinkEvent{{Type: "comment_created"}}},
			{Type: "github.pr", Kind: "owned-pr", Claim: "pr-owner", Description: "PRs the task opens", Events: []model.AgentLinkEvent{{Type: "pull_request_review", Wake: true}, {Type: "pull_request_closed", Public: true}}},
		},
	}
	assert.NilError(t, s.CreateAgent(ctx, nil, agent))
	assert.Assert(t, agent.ID != 0)

	// Get round-trips every field.
	got, err := s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, agent)

	// Update replaces the stored agent.
	agent.Name = "builder"
	agent.Prompt = ""
	agent.AutoArchive = 0
	agent.Variables = nil
	agent.Triggers = nil
	agent.Links = []model.AgentLink{{Type: "github.pr"}}
	assert.NilError(t, s.UpdateAgent(ctx, nil, agent))

	got, err = s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, agent)

	// Delete hides it.
	assert.NilError(t, s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.DeleteAgent(ctx, tx, org.OrgID, agent.ID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}))
	_, err = s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestDeleteAgent_Soft(t *testing.T) {
	t.Parallel()
	// Arrange - an agent with an archived task.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := teststore.CreateAgent(t, s, org, nil)
	task := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: agent.ID})
	task.Archived = true
	assert.NilError(t, s.UpdateTask(ctx, nil, task))

	// Act
	err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.DeleteAgent(ctx, tx, org.OrgID, agent.ID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})

	// Assert - every method sees no agent, and the archived task still loads
	// with its agent's ID.
	assert.NilError(t, err)
	_, err = s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.ErrorIs(t, err, pgx.ErrNoRows)
	agents, err := s.ListAgents(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(agents, 0))
	assert.ErrorIs(t, s.UpdateAgent(ctx, nil, agent), pgx.ErrNoRows)
	err = s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		return s.LockLiveAgent(ctx, tx, org.OrgID, agent.ID)
	})
	assert.ErrorIs(t, err, pgx.ErrNoRows)
	err = s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		return s.DeleteAgent(ctx, tx, org.OrgID, agent.ID)
	})
	assert.ErrorIs(t, err, pgx.ErrNoRows)
	got, err := s.GetTask(ctx, nil, task.ID, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, got.AgentID, agent.ID)
}

func TestListAgents(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	b := &model.Agent{OrgID: org.OrgID, Name: "b", Workspace: "w", Runner: "r"}
	a := &model.Agent{OrgID: org.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	aTwin := &model.Agent{OrgID: org.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	elsewhere := &model.Agent{OrgID: other.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	for _, agent := range []*model.Agent{b, a, aTwin, elsewhere} {
		assert.NilError(t, s.CreateAgent(ctx, nil, agent))
	}

	// Act
	got, err := s.ListAgents(ctx, nil, org.OrgID)

	// Assert - only the org's agents, ordered by name and ID
	assert.NilError(t, err)
	assert.DeepEqual(t, got, []*model.Agent{a, aTwin, b})
}

func TestGetAgent_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := &model.Agent{OrgID: org.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	assert.NilError(t, s.CreateAgent(ctx, nil, agent))

	// Act
	_, err := s.GetAgent(ctx, nil, other.OrgID, agent.ID)

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestUpdateAgent_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := &model.Agent{OrgID: org.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	assert.NilError(t, s.CreateAgent(ctx, nil, agent))

	// Act
	err := s.UpdateAgent(ctx, nil, &model.Agent{ID: agent.ID, OrgID: other.OrgID, Name: "b", Workspace: "w", Runner: "r"})

	// Assert - the other org can't touch it, and it is unchanged
	assert.ErrorIs(t, err, pgx.ErrNoRows)
	got, err := s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, agent)
}

func TestDeleteAgent_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := &model.Agent{OrgID: org.OrgID, Name: "a", Workspace: "w", Runner: "r"}
	assert.NilError(t, s.CreateAgent(ctx, nil, agent))

	// Act
	err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		return s.DeleteAgent(ctx, tx, other.OrgID, agent.ID)
	})

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
	_, err = s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
}

func TestDeleteAgent_InUse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		using func(t *testing.T, s *store.Store, org *teststore.Org, agentID int64)
		err   error
	}{
		{
			name: "unarchived task",
			using: func(t *testing.T, s *store.Store, org *teststore.Org, agentID int64) {
				teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: agentID})
			},
			err: store.ErrAgentInUse,
		},
		{
			name: "schedule",
			using: func(t *testing.T, s *store.Store, org *teststore.Org, agentID int64) {
				agent, err := s.GetAgent(t.Context(), nil, org.OrgID, agentID)
				assert.NilError(t, err)
				agent.Schedules = []*model.Schedule{{CronExpr: "@daily", Timezone: "UTC"}}
				assert.NilError(t, s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
					if err := s.UpdateAgent(t.Context(), tx, agent); err != nil {
						return err
					}
					return tx.Commit(t.Context())
				}))
			},
		},
		{
			name: "archived task",
			using: func(t *testing.T, s *store.Store, org *teststore.Org, agentID int64) {
				task := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: agentID})
				task.Archived = true
				assert.NilError(t, s.UpdateTask(t.Context(), nil, task))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			s := teststore.New(t)
			org := teststore.CreateOrg(t, s, nil)
			agent := teststore.CreateAgent(t, s, org, nil)
			tt.using(t, s, org, agent.ID)

			// Act
			err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
				return s.DeleteAgent(t.Context(), tx, org.OrgID, agent.ID)
			})

			// Assert
			if tt.err != nil {
				assert.ErrorIs(t, err, tt.err)
			} else {
				assert.NilError(t, err)
			}
		})
	}
}

func TestListAgentsForEvent(t *testing.T) {
	t.Parallel()
	// Arrange: an agent in a member org (the actor belongs to it) and one in a
	// distinct org the actor is NOT a member of.
	s := teststore.New(t)
	memberOrg := teststore.CreateOrg(t, s, nil)
	nonMemberOrg := teststore.CreateOrg(t, s, nil)
	memberAgent := teststore.CreateAgent(t, s, memberOrg, nil)
	nonMemberAgent := teststore.CreateAgent(t, s, nonMemberOrg, nil)

	// Act
	result, err := s.ListAgentsForEvent(t.Context(), nil, memberOrg.UserID, []int64{nonMemberOrg.OrgID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, result, []store.EventAgent{
		{Agent: memberAgent, IsMember: true},
		{Agent: nonMemberAgent, IsMember: false},
	})
}

func TestListAgentsForEvent_MembershipWins(t *testing.T) {
	t.Parallel()
	// Arrange: an org the actor is a member of, also named in the passed orgs.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	agent := teststore.CreateAgent(t, s, org, nil)

	// Act
	result, err := s.ListAgentsForEvent(t.Context(), nil, org.UserID, []int64{org.OrgID})

	// Assert: the org's agent is returned once, from the member branch.
	assert.NilError(t, err)
	assert.DeepEqual(t, result, []store.EventAgent{{Agent: agent, IsMember: true}})
}

func TestListAgentsForEvent_ExcludesArchivedOrgs(t *testing.T) {
	t.Parallel()
	// Arrange: an archived member org and an archived non-member org, each
	// with an agent.
	s := teststore.New(t)
	memberOrg := teststore.CreateOrg(t, s, nil)
	teststore.CreateAgent(t, s, memberOrg, nil)
	assert.NilError(t, s.ArchiveOrg(t.Context(), nil, memberOrg.OrgID))
	nonMemberOrg := teststore.CreateOrg(t, s, nil)
	teststore.CreateAgent(t, s, nonMemberOrg, nil)
	assert.NilError(t, s.ArchiveOrg(t.Context(), nil, nonMemberOrg.OrgID))

	// Act
	result, err := s.ListAgentsForEvent(t.Context(), nil, memberOrg.UserID, []int64{nonMemberOrg.OrgID})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(result, 0))
}

func TestListAgentsForEvent_EmptyUser(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	agent := teststore.CreateAgent(t, s, org, nil)

	// Act: an empty user id yields just the non-member branch.
	result, err := s.ListAgentsForEvent(t.Context(), nil, "", []int64{org.OrgID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, result, []store.EventAgent{{Agent: agent, IsMember: false}})
}

func TestListAgentsForEvent_ExcludesDeletedAgents(t *testing.T) {
	t.Parallel()
	// Arrange: a live agent and a deleted one in the actor's org.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	live := teststore.CreateAgent(t, s, org, &model.Agent{Name: "live"})
	deleted := teststore.CreateAgent(t, s, org, &model.Agent{Name: "deleted"})
	assert.NilError(t, s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		if err := s.DeleteAgent(t.Context(), tx, org.OrgID, deleted.ID); err != nil {
			return err
		}
		return tx.Commit(t.Context())
	}))

	// Act
	result, err := s.ListAgentsForEvent(t.Context(), nil, org.UserID, nil)

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, result, []store.EventAgent{{Agent: live, IsMember: true}})
}

func TestAgentSchedules_CreateGetList(t *testing.T) {
	t.Parallel()
	// Arrange - run state in the future, so no schedule is due.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	next := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond)
	last := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	task := teststore.CreateTask(t, s, teststore.CreateOrg(t, s, nil), nil)
	agent := &model.Agent{
		OrgID:     org.OrgID,
		Name:      "bumper",
		Workspace: "w",
		Runner:    "r",
		Schedules: []*model.Schedule{
			{Name: "nightly", CronExpr: "0 3 * * *", Timezone: "Europe/Paris", Enabled: true, NextRunAt: &next, LastRunAt: &last, LastTaskID: &task.ID, Prompt: "Bump outdated dependencies."},
			{Name: "weekend", CronExpr: "0 9 * * 6", Timezone: "UTC"},
		},
	}
	bare := &model.Agent{OrgID: org.OrgID, Name: "bare", Workspace: "w", Runner: "r"}

	// Act
	assert.NilError(t, s.CreateAgent(ctx, nil, agent))
	assert.NilError(t, s.CreateAgent(ctx, nil, bare))

	// Assert - the schedules got IDs and their agent, and load in order.
	for _, sched := range agent.Schedules {
		assert.Assert(t, sched.ID != 0)
		assert.Equal(t, sched.OrgID, org.OrgID)
		assert.Equal(t, sched.AgentID, agent.ID)
	}
	got, err := s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, agent)
	list, err := s.ListAgents(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, list, []*model.Agent{bare, agent})
}

func TestUpdateAgent_Schedules(t *testing.T) {
	t.Parallel()
	// Arrange - an agent with schedules a, b and c.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := teststore.CreateAgent(t, s, org, &model.Agent{Schedules: []*model.Schedule{
		{Name: "a", CronExpr: "@daily", Timezone: "UTC"},
		{Name: "b", CronExpr: "@daily", Timezone: "UTC"},
		{Name: "c", CronExpr: "@daily", Timezone: "UTC"},
	}})
	a, b, c := agent.Schedules[0], agent.Schedules[1], agent.Schedules[2]

	// Act - c renamed, given a prompt and moved first, a new d, a last, and b
	// left out.
	c.Name = "c2"
	c.Prompt = "Start with Go modules."
	d := &model.Schedule{Name: "d", CronExpr: "@hourly", Timezone: "UTC"}
	agent.Schedules = []*model.Schedule{c, d, a}
	err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.UpdateAgent(ctx, tx, agent); err != nil {
			return err
		}
		return tx.Commit(t.Context())
	})

	// Assert - c and a keep their IDs, d gets one, b is gone.
	assert.NilError(t, err)
	assert.Assert(t, d.ID != 0)
	got, err := s.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Schedules, []*model.Schedule{c, d, a})
	exists, err := store.ScheduleExists(ctx, s, b.ID)
	assert.NilError(t, err)
	assert.Assert(t, !exists)
}

func TestUpdateAgent_ForeignSchedule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		owner func(t *testing.T, s *store.Store, org *teststore.Org) *model.Agent
	}{
		{
			name: "another agent's",
			owner: func(t *testing.T, s *store.Store, org *teststore.Org) *model.Agent {
				return teststore.CreateAgent(t, s, org, &model.Agent{Name: "owner"})
			},
		},
		{
			name: "another org's",
			owner: func(t *testing.T, s *store.Store, org *teststore.Org) *model.Agent {
				return teststore.CreateAgent(t, s, teststore.CreateOrg(t, s, nil), &model.Agent{Name: "owner"})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			s := teststore.New(t)
			org := teststore.CreateOrg(t, s, nil)
			ctx := t.Context()
			owner := tt.owner(t, s, org)
			owner.Schedules = []*model.Schedule{{Name: "theirs", CronExpr: "@daily", Timezone: "UTC"}}
			assert.NilError(t, s.UpdateAgent(ctx, nil, owner))
			theirs := owner.Schedules[0]
			agent := teststore.CreateAgent(t, s, org, nil)

			// Act
			agent.Schedules = []*model.Schedule{{ID: theirs.ID, Name: "mine", CronExpr: "@hourly", Timezone: "UTC"}}
			err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
				if err := s.UpdateAgent(ctx, tx, agent); err != nil {
					return err
				}
				return tx.Commit(t.Context())
			})

			// Assert - the save fails, and the schedule stays its owner's.
			assert.ErrorContains(t, err, "is not a schedule of agent")
			got, err := s.GetAgent(ctx, nil, owner.OrgID, owner.ID)
			assert.NilError(t, err)
			assert.DeepEqual(t, got.Schedules, []*model.Schedule{theirs})
		})
	}
}

func TestLockAgentSchedules(t *testing.T) {
	t.Parallel()
	// Arrange - an agent with two schedules, beside another agent's.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := teststore.CreateAgent(t, s, org, &model.Agent{Schedules: []*model.Schedule{
		{Name: "a", CronExpr: "@daily", Timezone: "UTC"},
		{Name: "b", CronExpr: "@daily", Timezone: "UTC"},
	}})
	teststore.CreateAgent(t, s, org, &model.Agent{Name: "other", Schedules: []*model.Schedule{
		{Name: "c", CronExpr: "@daily", Timezone: "UTC"},
	}})

	// Act
	var got map[int64]*model.Schedule
	err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		var err error
		got, err = s.LockAgentSchedules(ctx, tx, org.OrgID, agent.ID)
		return err
	})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, got, map[int64]*model.Schedule{
		agent.Schedules[0].ID: agent.Schedules[0],
		agent.Schedules[1].ID: agent.Schedules[1],
	})
}

func TestDeleteAgent_DeletesSchedules(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	ctx := t.Context()
	agent := teststore.CreateAgent(t, s, org, &model.Agent{Schedules: []*model.Schedule{
		{Name: "a", CronExpr: "@daily", Timezone: "UTC"},
	}})
	other := teststore.CreateAgent(t, s, org, &model.Agent{Name: "other", Schedules: []*model.Schedule{
		{Name: "b", CronExpr: "@daily", Timezone: "UTC"},
	}})

	// Act
	err := s.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.DeleteAgent(ctx, tx, org.OrgID, agent.ID); err != nil {
			return err
		}
		return tx.Commit(t.Context())
	})

	// Assert - its schedule is gone, the other agent's stays.
	assert.NilError(t, err)
	exists, err := store.ScheduleExists(ctx, s, agent.Schedules[0].ID)
	assert.NilError(t, err)
	assert.Assert(t, !exists)
	got, err := s.GetAgent(ctx, nil, org.OrgID, other.ID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got.Schedules, other.Schedules)
}
