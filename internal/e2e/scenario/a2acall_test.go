package scenario_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent"
	"github.com/gritzapp/gritz/internal/runner/workspace"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// gritzMCPArgs returns the arguments of the gritz MCP server in the agent
// config the runner wrote for the task.
func gritzMCPArgs(t *testing.T, h *harness.Harness, task int64) []string {
	t.Helper()
	var cfg agent.Config
	path := fmt.Sprintf("tmp/gritz/%d.json", task)
	assert.NilError(t, json.Unmarshal([]byte(h.Backend.ReadFile(task, path)), &cfg))
	return cfg.McpServers["gritz"].Args
}

// TestA2ACall runs a task that hands work to another agent through the
// runner and the driver: the caller's sandbox gets the call tools, the
// called agent's task runs with the message in its prompt and gets
// update_a2a_task, and its report starts a second run of the caller, which
// has gone idle, with the result in its prompt. The test acts as each coding
// agent with the token of its sandbox.
func TestA2ACall(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{
		// The task's token, for the test to call the API as its agent.
		Commands: []workspace.Command{{Run: "printenv GRITZ_TOKEN > token"}},
	}})
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Prompt:    "You are the worker.",
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		AgentId:  orchestrator.Id,
		Messages: []*gritzv1.MessageInput{{Text: "Get PR 7 reviewed."}},
	})
	callerRun := h.Agent.WaitRun(caller.ID)
	callerClient := h.Server.Client(strings.TrimSpace(h.Backend.ReadFile(caller.ID, "token")))

	// Assert - the caller's gritz MCP server is started with the call
	// tools' capability.
	assert.Assert(t, slices.Contains(gritzMCPArgs(t, h, caller.ID), "a2a_call"))

	// Act - the caller hands the worker work, and its run ends.
	sent, err := callerClient.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7.",
	})
	assert.NilError(t, err)
	callerRun.Complete()
	caller.WaitStatus(gritzv1.TaskStatus_COMPLETED)

	// Assert - the worker's task runs with the message, and can report.
	callee := sent.A2ATask.TaskId
	calleeRun := h.Agent.WaitRun(callee)
	assert.Assert(t, cmp.Contains(calleeRun.Prompt, "You are the worker."))
	assert.Assert(t, cmp.Contains(calleeRun.Prompt, "Review PR 7."))
	assert.Assert(t, cmp.Contains(calleeRun.Prompt, sent.A2ATask.Id))
	assert.Assert(t, slices.Contains(gritzMCPArgs(t, h, callee), "a2a"))
	calleeClient := h.Server.Client(strings.TrimSpace(h.Backend.ReadFile(callee, "token")))

	// Act - the worker reports, and its run ends.
	_, err = calleeClient.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.A2ATask.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good to me.",
	})
	assert.NilError(t, err)
	calleeRun.Complete()

	// Assert - the idle caller runs again, with the result in its prompt,
	// and the worker's task completes without a reminder.
	wake := h.Agent.WaitRun(caller.ID)
	assert.Assert(t, cmp.Contains(wake.Prompt, "Looks good to me."))
	assert.Assert(t, cmp.Contains(wake.Prompt, sent.A2ATask.Id))
	assert.Assert(t, cmp.Contains(wake.Prompt, `The A2A task you sent agent "worker" completed`))
	wake.Complete()
	caller.WaitStatus(gritzv1.TaskStatus_COMPLETED)
	h.Org.WaitTask(callee, func(task *gritzv1.Task) bool { return task.Status == gritzv1.TaskStatus_COMPLETED })
	assert.Assert(t, cmp.Len(h.Agent.Runs(callee), 1))
}
