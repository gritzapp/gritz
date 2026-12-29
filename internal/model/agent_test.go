package model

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

func TestAgentMatchTrigger(t *testing.T) {
	agent := &Agent{Triggers: []AgentTrigger{
		{Source: "github", Type: "pull_request_closed"},
		{Source: "github", Type: "issue_comment", Conditions: []Condition{{Attr: "body", Op: "prefix", Value: "gritz:"}}},
		{Source: "github", Type: "issue_comment", Public: true},
	}}
	tests := []struct {
		name   string
		event  InputEvent
		member bool
		want   int
		ok     bool
	}{
		{"first matching wins", InputEvent{Source: "github", Type: "issue_comment", Data: "gritz: fix it"}, true, 1, true},
		{"skips non-matching", InputEvent{Source: "github", Type: "issue_comment", Data: "hello"}, true, 2, true},
		{"skips non-admitting", InputEvent{Source: "github", Type: "issue_comment", Data: "gritz: fix it"}, false, 2, true},
		{"none matches", InputEvent{Source: "github", Type: "push"}, true, 0, false},
		{"none admits", InputEvent{Source: "github", Type: "pull_request_closed"}, false, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := agent.MatchTrigger(tt.event, tt.member)
			assert.Equal(t, ok, tt.ok)
			assert.Equal(t, got, tt.want)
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
