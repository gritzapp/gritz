package agentauth

// Capability flags grant tasks additional capabilities beyond their own task
// data. They are capabilities of the task's sandbox, not authscope grammar
// scopes.
const (
	// CapabilityGitHubToken allows issuing GitHub App installation tokens via
	// the CreateGitHubToken RPC.
	CapabilityGitHubToken = "github_token"
	// CapabilityA2A allows updating A2A tasks via the UpdateA2ATask RPC. Only
	// the server grants it, when it mints the token of a task that is
	// responsible for an A2A task.
	CapabilityA2A = "a2a"
	// CapabilityA2ACall allows sending A2A messages to other agents via the
	// SendA2AMessage, ListA2AAgents and CancelA2ACall RPCs. Only the server
	// grants it, when it mints the token of a task whose agent lists agents
	// to call, or that has started an A2A task.
	CapabilityA2ACall = "a2a_call"
)

// ValidCapability reports whether capability is a capability a workspace may
// declare and a caller may request for a task's token. CapabilityA2A and
// CapabilityA2ACall aren't: only the server grants them.
func ValidCapability(capability string) bool {
	switch capability {
	case CapabilityGitHubToken:
		return true
	default:
		return false
	}
}
