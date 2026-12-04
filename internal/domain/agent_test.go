package domain

import (
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

func TestAgentLink(t *testing.T) {
	agent := &Agent{Links: []AgentLink{
		{Type: "jira.issue"},
		{Type: "github.pr", Kind: "owned-pr", Claim: "pr-owner"},
		{Type: "github.pr"},
	}}
	tests := []struct {
		kind string
		want AgentLink
		ok   bool
	}{
		{"jira.issue", AgentLink{Type: "jira.issue"}, true},
		{"owned-pr", AgentLink{Type: "github.pr", Kind: "owned-pr", Claim: "pr-owner"}, true},
		{"github.pr", AgentLink{Type: "github.pr"}, true},
		{"missing", AgentLink{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			got, ok := agent.Link(tt.kind)
			assert.Equal(t, ok, tt.ok)
			assert.DeepEqual(t, got, tt.want)
		})
	}
}

// TestAgentTask pins the agent -> task mapping: a pending/start task carrying
// the agent's template.
func TestAgentTask(t *testing.T) {
	agent := &Agent{
		ID:          3,
		OrgID:       7,
		Name:        "deps",
		Runner:      "r",
		Workspace:   "w",
		Prompt:      "Bump outdated dependencies.",
		AutoArchive: time.Hour,
		Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
	}
	assert.DeepEqual(t, agent.Task("nightly"), &Task{
		Name:        "nightly",
		Runner:      "r",
		Workspace:   "w",
		AgentID:     3,
		Status:      TaskStatusPending,
		Command:     TaskCommandStart,
		Version:     1,
		OrgID:       7,
		AutoArchive: time.Hour,
		Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
	})
}
