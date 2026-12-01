package agent

import (
	"encoding/json"
	"testing"

	"gotest.tools/v3/assert"
)

func TestOpenCodeAgent_ConfigContent(t *testing.T) {
	tests := []struct {
		name       string
		mcpServers map[string]McpServer
		options    *OpenCodeOptions
		want       string
	}{
		{
			name:    "no servers",
			options: &OpenCodeOptions{},
			want:    `{"mcp":{},"permission":"allow","autoupdate":false}`,
		},
		{
			name: "stdio",
			mcpServers: map[string]McpServer{
				"gritz": {Type: "stdio", Command: "gritz", Args: []string{"tool", "agent-mcp"}, Env: map[string]string{"GRITZ_TASK_ID": "7"}},
			},
			options: &OpenCodeOptions{},
			want:    `{"mcp":{"gritz":{"type":"local","command":["gritz","tool","agent-mcp"],"environment":{"GRITZ_TASK_ID":"7"}}},"permission":"allow","autoupdate":false}`,
		},
		{
			name: "stdio without args or env",
			mcpServers: map[string]McpServer{
				"stub": {Type: "stdio", Command: "stub"},
			},
			options: &OpenCodeOptions{},
			want:    `{"mcp":{"stub":{"type":"local","command":["stub"]}},"permission":"allow","autoupdate":false}`,
		},
		{
			name: "http and sse",
			mcpServers: map[string]McpServer{
				"linear": {Type: "http", URL: "https://mcp.linear.app/mcp", Headers: map[string]string{"Authorization": "Bearer x"}},
				"legacy": {Type: "sse", URL: "https://example.com/sse"},
			},
			options: &OpenCodeOptions{},
			want:    `{"mcp":{"linear":{"type":"remote","url":"https://mcp.linear.app/mcp","headers":{"Authorization":"Bearer x"}},"legacy":{"type":"remote","url":"https://example.com/sse"}},"permission":"allow","autoupdate":false}`,
		},
		{
			name: "options config is merged and gritz keys win",
			mcpServers: map[string]McpServer{
				"stub": {Type: "stdio", Command: "stub"},
			},
			options: &OpenCodeOptions{Config: map[string]any{
				"provider":   map[string]any{"bedrock": map[string]any{"options": map[string]any{"apiKey": "{env:AWS_BEARER_TOKEN_BEDROCK}"}}},
				"autoupdate": true,
			}},
			want: `{"provider":{"bedrock":{"options":{"apiKey":"{env:AWS_BEARER_TOKEN_BEDROCK}"}}},"mcp":{"stub":{"type":"local","command":["stub"]}},"permission":"allow","autoupdate":false}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			a := &OpenCodeAgent{mcpServers: tt.mcpServers, options: tt.options}

			// Act
			got, err := a.configContent()

			// Assert
			assert.NilError(t, err)
			var gotV, wantV any
			assert.NilError(t, json.Unmarshal(got, &gotV))
			assert.NilError(t, json.Unmarshal([]byte(tt.want), &wantV))
			assert.DeepEqual(t, gotV, wantV)
		})
	}
}
