package agentauth

// Capability flags grant tasks additional capabilities beyond their own task
// data. They are capabilities of the task's sandbox, not authscope grammar
// scopes.
const (
	// CapabilityGitHubToken allows issuing GitHub App installation tokens via
	// the CreateGitHubToken RPC.
	CapabilityGitHubToken = "github_token"
	// CapabilityA2A allows updating A2A tasks via the UpdateA2ATask RPC. Only
	// the task's agent's A2A setting grants it: the server adds it when it
	// mints the task's token.
	CapabilityA2A = "a2a"
)

// ValidCapability reports whether capability is a capability a workspace may
// declare and a caller may request for a task's token. CapabilityA2A isn't:
// only the agent's setting grants it.
func ValidCapability(capability string) bool {
	switch capability {
	case CapabilityGitHubToken:
		return true
	default:
		return false
	}
}
